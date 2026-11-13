package dms

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
)

type proofStored struct {
	Schema, Token, GUID, NativeSHA256 string
	NativeSize                        int64
}

// Caller holds p.mu. The input metadata must still agree with the original
// private intake record; a legacy stored state alone never supplies authority.
func (p *nativeProof) completionMetadata(record intakeRecord, target string) (proofIntent, proofCompletion, string, error) {
	in, dir, err := p.intent(record.DeliveryToken)
	var completed, started proofCompletion
	var ready proofReady
	var attempt proofAttempt
	if err != nil || in.Metadata != record.Metadata || in.Target != target || readProofJSON(dir, "ready.json", &ready) != nil || readProofJSON(dir, "started.json", &started) != nil || readProofJSON(dir, "native-attempt.json", &attempt) != nil || readProofJSON(dir, "completed.json", &completed) != nil || !validProofAttempt(attempt, completed) || attempt.Phase != "complete" || attempt.Result != (proofNativeResult{250, "processed", false}) || completed != started || completed.Schema != deliveryProofSchema || completed.Token != in.Token || completed.SMTPCode != 250 || completed.InputSHA256 != in.InputSHA256 || !intakeID.MatchString(completed.FilteredSHA256) || !intakeID.MatchString(completed.DeliverySHA256) || ready != (proofReady{deliveryProofSchema, in.Token, in.InputSHA256, completed.FilteredSHA256}) {
		return proofIntent{}, proofCompletion{}, "", ErrUnavailable
	}
	return in, completed, dir, nil
}

func (p *nativeProof) completion(record intakeRecord, target string) (proofIntent, proofCompletion, string, error) {
	in, completed, dir, err := p.completionMetadata(record, target)
	if err != nil {
		return in, completed, dir, err
	}
	var released proofCompletion
	err = readProofJSON(dir, "released.json", &released)
	if err == nil && released == completed {
		return in, completed, dir, nil
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) || err == nil {
		return proofIntent{}, proofCompletion{}, "", ErrUnavailable
	}
	for _, file := range []struct{ name, digest string }{{"input.eml", completed.InputSHA256}, {"filtered.eml", completed.FilteredSHA256}, {"delivery.eml", completed.DeliverySHA256}} {
		raw, err := readProofFile(dir, file.name, proofMessageMax)
		// ReleaseRequested is committed before any unlink. This is the sole
		// recovery path for an interrupted, already authorized cleanup.
		if errors.Is(err, os.ErrNotExist) && record.ReleaseRequested {
			continue
		}
		valid := err == nil && proofDigest(raw) == file.digest
		clear(raw)
		if !valid {
			return proofIntent{}, proofCompletion{}, "", ErrUnavailable
		}
	}
	return in, completed, dir, nil
}

type nativeAddressFact struct {
	Address string
	Stored  proofStored
}

// Read immutable final facts together with their original private intake
// metadata. A trace header, legacy receipt or copied GUID in another resource
// supplies no fact. Missing/corrupt evidence leaves that message unknown.
func (p *nativeProof) addressFacts(mailbox string) map[string]nativeAddressFact {
	p.mu.Lock()
	defer p.mu.Unlock()
	facts := map[string]nativeAddressFact{}
	ambiguous := map[string]bool{}
	if privateProofDirectory(p.root) != nil {
		return facts
	}
	entries, err := os.ReadDir(p.root)
	if err != nil {
		return facts
	}
	for _, entry := range entries {
		if !entry.IsDir() || !intakeID.MatchString(entry.Name()) {
			continue
		}
		in, dir, err := p.intent(entry.Name())
		if err != nil || in.Metadata.MailboxID != mailbox {
			continue
		}
		record, err := loadIntake(filepath.Join(p.intakeRoot, in.Metadata.Key()))
		if err != nil || record.DeliveryProof != deliveryProofSchema || record.DeliveryToken != in.Token || record.Metadata != in.Metadata {
			continue
		}
		if _, _, _, err = p.completionMetadata(record, in.Target); err != nil {
			continue
		}
		var stored proofStored
		if readProofJSON(dir, "stored.json", &stored) != nil || stored.Schema != deliveryProofSchema || stored.Token != in.Token || !accessGUID(stored.GUID) || !intakeID.MatchString(stored.NativeSHA256) || stored.NativeSize < 1 {
			continue
		}
		fact := nativeAddressFact{in.Metadata.AcceptedAddress, stored}
		if old, ok := facts[stored.GUID]; ok && old != fact {
			delete(facts, stored.GUID)
			ambiguous[stored.GUID] = true
		}
		if !ambiguous[stored.GUID] {
			facts[stored.GUID] = fact
		}
	}
	return facts
}

