package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"github.com/anas-project/ANAS/internal/directorymail"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
)

// WithNativeReceivingPolicy binds a copied Store to the current protected
// service configuration. A bare Store remains fail-closed for new transfers.
func (s Store) WithNativeReceivingPolicy(policy *sourceproof.NativeReceivingPolicy) Store {
	s.receivingPolicy = nil
	if policy != nil && policy.Validate() == nil {
		clone := policy.Clone()
		s.receivingPolicy = &clone
	}
	return s
}
func (s Store) receivingPolicyMatches(native *sourceproof.NativeReceivingEvidence) bool {
	return s.receivingPolicy != nil && s.receivingPolicy.Matches(native)
}

// These hashes are derived by the protected service constructor. A client
// confirmation only echoes the proposed hash; it cannot set either policy.
func (s Store) WithAddressTransferConfigVersions(current, base string) Store {
	s.transferConfigVersion, s.transferBaseConfigVersion = "", ""
	if ingressDigest.MatchString(current) && ingressDigest.MatchString(base) {
		s.transferConfigVersion, s.transferBaseConfigVersion = current, base
	}
	return s
}
func (s Store) transferConfigurationCompatible(v AddressTransferMaterial) bool {
	return s.transferConfigVersion != "" && (v.View.Review.MailConfigVersion == s.transferConfigVersion ||
		v.ReceivingBaseConfigVersion == s.transferBaseConfigVersion || v.ReceivingBaseConfigVersion == "" && v.View.Review.MailConfigVersion == s.transferBaseConfigVersion)
}
func (s Store) transferConfigurationCurrent(v AddressTransferMaterial) bool {
	return s.transferConfigurationCompatible(v) && v.ReceivingConfigVersion == s.transferConfigVersion
}

var ErrTransferReceivingCoverage = errors.New("address transfer requires current complete receiving-surface and native queue evidence")

// source_versions gains an explicit versioned union. The original CF/forward
// source bytes and (when present) original native receipt remain historical.
// Legacy arrays are not upgraded by a configuration flag or a schema migration.
// Only a fresh authenticated complete observation can publish the new union.
type withdrawalReceivingUnion struct {
	Schema          string                               `json:"schema"`
	ReceivingKind   string                               `json:"receiving_kind,omitempty"`
	OriginalSources json.RawMessage                      `json:"original_sources"`
	OriginalNative  *sourceproof.NativeReceivingEvidence `json:"original_native,omitempty"`
	Sources         []withdrawalSourceVersion            `json:"sources"`
	Native          sourceproof.NativeReceivingEvidence  `json:"native"`
}

