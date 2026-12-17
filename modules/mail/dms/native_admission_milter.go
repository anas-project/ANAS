package dms

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
	"hash"
	"log"
	"net"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const nativeRecipientActions uint32 = 0x01 | 0x04 | 0x08 // Milter ADDHEADER, ADDRCPT and DELRCPT.
// Rspamd 4.1.5 always requests this exact set of intermediate no-reply flags.
// It suppresses replies, not callbacks. EOM still requires its real verdict.
const nativeRspamdNoReply uint32 = 0x000ff080
const nativeCleanupDaemon = "anas-native-cleanup"

type nativeMilterMessage struct {
	mu                                               sync.Mutex
	writeMu                                          sync.Mutex
	negotiated                                       bool
	upstreamNoReply                                  bool
	offeredActions                                   uint32
	upstreamAccepted                                 bool
	active                                           bool
	eom                                              bool
	finished                                         bool
	queue                                            string
	daemon                                           string
	connectionDaemon                                 string
	pins                                             map[string]nativeRecipientPin
	originals                                        map[string]string
	digest                                           hash.Hash
	wireBytes                                        int64
	peer                                             *nativeQueuePeer
	sender                                           string
	body                                             []byte
	replacementBody                                  []byte
	bodyReplaced                                     bool
	changesBytes                                     int
	lastCommand                                      byte
	pendingRecipient                                 string
	pendingOriginal                                  string
	pendingPin                                       nativeRecipientPin
	directConnect                                    *sourceproof.DirectSMTP
	directTLSVersion, directCipher, directCipherBits string
	pendingTLS                                       [3]string
}

func (s *nativeMilterMessage) write(conn net.Conn, tag byte, data []byte) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return writeProofFrame(conn, tag, data)
}

func (a *Adapter) nativeMilter(ctx context.Context, client net.Conn, postfixUID int) {
	defer client.Close()
	peer, err := nativePeerIdentity(client, postfixUID)
	if err != nil || !slices.Contains(a.NativeInbound.SMTPDServices, peer.Service) {
		return
	}
	endpoint, err := a.nativeCoverage(ctx)
	if err != nil {
		return
	}
	master, runtimeDigest, err := a.nativeRuntimeFingerprint(ctx)
	if err != nil || master != peer.Master {
		return
	}
	if actual, err := nativeExecutableHash(peer.Process.Executable); err != nil || actual != peer.Process.SHA256 {
		return
	}
	peer.RuntimeSHA256 = runtimeDigest
	match := nativeRspamdEndpoint.FindStringSubmatch(endpoint)
	if len(match) != 3 {
		return
	}
	server, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp", "127.0.0.1:"+match[2])
	if err != nil {
		return
	}
	defer server.Close()
	a.proxyNativeMilter(ctx, client, server, func(work context.Context) error {
		if _, err := a.nativeCoverage(work); err != nil {
			return err
		}
		master, current, err := a.nativeRuntimeFingerprint(work)
		if err != nil || master != peer.Master || current != peer.RuntimeSHA256 {
			return ErrNativeAdmission
		}
		if actual, err := nativeExecutableHash(peer.Process.Executable); err != nil || actual != peer.Process.SHA256 {
			return ErrNativeAdmission
		}
		return nil
	}, &peer)
}

