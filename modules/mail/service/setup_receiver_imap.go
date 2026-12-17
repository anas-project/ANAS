package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/anas-project/ANAS/modules/mail/sourceproof"
	"github.com/anas-project/ANAS/modules/mail/store"
)

var errSetupReceiver = errors.New("independent receiver observation unavailable")

// This is a private, one-command maintenance input. It is never a public HTTP
// DTO, a stored credential or an endpoint inferred from the canary recipient.
type setupReceiverCredentials struct {
	Host           string `json:"host"`
	Account        string `json:"account"`
	Mailbox        string `json:"mailbox"`
	Authentication string `json:"authentication"`
	Password       string `json:"password,omitempty"`
	AccessToken    string `json:"access_token,omitempty"`
}

func (setupReceiverCredentials) String() string     { return "[private receiver credentials]" }
func (v setupReceiverCredentials) GoString() string { return v.String() }

func (v setupReceiverCredentials) valid(c store.SetupReceiverClaim, nativeHost string) bool {
	if !store.SetupReceiverIndependent(c, v.Host, v.Account, v.Mailbox) || strings.EqualFold(v.Host, nativeHost) ||
		strings.ContainsAny(v.Password+v.AccessToken, "\r\n\x00") || len(v.Password) > 4096 || len(v.AccessToken) > 8192 {
		return false
	}
	return v.Authentication == "password" && v.Password != "" && v.AccessToken == "" || v.Authentication == "XOAUTH2" && v.AccessToken != "" && v.Password == ""
}

func receiverQuote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

type receiverIMAP struct {
	conn      net.Conn
	reader    *bufio.Reader
	until     time.Time
	remaining int
	sequence  int
}

func (c *receiverIMAP) deadline() error {
	un := time.Now().Add(6 * time.Second)
	if c.until.Before(un) {
		un = c.until
	}
	if !un.After(time.Now()) {
		return errSetupReceiver
	}
	return c.conn.SetDeadline(un)
}
func (c *receiverIMAP) line() (string, error) {
	var raw []byte
	for {
		part, err := c.reader.ReadSlice('\n')
		c.remaining -= len(part)
		if c.remaining < 0 || len(raw)+len(part) > 8192 {
			return "", errSetupReceiver
		}
		raw = append(raw, part...)
		if err == bufio.ErrBufferFull {
			continue
		}
		if err != nil {
			return "", errSetupReceiver
		}
		break
	}
	if !strings.HasSuffix(string(raw), "\r\n") {
		return "", errSetupReceiver
	}
	return string(raw[:len(raw)-2]), nil
}
func (c *receiverIMAP) begin(command string) (string, error) {
	if err := c.deadline(); err != nil {
		return "", errSetupReceiver
	}
	c.sequence++
	tag := fmt.Sprintf("R%04d", c.sequence)
	if _, err := io.WriteString(c.conn, tag+" "+command+"\r\n"); err != nil {
		return "", errSetupReceiver
	}
	return tag, nil
}
func (c *receiverIMAP) completion(tag string) ([]string, error) {
	var rows []string
	for i := 0; i < 128; i++ {
		line, err := c.line()
		if err != nil {
			return nil, errSetupReceiver
		}
		if strings.HasPrefix(line, tag+" ") {
			if line != tag+" OK" && !strings.HasPrefix(line, tag+" OK ") {
				return nil, errSetupReceiver
			}
			return rows, nil
		}
		if !strings.HasPrefix(line, "* ") || strings.HasSuffix(line, "}") {
			return nil, errSetupReceiver
		}
		rows = append(rows, line)
	}
	return nil, errSetupReceiver
}
func (c *receiverIMAP) command(command string) ([]string, error) {
	tag, err := c.begin(command)
	if err != nil {
		return nil, err
	}
	return c.completion(tag)
}

// Require exactly one UID across all search hints, including rewritten IDs.
func (c *receiverIMAP) uniqueUID(criteria []string) (uint32, error) {
	var uid uint32
	for _, key := range criteria {
		rows, err := c.command("UID SEARCH " + key)
		if err != nil {
			return 0, err
		}
		seen := false
		for _, line := range rows {
			if line != "* SEARCH" && !strings.HasPrefix(line, "* SEARCH ") {
				continue
			}
			fields := strings.Fields(line)
			if seen || len(fields) > 3 {
				return 0, errSetupReceiver
			}
			seen = true
			if len(fields) == 2 {
				continue
			}
			n, err := strconv.ParseUint(fields[2], 10, 32)
			if err != nil || n == 0 || uid != 0 && uid != uint32(n) {
				return 0, errSetupReceiver
			}
			uid = uint32(n)
		}
		if !seen {
			return 0, errSetupReceiver
		}
	}
	if uid == 0 {
		return 0, errSetupReceiver
	}
	return uid, nil
}

