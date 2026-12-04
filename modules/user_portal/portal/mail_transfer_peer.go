package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"time"

	"github.com/anas-project/ANAS/internal/directorymail"
	"github.com/anas-project/ANAS/internal/serviceauth"
)

func (s *Server) consumeTransferMachine(ctx context.Context, action, ticket string, body []byte) error {
	if !s.credentialsEnabled() || len(ticket) != 69 || !strings.HasPrefix(ticket, "mat1-") {
		return errDenied
	}
	sum := sha256.Sum256(body)
	env := serviceauth.MailTransferEnvelope{Source: "mail", Target: "user_portal", Action: action, BodySHA256: hex.EncodeToString(sum[:])}
	if !env.Valid() {
		return errDenied
	}
	token, e := readServiceToken(s.config.ServiceAPITokenFile)
	if e != nil {
		return errDenied
	}
	input := struct {
		serviceauth.MailTransferEnvelope
		Ticket string `json:"ticket"`
	}{env, ticket}
	raw, e := json.Marshal(input)
	if e != nil {
		return errDenied
	}
	endpoint := strings.TrimRight(s.config.ServiceAPIURL, "/") + "/api/v1/service/workspaces/" + url.PathEscape(s.config.ServiceAPIWorkspace) + "/applications/mail/mail-address-transfer-ticket/consume"
	work, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	request, e := http.NewRequestWithContext(work, "POST", endpoint, bytes.NewReader(raw))
	if e != nil {
		return errDenied
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+token)
	client := *s.oidc.client
	client.Jar = nil
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, e := client.Do(request)
	if e != nil {
		return errDenied
	}
	defer response.Body.Close()
	raw, e = io.ReadAll(io.LimitReader(response.Body, 4097))
	if e != nil || len(raw) > 4096 || response.StatusCode != 200 {
		return errDenied
	}
	var binding serviceauth.MailTransferMachineBinding
	if directorymail.CanonicalTransferJSON(bytes.TrimSpace(raw), &binding) != nil || binding.Schema != "anas.mail-address-transfer-machine/v1" || binding.MailTransferEnvelope != env || binding.Workspace != s.config.ServiceAPIWorkspace || binding.SourceClientID == "" || binding.TargetClientID == "" || binding.SourceClientID == binding.TargetClientID || binding.CheckedAt.IsZero() || binding.CheckedAt.After(time.Now().Add(time.Second)) || time.Since(binding.CheckedAt) > 10*time.Second {
		return errDenied
	}
	return nil
}

var errTransferReviewConflict = errors.New("mail transfer review conflict")

// Publishing the tuple neither confirms it nor renews the browser authority. An
// identical replay (including a concurrent one) is a readback of the same bytes.
func (s *Server) bindTransferReview(record transferJournalRecord, review directorymail.TransferReview) (transferJournalRecord, error) {
	if record.Phase != "prepared" || record.Preparation == nil || !reflect.DeepEqual(review.Preparation, *record.Preparation) || record.Review != nil && !reflect.DeepEqual(*record.Review, review) {
		return record, errTransferReviewConflict
	}
	if record.Review != nil {
		return record, nil
	}
	next := cloneTransferRecord(record)
	next.Revision++
	next.UpdatedAt = time.Now().UTC()
	next.Review = &review
	if s.transfers.journal.append(record.Revision, next) == nil {
		return next, nil
	}
	latest, e := s.transfers.journal.read(record.ID)
	if e != nil || latest.Revision == record.Revision {
		return record, errTransferJournal
	}
	if latest.Phase != "prepared" || latest.Review == nil || !reflect.DeepEqual(*latest.Review, review) {
		return record, errTransferReviewConflict
	}
	return latest, nil
}

