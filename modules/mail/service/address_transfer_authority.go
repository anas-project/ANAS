package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"mime"
	"net/http"
	"time"

	"github.com/anas-project/ANAS/internal/directorymail"
	"github.com/anas-project/ANAS/internal/serviceauth"
)

// Only the original server-held operation and session can answer this callback.
// The Portal service token is consumed at Core and is never sent to Mail.
func (t *addressTransferHandler) authority(w http.ResponseWriter, r *http.Request) {
	media, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if r.Method != "POST" || r.URL.RawQuery != "" || r.URL.ForceQuery || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" || r.Header.Get("Origin") != "" || r.Header.Get("Sec-Fetch-Site") != "" || len(r.Header.Values("Content-Type")) != 1 || media != "application/json" || e != nil || len(r.Header.Values("X-ANAS-Mail-Transfer-Ticket")) != 1 {
		loginError(w, 403, "transfer-authority-denied")
		return
	}
	raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	var input directorymail.TransferAuthorityRequest
	if e != nil || directorymail.CanonicalTransferJSON(raw, &input) != nil || !input.Valid(time.Now()) {
		loginError(w, 400, "invalid-transfer")
		return
	}
	sum := sha256.Sum256(raw)
	env := serviceauth.MailTransferEnvelope{Source: "user_portal", Target: "mail", Action: "authority", BodySHA256: hex.EncodeToString(sum[:]), NotAfter: input.ExpiresAt.UTC().Format(time.RFC3339Nano)}
	if _, e = t.host.ConsumeTransferAuthority(r.Context(), env, r.Header.Get("X-ANAS-Mail-Transfer-Ticket")); e != nil {
		loginError(w, 403, "transfer-machine-unconfirmed")
		return
	}
	read, done := context.WithTimeout(r.Context(), 3*time.Second)
	before, e := t.data.AddressTransferAuthority(read, input)
	done()
	if e != nil || before.Issuer != t.login.issuer || !recentMailAuthentication(before.AuthenticatedAt) || !t.configurationCurrent(before.Material) {
		loginError(w, 403, "transfer-authority-denied")
		return
	}
	current, done := context.WithTimeout(r.Context(), 10*time.Second)
	person, e := t.login.directory.Person(current, before.Material.View.Review.Actor)
	var group string
	if e == nil {
		group, e = t.login.administrator(current, person)
	}
	done()
	if e != nil || person.Anchor != before.Material.View.Review.Actor || group != before.Material.Group {
		loginError(w, 403, "transfer-authority-denied")
		return
	}
	authorityCheckedAt := time.Now().UTC()
	current, done = context.WithTimeout(r.Context(), 10*time.Second)
	guid, e := t.directory.TransferActorGUID(current, person.Anchor)
	done()
	if e != nil || guid != input.ActorGUID {
		loginError(w, 403, "transfer-authority-denied")
		return
	}
	read, done = context.WithTimeout(r.Context(), 3*time.Second)
	after, e := t.data.AddressTransferAuthority(read, input)
	done()
	if e != nil || after.Material.View.Version != before.Material.View.Version || after.Material.SessionID != before.Material.SessionID || after.Material.Group != group || after.Material.ReviewSHA != before.Material.ReviewSHA || !t.configurationCurrent(after.Material) {
		loginError(w, 403, "transfer-authority-denied")
		return
	}
	now := time.Now().UTC()
	until := authorityCheckedAt.Add(5 * time.Second)
	if input.ExpiresAt.Before(until) {
		until = input.ExpiresAt
	}
	if !until.After(now) || r.Context().Err() != nil {
		loginError(w, 403, "transfer-authority-denied")
		return
	}
	proof := directorymail.TransferAuthorityResult{Schema: "anas.mail-address-transfer-authority/v1", OperationID: input.OperationID, EffectID: input.EffectID, Step: input.Step, ActorGUID: guid, ReviewSHA256: input.ReviewSHA256, CheckedAt: authorityCheckedAt, ExpiresAt: until}
	// No private session or receipt is exposed with this proof.
	reply(w, 200, proof)
}