// net.Pipe regression exercises this actual protocol implementation, without
// producing queue eligibility. The runtime above requires peer/config evidence.
func (a *Adapter) proxyNativeMilter(ctx context.Context, client, server net.Conn, coverage func(context.Context) error, peer ...*nativeQueuePeer) {
	if coverage == nil {
		return
	}
	_ = client.SetDeadline(time.Now().Add(45 * time.Second))
	_ = server.SetDeadline(time.Now().Add(45 * time.Second))
	stop := context.AfterFunc(ctx, func() { client.Close(); server.Close() })
	defer stop()
	if len(peer) > 1 {
		return
	}
	state := &nativeMilterMessage{}
	if len(peer) == 1 {
		state.peer = peer[0]
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer client.Close()
		defer server.Close()
		for {
			tag, data, err := readProofFrame(server)
			if err != nil {
				return
			}
			state.mu.Lock()
			if state.upstreamNoReply && (!state.eom || state.finished) {
				log.Printf("native admission unsolicited upstream reply: tag=%q", tag)
				state.mu.Unlock()
				clear(data)
				return // Unsolicited replies cannot be attributed to another callback.
			}
			valid := true
			output := data
			outputTag := tag
			switch tag {
			case 'O':
				if len(data) != 12 || state.negotiated || binary.BigEndian.Uint32(data[:4]) != 6 ||
					state.offeredActions&nativeRecipientActions != nativeRecipientActions ||
					(binary.BigEndian.Uint32(data[8:]) != 0 && binary.BigEndian.Uint32(data[8:]) != nativeRspamdNoReply) ||
					binary.BigEndian.Uint32(data[4:8])&^state.offeredActions != 0 {
					valid = false
					break
				}
				output = bytes.Clone(data)
				binary.BigEndian.PutUint32(output[4:8], binary.BigEndian.Uint32(data[4:8])|nativeRecipientActions)
				binary.BigEndian.PutUint32(output[8:], proofLeadingSpace)
				state.upstreamNoReply = binary.BigEndian.Uint32(data[8:]) == nativeRspamdNoReply
				state.negotiated = true
			case 'h', 'm', 'i', 'b':
				valid = state.eom && !state.finished && len(data) <= 1<<20 && state.changesBytes+len(data) <= proofMessageMax
				if !valid {
					break
				}
				state.changesBytes += len(data)
				if tag == 'b' {
					state.bodyReplaced = true
					state.replacementBody = append(state.replacementBody, data...)
				} else {
					fields := data
					if tag == 'm' || tag == 'i' {
						if len(data) < 4 {
							valid = false
							break
						}
						fields = data[4:]
					}
					parts := bytes.Split(fields, []byte{0})
					if len(parts) != 3 || bytes.EqualFold(parts[0], []byte(nativeAdmissionHeader)) || bytes.EqualFold(parts[0], []byte(intakeHeader)) {
						valid = false
						break
					}
					output, err = proofChangedHeaderPacket(tag, data)
					valid = err == nil
				}
			case 'c', 'a':
				if state.lastCommand == 'R' && !state.eom && len(data) == 0 {
					state.acceptNativeRecipient()
				}
				if state.eom && !state.finished {
					if len(data) != 0 || coverage(ctx) != nil || a.finishNativeMilter(state, client) != nil {
						_ = state.write(client, 't', nil)
						valid = false
					} else {
						state.finished = true
					}
				} else if tag == 'a' {
					if !state.active || state.finished || len(data) != 0 {
						valid = false
					} else {
						// Upstream acceptance ends its filtering, never this
						// proxy's own complete recipient/content/EOM fence.
						state.upstreamAccepted = true
						outputTag = 'c'
					}
				}
			case 'r', 't':
				valid = len(data) == 0
				if state.lastCommand != 'R' {
					state.finished = true
				} else {
					state.clearNativeRecipient()
				}
			case 'y':
				valid = len(data) >= 5 && data[len(data)-1] == 0 && (data[0] == '4' || data[0] == '5') &&
					data[1] >= '0' && data[1] <= '9' && data[2] >= '0' && data[2] <= '9' &&
					data[3] == ' ' && !bytes.ContainsAny(data[:len(data)-1], "\x00\r\n")
				if state.lastCommand != 'R' {
					state.finished = true
				} else {
					state.clearNativeRecipient()
				}
			case 'p', 'l':
			default:
				valid = false // No unsupported envelope rewrite/discard/quarantine/SKIP.
			}
			state.mu.Unlock()
			if !valid || state.write(client, outputTag, output) != nil {
				if !valid {
					log.Printf("native admission upstream reply refused: tag=%q", tag)
				}
				clear(data)
				return
			}
			clear(data)
		}
	}()
	defer func() { client.Close(); server.Close(); <-done }()
	for {
		tag, data, err := readProofFrame(client)
		if err != nil {
			return
		}
		state.mu.Lock()
		valid := true
		output := data
		if tag != 'M' {
			state.pendingTLS = [3]string{}
		}
		switch tag {
		case 'O':
			valid = len(data) == 12 && !state.negotiated && binary.BigEndian.Uint32(data[:4]) == 6
			if valid {
				state.offeredActions = binary.BigEndian.Uint32(data[4:8])
				valid = state.offeredActions&nativeRecipientActions == nativeRecipientActions && binary.BigEndian.Uint32(data[8:])&proofLeadingSpace != 0
				output = bytes.Clone(data)
				// Do not offer callback suppression, SKIP or no-reply options.
				// Early upstream acceptance must not remove our wire observations.
				binary.BigEndian.PutUint32(output[8:], 0)
			}
		case 'M':
			if !state.negotiated || len(data) < 2 || data[len(data)-1] != 0 {
				valid = false
				break
			}
			state.active, state.eom, state.finished = true, false, false
			state.upstreamAccepted = false
			state.queue, state.daemon = "", ""
			state.directTLSVersion, state.directCipher, state.directCipherBits = state.pendingTLS[0], state.pendingTLS[1], state.pendingTLS[2]
			state.pendingTLS = [3]string{}
			state.pins = map[string]nativeRecipientPin{}
			state.originals = map[string]string{}
			state.digest = sha256.New()
			state.wireBytes = 0
			state.body, state.replacementBody = nil, nil
			state.bodyReplaced = false
			state.changesBytes = 0
			state.sender = strings.TrimSuffix(strings.TrimPrefix(string(bytes.SplitN(data, []byte{0}, 2)[0]), "<"), ">")
			state.clearNativeRecipient()
		case 'R':
			if !state.active || state.eom || state.finished || len(data) < 2 || data[len(data)-1] != 0 {
				valid = false
				break
			}
			parts := bytes.Split(data, []byte{0})
			address, e := nativeEnvelopeAddress(string(parts[0]))
			if e != nil {
				valid = false
				break
			}
			key := strings.ToLower(address)
			pin, exists := state.pins[key]
			if !exists {
				if len(state.pins) >= 100 {
					valid = false
					break
				}
				pin, e = a.nativeRecipient(address)
				if e != nil {
					valid = false
					break
				}
			}
			state.pendingRecipient, state.pendingOriginal, state.pendingPin = key, address, pin
			if state.upstreamAccepted {
				state.acceptNativeRecipient()
			}
		case 'D':
			if len(data) < 1 {
				valid = false
				break
			}
			parts := bytes.Split(data[1:], []byte{0})
			if len(parts)%2 != 1 || len(parts[len(parts)-1]) != 0 {
				valid = false
				break
			}
			if data[0] == 'C' {
				if state.active {
					valid = false
					break
				}
				seen := false
				for i := 0; i < len(parts)-1; i += 2 {
					if string(parts[i]) != "{daemon_name}" {
						continue
					}
					value := string(parts[i+1])
					if seen || !nativeDaemonAllowed(a.NativeInbound, value) || state.connectionDaemon != "" && state.connectionDaemon != value {
						valid = false
						break
					}
					state.connectionDaemon, seen = value, true
				}
			}
			// smtpd supplies TLS before MAIL. The later cleanup process owns
			// the queue ID but has no access to the SMTP TLS session.
			if data[0] == 'M' {
				var ok bool
				state.pendingTLS, ok = nativeMailTLS(parts)
				if !ok {
					valid = false
					break
				}
			}
			// Only this message's trusted EOM group supplies queue authority.
			if state.active && data[0] == 'E' {
				seen := map[string]bool{}
				for i := 0; i < len(parts)-1; i += 2 {
					key, value := string(parts[i]), string(parts[i+1])
					if seen[key] {
						valid = false
						break
					}
					seen[key] = true
					switch key {
					case "i":
						if !postfixQueueID.MatchString(value) || state.queue != "" && state.queue != value {
							valid = false
							break
						}
						state.queue = value
					case "{daemon_name}":
						if state.daemon != "" && state.daemon != value {
							valid = false
							break
						}
						state.daemon = value
					}
				}
			}
		case 'E':
			valid = state.active && !state.eom && !state.finished && len(data) == 0 &&
				len(state.pins) > 0 && state.queue != "" && nativeMilterDaemonsMatch(a.NativeInbound, state)
			if !valid {
				log.Printf("native admission EOM refused: active=%t eom=%t finished=%t empty=%t recipients=%d queue_macro=%t cleanup_daemon=%t connection_daemon=%t peer_service_match=%t",
					state.active, state.eom, state.finished, len(data) == 0, len(state.pins), state.queue != "",
					state.daemon == nativeCleanupDaemon, nativeDaemonAllowed(a.NativeInbound, state.connectionDaemon),
					state.peer == nil || nativeServiceDaemon(a.NativeInbound, state.peer.Service) == state.connectionDaemon)
			}
			state.eom = valid
		case 'A', 'K':
			if tag == 'K' {
				state.directConnect = nil
				state.connectionDaemon = ""
			}
			state.active, state.eom, state.finished = false, false, false
			state.upstreamAccepted = false
			state.queue, state.daemon = "", ""
			state.directTLSVersion, state.directCipher, state.directCipherBits = "", "", ""
			state.pins, state.originals = nil, nil
			state.digest = nil
			state.body, state.replacementBody = nil, nil
			state.clearNativeRecipient()
		case 'L':
			valid = state.active && !state.eom && !state.finished
			parts := bytes.Split(data, []byte{0})
			if len(parts) != 3 || len(parts[2]) != 0 || bytes.EqualFold(parts[0], []byte(nativeAdmissionHeader)) {
				valid = false
				break
			}
			if valid && bytes.HasPrefix(parts[1], []byte{' '}) {
				parts[1] = parts[1][1:]
				output = bytes.Join(parts, []byte{0})
			}
		case 'B':
			valid = state.active && !state.eom && !state.finished && len(state.body)+len(data) <= proofMessageMax
			if valid {
				state.body = append(state.body, data...)
			}
		case 'N', 'T':
			valid = state.active && !state.eom && !state.finished
		case 'C':
			state.directConnect = parseNativeDirectConnect(data, time.Now().UTC())
		case 'H', 'Q':
		default:
			valid = false
		}
		if valid && state.active && (tag == 'M' || tag == 'R' || tag == 'L' || tag == 'B' || tag == 'N' || tag == 'T') {
			state.wireBytes += int64(len(data) + 5)
			if state.wireBytes > IntakeMaxBytes+(1<<20) {
				valid = false
			} else {
				state.digest.Write(binary.BigEndian.AppendUint32(nil, uint32(len(data)+1)))
				state.digest.Write([]byte{tag})
				state.digest.Write(data)
			}
		}
		if valid && tag != 'D' {
			state.lastCommand = tag
		}
		handled := valid && state.upstreamAccepted && tag != 'M' && tag != 'A' && tag != 'K' && tag != 'Q'
		noReply := valid && !handled && state.upstreamNoReply && strings.ContainsRune("CHMRTLNB", rune(tag))
		if noReply && tag == 'R' {
			state.acceptNativeRecipient()
		}
		if handled && tag != 'D' {
			if tag == 'E' {
				if coverage(ctx) != nil || a.finishNativeMilter(state, client) != nil {
					_ = state.write(client, 't', nil)
					valid = false
				} else {
					state.finished = true
					valid = state.write(client, 'c', nil) == nil
				}
			} else {
				valid = state.write(client, 'c', nil) == nil
			}
		}
		state.mu.Unlock()
		if !valid {
			log.Printf("native admission callback refused: tag=%q", tag)
			clear(data)
			return
		}
		if !handled && writeProofFrame(server, tag, output) != nil {
			clear(data)
			return
		}
		// This continues the SMTP transaction only. No reservation or final
		// acceptance is possible until the upstream EOM verdict is observed.
		if noReply && state.write(client, 'c', nil) != nil {
			clear(data)
			return
		}
		clear(data)
		if tag == 'Q' {
			return
		}
	}
}

