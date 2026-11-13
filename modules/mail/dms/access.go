package dms

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// These are private DMS observations, not application-facing source IDs or
// permission. The caller must independently check the current subscription.
type AccessFolder struct {
	GUID        string `json:"guid"`
	UIDValidity uint64 `json:"uidvalidity"`
	UIDNext     uint64 `json:"uidnext"`
}
type AccessMessage struct {
	GUID              string    `json:"guid"`
	FolderGUID        string    `json:"folder_guid"`
	UID               uint64    `json:"uid"`
	Received          time.Time `json:"received_at"`
	Size              int64     `json:"size"`
	Addresses         []string  `json:"addresses"`
	AddressFactsKnown bool      `json:"address_facts_known"`
	SHA256            string    `json:"sha256,omitempty"`
}
type AccessRequest struct {
	MailboxID      string `json:"mailbox_id"`
	OwnerAnchor    string `json:"owner_anchor"`
	FolderGUID     string `json:"folder_guid,omitempty"`
	FirstUID       uint64 `json:"first_uid,omitempty"`
	LastUID        uint64 `json:"last_uid,omitempty"`
	GUID           string `json:"guid,omitempty"`
	ExpectedSHA256 string `json:"expected_sha256,omitempty"`
}

func accessGUID(value string) bool {
	// Dovecot Maildir GUIDs can be filenames, not only 128-bit hex values.
	return len(value) > 0 && len(value) <= 512 && !strings.ContainsAny(value, "\x00\r\n\t /\\\"*") && value != "." && value != ".." && !strings.HasPrefix(value, "-")
}
func decodeDoveadm(raw string) ([]map[string]json.RawMessage, error) {
	var rows []map[string]json.RawMessage
	if json.Unmarshal([]byte(raw), &rows) != nil || rows == nil {
		return nil, ErrUnavailable
	}
	return rows, nil
}
func doveString(row map[string]json.RawMessage, key string) string {
	var out string
	if json.Unmarshal(row[key], &out) != nil {
		return ""
	}
	return out
}
func doveUint(row map[string]json.RawMessage, key string) (uint64, error) {
	var n json.Number
	if json.Unmarshal(row[key], &n) != nil {
		return 0, ErrUnavailable
	}
	u, err := strconv.ParseUint(string(n), 10, 64)
	if err != nil {
		return 0, ErrUnavailable
	}
	return u, nil
}
func (a *Adapter) accessBox(ctx context.Context, in AccessRequest) (entry, string, error) {
	if !uuid.MatchString(in.MailboxID) || !uuid.MatchString(in.OwnerAnchor) {
		return entry{}, "", ErrConflict
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	s, err := a.load()
	if err != nil {
		return entry{}, "", err
	}
	b, ok := s.Boxes[in.MailboxID]
	if !ok || !b.Applied || b.Projection.Mailbox.OwnerAnchor != in.OwnerAnchor || b.Projection.Resource.State != "active" {
		return entry{}, "", ErrConflict
	}
	probe := a.probe
	if probe == nil {
		probe = a.liveProbe
	}
	if probe(ctx, map[string]entry{in.MailboxID: b}) != nil {
		return entry{}, "", ErrUnavailable
	}
	return b, b.Projection.Mailbox.ProtocolLogin + "@" + ProtocolRealm, nil
}
func (a *Adapter) AccessFolders(ctx context.Context, in AccessRequest) ([]AccessFolder, error) {
	_, user, err := a.accessBox(ctx, in)
	if err != nil {
		return nil, err
	}
	raw, err := a.accessRun(ctx, "/usr/bin/doveadm", "-f", "json", "mailbox", "status", "-u", user, "guid uidvalidity uidnext", "*")
	if err != nil {
		return nil, err
	}
	rows, err := decodeDoveadm(raw)
	if err != nil {
		return nil, err
	}
	out := []AccessFolder{}
	for _, row := range rows {
		guid := doveString(row, "guid")
		valid, e1 := doveUint(row, "uidvalidity")
		next, e2 := doveUint(row, "uidnext")
		if len(guid) != 32 || strings.Trim(guid, "abcdef0123456789") != "" || e1 != nil || e2 != nil || valid == 0 || next == 0 {
			return nil, ErrUnavailable
		}
		out = append(out, AccessFolder{GUID: guid, UIDValidity: valid, UIDNext: next})
	}
	return out, nil
}
func (a *Adapter) AccessMessages(ctx context.Context, in AccessRequest) ([]AccessMessage, error) {
	_, user, err := a.accessBox(ctx, in)
	if err != nil {
		return nil, err
	}
	if len(in.FolderGUID) != 32 || strings.Trim(in.FolderGUID, "0123456789abcdef") != "" || in.FirstUID < 1 || in.LastUID < in.FirstUID || in.LastUID-in.FirstUID >= 200 {
		return nil, ErrConflict
	}
	raw, err := a.accessRun(ctx, "/usr/bin/doveadm", "-f", "json", "fetch", "-u", user, "guid uid date.received.unixtime size.physical", "mailbox-guid", in.FolderGUID, "uid", strconv.FormatUint(in.FirstUID, 10)+":"+strconv.FormatUint(in.LastUID, 10))
	if err != nil {
		return nil, err
	}
	rows, err := decodeDoveadm(raw)
	if err != nil {
		return nil, err
	}
	out := []AccessMessage{}
	facts := map[string]nativeAddressFact{}
	if a.nativeProof != nil {
		facts = a.nativeProof.addressFacts(in.MailboxID)
	}
	for _, row := range rows {
		guid := doveString(row, "guid")
		uid, e1 := doveUint(row, "uid")
		stamp, e2 := doveUint(row, "date.received.unixtime")
		size, e3 := doveUint(row, "size.physical")
		if !accessGUID(guid) || e1 != nil || e2 != nil || e3 != nil || uid < in.FirstUID || uid > in.LastUID || size > 1<<62 || stamp > 1<<62 {
			return nil, ErrUnavailable
		}
		m := AccessMessage{GUID: guid, FolderGUID: in.FolderGUID, UID: uid, Received: time.Unix(int64(stamp), 0).UTC(), Size: int64(size), Addresses: []string{}}
		if fact, ok := facts[guid]; ok && fact.Stored.NativeSize == int64(size) {
			m.AddressFactsKnown = true
			m.Addresses = []string{fact.Address}
			m.SHA256 = fact.Stored.NativeSHA256
		}
		out = append(out, m)
	}
	return out, nil
}

// OpenAccessMessage resolves a GUID inside this box through native Dovecot,
// then opens a regular file below the fixed private Maildir. Neither filesystem
// paths nor userdb usernames are accepted from the HTTP request.
func (a *Adapter) OpenAccessMessage(ctx context.Context, in AccessRequest) (*os.File, error) {
	b, user, err := a.accessBox(ctx, in)
	if err != nil {
		return nil, err
	}
	file, err := a.openNativeAccessMessage(ctx, b, user, in.GUID)
	if err != nil {
		return nil, err
	}
	expected := in.ExpectedSHA256
	if expected != "" && !intakeID.MatchString(expected) {
		file.Close()
		return nil, ErrConflict
	}
	if a.nativeProof != nil {
		if fact, ok := a.nativeProof.addressFacts(in.MailboxID)[in.GUID]; ok {
			if expected != "" && expected != fact.Stored.NativeSHA256 {
				file.Close()
				return nil, ErrConflict
			}
			expected = fact.Stored.NativeSHA256
		}
	}
	if expected != "" {
		h := sha256.New()
		if _, e := io.Copy(h, file); e != nil || hex.EncodeToString(h.Sum(nil)) != expected {
			file.Close()
			return nil, ErrConflict
		}
		if _, e := file.Seek(0, io.SeekStart); e != nil {
			file.Close()
			return nil, ErrUnavailable
		}
	}
	return file, nil
}

// Callers must already hold a current mailbox authorization. Native delivery
// reconciliation uses this helper while holding the adapter lock, so it must
// not re-enter accessBox or accept a caller-supplied storage path.
func (a *Adapter) openNativeAccessMessage(ctx context.Context, b entry, user, guid string) (*os.File, error) {
	if !accessGUID(guid) {
		return nil, ErrConflict
	}
	raw, err := a.accessRun(ctx, "/usr/bin/doveadm", "-f", "json", "fetch", "-u", user, "guid storageid", "GUID", guid)
	if err != nil {
		return nil, err
	}
	rows, err := decodeDoveadm(raw)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, os.ErrNotExist
	}
	ids := map[string]bool{}
	for _, row := range rows {
		if doveString(row, "guid") != guid {
			return nil, ErrUnavailable
		}
		id := doveString(row, "storageid")
		if !accessGUID(id) {
			return nil, ErrUnavailable
		}
		ids[id] = true
	}
	rootPath := "/var/mail/" + b.Projection.Mailbox.StorageRef
	if a.accessMailRoot != "" {
		rootPath = filepath.Join(a.accessMailRoot, b.Projection.Mailbox.StorageRef)
	}
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		return nil, ErrUnavailable
	}
	defer root.Close()
	paths := []string{}
	err = fs.WalkDir(root.FS(), ".", func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if d.IsDir() {
			if d.Name() == "tmp" || d.Name() == "home" {
				return fs.SkipDir
			}
			return nil
		}
		parent := filepath.Base(filepath.Dir(path))
		base := strings.SplitN(d.Name(), ":2,", 2)[0]
		if (parent == "new" || parent == "cur") && ids[base] && d.Type().IsRegular() {
			paths = append(paths, path)
		}
		return nil
	})
	if err != nil {
		return nil, ErrUnavailable
	}
	if len(paths) == 0 {
		return nil, os.ErrNotExist
	}
	// Resolve only native GUID-matched locations, verifying any copies agree.
	// A human webmail location remains separate from this content identity.
	f, err := root.Open(paths[0])
	if err != nil {
		return nil, ErrUnavailable
	}
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		f.Close()
		return nil, ErrUnavailable
	}
	if len(paths) > 1 {
		// Dovecot preserves a delivery GUID when copying within a mailbox.
		// Verify those existing GUID-matched locations agree byte for byte;
		// hashes here validate content, never assign or merge message identity.
		hash := sha256.New()
		if _, err = io.Copy(hash, f); err != nil {
			f.Close()
			return nil, ErrUnavailable
		}
		expected := hash.Sum(nil)
		for _, path := range paths[1:] {
			other, e := root.Open(path)
			if e != nil {
				f.Close()
				return nil, ErrUnavailable
			}
			h := sha256.New()
			_, e = io.Copy(h, other)
			other.Close()
			if e != nil || !bytes.Equal(expected, h.Sum(nil)) {
				f.Close()
				return nil, ErrConflict
			}
		}
		if _, err = f.Seek(0, io.SeekStart); err != nil {
			f.Close()
			return nil, ErrUnavailable
		}
	}
	return f, nil
}

