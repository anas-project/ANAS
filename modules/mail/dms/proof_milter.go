package dms

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"log"
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const proofLeadingSpace = 1 << 20

var nativeRspamdEndpoint = regexp.MustCompile(`^inet:(127\.0\.0\.1|localhost):([0-9]{1,5})$`)

type proofMilterMessage struct {
	mu                                   sync.Mutex
	headers                              [][]byte
	body                                 []byte
	changes                              []proofChange
	sender, target, token                string
	recipients, headerBytes, changesSize int
	flags                                uint32
	negotiated, eom                      bool
}

func readProofFrame(conn net.Conn) (byte, []byte, error) {
	var size [4]byte
	if _, err := io.ReadFull(conn, size[:]); err != nil {
		return 0, nil, err
	}
	n := binary.BigEndian.Uint32(size[:])
	if n < 1 || n > 1<<20 {
		return 0, nil, ErrConflict
	}
	data := make([]byte, n)
	if _, err := io.ReadFull(conn, data); err != nil {
		clear(data)
		return 0, nil, err
	}
	return data[0], data[1:], nil
}

func writeProofFrame(conn net.Conn, tag byte, data []byte) error {
	frame := binary.BigEndian.AppendUint32(nil, uint32(len(data)+1))
	frame = append(frame, tag)
	frame = append(frame, data...)
	defer clear(frame)
	_, err := io.Copy(conn, bytes.NewReader(frame))
	return err
}

func (p *nativeProof) matchInput(token, target string, headers [][]byte, body []byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	in, dir, err := p.intent(token)
	if err != nil || in.Target != target {
		return ErrConflict
	}
	original, err := readProofFile(dir, "input.eml", proofMessageMax)
	if err != nil || proofDigest(original) != in.InputSHA256 {
		clear(original)
		return ErrUnavailable
	}
	defer clear(original)
	copy, err := reconstructProofMessage(original, headers, body, nil, false)
	clear(copy)
	return err
}

func proofChangedHeaderPacket(tag byte, data []byte) ([]byte, error) {
	prefix, fields := []byte{}, data
	if tag == 'i' || tag == 'm' {
		if len(data) < 4 {
			return nil, ErrConflict
		}
		prefix, fields = data[:4], data[4:]
	}
	parts := bytes.Split(fields, []byte{0})
	if len(parts) != 3 || len(parts[2]) != 0 {
		return nil, ErrConflict
	}
	if len(parts[1]) > 0 || tag != 'm' {
		parts[1] = append([]byte{' '}, parts[1]...)
	}
	return append(bytes.Clone(prefix), bytes.Join(parts, []byte{0})...), nil
}