func nativeMilterDaemonsMatch(c *NativeInboundConfig, state *nativeMilterMessage) bool {
	if state.peer == nil {
		return nativeDaemonAllowed(c, state.daemon) // Protocol-only tests have no OS peer authority.
	}
	return state.daemon == nativeCleanupDaemon && nativeDaemonAllowed(c, state.connectionDaemon) &&
		nativeServiceDaemon(c, state.peer.Service) == state.connectionDaemon
}

func nativeDaemonAllowed(c *NativeInboundConfig, value string) bool {
	if c == nil {
		return false
	}
	for i := range c.SMTPDServices {
		if value == "anas-native-"+strconv.Itoa(i) {
			return true
		}
	}
	return false
}

// Reserve before the first rewriting packet. Any later failure leaves the
// original reservation unknown, never accepted/queued and never retargetable.
func (a *Adapter) finishNativeMilter(state *nativeMilterMessage, client net.Conn) error {
	pins := make([]nativeRecipientPin, 0, len(state.pins))
	for _, pin := range state.pins {
		pins = append(pins, pin)
	}
	var queueInput []nativeQueueInput
	if state.peer != nil {
		body := state.body
		if state.bodyReplaced {
			body = state.replacementBody
		}
		input := nativeQueueInput{Peer: *state.peer, Sender: state.sender, FilteredBodySHA256: proofDigest(body)}
		if a.NativeInbound != nil && a.NativeInbound.ReceivingMode == "direct" && state.peer.Service == "smtp/inet" {
			input.Direct = nativeDirectSMTPAtEOM(state, time.Now().UTC())
		}
		queueInput = append(queueInput, input)
	}
	// Read only the log lines added since the last pass, so a burst larger
	// than the limit does not wait for the 15-second release loop.
	release, done := context.WithTimeout(context.Background(), 2*time.Second)
	_ = a.ReleaseFinishedNativeAdmissions(release)
	done()
	record, err := a.reserveNative(state.queue, hex.EncodeToString(state.digest.Sum(nil)), pins, queueInput...)
	if err != nil {
		return err
	}
	targets := map[string]bool{}
	for _, pin := range record.Recipients {
		if pin.Managed {
			targets[nativeTarget(pin)] = true
		}
	}
	ordered := make([]string, 0, len(targets))
	for target := range targets {
		ordered = append(ordered, target)
	}
	sort.Strings(ordered)
	for _, target := range ordered {
		if state.write(client, '+', append([]byte(target), 0)) != nil {
			return ErrNativeAdmission
		}
	}
	originals := make([]string, 0, len(state.originals))
	for original, key := range state.originals {
		if state.pins[key].Managed {
			originals = append(originals, original)
		}
	}
	sort.Strings(originals)
	for _, original := range originals {
		if state.write(client, '-', append([]byte(original), 0)) != nil {
			return ErrNativeAdmission
		}
	}
	if record.Queue != nil {
		if state.write(client, 'h', append(append([]byte(nativeAdmissionHeader), 0), append([]byte(" "+record.Queue.Nonce), 0)...)) != nil {
			return ErrNativeAdmission
		}
	}
	return nil
}

func (s *nativeMilterMessage) clearNativeRecipient() {
	s.pendingRecipient, s.pendingOriginal = "", ""
	s.pendingPin = nativeRecipientPin{}
}
func (s *nativeMilterMessage) acceptNativeRecipient() {
	if s.pendingRecipient != "" {
		s.pins[s.pendingRecipient] = s.pendingPin
		s.originals[s.pendingOriginal] = s.pendingRecipient
	}
	s.clearNativeRecipient()
}
func nativeServiceDaemon(c *NativeInboundConfig, service string) string {
	if c != nil {
		for index, known := range c.SMTPDServices {
			if known == service {
				return "anas-native-" + strconv.Itoa(index)
			}
		}
	}
	return ""
}

func nativeMailTLS(parts [][]byte) ([3]string, bool) {
	var values [3]string
	var seen [3]bool
	for i := 0; i+1 < len(parts); i += 2 {
		var idx int
		switch string(parts[i]) {
		case "{tls_version}":
			idx = 0
		case "{cipher}":
			idx = 1
		case "{cipher_bits}":
			idx = 2
		default:
			continue
		}
		if seen[idx] {
			return [3]string{}, false
		}
		seen[idx] = true
		values[idx] = string(parts[i+1])
	}
	return values, true
}