var receiverValidity = regexp.MustCompile(`^\* STATUS ("(?:[^"\\]|\\.)*"|[^ ()]+) \(UIDVALIDITY ([1-9][0-9]*)\)$`)

func (c *receiverIMAP) validity(mailbox string) (uint32, error) {
	rows, err := c.command("STATUS " + receiverQuote(mailbox) + " (UIDVALIDITY)")
	if err != nil {
		return 0, err
	}
	var number uint32
	for _, line := range rows {
		m := receiverValidity.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		if number != 0 || m[1] != mailbox && m[1] != receiverQuote(mailbox) {
			return 0, errSetupReceiver
		}
		n, err := strconv.ParseUint(m[2], 10, 32)
		if err != nil || n == 0 {
			return 0, errSetupReceiver
		}
		number = uint32(n)
	}
	if number == 0 {
		return 0, errSetupReceiver
	}
	return number, nil
}

var receiverFetchUID = regexp.MustCompile(`(?:^|[ (])UID ([1-9][0-9]*)\b`)
var receiverFetchSize = regexp.MustCompile(`(?:^|[ (])RFC822.SIZE ([1-9][0-9]*)\b`)
var receiverFetchLiteral = regexp.MustCompile(` BODY\[\] \{([0-9]+)\}$`)

func (c *receiverIMAP) fetch(uid uint32) ([]byte, error) {
	tag, err := c.begin(fmt.Sprintf("UID FETCH %d (UID FLAGS RFC822.SIZE BODY.PEEK[])", uid))
	if err != nil {
		return nil, err
	}
	line, err := c.line()
	if err != nil {
		return nil, err
	}
	uids := receiverFetchUID.FindAllStringSubmatch(line, -1)
	sizes := receiverFetchSize.FindAllStringSubmatch(line, -1)
	literal := receiverFetchLiteral.FindStringSubmatch(line)
	if !strings.HasPrefix(line, "* ") || !strings.Contains(line, " FETCH (") || len(uids) != 1 || len(sizes) != 1 || len(literal) != 2 || uids[0][1] != strconv.FormatUint(uint64(uid), 10) || sizes[0][1] != literal[1] {
		return nil, errSetupReceiver
	}
	n, err := strconv.Atoi(literal[1])
	if err != nil || n < 1 || n > store.SetupReceiverMaximumBytes || n > c.remaining {
		return nil, errSetupReceiver
	}
	raw := make([]byte, n)
	if _, err = io.ReadFull(c.reader, raw); err != nil {
		return nil, errSetupReceiver
	}
	c.remaining -= n
	end, err := c.line()
	if err != nil || end != ")" {
		return nil, errSetupReceiver
	}
	rows, err := c.completion(tag)
	if err != nil || len(rows) != 0 {
		return nil, errSetupReceiver
	}
	return raw, nil
}