func (p *nativeProof) nativeFailure(record intakeRecord, target string) proofNativeResult {
	p.mu.Lock()
	defer p.mu.Unlock()
	in, dir, err := p.intent(record.DeliveryToken)
	var attempt proofAttempt
	if err != nil || in.Metadata != record.Metadata || in.Target != target || readProofJSON(dir, "native-attempt.json", &attempt) != nil || attempt.Schema != deliveryProofSchema || attempt.Token != in.Token || attempt.Result.SMTPCode < 400 || attempt.Result.SMTPCode > 599 {
		return proofNativeResult{}
	}
	result := attempt.Result
	if result.Kind != "quota" && result.Kind != "temporary" && result.Kind != "rejected" {
		return proofNativeResult{}
	}
	return result
}

func (p *nativeProof) release(record intakeRecord, target string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	_, completed, dir, err := p.completion(record, target)
	if err != nil || !record.ReleaseRequested {
		return ErrUnavailable
	}
	for _, name := range []string{"input.eml", "filtered.eml", "delivery.eml"} {
		path := filepath.Join(dir, name)
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || os.Remove(path) != nil {
			return ErrUnavailable
		}
	}
	if syncDirectory(dir) != nil {
		return ErrUnavailable
	}
	return p.saveJSON(dir, "released.json", completed)
}

// Dovecot's fixed native LMTP prepends these three headers and stores LF line
// endings. None of their values supplies address authority. The entire suffix
// must equal the private bytes actually sent to Dovecot, including its random
// private Received nonce. User headers and body may not be ignored.
func storedProofMatches(raw, delivered []byte, target string) bool {
	lf := bytes.ReplaceAll(raw, []byte("\r\n"), []byte{'\n'})
	defer clear(lf)
	if bytes.IndexByte(lf, '\r') >= 0 {
		return false
	}
	canonical := bytes.ReplaceAll(lf, []byte{'\n'}, []byte("\r\n"))
	defer clear(canonical)
	headers, body, err := splitProofMessage(canonical)
	if err != nil || len(headers) < 4 || !bytes.Equal(headers[0], []byte("Return-Path: <>")) || !bytes.Equal(headers[1], []byte("Delivered-To: "+target)) || !bytes.HasPrefix(headers[2], []byte("Received: from anas-controlled-intake")) {
		return false
	}
	suffix, err := renderProofMessage(headers[3:], body)
	defer clear(suffix)
	return err == nil && bytes.Equal(suffix, delivered)
}

// A successful LMTP result proves native processing, including a legitimate
// Sieve discard. Claiming stored additionally requires a unique native GUID
// whose actual full bytes match the private delivered copy.
func (a *Adapter) provenIntakeState(ctx context.Context, record intakeRecord, target string) (string, error) {
	p := a.nativeProof
	if p == nil {
		return "unknown", ErrUnavailable
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	in, _, dir, err := p.completion(record, target)
	if err != nil {
		return "unknown", ErrUnavailable
	}
	var stored proofStored
	if readProofJSON(dir, "stored.json", &stored) == nil && stored.Schema == deliveryProofSchema && stored.Token == in.Token && accessGUID(stored.GUID) && intakeID.MatchString(stored.NativeSHA256) && stored.NativeSize > 0 {
		return "stored", nil
	}
	delivered, err := readProofFile(dir, "delivery.eml", proofMessageMax)
	if err != nil {
		// Completed processing remains provable after acknowledged cleanup;
		// a missing/corrupt stored fact cannot be reconstructed without bytes.
		return "processed", nil
	}
	defer clear(delivered)
	raw, err := a.accessRun(ctx, "/usr/bin/doveadm", "-f", "json", "fetch", "-u", target, "guid", "HEADER", "Received", in.Nonce)
	if err != nil {
		return "processed", nil
	}
	rows, err := decodeDoveadm(raw)
	guids := map[string]bool{}
	for _, row := range rows {
		guid := doveString(row, "guid")
		if !accessGUID(guid) {
			return "processed", nil
		}
		guids[guid] = true
	}
	if err != nil || len(guids) != 1 {
		return "processed", nil
	}
	state, err := a.load()
	box, ok := state.Boxes[record.Metadata.MailboxID]
	if err != nil || !ok || box.Projection.Mailbox.ProtocolLogin+"@"+ProtocolRealm != target {
		return "processed", nil
	}
	for guid := range guids {
		file, err := a.openNativeAccessMessage(ctx, box, target, guid)
		if err != nil {
			return "processed", nil
		}
		content, err := io.ReadAll(io.LimitReader(file, proofMessageMax+1))
		file.Close()
		valid := err == nil && storedProofMatches(content, delivered, target)
		stored = proofStored{deliveryProofSchema, in.Token, guid, proofDigest(content), int64(len(content))}
		clear(content)
		if !valid || p.saveJSON(dir, "stored.json", stored) != nil {
			return "processed", nil
		}
	}
	return "stored", nil
}
