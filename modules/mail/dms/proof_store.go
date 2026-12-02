package dms

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const deliveryProofSchema = "anas.native-delivery-proof/v1"

type proofIntent struct {
	Schema, Token, Target, Nonce, Received, TransportDate, InputSHA256 string
	Metadata                                                           IntakeMetadata
}

func (proofIntent) String() string   { return "[private native delivery intent]" }
func (proofIntent) GoString() string { return "[private native delivery intent]" }

type proofReady struct {
	Schema, Token, InputSHA256, FilteredSHA256 string
}
type proofCompletion struct {
	Schema, Token, InputSHA256, FilteredSHA256, DeliverySHA256 string
	SMTPCode                                                   int
}

type proofNativeResult struct {
	SMTPCode   int
	Kind       string // processed, quota, temporary, rejected, unknown; never server text
	BeforeData bool   // a durable refusal before DATA is safe for the native queue to retry
}

type proofAttempt struct {
	Schema, Token, DeliverySHA256 string
	Number                        uint64
	Phase                         string // started, refused, unknown, complete
	Result                        proofNativeResult
}

func (p *nativeProof) saveAttempt(dir string, attempt proofAttempt) error {
	raw, err := json.Marshal(attempt)
	if err != nil || p.room(int64(len(raw))) != nil || privateProofDirectory(dir) != nil {
		return ErrUnavailable
	}
	defer clear(raw)
	f, err := os.CreateTemp(dir, ".proof-")
	if err != nil {
		return ErrUnavailable
	}
	defer os.Remove(f.Name())
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(raw)
	}
	if err == nil {
		err = f.Sync()
	}
	closed := f.Close()
	if err != nil || closed != nil {
		return ErrUnavailable
	}
	p.step("native-attempt-" + attempt.Phase + ".before_commit")
	if os.Rename(f.Name(), filepath.Join(dir, "native-attempt.json")) != nil {
		return ErrUnavailable
	}
	p.step("native-attempt-" + attempt.Phase + ".after_commit")
	if syncDirectory(dir) != nil {
		return ErrUnavailable
	}
	p.step("native-attempt-" + attempt.Phase + ".durable")
	return nil
}

func validProofAttempt(attempt proofAttempt, completed proofCompletion) bool {
	return attempt.Schema == deliveryProofSchema && attempt.Token == completed.Token && attempt.DeliverySHA256 == completed.DeliverySHA256 && attempt.Number > 0
}

// The same DMS process owns this store and both private protocol listeners.
// Files, rather than an extra database, remain the crash-recovery authority.
type nativeProof struct {
	root, intakeRoot string
	capacity         int64
	mu               sync.Mutex
	protocolReady    atomic.Bool
	socketFiles      []os.FileInfo
	checkpoint       func(string)               // test-only process termination boundaries
	activeNative     map[string]proofCompletion // process-local; never recovered as authority
}

func proofDigest(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func privateProofDirectory(path string) error {
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || info.Mode().Perm()&0077 != 0 {
		return ErrUnavailable
	}
	return nil
}

func readProofFile(dir, name string, limit int64) ([]byte, error) {
	if privateProofDirectory(dir) != nil {
		return nil, ErrUnavailable
	}
	path := filepath.Join(dir, name)
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > limit {
		return nil, ErrUnavailable
	}
	return os.ReadFile(path)
}

func readProofJSON(dir, name string, out any) error {
	raw, err := readProofFile(dir, name, 8192)
	if err != nil {
		return err
	}
	defer clear(raw)
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	var extra any
	if d.Decode(out) != nil || d.Decode(&extra) != io.EOF {
		return ErrUnavailable
	}
	canonical, err := json.Marshal(out)
	defer clear(canonical)
	if err != nil || !bytes.Equal(raw, canonical) {
		return ErrUnavailable
	}
	return nil
}

func (p *nativeProof) step(name string) {
	if p.checkpoint != nil {
		p.checkpoint(name)
	}
}

// Before adding a private copy, account for the retained intake originals and
// all proof files. The existing configured DMS capacity bounds these redundant
// copies together. Actual filesystem exhaustion also fails closed at write/fsync.
func (p *nativeProof) room(size int64) error {
	used := int64(0)
	for _, root := range []string{p.root, p.intakeRoot} {
		if root == "" {
			continue
		}
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, e error) error {
			if e != nil {
				return e
			}
			if entry.Type()&os.ModeSymlink != 0 {
				return ErrUnavailable
			}
			if !entry.IsDir() {
				info, err := entry.Info()
				if err != nil || !info.Mode().IsRegular() || info.Size() > p.capacity-used {
					return ErrUnavailable
				}
				used += info.Size()
			}
			return nil
		})
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return ErrUnavailable
		}
	}
	if size < 0 || p.capacity < 1 || size > p.capacity-used {
		return ErrUnavailable
	}
	return nil
}

