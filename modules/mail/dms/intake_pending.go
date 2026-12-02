package dms

import (
	"context"
	"errors"
	"os"
)

// ErrIntakePending is a non-final observation, not an unavailable/read failure.
// Only a current, exact queue observation plus its private proof chain may
// produce it. It deliberately does not wrap ErrUnavailable.
var ErrIntakePending = errors.New("DMS intake verified pending")

func intakePendingReceipt(r IntakeReceipt) bool {
	return r.State == "queued" && r.Check == "native-delivery" && r.SMTPCode == 250 && !r.RawReleased
}

func (a *Adapter) pendingIntakeResult(ctx context.Context, record intakeRecord, out IntakeReceipt, target string) (IntakeReceipt, error) {
	if ctx.Err() == nil && intakePendingReceipt(out) && record.State == "queued" && record.Check == "native-delivery" && record.SMTPCode == 250 && !record.RawReleased && !record.ReleaseRequested && a.nativeProof != nil && a.nativeProof.normalPending(record, target) && ctx.Err() == nil {
		return out, ErrIntakePending
	}
	return out, ErrUnavailable
}

// The current live queue was already checked against the private delivery token.
// This additional check separates normal work from a refused, corrupt or
// crash-ambiguous native attempt. Files alone never make a started attempt live.
func (p *nativeProof) normalPending(record intakeRecord, target string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	in, dir, err := p.intent(record.DeliveryToken)
	var ready proofReady
	if err != nil || in.Metadata != record.Metadata || in.Target != target || record.ReleaseRequested || record.RawReleased || readProofJSON(dir, "ready.json", &ready) != nil || ready.Schema != deliveryProofSchema || ready.Token != in.Token || ready.InputSHA256 != in.InputSHA256 || !intakeID.MatchString(ready.FilteredSHA256) {
		return false
	}
	for _, f := range []struct{ name, digest string }{{"input.eml", in.InputSHA256}, {"filtered.eml", ready.FilteredSHA256}} {
		raw, e := readProofFile(dir, f.name, proofMessageMax)
		valid := e == nil && proofDigest(raw) == f.digest
		clear(raw)
		if !valid {
			return false
		}
	}
	// A final proof may have committed after the caller's first completion
	// check. Keeping this response non-final until the next normal status read
	// is conservative; it does not authorize acknowledgement here.
	var completed proofCompletion
	e := readProofJSON(dir, "completed.json", &completed)
	if e == nil {
		_, _, _, e = p.completion(record, target)
		return e == nil
	}
	if !errors.Is(e, os.ErrNotExist) || !proofPathAbsent(dir, "released.json") || !proofPathAbsent(dir, "stored.json") {
		return false
	}
	var attempt proofAttempt
	var started proofCompletion
	attemptErr := readProofJSON(dir, "native-attempt.json", &attempt)
	startedErr := readProofJSON(dir, "started.json", &started)
	if errors.Is(attemptErr, os.ErrNotExist) && errors.Is(startedErr, os.ErrNotExist) {
		return proofPathAbsent(dir, "delivery.eml")
	}
	if attemptErr != nil || startedErr != nil || started.Schema != deliveryProofSchema || started.Token != in.Token || started.InputSHA256 != in.InputSHA256 || started.FilteredSHA256 != ready.FilteredSHA256 || !intakeID.MatchString(started.DeliverySHA256) || started.SMTPCode != 250 || !validProofAttempt(attempt, started) || attempt.Phase != "started" || attempt.Result != (proofNativeResult{}) || p.activeNative[in.Token] != started {
		return false
	}
	raw, e := readProofFile(dir, "delivery.eml", proofMessageMax)
	valid := e == nil && proofDigest(raw) == started.DeliverySHA256
	clear(raw)
	return valid
}

func proofPathAbsent(dir, name string) bool {
	raw, err := readProofFile(dir, name, proofMessageMax)
	clear(raw)
	return errors.Is(err, os.ErrNotExist)
}

// Only the invocation already authorized by the unchanged durable attempt
// rules is marked live. A panic or process restart cannot recover this marker.
// On normal return deliver removes it while holding p.mu and records the real
// result before any pending reader can observe the intermediate state.
func (p *nativeProof) callPendingNative(token, target string, delivered []byte, send func(string, []byte) proofNativeResult) (result proofNativeResult) {
	returned := false
	defer func() {
		if !returned {
			p.mu.Lock()
			delete(p.activeNative, token)
			p.mu.Unlock()
		}
	}()
	p.step("before_native")
	result = send(target, delivered)
	p.step("after_native")
	returned = true
	return result
}
