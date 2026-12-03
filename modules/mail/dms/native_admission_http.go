package dms

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"reflect"

	"github.com/anas-project/ANAS/modules/mail/sourceproof"
	"strings"
	"time"
)

// This read cannot reserve mail, close a binding or select a new target.
type NativeAdmissionQuery struct {
	Schema           string `json:"schema"`
	OperationID      string `json:"operation_id"`
	MailboxID        string `json:"mailbox_id"`
	OwnerAnchor      string `json:"owner_anchor"`
	Address          string `json:"address"`
	ClaimVersion     string `json:"claim_version"`
	RemainingDefault string `json:"remaining_default"`
	Revision         string `json:"revision"`
	Fingerprint      string `json:"fingerprint"`
	Epoch            int64  `json:"epoch"`
	Withdrawn        bool   `json:"withdrawn"`
}

func (q NativeAdmissionQuery) valid() bool {
	if q.Schema != "anas.native-admission-query/v1" || !uuid.MatchString(q.OperationID) ||
		!uuid.MatchString(q.MailboxID) || !uuid.MatchString(q.OwnerAnchor) ||
		!uuid.MatchString(q.ClaimVersion) || !uuid.MatchString(q.Revision) ||
		!serviceKey.MatchString(q.Fingerprint) || q.Epoch < 1 ||
		q.Address == q.RemainingDefault || len(q.Address) > 254 || len(q.RemainingDefault) > 254 {
		return false
	}
	for _, address := range []string{q.Address, q.RemainingDefault} {
		if strings.ContainsAny(address, "\x00\r\n<> ") || strings.Count(address, "@") != 1 {
			return false
		}
	}
	return true
}

type NativeAdmissionObservation struct {
	Schema              string                               `json:"schema"`
	Query               NativeAdmissionQuery                 `json:"query"`
	Generation          string                               `json:"generation"`
	ConfigurationSHA256 string                               `json:"configuration_sha256"`
	Sequence            int64                                `json:"sequence"`
	OriginalBindings    []nativeBinding                      `json:"original_bindings"`
	RemainingDefault    nativeRecipientPin                   `json:"remaining_default"`
	CheckedAt           time.Time                            `json:"checked_at"`
	SurfaceCoverage     string                               `json:"surface_coverage"`
	QueueContract       string                               `json:"queue_contract"`
	TransferEligible    bool                                 `json:"transfer_eligible"`
	Evidence            *sourceproof.NativeReceivingEvidence `json:"evidence,omitempty"`
}

func (NativeAdmissionObservation) String() string     { return "[private native admission observation]" }
func (o NativeAdmissionObservation) GoString() string { return o.String() }

