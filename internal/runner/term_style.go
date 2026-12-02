package runner

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
)

// messageLevel says how much attention a line on stderr needs. The text label
// carries the meaning on its own, so a terminal without colour, a log file or
// a pipe loses nothing: colour only repeats what the label already says.
type messageLevel int

const (
	levelNote messageLevel = iota
	levelOK
	levelWarning
	levelError
)

func (l messageLevel) label() string {
	switch l {
	case levelOK:
		return "ok"
	case levelWarning:
		return "warning"
	case levelError:
		return "error"
	default:
		return "note"
	}
}

func (l messageLevel) color() string {
	switch l {
	case levelOK:
		return "\x1b[32m"
	case levelWarning:
		return "\x1b[33m"
	case levelError:
		return "\x1b[31m"
	default:
		return "\x1b[36m"
	}
}

// colorEnabled follows the NO_COLOR convention (https://no-color.org) and
// TERM=dumb, and otherwise colours only a real terminal, never a pipe or file.
func colorEnabled(f *os.File) bool {
	if f == nil || os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}
	return isTerminal(f.Fd())
}

// styledLabel renders "warning:" either plain or coloured and bold.
func styledLabel(f *os.File, level messageLevel) string {
	label := level.label() + ":"
	if !colorEnabled(f) {
		return label
	}
	return "\x1b[1m" + level.color() + label + "\x1b[0m"
}

// emphasize makes text bold on a colour terminal and leaves it unchanged
// otherwise; it is for headings and prompts, never for meaning.
func emphasize(f *os.File, text string) string {
	if !colorEnabled(f) {
		return text
	}
	return "\x1b[1m" + text + "\x1b[0m"
}

func printLevel(f *os.File, level messageLevel, message string) {
	fmt.Fprintf(f, "%s %s\n", styledLabel(f, level), message)
}

// emitNotice is emitWarning's informational sibling: something the operator
// should know, not something that went wrong or that loses a capability.
func emitNotice(jsonMode bool, code, format string, args ...any) {
	emitLevel(jsonMode, levelNote, "notice", code, fmt.Sprintf(format, args...))
}

func emitLevel(jsonMode bool, level messageLevel, kind, code, message string) {
	if !jsonMode {
		printLevel(os.Stderr, level, message)
		return
	}
	b, err := json.Marshal(map[string]any{"type": kind, "code": code, "message": message})
	if err != nil {
		return
	}
	fmt.Fprintf(os.Stderr, "%s\n", b)
}

// PrintError writes a top-level CLI failure to stderr with the same label and
// colour rules as warnings.
func PrintError(err error) {
	printLevel(os.Stderr, levelError, strings.TrimPrefix(err.Error(), "anas: "))
}

// stdinLines is shared by every prompt in one process. Separate bufio readers
// on the same stdin each read ahead, so the second prompt of a guided flow
// would lose answers already buffered by the first.
var (
	stdinOnce   sync.Once
	stdinReader *bufio.Reader
)

func sharedStdin() *bufio.Reader {
	stdinOnce.Do(func() { stdinReader = bufio.NewReader(os.Stdin) })
	return stdinReader
}

// readAnswer prints prompt and returns the trimmed line, or fallback when the
// line is empty.
func readAnswer(out io.Writer, prompt, fallback string) (string, error) {
	if fallback != "" {
		fmt.Fprintf(out, "%s [%s]: ", prompt, fallback)
	} else {
		fmt.Fprintf(out, "%s: ", prompt)
	}
	line, err := sharedStdin().ReadString('\n')
	if err != nil && (err != io.EOF || line == "") {
		return "", err
	}
	line = strings.TrimSpace(line)
	if line == "" {
		return fallback, nil
	}
	return line, nil
}
