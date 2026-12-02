package dms

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"net"
	"net/textproto"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const proofMilterSocket = "/var/spool/postfix/private/anas-intake-milter.sock"
const proofLMTPSocket = "/var/spool/postfix/private/anas-intake-lmtp.sock"

// StartNativeProof is invoked by the existing adapter, not an extra service.
// Startup acquires exclusive process ownership before replacing stale sockets.
// The HTTP adapter remains available for initial mailbox creation while native
// Postfix/Dovecot complete their own startup.
func (a *Adapter) StartNativeProof(ctx context.Context) (func(), error) {
	if privateProofDirectory(a.StateDir) != nil || a.CapacityBytes < 1<<20 {
		return nil, ErrUnavailable
	}
	lockPath := filepath.Join(a.StateDir, "native-proof.lock")
	if info, err := os.Lstat(lockPath); err == nil && (!info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0) || err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, ErrUnavailable
	}
	lock, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, ErrUnavailable
	}
	if lockNativeProof(lock) != nil {
		lock.Close()
		return nil, ErrUnavailable
	}
	postfix, err := user.Lookup("postfix")
	if err != nil {
		lock.Close()
		return nil, ErrUnavailable
	}
	uid, e1 := strconv.Atoi(postfix.Uid)
	gid, e2 := strconv.Atoi(postfix.Gid)
	if e1 != nil || e2 != nil || uid < 1 || gid < 1 {
		lock.Close()
		return nil, ErrUnavailable
	}
	// One maximum-size intake needs its archive plus three transport/proof
	// copies before a native quota decision is possible, even for a small box.
	// This is a derived staging allowance, not an increased mailbox quota.
	p := &nativeProof{root: filepath.Join(a.StateDir, "delivery-proof"), intakeRoot: filepath.Join(a.StateDir, "intake"), capacity: max(a.CapacityBytes, 4*proofMessageMax)}
	if os.MkdirAll(p.root, 0700) != nil || privateProofDirectory(p.root) != nil {
		lock.Close()
		return nil, ErrUnavailable
	}
	if p.removeTemps() != nil {
		lock.Close()
		return nil, ErrUnavailable
	}
	ctx, cancel := context.WithCancel(ctx)
	var listeners []*net.UnixListener
	var listenerMu sync.Mutex
	var workers sync.WaitGroup
	var once sync.Once
	a.nativeProof = p
	closeNativeAdmission := a.startNativeAdmission(ctx, uid, gid)
	closeAll := func() {
		once.Do(func() {
			closeNativeAdmission()
			cancel()
			p.protocolReady.Store(false)
			listenerMu.Lock()
			for _, listener := range listeners {
				listener.Close()
			}
			listenerMu.Unlock()
			workers.Wait()
			lock.Close()
		})
	}
	workers.Add(1)
	go func() {
		defer workers.Done()
		// DMS moves the initial Postfix spool into persistent storage after
		// creating its first mailbox. Binding earlier leaves copied, stale
		// socket inodes. HTTP must serve that bootstrap without waiting here.
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		for !nativeProofProcessesReady(ctx) {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
		listenerMu.Lock()
		if ctx.Err() != nil {
			listenerMu.Unlock()
			return
		}
		for _, path := range []string{proofMilterSocket, proofLMTPSocket} {
			if info, err := os.Lstat(path); err == nil {
				if info.Mode()&os.ModeSocket == 0 || os.Remove(path) != nil {
					listenerMu.Unlock()
					log.Print("DMS native proof listener unavailable")
					return
				}
			} else if !errors.Is(err, os.ErrNotExist) {
				listenerMu.Unlock()
				log.Print("DMS native proof listener unavailable")
				return
			}
			listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
			if err != nil {
				listenerMu.Unlock()
				log.Print("DMS native proof listener unavailable")
				return
			}
			listeners = append(listeners, listener)
			if os.Chown(path, 0, gid) != nil || os.Chmod(path, 0660) != nil {
				listenerMu.Unlock()
				log.Print("DMS native proof listener unavailable")
				return
			}
			info, err := os.Lstat(path)
			if err != nil {
				listenerMu.Unlock()
				log.Print("DMS native proof listener unavailable")
				return
			}
			p.socketFiles = append(p.socketFiles, info)
		}
		for i, listener := range listeners {
			// Intake is serialized; bounded slots allow overlap with native
			// queued delivery without unbounded MIME allocations.
			slots := make(chan struct{}, 2)
			workers.Add(1)
			go func(i int, listener *net.UnixListener) {
				defer workers.Done()
				for {
					conn, err := listener.AcceptUnix()
					if err != nil {
						return
					}
					select {
					case slots <- struct{}{}:
						workers.Add(1)
						go func() {
							defer workers.Done()
							defer func() { <-slots }()
							if i == 0 {
								p.milter(ctx, conn, uid)
							} else {
								p.lmtp(ctx, conn, uid)
							}
						}()
					default:
						conn.Close()
					}
				}
			}(i, listener)
		}
		p.protocolReady.Store(true)
		listenerMu.Unlock()
	}()
	return closeAll, nil
}

