package directorymail

import "time"

// These bodies travel only over the purpose-specific authenticated backchannel.
// Browser handlers construct them from current sessions and durable operations;
// no browser endpoint decodes them or accepts an authority/proof field.
type TransferPeerRequest struct {
	Schema          string          `json:"schema"`
	PreparationID   string          `json:"preparation_id"`
	Actor           string          `json:"actor"`
	ActorGUID       string          `json:"actor_guid"`
	AuthorizationID string          `json:"authorization_id"`
	MailCheckedAt   time.Time       `json:"mail_checked_at"`
	MailExpiresAt   time.Time       `json:"mail_expires_at"`
	Step            string          `json:"step"`
	EffectID        string          `json:"effect_id"`
	Review          *TransferReview `json:"review"`
	Proof           *TransferRecord `json:"proof"`
}

func (r TransferPeerRequest) Valid(action string, now time.Time) bool {
	if r.Schema != "anas.mail-address-transfer-peer/v1" || !TransferUUID(r.PreparationID) || !TransferUUID(r.Actor) || !TransferUUID(r.ActorGUID) || r.MailCheckedAt.IsZero() || r.MailCheckedAt.After(now.Add(time.Second)) || now.Sub(r.MailCheckedAt) > 30*time.Second || !r.MailExpiresAt.After(now) || r.MailExpiresAt.Sub(r.MailCheckedAt) > 90*time.Second {
		return false
	}
	if action == "inspect" {
		return r.AuthorizationID == "" && r.EffectID == "" && r.Step == "" && r.Review == nil && r.Proof == nil
	}
	if !TransferUUID(r.AuthorizationID) {
		return false
	}
	// Review only publishes the immutable tuple; authorize separately verifies the
	// explicit browser confirmation of that same already-published tuple.
	if action == "review" || action == "authorize" {
		return r.EffectID == "" && r.Step == "" && r.Review != nil && r.Review.Valid() && r.Review.Actor == r.Actor && r.Review.ActorGUID == r.ActorGUID && r.Review.Preparation.ID == r.PreparationID && r.Proof == nil
	}
	if action == "recover" {
		return r.EffectID == "" && r.Step == "" && r.Review == nil && r.Proof == nil
	}
	if action != "commit" || r.Review == nil || !r.Review.Valid() || r.Proof == nil || !r.Proof.Valid() || r.Review.Actor != r.Actor || r.Review.ActorGUID != r.ActorGUID || r.Review.Preparation.ID != r.PreparationID {
		return false
	}
	return TransferUUID(r.EffectID) && (r.Step == "create" || r.Step == "confirm" || r.Step == "complete")
}

type TransferPeerAuthority struct {
	ID                  string    `json:"id"`
	ActorGUID           string    `json:"actor_guid"`
	PreparationID       string    `json:"preparation_id"`
	PortalConfigVersion string    `json:"portal_config_version"`
	CheckedAt           time.Time `json:"checked_at"`
	ExpiresAt           time.Time `json:"expires_at"`
}

func (a TransferPeerAuthority) Valid(now time.Time) bool {
	return TransferUUID(a.ID) && TransferUUID(a.ActorGUID) && TransferUUID(a.PreparationID) && TransferDigest(a.PortalConfigVersion) && !a.CheckedAt.IsZero() && !a.CheckedAt.After(now.Add(time.Second)) && now.Sub(a.CheckedAt) <= 30*time.Second && a.ExpiresAt.After(now) && a.ExpiresAt.Sub(a.CheckedAt) <= 90*time.Second
}

type TransferPeerResult struct {
	Schema                string                 `json:"schema"`
	PreparationID         string                 `json:"preparation_id"`
	Phase                 string                 `json:"phase"`
	Revision              uint64                 `json:"revision"`
	Preparation           *TransferPreparation   `json:"preparation"`
	Authority             *TransferPeerAuthority `json:"authority"`
	PersonGUID            string                 `json:"person_guid"`
	RequiresPasswordReset bool                   `json:"requires_password_reset"`
	Reason                string                 `json:"reason"`
	ReviewSHA256          string                 `json:"review_sha256"`
	Review                *TransferReview        `json:"review,omitempty"`
}
