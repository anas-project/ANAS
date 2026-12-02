package directorymail

import (
	"encoding/json"
	"reflect"
	"sort"

	"github.com/go-ldap/ldap/v3"
)

type TransferClaimFact struct {
	Address             string      `json:"address"`
	Owner               string      `json:"owner"`
	PersonGUID          string      `json:"person_guid"`
	Mailbox             MailboxFact `json:"mailbox"`
	ClaimVersion        string      `json:"claim_version"`
	ClaimKind           string      `json:"claim_kind"`
	ClaimState          string      `json:"claim_state"`
	ManagementVersion   string      `json:"management_version"`
	DefaultClaimVersion string      `json:"default_claim_version"`
}

// InspectTransferClaim reads the actual address, owner, default and management
// versions. An ordinary maintenance request has no transfer or proof field.
func (d *ManagementDirectory) InspectTransferClaim(owner, guid, address string) (TransferClaimFact, error) {
	if !TransferAddress(address) || d.check() != nil {
		return TransferClaimFact{}, ErrDenied
	}
	for _, a := range d.policy.Protected {
		if address == a {
			return TransferClaimFact{}, ErrProtected
		}
	}
	person, e := d.person(owner, guid)
	if e != nil {
		return TransferClaimFact{}, e
	}
	primary, state, e := d.primary(owner, guid)
	if e != nil {
		return TransferClaimFact{}, e
	}
	if state.Pending != nil {
		return TransferClaimFact{}, ErrConflict
	}
	view, e := d.inventory(owner, person, primary, state)
	if e != nil {
		return TransferClaimFact{}, e
	}
	dn, _, _ := AddressClaimDN(d.base, address)
	claim, e := d.read(dn)
	if e != nil || claim == nil {
		return TransferClaimFact{}, ErrUnknown
	}
	if singleton(claim, OwnerAnchorAttribute) != owner || singleton(claim, "anasMailOperationState") != "complete" || len(claim.GetAttributeValues("anasMailOwnershipHistory")) != 0 {
		return TransferClaimFact{}, ErrConflict
	}
	kind, phase := singleton(claim, "anasMailAddressKind"), singleton(claim, "anasMailState")
	if kind != "alias" && kind != "additional" || phase != "active" && phase != "retained" || kind == "alias" && !personalAlias(claim) {
		return TransferClaimFact{}, ErrProtected
	}
	var box MailboxFact
	for _, v := range view.Boxes {
		if v.ID == singleton(claim, MailboxIDAttribute) {
			box = v
		}
	}
	if box.ID == "" || box.State != "active" || kind == "additional" && (box.Kind != "additional" || box.DefaultAddress != address) || kind == "alias" && box.DefaultAddress == address {
		return TransferClaimFact{}, ErrConflict
	}
	defaultDN, _, _ := AddressClaimDN(d.base, box.DefaultAddress)
	dc, e := d.read(defaultDN)
	if e != nil || dc == nil {
		return TransferClaimFact{}, ErrUnknown
	}
	if singleton(dc, OwnerAnchorAttribute) != owner || singleton(dc, MailboxIDAttribute) != box.ID || singleton(dc, "anasMailState") != "active" || singleton(dc, "anasMailOperationState") != "complete" || !TransferUUID(singleton(dc, ConfigVersionAttribute)) {
		return TransferClaimFact{}, ErrConflict
	}
	return TransferClaimFact{address, owner, guid, box, singleton(claim, ConfigVersionAttribute), kind, phase, view.Version, singleton(dc, ConfigVersionAttribute)}, nil
}

// TransferredCreationState is the Portal-side exact readback before a creation
// phase. History alone is not authority; the caller must also hold both actual
// current sessions and the server-held operation which supplied this proof.
func (d *PrimaryDirectory) TransferredCreationState(owner, address string, intent AccountIntent, record TransferRecord) (PrimaryRegistration, error) {
	if !record.Valid() || record.ToOwner != owner || record.Address != address {
		return PrimaryRegistration{}, ErrConflict
	}
	r, e := d.CreationState(owner, address, intent)
	if e != nil {
		return r, e
	}
	if r.MailboxID != record.ToMailbox || r.OperationID != record.ToCreationOperation {
		return PrimaryRegistration{}, ErrConflict
	}
	dn, _, _ := AddressClaimDN(d.base, address)
	claim, e := d.read(dn)
	if e != nil || claim == nil {
		return PrimaryRegistration{}, ErrUnknown
	}
	if !claimMatches(claim, r) {
		return PrimaryRegistration{}, ErrConflict
	}
	current, e := CurrentTransferRecord(claim.GetAttributeValues("anasMailOwnershipHistory"), address, owner, r.MailboxID)
	raw, _ := json.Marshal(record)
	if e != nil || current != string(raw) {
		return PrimaryRegistration{}, ErrConflict
	}
	return r, nil
}

