package directorymail

import "time"

// A purpose-specific callback request. All references come from the two server
// coordinators; none is accepted as a browser assertion of personnel authority.
type TransferAuthorityRequest struct {
	Schema                string    `json:"schema"`
	OperationID           string    `json:"operation_id"`
	EffectID              string    `json:"effect_id"`
	Step                  string    `json:"step"`
	ActorGUID             string    `json:"actor_guid"`
	PreparationID         string    `json:"preparation_id"`
	PortalAuthorizationID string    `json:"portal_authorization_id"`
	ReviewSHA256          string    `json:"review_sha256"`
	ExpiresAt             time.Time `json:"expires_at"`
}

func (v TransferAuthorityRequest) Valid(now time.Time) bool {
	if v.Schema != "anas.mail-address-transfer-authority-request/v1" || !TransferDigest(v.ReviewSHA256) || v.ExpiresAt.IsZero() || !v.ExpiresAt.After(now) {
		return false
	}
	for _, id := range []string{v.OperationID, v.EffectID, v.ActorGUID, v.PreparationID, v.PortalAuthorizationID} {
		if !TransferUUID(id) {
			return false
		}
	}
	return v.Step == "create" || v.Step == "confirm" || v.Step == "complete"
}

type TransferAuthorityResult struct {
	Schema       string    `json:"schema"`
	OperationID  string    `json:"operation_id"`
	EffectID     string    `json:"effect_id"`
	Step         string    `json:"step"`
	ActorGUID    string    `json:"actor_guid"`
	ReviewSHA256 string    `json:"review_sha256"`
	CheckedAt    time.Time `json:"checked_at"`
	ExpiresAt    time.Time `json:"expires_at"`
}

func (v TransferAuthorityResult) Matches(r TransferAuthorityRequest, now time.Time) bool {
	return v.Schema == "anas.mail-address-transfer-authority/v1" && v.OperationID == r.OperationID && v.EffectID == r.EffectID && v.Step == r.Step && v.ActorGUID == r.ActorGUID && v.ReviewSHA256 == r.ReviewSHA256 && !v.CheckedAt.IsZero() && !v.CheckedAt.After(now.Add(time.Second)) && now.Sub(v.CheckedAt) <= 5*time.Second && v.ExpiresAt.After(now) && !v.ExpiresAt.After(r.ExpiresAt) && v.ExpiresAt.Sub(v.CheckedAt) <= 5*time.Second
}