// Peer identity restricts the socket; private input comparison, rather than
// the UID or copied correlation field, supplies message authority.
func (p *nativeProof) milter(ctx context.Context, client net.Conn, postfixUID int) {
	defer client.Close()
	if !proofPeer(client, postfixUID) {
		return
	}
	filters, err := command(ctx, "/usr/sbin/postconf", "-xh", "smtpd_milters")
	match := nativeRspamdEndpoint.FindStringSubmatch(strings.TrimSpace(filters))
	if err != nil || len(match) != 3 {
		return
	}
	port, err := strconv.Atoi(match[2])
	if err != nil || port < 1 || port > 65535 {
		return
	}
	server, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp", "127.0.0.1:"+match[2])
	if err != nil {
		return
	}
	defer server.Close()
	_ = client.SetDeadline(time.Now().Add(45 * time.Second))
	_ = server.SetDeadline(time.Now().Add(45 * time.Second))
	stop := context.AfterFunc(ctx, func() { client.Close(); server.Close() })
	defer stop()
	state := &proofMilterMessage{}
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
			output, valid := data, true
			switch tag {
			case 'O':
				if len(data) != 12 || state.negotiated || binary.BigEndian.Uint32(data[:4]) != 6 {
					valid = false
					break
				}
				flags := binary.BigEndian.Uint32(data[8:])
				// Complete envelope/header/body observations are mandatory. The
				// fixed Rspamd may suppress unrelated callbacks or their replies.
				if flags&0x3c != 0 {
					valid = false
					break
				}
				state.flags, state.negotiated = flags, true
				output = bytes.Clone(data)
				binary.BigEndian.PutUint32(output[8:], (flags|proofLeadingSpace)&^uint32(0x400))
			case 'h', 'm', 'b':
				if !state.eom || len(state.changes) >= 1024 || state.changesSize+len(data) > proofMessageMax {
					valid = false
					break
				}
				state.changesSize += len(data)
				state.changes = append(state.changes, proofChange{tag, bytes.Clone(data)})
				if tag != 'b' && state.flags&proofLeadingSpace == 0 {
					output, err = proofChangedHeaderPacket(tag, data)
					valid = err == nil
				}
			case 'c', 'a':
				if state.eom {
					valid = p.filtered(state.token, state.target, state.headers, state.body, state.changes, state.flags&proofLeadingSpace != 0) == nil
				} else if tag == 'a' {
					log.Print("DMS native proof refused: early-filter-accept")
					valid = false // Early acceptance omits required observations.
				}
			case 'r', 't', 'y':
				// Preserve native filter rejection/defer; never create proof.
			case 'p', 'l':
				// Progress and macro requests change no message bytes.
			default:
				// Insertion indexes involving the hidden Received, envelope
				// rewriting, discard/quarantine and skip need their own proof.
				valid = false
			}
			state.mu.Unlock()
			if !valid || writeProofFrame(client, tag, output) != nil {
				log.Printf("DMS native proof refused: milter-filter-result tag=%d", tag)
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
		output, valid := data, true
		switch tag {
		case 'O':
			if len(data) != 12 || binary.BigEndian.Uint32(data[:4]) != 6 {
				valid = false
				break
			}
			output = bytes.Clone(data)
			binary.BigEndian.PutUint32(output[8:], binary.BigEndian.Uint32(data[8:])&^uint32(0x400))
		case 'M':
			state.sender = string(bytes.SplitN(data, []byte{0}, 2)[0])
			state.target, state.token = "", ""
			state.recipients, state.headerBytes, state.changesSize = 0, 0, 0
			state.headers, state.body, state.changes, state.eom = nil, nil, nil, false
			valid = state.negotiated && state.sender == "<>"
		case 'R':
			state.recipients++
			target := string(bytes.SplitN(data, []byte{0}, 2)[0])
			valid = state.recipients == 1 && strings.HasPrefix(target, "<") && strings.HasSuffix(target, ">")
			state.target = strings.TrimSuffix(strings.TrimPrefix(target, "<"), ">")
		case 'L':
			state.headerBytes += len(data)
			parts := bytes.Split(data, []byte{0})
			valid = len(parts) == 3 && len(parts[2]) == 0 && state.headerBytes <= 256<<10 && len(state.headers) < 512
			if !valid {
				break
			}
			state.headers = append(state.headers, bytes.Clone(data))
			if bytes.EqualFold(parts[0], []byte(intakeHeader)) {
				valid = state.token == ""
				state.token = strings.TrimSpace(string(parts[1]))
			}
			if state.flags&proofLeadingSpace == 0 && bytes.HasPrefix(parts[1], []byte{' '}) {
				parts[1] = parts[1][1:]
				output = bytes.Join(parts, []byte{0})
			}
		case 'B':
			valid = len(data) <= proofMessageMax-len(state.body)
			if valid {
				state.body = append(state.body, data...)
			}
		case 'E':
			valid = len(data) == 0 && state.recipients == 1 && state.sender == "<>" && p.matchInput(state.token, state.target, state.headers, state.body) == nil
			state.eom = valid
		case 'C', 'H', 'D', 'N', 'T', 'A', 'Q', 'K':
		default:
			valid = false
		}
		state.mu.Unlock()
		if !valid || writeProofFrame(server, tag, output) != nil {
			log.Printf("DMS native proof refused: milter-input tag=%d", tag)
			clear(data)
			return
		}
		clear(data)
		if tag == 'Q' {
			return
		}
	}
}