// A definite SMTP refusal may leave verified input/filter files, but never a
// native start. Retrying that intake can discard only those unused copies.
// Any native-start or unexpected fact instead requires reconciliation.
func (p *nativeProof) discardUnsubmitted(record intakeRecord, target string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !intakeID.MatchString(record.DeliveryToken) {
		return nil
	}
	dir := filepath.Join(p.root, record.DeliveryToken)
	if _, err := os.Lstat(dir); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	in, _, intentErr := p.intent(record.DeliveryToken)
	intentMissing := false
	if intentErr != nil {
		_, statErr := os.Lstat(filepath.Join(dir, "intent.json"))
		if !errors.Is(statErr, os.ErrNotExist) {
			return ErrUnavailable
		}
		intentMissing = true
	} else if in.Metadata != record.Metadata || in.Target != target {
		return ErrUnavailable
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ErrUnavailable
	}
	for _, entry := range entries {
		name := entry.Name()
		// A full filesystem can fail before intent publication. Only an empty
		// directory or unpublished temporary files are safe in that case.
		if intentMissing && !strings.HasPrefix(name, ".proof-") {
			return ErrUnavailable
		}
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 || name != "intent.json" && name != "input.eml" && name != "filtered.eml" && name != "ready.json" && !strings.HasPrefix(name, ".proof-") {
			return ErrUnavailable
		}
	}
	for _, entry := range entries {
		if os.Remove(filepath.Join(dir, entry.Name())) != nil {
			return ErrUnavailable
		}
	}
	if os.Remove(dir) != nil || syncDirectory(p.root) != nil {
		return ErrUnavailable
	}
	return nil
}

// An exclusive process lock is held at startup. Unpublished temp names never
// supply evidence; removing their stale names also handles interrupted links.
func (p *nativeProof) removeTemps() error {
	return filepath.WalkDir(p.root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return ErrUnavailable
		}
		if strings.HasPrefix(entry.Name(), ".proof-") {
			if entry.IsDir() || !entry.Type().IsRegular() || os.Remove(path) != nil || syncDirectory(filepath.Dir(path)) != nil {
				return ErrUnavailable
			}
		}
		return nil
	})
}

// Immutable publication is recoverable after link but before directory sync.
// A started/completed fact is never overwritten or inferred from a temp file.
func (p *nativeProof) save(dir, name string, raw []byte) error {
	if len(raw) > proofMessageMax || privateProofDirectory(dir) != nil {
		return ErrUnavailable
	}
	old, err := readProofFile(dir, name, proofMessageMax)
	if err == nil {
		defer clear(old)
		if !bytes.Equal(old, raw) {
			return ErrConflict
		}
		return syncDirectory(dir)
	}
	if !errors.Is(err, os.ErrNotExist) || p.room(int64(len(raw))) != nil {
		return ErrUnavailable
	}
	f, err := os.CreateTemp(dir, ".proof-")
	if err != nil {
		return ErrUnavailable
	}
	defer os.Remove(f.Name())
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(raw)
	}
	if err == nil {
		err = f.Sync()
	}
	closed := f.Close()
	if err != nil || closed != nil {
		return ErrUnavailable
	}
	p.step(name + ".before_commit")
	if os.Link(f.Name(), filepath.Join(dir, name)) != nil {
		return ErrUnavailable
	}
	p.step(name + ".after_commit")
	if os.Remove(f.Name()) != nil || syncDirectory(dir) != nil {
		return ErrUnavailable
	}
	p.step(name + ".durable")
	return nil
}