func (s *Server) mailTransferPeer(w http.ResponseWriter, r *http.Request) {
	action := r.PathValue("action")
	budget := 85 * time.Second
	switch action {
	case "inspect":
		budget = 180 * time.Second
	case "review", "authorize":
	case "recover":
		budget = 180 * time.Second
	case "commit":
		budget = transferPortalCommitBudget
	default:
		failure(w, 404, "not_found")
		return
	}
	r, cancel := transferDeadline(w, r, budget)
	defer cancel()
	if !s.transferEnabled() || r.URL.RawQuery != "" || r.URL.ForceQuery || len(r.Header.Values("Content-Type")) != 1 || len(r.Header.Values("X-ANAS-Mail-Transfer-Ticket")) != 1 || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" || r.Header.Get("Origin") != "" || r.Header.Get("Sec-Fetch-Site") != "" || mediaType(r) != "application/json" {
		failure(w, 403, "access_denied")
		return
	}
	raw, e := io.ReadAll(io.LimitReader(r.Body, 16385))
	if e != nil || len(raw) > 16384 {
		failure(w, 400, "invalid_request")
		return
	}
	var request directorymail.TransferPeerRequest
	if directorymail.CanonicalTransferJSON(raw, &request) != nil || !request.Valid(action, time.Now().UTC()) {
		failure(w, 400, "invalid_request")
		return
	}
	if s.consumeTransferMachine(r.Context(), action, r.Header.Get("X-ANAS-Mail-Transfer-Ticket"), raw) != nil {
		failure(w, 403, "machine_binding_unconfirmed")
		return
	}
	record, e := s.transfers.journal.read(request.PreparationID)
	if e != nil {
		failure(w, 404, "not_found")
		return
	}
	// A refused preparation never gained an authority binding; report the
	// refusal itself rather than missing authority.
	if transferPrepareRefused(record) {
		failure(w, 409, "preparation_refused")
		return
	}
	authority, e := s.transferPeerAuthority(r.Context(), record, request, action == "inspect")
	if e != nil {
		failure(w, 403, "current_creation_authority_required")
		return
	}
	// A long phase budget never renews the original two-session authorization.
	// Expiry closes active LDAP I/O. A new authority cannot replay a started Add.
	work, stop := context.WithDeadline(r.Context(), authority.ExpiresAt)
	defer stop()
	switch action {
	case "inspect":
		if record.Phase == "unknown" || strings.HasSuffix(record.Phase, "-started") {
			record, e = s.recoverPortalTransfer(work, record)
			if e != nil {
				failure(w, 503, "observation_unavailable")
				return
			}
		}
		observation, err := s.directory.(portalTransferDirectory).ObserveTransferAccount(work, record, record.Proof)
		if err != nil || record.Preparation == nil || observation.Registration.Owner != record.TargetOwner || observation.Registration.MailboxID != record.Preparation.ToMailbox || observation.Registration.OperationID != record.Preparation.ToCreationOperation || observation.Registration.Address != record.Preparation.Address || observation.Registration.Version != record.Preparation.ToMailboxVersion {
			failure(w, 409, "prepared_target_unconfirmed")
			return
		}

	case "review":
		if work.Err() != nil {
			failure(w, 503, "coordination_unavailable")
			return
		}
		record, e = s.bindTransferReview(record, *request.Review)
		if errors.Is(e, errTransferReviewConflict) {
			failure(w, 409, "operation_conflict")
			return
		}
		if e != nil {
			failure(w, 503, "coordination_unavailable")
			return
		}
	case "authorize":
		if record.Review == nil {
			failure(w, 409, "review_binding_required")
			return
		}
		if !reflect.DeepEqual(record.Review, request.Review) {
			failure(w, 409, "operation_conflict")
			return
		}
		if !s.transferReviewConfirmed(record, request.AuthorizationID) {
			failure(w, 409, "review_confirmation_required")
			return
		}
	case "recover":
		record, e = s.recoverPortalTransfer(work, record)
		if e != nil {
			failure(w, 503, "observation_unavailable")
			return
		}
	case "commit":
		if !s.writes.TryLock() {
			failure(w, 409, "operation_busy")
			return
		}
		defer s.writes.Unlock()
		record, e = s.commitPortalTransfer(work, record, request)
		if e != nil {
			failure(w, 409, "effect_not_confirmed")
			return
		}
	}
	if work.Err() != nil || !authority.ExpiresAt.After(time.Now()) {
		failure(w, 503, "effect_not_confirmed")
		return
	}
	// This in-memory session/receipt check is in addition to the actual IAM/AD
	// check above and the before-write checks in ApplyTransferCreation.
	s.transfers.mu.Lock()
	current, ok := s.transfers.authority[record.ID]
	s.transfers.mu.Unlock()
	session, alive := s.store.get(current.SessionID)
	if !ok || !alive || session.Anonymous || current.ID != authority.ID || session.Subject != record.Actor || session.DirectoryGUID != record.ActorGUID || !s.recentSession(session) {
		failure(w, 403, "current_creation_authority_required")
		return
	}
	result := transferPublicResult(record)
	result.Authority = &authority
	respond(w, 200, result)
}