func nativeProofProcessesReady(ctx context.Context) bool {
	if _, err := command(ctx, "/usr/sbin/postfix", "status"); err != nil || !nativeIntakeProtected(ctx) {
		return false
	}
	info, err := os.Lstat("/var/run/dovecot/lmtp")
	if err != nil || info.Mode()&os.ModeSocket == 0 {
		return false
	}
	filters, err := command(ctx, "/usr/sbin/postconf", "-xh", "smtpd_milters")
	match := nativeRspamdEndpoint.FindStringSubmatch(strings.TrimSpace(filters))
	if err != nil || len(match) != 3 {
		return false
	}
	conn, err := (&net.Dialer{Timeout: time.Second}).DialContext(ctx, "tcp", "127.0.0.1:"+match[2])
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

func (p *nativeProof) ready() bool {
	if !p.protocolReady.Load() || len(p.socketFiles) != 2 {
		return false
	}
	for i, path := range []string{proofMilterSocket, proofLMTPSocket} {
		info, err := os.Lstat(path)
		if err != nil || !os.SameFile(info, p.socketFiles[i]) {
			return false
		}
	}
	return true
}

func proofMessageToken(raw []byte) (string, error) {
	headers, _, err := splitProofMessage(raw)
	if err != nil {
		return "", err
	}
	token := ""
	for _, header := range headers {
		name, value, _ := bytes.Cut(header, []byte(":"))
		if bytes.EqualFold(name, []byte(intakeHeader)) {
			if token != "" {
				return "", ErrConflict
			}
			token = strings.TrimSpace(string(value))
		}
	}
	if !intakeID.MatchString(token) {
		return "", ErrConflict
	}
	return token, nil
}

func (p *nativeProof) lmtp(ctx context.Context, conn net.Conn, postfixUID int) {
	defer conn.Close()
	if !proofPeer(conn, postfixUID) {
		return
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	_ = conn.SetDeadline(time.Now().Add(45 * time.Second))
	wire := textproto.NewConn(conn)
	if wire.PrintfLine("220 ANAS private native delivery") != nil {
		return
	}
	sender, target := false, ""
	for {
		// textproto.ReadLine has no per-command bound. Read the command from
		// its shared buffered reader and require the SMTP CRLF framing.
		line, err := wire.R.ReadSlice('\n')
		if err != nil || len(line) > 4096 || !bytes.HasSuffix(line, []byte("\r\n")) {
			return
		}
		command := string(line[:len(line)-2])
		upper := strings.ToUpper(command)
		code, message := 250, "OK"
		switch {
		case strings.HasPrefix(upper, "LHLO "):
			sender, target = false, ""
		case upper == "MAIL FROM:<>":
			sender, target = true, ""
		case strings.HasPrefix(upper, "RCPT TO:<") && strings.HasSuffix(command, ">") && sender && target == "":
			candidate := command[len("RCPT TO:<") : len(command)-1]
			if !strings.HasSuffix(candidate, "@"+ProtocolRealm) || !login.MatchString(strings.TrimSuffix(candidate, "@"+ProtocolRealm)) {
				code, message = 550, "Invalid private target"
			} else {
				target = candidate
			}
		case upper == "DATA" && sender && target != "":
			if wire.PrintfLine("354 Send verified message") != nil {
				return
			}
			raw, err := readProofSMTPData(wire.R)
			if err != nil {
				return
			}
			token, err := proofMessageToken(raw)
			if err != nil {
				code = 550
			} else {
				code = p.deliver(token, target, raw, nativeProofSend)
				if code == 451 {
					p.mu.Lock()
					var attempt proofAttempt
					if readProofJSON(filepath.Join(p.root, token), "native-attempt.json", &attempt) == nil && attempt.Result.Kind == "quota" {
						message = "Native quota refusal; completion unknown"
					}
					p.mu.Unlock()
				}
			}
			clear(raw)
			if message == "OK" {
				message = "Private delivery result"
			}
			sender, target = false, ""
		case upper == "RSET":
			sender, target = false, ""
		case upper == "QUIT":
			_ = wire.PrintfLine("221 Bye")
			return
		case upper == "NOOP":
		default:
			code, message = 550, "Unsupported private command"
		}
		if wire.PrintfLine("%d %s", code, message) != nil {
			return
		}
	}
}

// Preserve exact CRLF bytes and undo only SMTP dot transparency. In particular,
// textproto.DotReader's LF normalization must not weaken the byte comparison.
func readProofSMTPData(reader *bufio.Reader) ([]byte, error) {
	var raw bytes.Buffer
	for {
		var line []byte
		for {
			part, err := reader.ReadSlice('\n')
			if raw.Len()+len(line)+len(part) > proofMessageMax {
				return nil, ErrConflict
			}
			line = append(line, part...)
			if errors.Is(err, bufio.ErrBufferFull) {
				continue
			}
			if err != nil {
				return nil, ErrConflict
			}
			break
		}
		if !bytes.HasSuffix(line, []byte("\r\n")) {
			return nil, ErrConflict
		}
		if bytes.Equal(line, []byte(".\r\n")) {
			return raw.Bytes(), nil
		}
		if line[0] == '.' {
			if len(line) < 2 || line[1] != '.' {
				return nil, ErrConflict
			}
			line = line[1:]
		}
		raw.Write(line)
	}
}

func nativeProofError(err error, beforeData bool) proofNativeResult {
	var smtp *textproto.Error
	if errors.As(err, &smtp) && smtp.Code >= 400 && smtp.Code <= 599 {
		kind := "temporary"
		if smtp.Code >= 500 {
			kind = "rejected"
		}
		if strings.Contains(strings.ToLower(smtp.Msg), "quota") || strings.Contains(strings.ToLower(smtp.Msg), "mailbox is full") {
			kind = "quota"
		}
		return proofNativeResult{smtp.Code, kind, beforeData}
	}
	return proofNativeResult{0, "unknown", beforeData}
}

func nativeProofSend(target string, raw []byte) proofNativeResult {
	path := "/var/run/dovecot/lmtp"
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeSocket == 0 {
		return nativeProofError(err, true)
	}
	conn, err := net.DialTimeout("unix", path, 5*time.Second)
	if err != nil {
		return nativeProofError(err, true)
	}
	defer conn.Close()
	// The native socket is created by the Dovecot root master. An alternate
	// listener with Postfix peer identity cannot forge successful processing.
	if !proofPeer(conn, 0) {
		return nativeProofError(ErrUnavailable, true)
	}
	_ = conn.SetDeadline(time.Now().Add(25 * time.Second))
	wire := textproto.NewConn(conn)
	if _, _, err = wire.ReadResponse(220); err != nil {
		return nativeProofError(err, true)
	}
	if err = wire.PrintfLine("LHLO anas-controlled-intake"); err != nil {
		return nativeProofError(err, true)
	}
	_, features, err := wire.ReadResponse(250)
	if err != nil {
		return nativeProofError(err, true)
	}
	mailFrom := "MAIL FROM:<>"
	for _, line := range strings.Split(features, "\n") {
		fields := strings.Fields(line)
		if len(fields) > 0 && strings.EqualFold(fields[0], "SIZE") {
			mailFrom += " SIZE=" + strconv.Itoa(len(raw))
			break
		}
	}
	for _, row := range []string{mailFrom, "RCPT TO:<" + target + ">"} {
		if err = wire.PrintfLine("%s", row); err != nil {
			return nativeProofError(err, true)
		}
		if _, _, err = wire.ReadResponse(250); err != nil {
			return nativeProofError(err, true)
		}
	}
	if err = wire.PrintfLine("DATA"); err != nil {
		return nativeProofError(err, false)
	}
	if _, _, err = wire.ReadResponse(354); err != nil {
		return nativeProofError(err, false)
	}
	writer := wire.DotWriter()
	if _, err = io.Copy(writer, bytes.NewReader(raw)); err != nil {
		return nativeProofError(err, false)
	}
	if err = writer.Close(); err != nil {
		return nativeProofError(err, false)
	}
	if _, _, err = wire.ReadResponse(250); err != nil {
		return nativeProofError(err, false)
	}
	return proofNativeResult{250, "processed", false}
}