func (p *nativeProof) saveJSON(dir, name string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return ErrUnavailable
	}
	defer clear(raw)
	return p.save(dir, name, raw)
}

func canonicalProofTransport(raw []byte, intent proofIntent) ([]byte, error) {
	if proofDigest(raw) != intent.Metadata.SHA256 {
		return nil, ErrConflict
	}
	reader, err := intakeTransport(bytes.NewReader(raw), intent.Token)
	if err != nil {
		return nil, err
	}
	transport, err := io.ReadAll(io.LimitReader(reader, proofMessageMax+1))
	if err != nil {
		return nil, ErrUnavailable
	}
	defer clear(transport)
	lf := bytes.ReplaceAll(transport, []byte("\r\n"), []byte{'\n'})
	defer clear(lf)
	if bytes.IndexByte(lf, '\r') >= 0 {
		return nil, ErrConflict
	}
	canonical := bytes.ReplaceAll(lf, []byte{'\n'}, []byte("\r\n"))
	if !bytes.HasSuffix(canonical, []byte("\r\n")) {
		canonical = append(canonical, '\r', '\n')
	}
	headers, body, err := splitProofMessage(canonical)
	defer clear(canonical)
	if err != nil {
		return nil, err
	}
	hasDate, hasID := false, false
	for _, header := range headers {
		name, _, _ := bytes.Cut(header, []byte(":"))
		hasDate = hasDate || bytes.EqualFold(name, []byte("Date"))
		hasID = hasID || bytes.EqualFold(name, []byte("Message-ID"))
	}
	// Prevent cleanup from inventing unobserved headers. Existing user headers,
	// including a supplied Message-ID, remain byte-identical in the transport.
	if !hasDate {
		headers = append(headers, []byte("Date: "+intent.TransportDate))
	}
	if !hasID {
		headers = append(headers, []byte("Message-ID: <"+intent.Token+"@anas-intake.invalid>"))
	}
	return renderProofMessage(headers, body)
}

func (p *nativeProof) intent(token string) (proofIntent, string, error) {
	var in proofIntent
	if !intakeID.MatchString(token) || privateProofDirectory(p.root) != nil {
		return in, "", ErrUnavailable
	}
	dir := filepath.Join(p.root, token)
	if readProofJSON(dir, "intent.json", &in) != nil || in.Schema != deliveryProofSchema || in.Token != token || !in.Metadata.valid() || !intakeID.MatchString(in.Nonce) || !intakeID.MatchString(in.InputSHA256) || !login.MatchString(strings.TrimSuffix(in.Target, "@"+ProtocolRealm)) || !strings.HasSuffix(in.Target, "@"+ProtocolRealm) || strings.ContainsAny(in.TransportDate, "\r\n\x00") || !strings.HasPrefix(in.Received, "Received: by anas-controlled-intake ("+in.Nonce+"); ") {
		return proofIntent{}, "", ErrUnavailable
	}
	return in, dir, nil
}

