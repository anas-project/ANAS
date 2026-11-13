package access

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"strconv"
	"strings"

	"golang.org/x/net/html/charset"
)

type MIMEView struct {
	Body         *Body
	Attachments  []Attachment
	BodyComplete bool
}
type mimePart struct {
	ID, Name, MediaType string
	Body                bool
	Reader              io.Reader
}

// Headers have a parsing budget; this never truncates an original download.
// A message that cannot be parsed remains available as its complete raw MIME.
func readMIMEHeaders(r io.Reader) (textproto.MIMEHeader, io.Reader, error) {
	b := bufio.NewReaderSize(r, 32<<10)
	var header bytes.Buffer
	lineLength := 0
	for {
		line, err := b.ReadSlice('\n')
		if header.Len()+len(line) > 1<<20 {
			return nil, nil, ErrInvalid
		}
		header.Write(line)
		lineLength += len(line)
		if err == bufio.ErrBufferFull {
			continue
		}
		if err != nil {
			return nil, nil, ErrInvalid
		}
		blank := lineLength == 1 && line[len(line)-1] == '\n' || lineLength == 2 && bytes.Equal(line, []byte("\r\n"))
		lineLength = 0
		if blank {
			break
		}
	}
	m, err := mail.ReadMessage(io.MultiReader(bytes.NewReader(header.Bytes()), strings.NewReader("")))
	if err != nil {
		return nil, nil, ErrInvalid
	}
	return textproto.MIMEHeader(m.Header), b, nil
}
func walkMIME(raw io.Reader, visit func(mimePart) error) error {
	h, body, err := readMIMEHeaders(raw)
	if err != nil {
		return err
	}
	var walk func(textproto.MIMEHeader, io.Reader, string, int) error
	walk = func(h textproto.MIMEHeader, r io.Reader, id string, depth int) error {
		if depth > 32 {
			return ErrInvalid
		}
		kind, params, err := mime.ParseMediaType(h.Get("Content-Type"))
		if h.Get("Content-Type") == "" {
			kind, params, err = "text/plain", map[string]string{}, nil
		}
		if err != nil {
			return ErrInvalid
		}
		if strings.HasPrefix(kind, "multipart/") {
			if params["boundary"] == "" {
				return ErrInvalid
			}
			multi := multipart.NewReader(r, params["boundary"])
			for i := 1; ; i++ {
				p, e := multi.NextRawPart()
				if e == io.EOF {
					return nil
				}
				if e != nil {
					return e
				}
				if e = walk(p.Header, p, id+"."+strconv.Itoa(i), depth+1); e != nil {
					p.Close()
					return e
				}
				p.Close()
			}
		}
		switch strings.ToLower(h.Get("Content-Transfer-Encoding")) {
		case "", "7bit", "8bit", "binary":
		case "base64":
			r = base64.NewDecoder(base64.StdEncoding, r)
		case "quoted-printable":
			r = quotedprintable.NewReader(r)
		default:
			return ErrInvalid
		}
		disposition, dp, e := mime.ParseMediaType(h.Get("Content-Disposition"))
		if h.Get("Content-Disposition") != "" && e != nil {
			return ErrInvalid
		}
		name := dp["filename"]
		if name == "" {
			name = params["name"]
		}
		isBody := (kind == "text/plain" || kind == "text/html") && disposition != "attachment" && name == ""
		if isBody && params["charset"] != "" {
			r, err = charset.NewReaderLabel(params["charset"], r)
			if err != nil {
				return ErrInvalid
			}
		}
		if name != "" {
			d := mime.WordDecoder{CharsetReader: func(c string, r io.Reader) (io.Reader, error) { return charset.NewReaderLabel(c, r) }}
			name, err = d.DecodeHeader(name)
			if err != nil {
				return ErrInvalid
			}
		}
		return visit(mimePart{ID: id, Name: name, MediaType: kind, Body: isBody, Reader: r})
	}
	return walk(h, body, "p", 0)
}

type cappedBody struct {
	buffer    bytes.Buffer
	remaining int64
	overflow  bool
}

func (b *cappedBody) Write(p []byte) (int, error) {
	n := len(p)
	if int64(n) > b.remaining {
		p = p[:b.remaining]
		b.overflow = true
	}
	b.buffer.Write(p)
	b.remaining -= int64(len(p))
	return n, nil
}

func InspectMIME(raw io.Reader, bodyLimit int64) (MIMEView, error) {
	view := MIMEView{Attachments: []Attachment{}, BodyComplete: true}
	if bodyLimit < 0 || bodyLimit > 64<<20 {
		return view, ErrInvalid
	}
	body := Body{}
	remaining := bodyLimit
	err := walkMIME(raw, func(p mimePart) error {
		if p.Body {
			b := &cappedBody{remaining: remaining}
			if _, err := io.Copy(b, p.Reader); err != nil {
				return err
			}
			text := b.buffer.String()
			remaining = b.remaining
			if p.MediaType == "text/html" {
				body.HTML += text
			} else {
				body.Text += text
			}
			if b.overflow {
				view.BodyComplete = false
			}
			return nil
		}
		hash := sha256.New()
		size, err := io.Copy(hash, p.Reader)
		if err != nil {
			return err
		}
		view.Attachments = append(view.Attachments, Attachment{ID: p.ID, Name: p.Name, MediaType: p.MediaType, Size: size, SHA256: hex.EncodeToString(hash.Sum(nil))})
		return nil
	})
	if err != nil {
		return MIMEView{}, err
	}
	if view.BodyComplete {
		view.Body = &body
	}
	return view, nil
}

func WriteMIMEPart(raw io.Reader, id string, w io.Writer) error {
	found := false
	err := walkMIME(raw, func(p mimePart) error {
		if p.ID == id && !p.Body {
			found = true
			_, err := io.Copy(w, p.Reader)
			return err
		}
		_, err := io.Copy(io.Discard, p.Reader)
		return err
	})
	if err != nil {
		return err
	}
	if !found {
		return ErrInvalid
	}
	return nil
}
func writeJSONText(w io.Writer, r io.Reader) error {
	b := bufio.NewReaderSize(r, 32<<10)
	var out strings.Builder
	flush := func() error {
		raw, err := json.Marshal(out.String())
		if err != nil {
			return err
		}
		_, err = w.Write(raw[1 : len(raw)-1])
		out.Reset()
		return err
	}
	for {
		c, _, err := b.ReadRune()
		if err == io.EOF {
			return flush()
		}
		if err != nil {
			return err
		}
		out.WriteRune(c)
		if out.Len() >= 32<<10 {
			if err = flush(); err != nil {
				return err
			}
		}
	}
}

// WriteMIMEBody streams valid JSON without buffering a whole text/HTML body.
// open must return a fresh authorized source stream each time it is called.
func WriteMIMEBody(open func() (io.ReadCloser, error), w io.Writer) error {
	if _, err := io.WriteString(w, `{"text":"`); err != nil {
		return err
	}
	for index, kind := range []string{"text/plain", "text/html"} {
		if index == 1 {
			if _, err := io.WriteString(w, `","html":"`); err != nil {
				return err
			}
		}
		raw, err := open()
		if err != nil {
			return err
		}
		err = walkMIME(raw, func(p mimePart) error {
			if p.Body && p.MediaType == kind {
				return writeJSONText(w, p.Reader)
			}
			_, err := io.Copy(io.Discard, p.Reader)
			return err
		})
		raw.Close()
		if err != nil {
			return err
		}
	}
	_, err := io.WriteString(w, `"}`)
	return err
}
