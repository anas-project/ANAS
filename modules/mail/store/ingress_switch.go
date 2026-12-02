package store

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/anas-project/ANAS/internal/application"
)

//go:embed ingress_switch.sql
var ingressSwitchSchema string

var ErrIngressSwitchRequired = errors.New("mail source switch requires an explicit current administrator step")
var ErrIngressSwitchConflict = errors.New("mail source switch precondition changed")
var ErrIngressSwitchUnknown = errors.New("mail source switch original operation outcome unknown")
var ErrIngressSwitchNotFound = errors.New("mail source switch unavailable")

const IngressSwitchMaximumAddresses = 5000
const IngressSwitchMaximumRequests = 1024

// The browser selects addresses, not an owner/claim tuple or a provider rule.
// The Store resolves and freezes each selected tuple under real row locks.
type IngressSwitchRequest struct {
	OperationID      string   `json:"operation_id"`
	FromSource       string   `json:"from_source_id"`
	FromGeneration   string   `json:"from_generation"`
	TargetSource     string   `json:"target_source_id"`
	TargetGeneration string   `json:"target_generation"`
	Addresses        []string `json:"addresses"`
}

type IngressSwitchSource struct {
	ID, Generation, Mode, Provider, Structure string
	Domains                                   []string
}

// This is a private in-process observation of the normally deployed runtime.
// It is never decoded from a browser body and contains no ConfigService write.
type IngressSwitchDeployment struct {
	From, Target IngressSwitchSource                        `json:"-"`
	Publication  IngressPublicationClaim                    `json:"-"`
	Binding      *application.MailVerificationPublicBinding `json:"-"`
	CheckedAt    time.Time                                  `json:"-"`
}

func (IngressSwitchDeployment) String() string {
	return "[private source switch deployment observation]"
}
func (v IngressSwitchDeployment) GoString() string { return v.String() }

type IngressSwitchStepView struct {
	OperationID string                      `json:"operation_id"`
	ID          string                      `json:"step_id"`
	Action      string                      `json:"action"`
	Actor       string                      `json:"actor"`
	State       string                      `json:"state"`
	Reason      string                      `json:"reason"`
	StartedAt   time.Time                   `json:"started_at"`
	FinishedAt  *time.Time                  `json:"finished_at"`
	Readbacks   []IngressSwitchReadbackView `json:"readbacks"`
}
type IngressSwitchChildView struct {
	Address        string                  `json:"address"`
	MailboxID      string                  `json:"mailbox_id"`
	State          string                  `json:"state"`
	Reason         string                  `json:"reason"`
	UpdatedAt      time.Time               `json:"updated_at"`
	CompletedAt    *time.Time              `json:"completed_at"`
	AllowedActions []string                `json:"allowed_actions"`
	Steps          []IngressSwitchStepView `json:"steps"`
}
type IngressSwitchView struct {
	OperationID          string                   `json:"operation_id"`
	Version              int64                    `json:"version"`
	FromSource           string                   `json:"from_source_id"`
	FromGeneration       string                   `json:"from_generation"`
	TargetSource         string                   `json:"target_source_id"`
	TargetGeneration     string                   `json:"target_generation"`
	OriginalActor        string                   `json:"original_actor"`
	State                string                   `json:"state"`
	Reason               string                   `json:"reason"`
	RequiresRevalidation bool                     `json:"requires_revalidation"`
	CreatedAt            time.Time                `json:"created_at"`
	UpdatedAt            time.Time                `json:"updated_at"`
	CheckedAt            time.Time                `json:"checked_at"`
	Children             []IngressSwitchChildView `json:"children"`
}

func canonicalIngressSwitchRequest(v IngressSwitchRequest) (IngressSwitchRequest, string, error) {
	if !VerificationOperationValid(v.OperationID) || !verificationUUID(v.FromSource) || !verificationUUID(v.FromGeneration) || !verificationUUID(v.TargetSource) || !verificationUUID(v.TargetGeneration) || v.FromSource == v.TargetSource || len(v.Addresses) < 1 || len(v.Addresses) > IngressSwitchMaximumAddresses {
		return IngressSwitchRequest{}, "", ErrSetupVerificationInvalid
	}
	v.Addresses = append([]string{}, v.Addresses...)
	sort.Strings(v.Addresses)
	previous := ""
	for _, address := range v.Addresses {
		actual, e := primaryAddress(address)
		if e != nil || actual != address || address == previous {
			return IngressSwitchRequest{}, "", ErrSetupVerificationInvalid
		}
		previous = address
	}
	raw, e := json.Marshal(v)
	if e != nil {
		return IngressSwitchRequest{}, "", e
	}
	return v, ingressHash(string(raw)), nil
}

