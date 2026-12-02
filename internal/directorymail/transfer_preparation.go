package directorymail

import (
	"bytes"
	"encoding/json"
	"time"
)

const TransferPreparationSchema = "anas.mail-address-transfer-preparation/v1"
const TransferReviewSchema = "anas.mail-address-transfer-review/v1"

// TransferPreparation is emitted only by Portal's durable creation coordinator.
// It is public intent, not proof of an authenticated administrator or a person.
type TransferPreparation struct {
	Schema              string    `json:"schema"`
	ID                  string    `json:"id"`
	Version             uint64    `json:"version"`
	ActorGUID           string    `json:"actor_guid"`
	Address             string    `json:"address"`
	ToOwner             string    `json:"to_owner"`
	ToMailbox           string    `json:"to_mailbox"`
	ToCreationOperation string    `json:"to_creation_operation"`
	ToMailboxVersion    string    `json:"to_mailbox_version"`
	PortalConfigVersion string    `json:"portal_config_version"`
	Username            string    `json:"username"`
	DisplayName         string    `json:"display_name"`
	Stage               string    `json:"stage"`
	CreatedAt           time.Time `json:"created_at"`
}

func TransferDigest(v string) bool {
	return len(v) == 64 && len(bytes.Trim([]byte(v), "0123456789abcdef")) == 0
}
func TransferUUID(v string) bool { return resourceUUID.MatchString(v) }
func TransferAddress(v string) bool {
	_, a, err := AddressClaimDN("DC=check,DC=invalid", v)
	return err == nil && a == v
}
func (p TransferPreparation) Valid() bool {
	if p.Schema != TransferPreparationSchema || p.Version == 0 || !TransferDigest(p.PortalConfigVersion) || !TransferAddress(p.Address) || p.Username == "" || len(p.Username) > 20 || len(p.DisplayName) > 512 || p.CreatedAt.IsZero() {
		return false
	}
	for _, id := range []string{p.ID, p.ActorGUID, p.ToOwner, p.ToMailbox, p.ToCreationOperation, p.ToMailboxVersion} {
		if !TransferUUID(id) {
			return false
		}
	}
	switch p.Stage {
	case "prepared", "creating", "account-created", "complete", "unknown":
		return true
	}
	return false
}

// TransferReview is the immutable full tuple displayed for explicit Mail-side
// confirmation. Neither it nor a browser confirmation authorizes a write: each
// effect separately checks the two actual sessions and the current directory.
type TransferReview struct {
	Schema                  string              `json:"schema"`
	OperationID             string              `json:"operation_id"`
	Actor                   string              `json:"actor"`
	ActorGUID               string              `json:"actor_guid"`
	FromOwner               string              `json:"from_owner"`
	FromPersonGUID          string              `json:"from_person_guid"`
	FromMailbox             string              `json:"from_mailbox"`
	FromKind                string              `json:"from_kind"`
	Address                 string              `json:"address"`
	FromClaimVersion        string              `json:"from_claim_version"`
	FromMailboxVersion      string              `json:"from_mailbox_version"`
	FromManagementVersion   string              `json:"from_management_version"`
	RemainingDefault        string              `json:"remaining_default"`
	ReplacementClaimVersion string              `json:"replacement_claim_version"`
	MailConfigVersion       string              `json:"mail_config_version"`
	Preparation             TransferPreparation `json:"preparation"`
}

func (r TransferReview) Valid() bool {
	if r.Schema != TransferReviewSchema || !r.Preparation.Valid() || r.Preparation.Stage != "prepared" || r.ActorGUID != r.Preparation.ActorGUID || r.Address != r.Preparation.Address || r.FromOwner == r.Preparation.ToOwner || r.FromMailbox == r.Preparation.ToMailbox || r.Address == r.RemainingDefault || !TransferAddress(r.Address) || !TransferAddress(r.RemainingDefault) || !TransferDigest(r.MailConfigVersion) || r.FromKind != "alias" && r.FromKind != "additional" {
		return false
	}
	for _, id := range []string{r.OperationID, r.Actor, r.ActorGUID, r.FromOwner, r.FromPersonGUID, r.FromMailbox, r.FromClaimVersion, r.FromMailboxVersion, r.FromManagementVersion, r.ReplacementClaimVersion} {
		if !TransferUUID(id) {
			return false
		}
	}
	return true
}

// CanonicalTransferJSON is a bounded wire/storage decoder. Requiring the exact
// producer representation rejects duplicate, omitted, aliased and unknown keys.
func CanonicalTransferJSON(raw []byte, into any) error {
	if len(raw) == 0 || len(raw) > 16384 {
		return ErrConflict
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(into) != nil {
		return ErrConflict
	}
	canonical, e := json.Marshal(into)
	if e != nil || !bytes.Equal(raw, canonical) {
		return ErrConflict
	}
	return nil
}

// CreationState is a read of the exact server-held intent in any existing stage.
// It neither reserves, reconstructs a deleted record, nor resumes User Add.
func (d *PrimaryDirectory) CreationState(owner, address string, intent AccountIntent) (PrimaryRegistration, error) {
	if !TransferUUID(owner) || !TransferAddress(address) || !validIntent(intent) {
		return PrimaryRegistration{}, ErrConflict
	}
	r, found, e := d.mailbox(owner, intent)
	if e != nil {
		return PrimaryRegistration{}, e
	}
	if !found {
		return PrimaryRegistration{}, ErrUnknown
	}
	if r.Address != address {
		return PrimaryRegistration{}, ErrConflict
	}
	return r, nil
}

// The intent is read from the exact pending resource prepared by Portal. Mail
// never derives a target DN or profile from a browser-supplied proof.
func (d *PrimaryDirectory) PreparedTransferIntent(p TransferPreparation) (AccountIntent, error) {
	if !p.Valid() {
		return AccountIntent{}, ErrConflict
	}
	dn, e := PrimaryMailboxDN(d.base, p.ToOwner)
	if e != nil {
		return AccountIntent{}, e
	}
	entry, e := d.read(dn)
	if e != nil || entry == nil {
		return AccountIntent{}, ErrUnknown
	}
	var data primaryOperation
	raw := singleton(entry, "anasMailOperationData")
	if len(raw) > 65536 || json.Unmarshal([]byte(raw), &data) != nil || data.Type != "user.create" || !validIntent(data.Account) || data.Account.Username != p.Username {
		return AccountIntent{}, ErrConflict
	}
	reg, e := d.CreationState(p.ToOwner, p.Address, data.Account)
	if e != nil || reg.MailboxID != p.ToMailbox || reg.OperationID != p.ToCreationOperation || reg.Version != p.ToMailboxVersion || reg.Stage != "reserved" || reg.ObjectGUID != "" {
		return AccountIntent{}, ErrConflict
	}
	return data.Account, nil
}
