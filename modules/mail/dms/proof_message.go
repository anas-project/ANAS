package dms

import (
	"bytes"
	"encoding/binary"
	"regexp"
)

// Postfix's existing 25 MiB intake plus transport headers. This does not limit
// application downloads of messages already in native storage.
const proofMessageMax = 26 << 20

var proofHeaderName = regexp.MustCompile("^[A-Za-z0-9!#$%&'*+.^_`|~-]+$")

type proofChange struct {
	tag  byte
	data []byte
}

func splitProofMessage(raw []byte) ([][]byte, []byte, error) {
	if len(raw) > proofMessageMax || bytes.IndexByte(raw, 0) >= 0 {
		return nil, nil, ErrConflict
	}
	head, body, ok := bytes.Cut(raw, []byte("\r\n\r\n"))
	if !ok || len(head) > 256<<10 || bytes.ContainsAny(bytes.ReplaceAll(head, []byte("\r\n"), nil), "\r\n") || bytes.ContainsAny(bytes.ReplaceAll(body, []byte("\r\n"), nil), "\r\n") || len(body) > 0 && !bytes.HasSuffix(body, []byte("\r\n")) {
		return nil, nil, ErrConflict
	}
	headers := [][]byte{}
	for _, line := range bytes.Split(head, []byte("\r\n")) {
		if len(line) > 0 && (line[0] == ' ' || line[0] == '\t') {
			if len(headers) == 0 {
				return nil, nil, ErrConflict
			}
			i := len(headers) - 1
			headers[i] = append(append(headers[i], '\r', '\n'), line...)
			continue
		}
		name, _, found := bytes.Cut(line, []byte(":"))
		if !found || !proofHeaderName.Match(name) || len(headers) >= 512 {
			return nil, nil, ErrConflict
		}
		headers = append(headers, bytes.Clone(line))
	}
	return headers, body, nil
}

func renderProofMessage(headers [][]byte, body []byte) ([]byte, error) {
	raw := bytes.Join(headers, []byte("\r\n"))
	raw = append(raw, '\r', '\n', '\r', '\n')
	raw = append(raw, body...)
	if _, _, err := splitProofMessage(raw); err != nil {
		clear(raw)
		return nil, err
	}
	return raw, nil
}

func proofFrameHeader(frame []byte, leadingSpace bool) ([]byte, error) {
	parts := bytes.Split(frame, []byte{0})
	if len(parts) != 3 || len(parts[2]) != 0 || !proofHeaderName.Match(parts[0]) || bytes.IndexByte(parts[1], '\r') >= 0 {
		return nil, ErrConflict
	}
	for i, line := range bytes.Split(parts[1], []byte{'\n'}) {
		if i > 0 && (len(line) == 0 || line[0] != ' ' && line[0] != '\t') {
			return nil, ErrConflict
		}
	}
	value := bytes.ReplaceAll(parts[1], []byte{'\n'}, []byte("\r\n"))
	out := append(bytes.Clone(parts[0]), ':')
	if !leadingSpace {
		out = append(out, ' ')
	}
	return append(out, value...), nil
}

// Reconstruct only operations whose byte semantics were checked against the
// fixed native Postfix. Unknown operations, including hidden-header insertion
// indexes and envelope changes, fail before the final Milter acceptance.
func reconstructProofMessage(original []byte, frames [][]byte, body []byte, changes []proofChange, upstreamLeadingSpace bool) ([]byte, error) {
	headers := [][]byte{}
	for _, frame := range frames {
		h, err := proofFrameHeader(frame, true)
		if err != nil {
			return nil, err
		}
		headers = append(headers, h)
	}
	input, err := renderProofMessage(headers, body)
	if err != nil || !bytes.Equal(input, original) {
		clear(input)
		return nil, ErrConflict
	}
	clear(input)
	var replacement []byte
	for _, change := range changes {
		if change.tag == 'b' {
			if replacement == nil {
				replacement = []byte{}
			}
			if len(change.data) > proofMessageMax-len(replacement) {
				return nil, ErrConflict
			}
			replacement = append(replacement, change.data...)
			continue
		}
		if change.tag != 'h' && change.tag != 'm' {
			return nil, ErrConflict
		}
		frame, index := change.data, uint32(0)
		if change.tag == 'm' {
			if len(frame) < 4 {
				return nil, ErrConflict
			}
			index, frame = binary.BigEndian.Uint32(frame[:4]), frame[4:]
			if index == 0 {
				index = 1 // Fixed Postfix treats CHGHEADER zero as first.
			}
		}
		h, err := proofFrameHeader(frame, upstreamLeadingSpace)
		if err != nil {
			return nil, err
		}
		name, field, _ := bytes.Cut(frame, []byte{0})
		if bytes.EqualFold(name, []byte(intakeHeader)) {
			return nil, ErrConflict
		}
		if change.tag == 'h' {
			headers = append(headers, h)
			continue
		}
		found := false
		for position, old := range headers {
			oldName, _, _ := bytes.Cut(old, []byte(":"))
			if !bytes.EqualFold(oldName, name) {
				continue
			}
			index--
			if index != 0 {
				continue
			}
			if bytes.Equal(field, []byte{0}) {
				headers = append(headers[:position], headers[position+1:]...)
			} else {
				headers[position] = h
			}
			found = true
			break
		}
		if !found && !bytes.Equal(field, []byte{0}) {
			// cleanup_upd_header appends a nonempty value when the requested
			// instance is absent. Rspamd uses this for its normal X-Spam field.
			headers = append(headers, h)
		}
	}
	if replacement != nil {
		body = replacement
	}
	return renderProofMessage(headers, body)
}

func bindProofDelivery(incoming, filtered, received []byte) ([]byte, error) {
	headers, body, err := splitProofMessage(incoming)
	want, wantBody, e := splitProofMessage(filtered)
	if err != nil || e != nil || len(headers) != len(want)+1 || !bytes.HasPrefix(headers[0], []byte("Received: ")) || !bytes.Equal(body, wantBody) {
		return nil, ErrConflict
	}
	for i := range want {
		if !bytes.Equal(headers[i+1], want[i]) {
			return nil, ErrConflict
		}
	}
	private, empty, err := splitProofMessage(append(bytes.Clone(received), []byte("\r\n\r\n")...))
	if err != nil || len(private) != 1 || len(empty) != 0 || !bytes.HasPrefix(private[0], []byte("Received: by anas-controlled-intake ")) {
		return nil, ErrConflict
	}
	return renderProofMessage(append(private, want...), wantBody)
}