func (h Handler) serveAccess(w http.ResponseWriter, r *http.Request) {
	var in AccessRequest
	if r.Method != "POST" || !decode(w, r, &in) {
		reply(w, 400, map[string]string{"error": "invalid-content-request"})
		return
	}
	var out any
	var err error
	switch r.URL.Path {
	case "/v1/access/folders":
		out, err = h.Adapter.AccessFolders(r.Context(), in)
	case "/v1/access/messages":
		out, err = h.Adapter.AccessMessages(r.Context(), in)
	case "/v1/access/raw":
		var f *os.File
		f, err = h.Adapter.OpenAccessMessage(r.Context(), in)
		if err == nil {
			defer f.Close()
			st, e := f.Stat()
			if e != nil {
				err = ErrUnavailable
				break
			}
			_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
			w.Header().Set("Content-Type", "message/rfc822")
			w.Header().Set("Content-Length", strconv.FormatInt(st.Size(), 10))
			w.WriteHeader(200)
			_, _ = io.Copy(w, f)
			return
		}
	default:
		reply(w, 404, map[string]string{"error": "not-found"})
		return
	}
	if errors.Is(err, os.ErrNotExist) {
		reply(w, 410, map[string]string{"error": "source-unavailable"})
		return
	}
	if errors.Is(err, ErrConflict) {
		reply(w, 409, map[string]string{"error": "source-ambiguous-or-not-authorized"})
		return
	}
	if err != nil {
		reply(w, 503, map[string]string{"error": "content-unavailable"})
		return
	}
	reply(w, 200, out)
}

