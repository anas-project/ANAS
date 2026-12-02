// Package terminalrelay carries a terminal `anas` command to anasd and back
// over anasd's unix socket (docs/architecture/cli-via-anasd.md).
//
// The client sends one JSON Request in an HTTP POST. When anasd accepts it,
// the connection switches protocols and both sides exchange frames: a type
// byte, a big-endian uint32 length and the payload. anasd runs the same anas
// program as root and relays its input and output unchanged, so the terminal
// sees exactly what a direct run would print.
package terminalrelay

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sync"
)

const (
	// Path is the socket route; it is not part of the /api/v1 surface.
	Path = "/terminal/v1/commands"
	// Upgrade names the protocol the connection switches to.
	Upgrade       = "anas-terminal/1"
	RequestSchema = "anas.terminal-command/v1"
	// MaxRequestBytes bounds the JSON request.
	MaxRequestBytes = 64 << 10
	maxFrameBytes   = 1 << 20
)

// Frame types. Client to anasd: stdin data, stdin end, window size, interrupt.
// anasd to client: stdout, stderr, exit status.
const (
	FrameStdin     byte = 'i'
	FrameStdinEOF  byte = 'e'
	FrameResize    byte = 'w'
	FrameInterrupt byte = 's'
	FrameStdout    byte = 'o'
	FrameStderr    byte = 'r'
	FrameExit      byte = 'x'
)

// Request is what the terminal sends. Env carries only the locale and
// terminal variables anasd accepts (see AllowedEnv).
type Request struct {
	Schema string            `json:"schema"`
	Argv   []string          `json:"argv"`
	Cwd    string            `json:"cwd"`
	TTY    bool              `json:"tty"`
	Rows   uint16            `json:"rows,omitempty"`
	Cols   uint16            `json:"cols,omitempty"`
	Env    map[string]string `json:"env,omitempty"`
}

// FrameWriter serializes frames from several goroutines onto one stream.
type FrameWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func NewFrameWriter(w io.Writer) *FrameWriter { return &FrameWriter{w: w} }

func (fw *FrameWriter) Write(kind byte, payload []byte) error {
	if len(payload) > maxFrameBytes {
		return errors.New("terminal frame is too large")
	}
	header := make([]byte, 5)
	header[0] = kind
	binary.BigEndian.PutUint32(header[1:], uint32(len(payload)))
	fw.mu.Lock()
	defer fw.mu.Unlock()
	if _, err := fw.w.Write(header); err != nil {
		return err
	}
	_, err := fw.w.Write(payload)
	return err
}

// Exit sends the command's exit status, the last frame anasd writes.
func (fw *FrameWriter) Exit(code int) error {
	payload := make([]byte, 4)
	binary.BigEndian.PutUint32(payload, uint32(int32(code)))
	return fw.Write(FrameExit, payload)
}

// Resize sends a window size.
func (fw *FrameWriter) Resize(rows, cols uint16) error {
	payload := make([]byte, 4)
	binary.BigEndian.PutUint16(payload, rows)
	binary.BigEndian.PutUint16(payload[2:], cols)
	return fw.Write(FrameResize, payload)
}

// ReadFrame reads one frame.
func ReadFrame(r io.Reader) (byte, []byte, error) {
	header := make([]byte, 5)
	if _, err := io.ReadFull(r, header); err != nil {
		return 0, nil, err
	}
	size := binary.BigEndian.Uint32(header[1:])
	if size > maxFrameBytes {
		return 0, nil, fmt.Errorf("terminal frame of %d bytes is too large", size)
	}
	payload := make([]byte, size)
	if _, err := io.ReadFull(r, payload); err != nil {
		return 0, nil, err
	}
	return header[0], payload, nil
}

// ExitCode decodes a FrameExit payload.
func ExitCode(payload []byte) (int, error) {
	if len(payload) != 4 {
		return 0, errors.New("malformed exit frame")
	}
	return int(int32(binary.BigEndian.Uint32(payload))), nil
}

// WindowSize decodes a FrameResize payload.
func WindowSize(payload []byte) (rows, cols uint16, err error) {
	if len(payload) != 4 {
		return 0, 0, errors.New("malformed resize frame")
	}
	return binary.BigEndian.Uint16(payload), binary.BigEndian.Uint16(payload[2:]), nil
}