// TransferRetainedClaim is a trusted coordinator-only writer. Its record must
// come from Store.RecordAddressWithdrawal after real native/source observations.
// It changes only this retained claim, appending the recognized history in the
// same old-version LDAP Modify. It never releases, deletes, recreates a person,
// moves a mailbox or changes the old box's default.
func (d *ManagementDirectory) TransferRetainedClaim(record TransferRecord, fromGUID, managementVersion string, intent AccountIntent) (string, error) {
	if !record.Valid() || !TransferUUID(fromGUID) || !TransferUUID(managementVersion) || !validIntent(intent) || d.check() != nil {
		return "", ErrDenied
	}
	fact, e := d.InspectTransferClaim(record.FromOwner, fromGUID, record.Address)
	if e != nil {
		return "", e
	}
	if fact.ClaimKind != "alias" || fact.ClaimState != "retained" || fact.ClaimVersion != record.FromClaimVersion || fact.Mailbox.ID != record.FromMailbox || fact.Mailbox.Version != record.FromMailboxVersion || fact.Mailbox.DefaultAddress != record.RemainingDefault || fact.ManagementVersion != managementVersion || record.FromKind == "additional" && fact.Mailbox.Kind != "additional" {
		return "", ErrConflict
	}
	occupied, e := d.namespace(record.Address, fromGUID)
	if e != nil {
		return "", e
	}
	if occupied {
		return "", ErrConflict
	}
	target, e := d.CreationState(record.ToOwner, record.Address, intent)
	if e != nil {
		return "", e
	}
	if target.MailboxID != record.ToMailbox || target.OperationID != record.ToCreationOperation || target.Stage != "reserved" || target.ObjectGUID != "" {
		return "", ErrConflict
	}
	dn, _, _ := AddressClaimDN(d.base, record.Address)
	old, e := d.read(dn)
	if e != nil || old == nil {
		return "", ErrUnknown
	}
	if singleton(old, ConfigVersionAttribute) != record.FromClaimVersion || singleton(old, OwnerAnchorAttribute) != record.FromOwner || singleton(old, MailboxIDAttribute) != record.FromMailbox || singleton(old, "anasMailState") != "retained" || singleton(old, "anasMailAddressKind") != "alias" || !personalAlias(old) {
		return "", ErrConflict
	}
	history := append([]string{}, old.GetAttributeValues("anasMailOwnershipHistory")...)
	// Ordinary personal aliases have no history. Still validate and retain every
	// existing value if a future explicitly reviewed producer makes one eligible.
	if len(history) >= 64 {
		return "", ErrConflict
	}
	for _, v := range history {
		q, e := ParseTransferRecord(v)
		if e != nil || q.Address != record.Address || q.ProofID == record.ProofID {
			return "", ErrConflict
		}
	}
	raw, _ := json.Marshal(record)
	history = append(history, string(raw))
	if _, e = CurrentTransferRecord(history, record.Address, record.ToOwner, record.ToMailbox); e != nil {
		return "", e
	}
	if d.check() != nil {
		return "", ErrDenied
	}
	version, e := newResourceUUID()
	if e != nil {
		return "", ErrUnknown
	}
	request := ldap.NewModifyRequest(dn, nil)
	request.Delete(ConfigVersionAttribute, []string{record.FromClaimVersion})
	request.Add(ConfigVersionAttribute, []string{version})
	changes := map[string][]string{OwnerAnchorAttribute: {record.ToOwner}, MailboxIDAttribute: {record.ToMailbox}, "anasMailAddressKind": {"primary"}, "anasMailState": {"pending"}, "anasMailOperationID": {record.ToCreationOperation}, "anasMailOperationState": {"reserved"}, "anasMailOwnershipHistory": history, "anasMailOperationData": {}}
	for name, values := range changes {
		request.Replace(name, values)
	}
	writeErr := d.conn.Modify(request)
	actual, e := d.read(dn)
	if e != nil || actual == nil {
		return "", ErrUnknown
	}
	if singleton(actual, ConfigVersionAttribute) != version {
		if writeErr != nil {
			return "", ErrConflict
		}
		return "", ErrUnknown
	}
	for name, want := range changes {
		got := append([]string{}, actual.GetAttributeValues(name)...)
		want = append([]string{}, want...)
		sort.Strings(got)
		sort.Strings(want)
		if !reflect.DeepEqual(got, want) {
			return "", ErrUnknown
		}
	}
	if _, e = d.TransferredCreationState(record.ToOwner, record.Address, intent, record); e != nil {
		return "", ErrUnknown
	}
	return version, nil
}

// ReadTransferredClaim is recovery only. A completed exact transfer can be
// recognized after a lost Modify response; this method cannot replay Modify.
func (d *ManagementDirectory) ReadTransferredClaim(record TransferRecord, intent AccountIntent) (string, error) {
	if !record.Valid() || d.check() != nil {
		return "", ErrDenied
	}
	if _, e := d.TransferredCreationState(record.ToOwner, record.Address, intent, record); e != nil {
		return "", e
	}
	dn, _, _ := AddressClaimDN(d.base, record.Address)
	c, e := d.read(dn)
	if e != nil || c == nil {
		return "", ErrUnknown
	}
	v := singleton(c, ConfigVersionAttribute)
	if !TransferUUID(v) {
		return "", ErrConflict
	}
	return v, nil
}

// ObserveTransferManagementResult recognizes only this coordinator's exact
// original management request. A coincidental final address/default state or a
// different administrator's later operation cannot complete a lost effect.
func (d *ManagementDirectory) ObserveTransferManagementResult(owner, guid, address, actor string, request MailRequest) (TransferClaimFact, error) {
	if !request.Valid() || request.Action != "alias.remove" && request.Action != "additional.default" || d.check() != nil {
		return TransferClaimFact{}, ErrDenied
	}
	_, state, e := d.primary(owner, guid)
	if e != nil || state.Pending != nil || state.Last == nil || state.LastResult != "saved" {
		return TransferClaimFact{}, ErrUnknown
	}
	last := state.Last
	if last.Request != request || last.Actor != actor || last.PersonGUID != guid || last.BoxID != request.MailboxID || !reflect.DeepEqual(last.Policy, d.policy) {
		return TransferClaimFact{}, ErrConflict
	}
	return d.InspectTransferClaim(owner, guid, address)
}