func withdrawalVersions(sources []VerifiedWithdrawalSource, address string) []withdrawalSourceVersion {
	versions := make([]withdrawalSourceVersion, 0, len(sources))
	for _, observation := range sources {
		state := observation.State
		version := withdrawalSourceVersion{SourceID: state.SourceID, Generation: state.Generation, Fingerprint: state.Fingerprint, IdentityFingerprint: observation.IdentityFingerprint,
			Revision: state.Revision, Sequence: state.Sequence, ClosedBindings: []IngressRouteBinding{}, RemainingDefaultRule: observation.RemainingDefaultRule}
		for _, binding := range state.Bindings {
			if binding.Address == address {
				version.ClosedBindings = append(version.ClosedBindings, binding)
			}
		}
		versions = append(versions, version)
	}
	sort.Slice(versions, func(i, j int) bool { return versions[i].SourceID < versions[j].SourceID })
	return versions
}
func receivingScopeMatches(record directorymail.TransferRecord, native *sourceproof.NativeReceivingEvidence) bool {
	if native == nil || !native.FreshAt(time.Now().UTC()) {
		return false
	}
	return receivingRecordScopeMatches(record, native.Scope)
}
func receivingRecordScopeMatches(record directorymail.TransferRecord, q sourceproof.NativeReceivingScope) bool {
	return q.Withdrawn && q.OperationID == record.OperationID && q.MailboxID == record.FromMailbox && q.OwnerAnchor == record.FromOwner &&
		q.Address == record.Address && q.ClaimVersion == record.FromClaimVersion && q.RemainingDefault == record.RemainingDefault
}
func receivingProjectionMatches(p Projection, native *sourceproof.NativeReceivingEvidence) bool {
	if native == nil || !p.Applied {
		return false
	}
	q := native.Scope
	if p.Mailbox.ID != q.MailboxID || p.Mailbox.OwnerAnchor != q.OwnerAnchor || p.Revision != q.Revision || p.Fingerprint != q.Fingerprint || p.Epoch != q.Epoch ||
		p.Resource.DefaultAddress != q.RemainingDefault || p.Mailbox.ProtocolLogin != native.RemainingDefault.ProtocolLogin || p.Mailbox.StorageRef != native.RemainingDefault.StorageRef {
		return false
	}
	for _, address := range p.Resource.Addresses {
		if address.Address == q.RemainingDefault && address.State == "active" && address.OperationState == "complete" && address.Version == native.RemainingDefault.ClaimVersion {
			return true
		}
	}
	return false
}
func receivingSourcesValid(versions []withdrawalSourceVersion, record directorymail.TransferRecord) bool {
	if len(versions) < 1 || len(versions) > 8 {
		return false
	}
	for i, version := range versions {
		if !anchorPattern.MatchString(version.SourceID) || !anchorPattern.MatchString(version.Generation) ||
			!ingressDigest.MatchString(version.Fingerprint) || !ingressDigest.MatchString(version.IdentityFingerprint) || version.Revision < 0 || version.Sequence < 0 ||
			!version.RemainingDefaultRule.valid() || i > 0 && versions[i-1].SourceID >= version.SourceID {
			return false
		}
		for _, binding := range version.ClosedBindings {
			if binding.Address != record.Address || binding.OwnerAnchor != record.FromOwner || binding.MailboxID != record.FromMailbox ||
				binding.ClosedSequence == nil || *binding.ClosedSequence > version.Sequence {
				return false
			}
		}
	}
	return true
}
func decodeReceivingUnion(raw []byte, record directorymail.TransferRecord) (withdrawalReceivingUnion, error) {
	var out withdrawalReceivingUnion
	if !verificationDecode(raw, &out, 4<<20) || !receivingScopeMatches(record, &out.Native) {
		return out, ErrTransferReceivingCoverage
	}
	if out.Schema == directReceivingUnionSchema {
		if !directReceivingUnionValid(out, record) {
			return out, ErrTransferReceivingCoverage
		}
		return out, nil
	}
	if out.Schema != "anas.address-withdrawal-receiving-union/v1" || out.ReceivingKind != "" || !receivingSourcesValid(out.Sources, record) {
		return out, ErrTransferReceivingCoverage
	}
	var original []withdrawalSourceVersion
	if !verificationDecode(out.OriginalSources, &original, 2<<20) || !receivingSourcesValid(original, record) {
		return out, ErrTransferReceivingCoverage
	}
	if out.OriginalNative != nil && (out.OriginalNative.Validate() != nil || out.OriginalNative.Scope.OperationID != record.OperationID) {
		return out, ErrTransferReceivingCoverage
	}
	return out, nil
}
func receivingUnionBytes(versions []withdrawalSourceVersion, native *sourceproof.NativeReceivingEvidence, original []byte) ([]byte, error) {
	if native == nil || !native.FreshAt(time.Now().UTC()) {
		return nil, ErrTransferReceivingCoverage
	}
	out := withdrawalReceivingUnion{Schema: "anas.address-withdrawal-receiving-union/v1", Sources: versions, Native: *native}
	if len(original) == 0 {
		out.OriginalSources, _ = json.Marshal(versions)
		copy := *native
		out.OriginalNative = &copy
	} else {
		var prior withdrawalReceivingUnion
		if verificationDecode(original, &prior, 4<<20) && prior.Schema == out.Schema {
			out.OriginalSources, out.OriginalNative = prior.OriginalSources, prior.OriginalNative
		} else {
			var legacy []withdrawalSourceVersion
			if !verificationDecode(original, &legacy, 2<<20) {
				return nil, ErrTransferReceivingCoverage
			}
			out.OriginalSources = append(json.RawMessage(nil), original...)
		}
	}
	raw, err := json.Marshal(out)
	if err != nil || len(raw) > 4<<20 {
		return nil, ErrTransferReceivingCoverage
	}
	return raw, nil
}
func receivingSourcesCurrent(ctx context.Context, tx *sql.Tx, versions []withdrawalSourceVersion) error {
	rows, err := tx.QueryContext(ctx, `SELECT source_id,generation,revision,fingerprint,COALESCE(source_identity_fingerprint,''),reserved_capacity_bytes FROM mail.ingress_route_state ORDER BY source_id FOR SHARE`)
	if err != nil {
		return err
	}
	defer rows.Close()
	index := 0
	for rows.Next() {
		var id, generation, fingerprint, identity string
		var revision, capacity int64
		if err = rows.Scan(&id, &generation, &revision, &fingerprint, &identity, &capacity); err != nil {
			return err
		}
		if index >= len(versions) {
			return ErrTransferReceivingCoverage
		}
		v := versions[index]
		index++
		if v.SourceID != id || v.Generation != generation || v.Revision != revision || v.Fingerprint != fingerprint || v.IdentityFingerprint != identity || capacity < 1 {
			return ErrTransferReceivingCoverage
		}
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if index != len(versions) {
		return ErrTransferReceivingCoverage
	}
	return nil
}

// Refreshing an unconsumed proof is the only legacy-to-union migration. It
// retains the exact proof/target and all old source evidence. Every native and
// CF/forward fact is reobserved before this transaction; durable guards below
// still check complete source membership, default validity and closed bindings.
func (s Store) BindAddressTransferReceivingCoverage(ctx context.Context, a SetupVerificationAuthority, id string, version int64,
	p Projection, sources []VerifiedWithdrawalSource, native *sourceproof.NativeReceivingEvidence) (AddressTransferView, error) {
	var zero AddressTransferView
	if !s.receivingPolicyMatches(native) || native == nil || !native.FreshAt(time.Now().UTC()) || !receivingProjectionMatches(p, native) || !receivingSourceCountMatchesPolicy(s.receivingPolicy, len(sources)) {
		return zero, ErrTransferReceivingCoverage
	}
	read, err := s.ReadAddressTransfer(ctx, a, id)
	if err != nil {
		return zero, err
	}
	if read.Proof == nil || !receivingScopeMatches(*read.Proof, native) {
		return zero, ErrTransferReceivingCoverage
	}
	observations := map[string]VerifiedWithdrawalSource{}
	for _, o := range sources {
		if observations[o.State.SourceID].State.SourceID != "" || !o.PublicRuleAbsent || !o.RemainingDefaultRule.valid() || !ingressDigest.MatchString(o.IdentityFingerprint) {
			return zero, ErrTransferReceivingCoverage
		}
		for _, binding := range o.State.Bindings {
			if binding.Address == read.Proof.Address && binding.ClosedSequence == nil {
				return zero, ErrTransferReceivingCoverage
			}
		}
		observations[o.State.SourceID] = o
	}
	for _, o := range sources {
		if err = s.ObserveSourceRoutes(ctx, o.State); err != nil {
			return zero, err
		}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return zero, err
	}
	defer tx.Rollback()
	if err = ingressReservationLock(ctx, tx); err != nil {
		return zero, err
	}
	current, err := transferRead(ctx, tx, id, false)
	if err != nil {
		return zero, err
	}
	if _, err = transferAuth(ctx, tx, a, current, true); err != nil {
		return zero, err
	}
	current, err = transferRead(ctx, tx, id, true)
	if err != nil {
		return zero, err
	}
	if current.View.Version != version || current.Proof == nil || *current.Proof != *read.Proof {
		return zero, ErrTransferChanged
	}
	var body, original []byte
	var consumed bool
	err = tx.QueryRowContext(ctx, `SELECT record,source_versions,consumed_at IS NOT NULL FROM mail.address_transfer_proof WHERE id=$1 FOR UPDATE`, read.Proof.ProofID).Scan(&body, &original, &consumed)
	if err != nil {
		return zero, err
	}
	proof, err := directorymail.ParseTransferRecord(string(body))
	if err != nil || proof != *read.Proof {
		return zero, ErrTransferChanged
	}
	// The consumed proof itself is immutable. The existing operation may still
	// need a fresh observation before its later create/confirm/complete effects.
	if !s.transferConfigurationCurrent(current) {
		return zero, ErrTransferReceivingCoverage
	}
	for _, effect := range current.View.Effects {
		if effect.State == "started" || effect.State == "unknown" {
			return zero, ErrTransferUnknown
		}
	}
	if err = receivingRefreshOrder(original, native); err != nil {
		return zero, err
	}
	if len(current.ReceivingCoverage) > 0 {
		if err = receivingRefreshOrder(current.ReceivingCoverage, native); err != nil {
			return zero, err
		}
	}
	actual, err := scanProjection(tx.QueryRowContext(ctx, projectionSelect+` WHERE p.mailbox_id=$1 FOR SHARE OF p,m`, p.Mailbox.ID))
	if err != nil {
		return zero, err
	}
	if !receivingProjectionMatches(actual, native) {
		return zero, ErrTransferChanged
	}
	if err = s.verifyWithdrawalReceiving(ctx, tx, proof, native.RemainingDefault.ClaimVersion, observations, native); err != nil {
		return zero, err
	}
	union, err := receivingUnionForPolicy(s.receivingPolicy, withdrawalVersions(sources, proof.Address), native, original, proof)
	if err != nil {
		return zero, err
	}
	if _, err = decodeReceivingUnion(union, proof); err != nil {
		return zero, err
	}
	if !consumed {
		if _, err = tx.ExecContext(ctx, `UPDATE mail.address_transfer_proof SET source_versions=$2 WHERE id=$1 AND consumed_at IS NULL`, proof.ProofID, union); err != nil {
			return zero, err
		}
	}
	if _, err = tx.ExecContext(ctx, `UPDATE mail.address_transfer_operation SET receiving_coverage=$2 WHERE id=$1`, id, union); err != nil {
		return zero, err
	}
	if err = transferStep(ctx, tx, id, current.View.Phase, "receiving-coverage-fresh"); err != nil {
		return zero, err
	}
	current, err = transferRead(ctx, tx, id, false)
	if err != nil {
		return zero, err
	}
	return current.View, tx.Commit()
}

// Binding and effect creation share the operation CAS. An older observation
// may not overwrite a newer state, even while both receipts are still fresh.
func receivingRefreshOrder(original []byte, next *sourceproof.NativeReceivingEvidence) error {
	var prior withdrawalReceivingUnion
	if verificationDecode(original, &prior, 4<<20) && (prior.Schema == "anas.address-withdrawal-receiving-union/v1" || prior.Schema == directReceivingUnionSchema) {
		if prior.Native.Validate() != nil || next == nil || next.CheckedAt.Before(prior.Native.CheckedAt) {
			return ErrTransferReceivingCoverage
		}
		if next.Generation == prior.Native.Generation {
			if next.ConfigurationSHA256 != prior.Native.ConfigurationSHA256 || next.Sequence < prior.Native.Sequence {
				return ErrTransferReceivingCoverage
			}
			if next.CheckedAt.Equal(prior.Native.CheckedAt) && sourceproof.NativeConfigurationDigest(*next) != sourceproof.NativeConfigurationDigest(prior.Native) {
				return ErrTransferReceivingCoverage
			}
		}
	}
	return nil
}

func (s Store) transferCoverageCurrent(ctx context.Context, tx *sql.Tx, v AddressTransferMaterial) error {
	if v.Proof == nil || !s.transferConfigurationCurrent(v) {
		return ErrTransferReceivingCoverage
	}
	coverage, err := decodeReceivingUnion(v.ReceivingCoverage, *v.Proof)
	if err != nil || !receivingPolicyMatchesUnion(s.receivingPolicy, coverage) {
		return ErrTransferReceivingCoverage
	}
	if err = receivingSourcesCurrent(ctx, tx, coverage.Sources); err != nil {
		return err
	}
	if coverage.Schema == directReceivingUnionSchema {
		if err = withdrawalSourcesSettled(ctx, tx, v.Proof.Address); err != nil {
			return err
		}
	}
	p, err := scanProjection(tx.QueryRowContext(ctx, projectionSelect+` WHERE p.mailbox_id=$1 FOR SHARE OF p,m`, v.Proof.FromMailbox))
	if err != nil {
		return err
	}
	if !receivingProjectionMatches(p, &coverage.Native) {
		return ErrTransferReceivingCoverage
	}
	return nil
}