func (c *Client) accessRequest(ctx context.Context, path string, in AccessRequest) (*http.Response, error) {
	raw, err := json.Marshal(in)
	if err != nil {
		return nil, ErrConflict
	}
	r, err := http.NewRequestWithContext(ctx, "POST", c.base+"/v1/access/"+path, strings.NewReader(string(raw)))
	if err != nil {
		return nil, ErrConflict
	}
	r.Header.Set("Authorization", "Bearer "+c.token)
	r.Header.Set("Content-Type", "application/json")
	// A streaming body has no fixed total deadline. The caller owns cancellation;
	// TLS and response-header deadlines still bound establishment.
	client := *c.http
	client.Timeout = 0
	response, err := client.Do(r)
	if err != nil {
		return nil, ErrUnavailable
	}
	if response.StatusCode != 200 {
		response.Body.Close()
		if response.StatusCode == 410 {
			return nil, os.ErrNotExist
		}
		if response.StatusCode == 409 {
			return nil, ErrConflict
		}
		return nil, ErrUnavailable
	}
	return response, nil
}
func (c *Client) AccessFolders(ctx context.Context, in AccessRequest) ([]AccessFolder, error) {
	r, err := c.accessRequest(ctx, "folders", in)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	var out []AccessFolder
	d := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	if d.Decode(&out) != nil {
		return nil, ErrUnavailable
	}
	return out, nil
}
func (c *Client) AccessMessages(ctx context.Context, in AccessRequest) ([]AccessMessage, error) {
	r, err := c.accessRequest(ctx, "messages", in)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	var out []AccessMessage
	d := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	if d.Decode(&out) != nil {
		return nil, ErrUnavailable
	}
	return out, nil
}
func (c *Client) OpenAccessMessage(ctx context.Context, in AccessRequest) (io.ReadCloser, error) {
	r, err := c.accessRequest(ctx, "raw", in)
	if err != nil {
		return nil, err
	}
	return r.Body, nil
}

func (a *Adapter) accessRun(ctx context.Context, name string, args ...string) (string, error) {
	if a.accessCommand != nil {
		return a.accessCommand(ctx, name, args...)
	}
	return command(ctx, name, args...)
}
