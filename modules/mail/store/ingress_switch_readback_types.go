package store

import (
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
	"time"
)

// This is a separate finite GET intent. It never extends or replaces the
// original mutation lease and cannot be passed to IngressSwitchContext/Execute.
const IngressSwitchReadbackWindow = 180 * time.Second

type IngressSwitchReadbackClaim struct {
	ID, RequestID, OperationID, StepID, StepOperationID, ChildID string             `json:"-"`
	Version                                                      int64              `json:"-"`
	FromSource, FromGeneration, TargetSource, TargetGeneration   string             `json:"-"`
	SourceID, Generation, Action                                 string             `json:"-"`
	Target                                                       IngressRoute       `json:"-"`
	StartedAt, Deadline                                          time.Time          `json:"-"`
	OriginalOperationID                                          string             `json:"-"`
	Kind                                                         string             `json:"-"`
	SourceRevision                                               int64              `json:"-"`
	SourceFingerprint                                            string             `json:"-"`
	Rule                                                         CloudflareRuleFact `json:"-"`
	DestinationID                                                string             `json:"-"`
	PublicScope                                                  sourceproof.Scope  `json:"-"`
	original                                                     IngressSwitchClaim
	authority                                                    SetupVerificationAuthority
	sessionID                                                    string
	snapshot                                                     []byte
}

func (IngressSwitchReadbackClaim) String() string {
	return "[private original-operation read-only observation]"
}
func (v IngressSwitchReadbackClaim) GoString() string { return v.String() }

// Public history has no provider IDs, private result body or write capability.
// Every record retains the original step identity and this observation actor.
type IngressSwitchReadbackView struct {
	ID            string     `json:"readback_id"`
	Version       int64      `json:"request_version"`
	Actor         string     `json:"actor"`
	State         string     `json:"state"`
	Reason        string     `json:"reason"`
	StartedAt     time.Time  `json:"started_at"`
	FinishedAt    *time.Time `json:"finished_at"`
	AdvancedChild bool       `json:"advanced_child"`
}