// This reproduces the existing receiver's finite IMAP sequence: authentication,
// EXAMINE, UIDVALIDITY before/after, one SEARCH result and complete BODY.PEEK[].
// There is no SELECT, STORE, move, delete, reconnect or automatic retry.
func captureSetupReceiverIMAP(ctx context.Context, conn net.Conn, until time.Time, credentials setupReceiverCredentials, claim store.SetupReceiverClaim, peer netip.Addr, started time.Time) (store.SetupReceiverObservation, error) {
	var zero store.SetupReceiverObservation
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	c := &receiverIMAP{conn: conn, reader: bufio.NewReaderSize(conn, 8192), until: until, remaining: 256 << 10}
	if c.deadline() != nil {
		return zero, errSetupReceiver
	}
	greeting, err := c.line()
	if err != nil || greeting != "* OK" && !strings.HasPrefix(greeting, "* OK ") {
		return zero, errSetupReceiver
	}
	if credentials.Authentication == "password" {
		_, err = c.command("LOGIN " + receiverQuote(credentials.Account) + " " + receiverQuote(credentials.Password))
	} else {
		var tag, line string
		tag, err = c.begin("AUTHENTICATE XOAUTH2")
		if err == nil {
			line, err = c.line()
		}
		if err == nil && (line != "+" && line != "+ ") {
			err = errSetupReceiver
		}
		if err == nil {
			payload := []byte("user=" + credentials.Account + "\x01auth=Bearer " + credentials.AccessToken + "\x01\x01")
			_, err = io.WriteString(c.conn, base64.StdEncoding.EncodeToString(payload)+"\r\n")
			clear(payload)
		}
		if err == nil {
			_, err = c.completion(tag)
		}
	}
	if err != nil {
		return zero, errSetupReceiver
	}
	// 126 rejects read-only EXAMINE without a client ID after login.
	netease126 := strings.EqualFold(credentials.Host, "imap.126.com")
	if netease126 {
		if _, err = c.command(`ID ("name" "ANAS Mail" "version" "1.0")`); err != nil {
			return zero, err
		}
	}
	if _, err = c.command("EXAMINE " + receiverQuote(credentials.Mailbox)); err != nil {
		return zero, err
	}
	birth, err := c.validity(credentials.Mailbox)
	if err != nil {
		return zero, err
	}
	messageID := "<anas-verification." + claim.Material.Nonce + "@" + strings.Split(claim.Material.Sender, "@")[1] + ">"
	header := "HEADER Message-ID " + receiverQuote(messageID)
	body := "BODY " + receiverQuote(claim.Material.Nonce)
	criteria := []string{"OR " + header + " " + body}
	if netease126 {
		// 126 returns an empty OR even when BODY alone finds the message.
		criteria = []string{header, body}
	}
	uid, err := c.uniqueUID(criteria)
	if err != nil {
		return zero, err
	}
	raw, err := c.fetch(uid)
	if err != nil || !store.SetupReceiverMessageMatches(claim.Material, raw) {
		return zero, errSetupReceiver
	}
	after, err := c.validity(credentials.Mailbox)
	if err != nil || after != birth {
		return zero, errSetupReceiver
	}
	if _, err = c.command("LOGOUT"); err != nil {
		return zero, errSetupReceiver
	}
	checked := time.Now().UTC()
	if ctx.Err() != nil || !checked.Before(until) {
		return zero, errSetupReceiver
	}
	result := store.SetupReceiverObservation{Host: credentials.Host, Account: credentials.Account, Mailbox: credentials.Mailbox, Peer: peer,
		UIDValidity: birth, UID: uid, StartedAt: started, CheckedAt: checked, Raw: raw,
		TLSVerified: true, ReadOnly: true, FullMessage: true, StableMailbox: true}
	if !store.ValidSetupReceiverObservation(claim, result, checked) {
		return zero, errSetupReceiver
	}
	return result, nil
}

func observeSetupReceiver(ctx context.Context, credentials setupReceiverCredentials, claim store.SetupReceiverClaim, nativeHost string) (store.SetupReceiverObservation, error) {
	var zero store.SetupReceiverObservation
	if !credentials.valid(claim, nativeHost) || !store.ValidSetupVerificationCanaryMaterial(claim.Material) {
		return zero, errSetupReceiver
	}
	started := time.Now().UTC()
	until := started.Add(store.SetupReceiverObservationTimeout)
	if claim.Deadline.Before(until) {
		until = claim.Deadline
	}
	if !until.After(started) {
		return zero, errSetupReceiver
	}
	work, cancel := context.WithDeadline(ctx, until)
	defer cancel()
	dns, stop := context.WithTimeout(work, 6*time.Second)
	addresses, err := net.DefaultResolver.LookupNetIP(dns, "ip", credentials.Host)
	stop()
	if err != nil {
		return zero, errSetupReceiver
	}
	var peer netip.Addr
	for _, candidate := range addresses {
		if sourceproof.GloballyRoutable(candidate.Unmap()) {
			peer = candidate.Unmap()
			break
		}
	}
	if !peer.IsValid() {
		return zero, errSetupReceiver
	}
	connect, done := context.WithTimeout(work, 6*time.Second)
	secure := tls.Dialer{NetDialer: &net.Dialer{Timeout: 6 * time.Second}, Config: &tls.Config{MinVersion: tls.VersionTLS12, ServerName: credentials.Host}}
	conn, err := secure.DialContext(connect, "tcp", net.JoinHostPort(peer.String(), "993"))
	done()
	if err != nil {
		return zero, errSetupReceiver
	}
	defer conn.Close()
	tlsConn, ok := conn.(*tls.Conn)
	if !ok {
		return zero, errSetupReceiver
	}
	state := tlsConn.ConnectionState()
	address, ok := conn.RemoteAddr().(*net.TCPAddr)
	if !ok || !state.HandshakeComplete || state.Version < tls.VersionTLS12 || len(state.VerifiedChains) == 0 || address.AddrPort().Addr().Unmap() != peer {
		return zero, errSetupReceiver
	}
	return captureSetupReceiverIMAP(work, conn, until, credentials, claim, peer, started)
}