func (p *nativeProof) prepare(record intakeRecord, target string, raw []byte) ([]byte, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !record.Metadata.valid() || !intakeID.MatchString(record.DeliveryToken) || !login.MatchString(strings.TrimSuffix(target, "@"+ProtocolRealm)) || !strings.HasSuffix(target, "@"+ProtocolRealm) {
		return nil, ErrConflict
	}
	if os.MkdirAll(p.root, 0700) != nil || privateProofDirectory(p.root) != nil {
		return nil, ErrUnavailable
	}
	dir := filepath.Join(p.root, record.DeliveryToken)
	if err := os.Mkdir(dir, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, ErrUnavailable
	}
	if privateProofDirectory(dir) != nil || syncDirectory(p.root) != nil {
		return nil, ErrUnavailable
	}
	var in proofIntent
	err := readProofJSON(dir, "intent.json", &in)
	if errors.Is(err, os.ErrNotExist) {
		nonce, err := newIntakeDeliveryToken()
		if err != nil {
			return nil, err
		}
		date := time.Now().UTC().Format(time.RFC1123Z)
		in = proofIntent{Schema: deliveryProofSchema, Token: record.DeliveryToken, Target: target, Metadata: record.Metadata, Nonce: nonce, TransportDate: date, Received: "Received: by anas-controlled-intake (" + nonce + "); " + date}
	} else if err != nil || in.Metadata != record.Metadata || in.Target != target || in.Token != record.DeliveryToken {
		return nil, ErrUnavailable
	}
	transport, err := canonicalProofTransport(raw, in)
	if err != nil {
		return nil, err
	}
	digest := proofDigest(transport)
	if in.InputSHA256 != "" && in.InputSHA256 != digest {
		clear(transport)
		return nil, ErrConflict
	}
	in.InputSHA256 = digest
	if p.saveJSON(dir, "intent.json", in) != nil || p.save(dir, "input.eml", transport) != nil {
		clear(transport)
		return nil, ErrUnavailable
	}
	return transport, nil
}

func (p *nativeProof) filtered(token, target string, frames [][]byte, body []byte, changes []proofChange, leadingSpace bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	in, dir, err := p.intent(token)
	if err != nil || in.Target != target {
		log.Print("DMS native proof refused: filter-intent")
		return ErrUnavailable
	}
	original, err := readProofFile(dir, "input.eml", proofMessageMax)
	if err != nil || proofDigest(original) != in.InputSHA256 {
		log.Print("DMS native proof refused: filter-input-storage")
		clear(original)
		return ErrUnavailable
	}
	defer clear(original)
	filtered, err := reconstructProofMessage(original, frames, body, changes, leadingSpace)
	if err != nil {
		// Operation tags and numeric indexes are diagnostic metadata; never
		// log header values, message bytes, targets or private correlation.
		operations := []string{}
		for _, change := range changes {
			value := strconv.Itoa(int(change.tag))
			if change.tag == 'm' && len(change.data) >= 4 {
				value += "/" + strconv.FormatUint(uint64(binary.BigEndian.Uint32(change.data[:4])), 10)
			}
			operations = append(operations, value)
		}
		log.Print("DMS native proof refused: filter-reconstruction ops=" + strings.Join(operations, ","))
		return err
	}
	defer clear(filtered)
	if p.save(dir, "filtered.eml", filtered) != nil {
		log.Print("DMS native proof refused: filter-copy-storage")
		return ErrUnavailable
	}
	return p.saveJSON(dir, "ready.json", proofReady{deliveryProofSchema, token, in.InputSHA256, proofDigest(filtered)})
}