func (a *Adapter) ReadNativeAdmission(ctx context.Context, q NativeAdmissionQuery) (NativeAdmissionObservation, error) {
	var out NativeAdmissionObservation
	if !q.valid() || a.NativeInbound == nil {
		return out, ErrNativeAdmission
	}
	if _, err := a.nativeCoverage(ctx); err != nil {
		return out, err
	}
	// Finished deliveries no longer count as retained admissions.
	_ = a.ReleaseFinishedNativeAdmissions(ctx)
	// Missing queues stay unknown; only an actual completed read can add a
	// contract witness. No receipt is inferred from an empty inventory.
	_ = a.refreshNativeQueueWitnesses(ctx)
	master, runtimeDigest, runtimeErr := a.nativeRuntimeFingerprint(ctx)
	instance, instanceErr := nativeContainerInstance()
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return out, err
	}
	state, err := a.load()
	if err != nil || state.NativeAdmission == nil {
		return out, ErrNativeAdmission
	}
	box, ok := state.Boxes[q.MailboxID]
	if !ok || !box.Applied || box.Projection.Mailbox.OwnerAnchor != q.OwnerAnchor ||
		box.Projection.Revision != q.Revision || box.Projection.Fingerprint != q.Fingerprint ||
		box.Projection.Epoch != q.Epoch || box.Projection.Resource.DefaultAddress != q.RemainingDefault {
		return out, ErrNativeAdmission
	}
	n := state.NativeAdmission
	original := []nativeBinding{}
	var remaining nativeRecipientPin
	for _, binding := range n.Bindings {
		pin := binding.Pin
		if pin.MailboxID != q.MailboxID || pin.OwnerAnchor != q.OwnerAnchor {
			continue
		}
		if pin.Address == q.Address {
			if q.Withdrawn && binding.ClosedSequence == nil {
				return out, ErrNativeAdmission
			}
			original = append(original, binding)
		}
		if pin.Address == q.RemainingDefault && binding.ClosedSequence == nil {
			remaining = pin
		}
	}
	if len(original) == 0 || !remaining.Managed || remaining.Revision != q.Revision ||
		remaining.Fingerprint != q.Fingerprint || remaining.Epoch != q.Epoch {
		return out, ErrNativeAdmission
	}
	out = NativeAdmissionObservation{Schema: "anas.native-admission-local-observation/v1", Query: q,
		Generation: n.Config.Generation, ConfigurationSHA256: nativeConfigDigest(&n.Config),
		Sequence: n.Sequence, OriginalBindings: original, RemainingDefault: remaining, CheckedAt: time.Now().UTC(),
		SurfaceCoverage: "local-native-only", QueueContract: "unverified", TransferEligible: false}
	if runtimeErr == nil && instanceErr == nil {
		if evidence, err := nativeReceivingEvidence(state, q, original, remaining, master, runtimeDigest, instance, out.CheckedAt); err == nil {
			out.Evidence = evidence
			out.SurfaceCoverage = "complete-current-postfix-generation"
			out.QueueContract = "configured-fixed-recipients"
			out.TransferEligible = true
		}
	}
	return out, nil
}
func (h Handler) serveNativeAdmission(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || r.URL.Path != "/v1/native-admission/read" {
		reply(w, 404, map[string]string{"error": "not-found"})
		return
	}
	var q NativeAdmissionQuery
	if !decode(w, r, &q) || !q.valid() {
		reply(w, 400, map[string]string{"error": "invalid-native-admission-read"})
		return
	}
	value, err := h.Adapter.ReadNativeAdmission(r.Context(), q)
	if err != nil {
		reply(w, 503, map[string]string{"error": "native-admission-unverified"})
		return
	}
	reply(w, 200, value)
}
func (c *Client) ReadNativeAdmission(ctx context.Context, q NativeAdmissionQuery) (NativeAdmissionObservation, error) {
	var out NativeAdmissionObservation
	if !q.valid() {
		return out, ErrNativeAdmission
	}
	body, err := json.Marshal(q)
	if err != nil {
		return out, ErrNativeAdmission
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/v1/native-admission/read", bytes.NewReader(body))
	if err != nil {
		return out, ErrNativeAdmission
	}
	request.Header.Set("Authorization", "Bearer "+c.token)
	request.Header.Set("Content-Type", "application/json")
	response, err := c.http.Do(request)
	if err != nil {
		return out, ErrNativeAdmission
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return out, ErrNativeAdmission
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, (1<<20)+1))
	if err != nil || len(raw) > 1<<20 || !nativeUniqueJSON(raw) {
		return out, ErrNativeAdmission
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&out) != nil {
		return NativeAdmissionObservation{}, ErrNativeAdmission
	}
	var extra any
	now := time.Now().UTC()
	if d.Decode(&extra) != io.EOF || out.Schema != "anas.native-admission-local-observation/v1" ||
		out.Query != q || !uuid.MatchString(out.Generation) || !serviceKey.MatchString(out.ConfigurationSHA256) ||
		out.Sequence < 0 || out.OriginalBindings == nil || len(out.OriginalBindings) == 0 ||
		out.CheckedAt.IsZero() || out.CheckedAt.After(now.Add(time.Second)) || now.Sub(out.CheckedAt) > 20*time.Second ||
		out.SurfaceCoverage == "" || out.QueueContract == "" {
		return NativeAdmissionObservation{}, ErrNativeAdmission
	}
	if out.Evidence == nil {
		if out.SurfaceCoverage != "local-native-only" || out.QueueContract != "unverified" || out.TransferEligible {
			return NativeAdmissionObservation{}, ErrNativeAdmission
		}
	} else {
		e := out.Evidence
		if !out.TransferEligible || out.SurfaceCoverage != "complete-current-postfix-generation" || out.QueueContract != "configured-fixed-recipients" ||
			!e.FreshAt(now) || e.Scope != nativeReceivingScope(q) || e.Generation != out.Generation ||
			e.ConfigurationSHA256 != out.ConfigurationSHA256 || e.Sequence != out.Sequence || !e.CheckedAt.Equal(out.CheckedAt) ||
			!reflect.DeepEqual(e.OriginalBindings, out.OriginalBindings) || e.RemainingDefault != out.RemainingDefault {
			return NativeAdmissionObservation{}, ErrNativeAdmission
		}
	}
	return out, nil
}
