package directorymail

import (
	"encoding/json"
	"maps"
	"reflect"
	"strings"

	"github.com/go-ldap/ldap/v3"
)

func validReplaced(i mailIntent) bool {
	if i.Request.Action != "additional.default" {
		return i.Replaced == ""
	}
	local, domain, ok := strings.Cut(i.Replaced, "@")
	canonical, err := Address(local, domain)
	return ok && err == nil && canonical == i.Replaced && i.Replaced != i.Request.Address
}

// applyDefault makes an active personal alias the default of the same
// independent box and keeps the old default as an active alias of that box.
// The box always has exactly one active default: only the box attribute
// selects it, and both addresses stay in proxyAddresses throughout. The
// pending intent on the primary box makes every step replayable after an
// interruption or lost reply. It never releases an address or touches the
// primary box's default (the system main address stays read-only).
func (d *ManagementDirectory) applyDefault(owner, guid, actor string, request MailRequest) (ManagementResult, error) {
	person, err := d.person(owner, guid)
	if err != nil {
		return ManagementResult{}, err
	}
	primary, state, err := d.primary(owner, guid)
	if err != nil {
		return ManagementResult{}, err
	}
	boxDN, err := AdditionalMailboxDN(d.base, request.MailboxID)
	if err != nil {
		return ManagementResult{}, ErrDenied
	}
	newDN, _, _ := AddressClaimDN(d.base, request.Address)
	i := mailIntent{Request: request, Actor: actor, PersonGUID: guid, BoxID: request.MailboxID, Policy: d.policy}
	switch {
	case state.Pending != nil:
		i.Replaced = state.Pending.Replaced
		if !reflect.DeepEqual(i, *state.Pending) {
			return ManagementResult{}, ErrConflict
		}
	case state.Last != nil && state.Last.Request == request:
		i.Replaced = state.Last.Replaced
		if !reflect.DeepEqual(i, *state.Last) || state.LastResult != "saved" {
			return ManagementResult{}, ErrConflict
		}
		return d.confirmDefault(owner, primary, i)
	default:
		if singleton(primary, ConfigVersionAttribute) != request.Version {
			return ManagementResult{}, ErrConflict
		}
		if _, err = d.inventory(owner, person, primary, state); err != nil {
			return ManagementResult{}, err
		}
		boxEntry, err := d.read(boxDN)
		if err != nil {
			return ManagementResult{}, err
		}
		if boxEntry == nil {
			return ManagementResult{}, ErrConflict
		}
		box, err := d.box(boxEntry, owner)
		if err != nil || box.Kind != "additional" || box.ID != request.MailboxID || box.State != "active" && box.State != "disabled" {
			return ManagementResult{}, ErrConflict
		}
		if box.DefaultAddress == request.Address {
			return ManagementResult{}, ErrConflict
		}
		claim, err := d.read(newDN)
		if err != nil {
			return ManagementResult{}, err
		}
		if claim == nil || !d.claimOf(claim, owner, box.ID, request.Address, "alias") || singleton(claim, "anasMailState") != "active" || !personalAlias(claim) || len(claim.GetAttributeValues("anasMailOwnershipHistory")) != 0 {
			return ManagementResult{}, ErrConflict
		}
		oldDN, _, _ := AddressClaimDN(d.base, box.DefaultAddress)
		old, err := d.read(oldDN)
		if err != nil {
			return ManagementResult{}, err
		}
		if old == nil || !d.claimOf(old, owner, box.ID, box.DefaultAddress, "additional") || singleton(old, "anasMailState") != "active" {
			return ManagementResult{}, ErrConflict
		}
		if len(smtpValues(person, request.Address)) == 0 || len(smtpValues(person, box.DefaultAddress)) == 0 {
			return ManagementResult{}, ErrConflict
		}
		if _, err = d.namespace(request.Address, guid); err != nil {
			return ManagementResult{}, err
		}
		i.Replaced = box.DefaultAddress
		state.Pending = &i
		if primary, err = d.saveState(primary, state); err != nil {
			return ManagementResult{}, err
		}
	}
	raw, _ := json.Marshal(i)
	operation := map[string][]string{"anasMailOperationID": {request.ID}, "anasMailOperationData": {string(raw)}}
	with := func(kind string) map[string][]string {
		changes := map[string][]string{"anasMailAddressKind": {kind}}
		maps.Copy(changes, operation)
		return changes
	}
	// Step 1: the new default's claim becomes the box's additional address.
	claim, err := d.read(newDN)
	if err != nil {
		return ManagementResult{}, err
	}
	if claim == nil || singleton(claim, "anasMailState") != "active" || singleton(claim, "anasMailOperationState") != "complete" {
		return ManagementResult{}, ErrConflict
	}
	if !d.claimOf(claim, owner, i.BoxID, request.Address, "additional") || singleton(claim, "anasMailOperationID") != request.ID {
		if !d.claimOf(claim, owner, i.BoxID, request.Address, "alias") || !personalAlias(claim) {
			return ManagementResult{}, ErrConflict
		}
		if _, err = d.compare(claim, with("additional")); err != nil {
			return ManagementResult{}, err
		}
	}
	// Step 2: the box attribute switches the delivery default.
	boxEntry, err := d.read(boxDN)
	if err != nil || boxEntry == nil {
		return ManagementResult{}, ErrUnknown
	}
	box, err := d.box(boxEntry, owner)
	if err != nil || box.Kind != "additional" || box.State != "active" && box.State != "disabled" {
		return ManagementResult{}, ErrConflict
	}
	if box.DefaultAddress != request.Address {
		if box.DefaultAddress != i.Replaced {
			return ManagementResult{}, ErrConflict
		}
		if _, err = d.compare(boxEntry, map[string][]string{"anasMailDefaultAddress": {request.Address}}); err != nil {
			return ManagementResult{}, err
		}
	}
	// Step 3: the old default stays reachable as an alias of the same box.
	oldDN, _, _ := AddressClaimDN(d.base, i.Replaced)
	old, err := d.read(oldDN)
	if err != nil {
		return ManagementResult{}, err
	}
	if old == nil || singleton(old, "anasMailState") != "active" || singleton(old, "anasMailOperationState") != "complete" {
		return ManagementResult{}, ErrConflict
	}
	if !d.claimOf(old, owner, i.BoxID, i.Replaced, "alias") || singleton(old, "anasMailOperationID") != request.ID {
		if !d.claimOf(old, owner, i.BoxID, i.Replaced, "additional") {
			return ManagementResult{}, ErrConflict
		}
		if _, err = d.compare(old, with("alias")); err != nil {
			return ManagementResult{}, err
		}
	}
	primary, state, err = d.primary(owner, guid)
	if err != nil {
		return ManagementResult{}, err
	}
	if state.Pending == nil {
		if state.Last != nil && reflect.DeepEqual(*state.Last, i) && state.LastResult == "saved" {
			return d.confirmDefault(owner, primary, i)
		}
		return ManagementResult{}, ErrConflict
	}
	if !reflect.DeepEqual(*state.Pending, i) {
		return ManagementResult{}, ErrConflict
	}
	state.Pending, state.Last, state.LastResult = nil, &i, "saved"
	if primary, err = d.saveState(primary, state); err != nil {
		return ManagementResult{}, err
	}
	return d.confirmDefault(owner, primary, i)
}