func (p *nativeProof) deliver(token, target string, incoming []byte, send func(string, []byte) proofNativeResult) int {
	p.mu.Lock()
	in, dir, err := p.intent(token)
	var ready proofReady
	if err != nil || in.Target != target || readProofJSON(dir, "ready.json", &ready) != nil || ready.Schema != deliveryProofSchema || ready.Token != token || ready.InputSHA256 != in.InputSHA256 {
		p.mu.Unlock()
		return 451
	}
	filtered, err := readProofFile(dir, "filtered.eml", proofMessageMax)
	if err != nil || proofDigest(filtered) != ready.FilteredSHA256 {
		clear(filtered)
		p.mu.Unlock()
		return 451
	}
	delivered, err := bindProofDelivery(incoming, filtered, []byte(in.Received))
	clear(filtered)
	if err != nil {
		p.mu.Unlock()
		return 550
	}
	defer clear(delivered)
	completion := proofCompletion{deliveryProofSchema, token, in.InputSHA256, ready.FilteredSHA256, proofDigest(delivered), 250}
	var existing proofCompletion
	var attempt proofAttempt
	attemptErr := readProofJSON(dir, "native-attempt.json", &attempt)
	err = readProofJSON(dir, "completed.json", &existing)
	if err == nil {
		var started proofCompletion
		stored, readErr := readProofFile(dir, "delivery.eml", proofMessageMax)
		valid := existing == completion && readProofJSON(dir, "started.json", &started) == nil && started == completion && readErr == nil && bytes.Equal(stored, delivered) && attemptErr == nil && validProofAttempt(attempt, completion) && attempt.Phase == "complete" && attempt.Result == (proofNativeResult{250, "processed", false})
		clear(stored)
		p.mu.Unlock()
		if valid && syncDirectory(dir) == nil {
			return 250
		}
		return 451
	}
	if !errors.Is(err, os.ErrNotExist) {
		p.mu.Unlock()
		return 451
	}
	var started proofCompletion
	startedErr := readProofJSON(dir, "started.json", &started)
	// The native 250 is already durably known. Recover a missing completion
	// publication without issuing another DATA transaction.
	if attemptErr == nil && startedErr == nil && started == completion && validProofAttempt(attempt, completion) && attempt.Phase == "complete" && attempt.Result == (proofNativeResult{250, "processed", false}) {
		stored, readErr := readProofFile(dir, "delivery.eml", proofMessageMax)
		valid := readErr == nil && bytes.Equal(stored, delivered)
		clear(stored)
		if valid {
			err = p.saveJSON(dir, "completed.json", completion)
		} else {
			err = ErrUnavailable
		}
		p.mu.Unlock()
		if err == nil {
			return 250
		}
		return 451
	}
	if errors.Is(attemptErr, os.ErrNotExist) && errors.Is(startedErr, os.ErrNotExist) {
		attempt = proofAttempt{Schema: deliveryProofSchema, Token: token, DeliverySHA256: completion.DeliverySHA256, Number: 1, Phase: "started"}
	} else if attemptErr == nil && startedErr == nil && started == completion && validProofAttempt(attempt, completion) && attempt.Phase == "refused" && attempt.Result.BeforeData && (attempt.Result.SMTPCode == 0 || attempt.Result.SMTPCode >= 400 && attempt.Result.SMTPCode <= 599) && attempt.Number < ^uint64(0) {
		attempt.Number++
		attempt.Phase, attempt.Result = "started", proofNativeResult{}
	} else {
		p.mu.Unlock()
		return 451
	}
	if p.save(dir, "delivery.eml", delivered) != nil || p.saveJSON(dir, "started.json", completion) != nil || p.saveAttempt(dir, attempt) != nil {
		p.mu.Unlock()
		return 451
	}
	if p.activeNative == nil {
		p.activeNative = make(map[string]proofCompletion)
	}
	p.activeNative[token] = completion
	p.mu.Unlock()
	result := p.callPendingNative(token, target, delivered, send)
	p.mu.Lock()
	delete(p.activeNative, token)
	attempt.Result, attempt.Phase = result, "unknown"
	if result.BeforeData && (result.SMTPCode == 0 || result.SMTPCode >= 400 && result.SMTPCode <= 599) {
		attempt.Phase = "refused"
	}
	if result == (proofNativeResult{250, "processed", false}) {
		attempt.Phase = "complete"
	}
	err = p.saveAttempt(dir, attempt)
	if err == nil && attempt.Phase == "complete" {
		err = p.saveJSON(dir, "completed.json", completion)
	}
	p.mu.Unlock()
	if err != nil || attempt.Phase != "complete" {
		return 451
	}
	p.step("before_response")
	return 250
}