func ingressSwitchSourceValid(v IngressSwitchSource) bool {
	if !verificationUUID(v.ID) || !verificationUUID(v.Generation) || !ingressDigest.MatchString(v.Structure) || v.Mode != "active" && v.Mode != "draining" || v.Provider != "worker-r2" && v.Provider != "cloud-relay" || len(v.Domains) < 1 || len(v.Domains) > 100 {
		return false
	}
	seen := map[string]bool{}
	for _, domain := range v.Domains {
		actual, e := primaryAddress("anas-switch@" + domain)
		if e != nil || actual != "anas-switch@"+domain || seen[domain] {
			return false
		}
		seen[domain] = true
	}
	return true
}
func ingressSwitchDomain(address string, from, target IngressSwitchSource) bool {
	_, domain, ok := strings.Cut(address, "@")
	if !ok {
		return false
	}
	old, new := false, false
	for _, x := range from.Domains {
		old = old || x == domain
	}
	for _, x := range target.Domains {
		new = new || x == domain
	}
	return old && new
}

// This records structural deployment prerequisites only. It never creates a
// request, revokes a route, moves a message, changes capacity or grants a step.
func (s Store) ConfigureIngressCutoverSources(ctx context.Context, sources []IngressSwitchSource) error {
	if len(sources) > 8 {
		return ErrIngressSwitchConflict
	}
	keys := []ingressGateKey{}
	byID := map[string]IngressSwitchSource{}
	for _, source := range sources {
		if !ingressSwitchSourceValid(source) {
			return ErrIngressSwitchConflict
		}
		if _, ok := byID[source.ID]; ok {
			return ErrIngressSwitchConflict
		}
		byID[source.ID] = source
		keys = append(keys, ingressGateKey{source.ID, source.Generation})
	}
	if len(keys) == 0 {
		return nil
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	gates, e := lockIngressGates(ctx, tx, keys)
	if e != nil {
		return e
	}
	ordered, _ := orderedIngressGateKeys(keys)
	for _, key := range ordered {
		source := byID[key.source]
		domains := append([]string{}, source.Domains...)
		sort.Strings(domains)
		raw, e := json.Marshal(domains)
		if e != nil {
			return e
		}
		result, e := tx.ExecContext(ctx, `INSERT INTO mail.ingress_cutover_source(source_id,generation,mode,domains,structural_fingerprint,provenance,observed_at) VALUES($1,$2,$3,$4::jsonb,$5,'deployed-runtime',$6) ON CONFLICT(source_id) DO UPDATE SET mode=EXCLUDED.mode,domains=EXCLUDED.domains,structural_fingerprint=EXCLUDED.structural_fingerprint,provenance='deployed-runtime',observed_at=EXCLUDED.observed_at WHERE ingress_cutover_source.generation=EXCLUDED.generation`, source.ID, source.Generation, source.Mode, raw, source.Structure, gates[source.ID].now)
		if e != nil {
			return e
		}
		if n, e := result.RowsAffected(); e != nil || n != 1 {
			return ErrIngressSwitchConflict
		}
	}
	return tx.Commit()
}

// A stable error vocabulary prevents private host/provider payloads escaping
// through either current status or persistent failure history.
func safeIngressSwitchReason(reason string) string {
	switch reason {
	case "explicit-switch-pending", "target-local-pending", "target-local-confirmed", "destination-pending", "destination-confirmed", "old-public-close-pending", "old-public-closed", "target-public-pending", "target-public-confirmed", "public-path-pending", "public-path-confirmed", "old-local-close-pending", "switch-complete", "step-prepared", "external-outcome-pending", "step-observed", "source-changed", "claim-changed", "configuration-changed", "publication-unavailable", "authorization-changed", "postgres-restarted", "step-expired", "external-conflict", "external-unavailable", "original-outcome-unknown", "legacy-provenance-unverified", "readback-pending", "original-outcome-observed", "history-only", "readback-expired":
		return reason
	default:
		return "observation-unavailable"
	}
}

func ingressSwitchError(e error) error {
	if errors.Is(e, sql.ErrNoRows) {
		return ErrIngressSwitchNotFound
	}
	return e
}