func (d *ManagementDirectory) claimOf(e *ldap.Entry, owner, box, address, kind string) bool {
	return hasClass(e, AddressClaimClass) && singleton(e, OwnerAnchorAttribute) == owner && singleton(e, MailboxIDAttribute) == box && singleton(e, "anasMailAddress") == address && singleton(e, "anasMailAddressKind") == kind
}

func (d *ManagementDirectory) confirmDefault(owner string, primary *ldap.Entry, i mailIntent) (ManagementResult, error) {
	if d.check() != nil {
		return ManagementResult{}, ErrDenied
	}
	person, err := d.person(owner, i.PersonGUID)
	if err != nil {
		return ManagementResult{}, err
	}
	for address, kind := range map[string]string{i.Request.Address: "additional", i.Replaced: "alias"} {
		dn, _, _ := AddressClaimDN(d.base, address)
		claim, err := d.read(dn)
		if err != nil || claim == nil {
			return ManagementResult{}, ErrUnknown
		}
		var actual mailIntent
		if !d.claimOf(claim, owner, i.BoxID, address, kind) || singleton(claim, "anasMailState") != "active" || singleton(claim, "anasMailOperationState") != "complete" || singleton(claim, "anasMailOperationID") != i.Request.ID || strictJSON(singleton(claim, "anasMailOperationData"), &actual) != nil || !reflect.DeepEqual(actual, i) || len(smtpValues(person, address)) == 0 {
			return ManagementResult{}, ErrConflict
		}
	}
	boxDN, _ := AdditionalMailboxDN(d.base, i.BoxID)
	entry, err := d.read(boxDN)
	if err != nil || entry == nil {
		return ManagementResult{}, ErrUnknown
	}
	box, err := d.box(entry, owner)
	if err != nil || box.Kind != "additional" || box.DefaultAddress != i.Request.Address || box.State != "active" && box.State != "disabled" {
		return ManagementResult{}, ErrConflict
	}
	return ManagementResult{MailboxID: i.BoxID, Version: singleton(primary, ConfigVersionAttribute)}, nil
}
