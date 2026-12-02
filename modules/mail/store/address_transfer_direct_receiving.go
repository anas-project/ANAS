package store

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/anas-project/ANAS/internal/directorymail"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
)

const directReceivingUnionSchema = "anas.address-withdrawal-receiving-union/v2"
const directReceivingKind = "native-direct"

// The mode comes only from the copied protected service policy. It is not a
// request field and cannot be selected by supplying an empty source array.
func receivingSourceCountMatchesPolicy(policy *sourceproof.NativeReceivingPolicy, count int) bool {
	if policy == nil || policy.Validate() != nil {
		return false
	}
	if policy.ReceivingMode == "direct" {
		return count == 0
	}
	return count >= 1 && count <= 8
}
func receivingPolicyMatchesUnion(policy *sourceproof.NativeReceivingPolicy, coverage withdrawalReceivingUnion) bool {
	if policy == nil || !policy.Matches(&coverage.Native) || !receivingSourceCountMatchesPolicy(policy, len(coverage.Sources)) {
		return false
	}
	if policy.ReceivingMode == "direct" {
		return coverage.Schema == directReceivingUnionSchema && coverage.ReceivingKind == directReceivingKind
	}
	return coverage.Schema == "anas.address-withdrawal-receiving-union/v1" && coverage.ReceivingKind == ""
}

// Only this new kind can represent zero cloud sources. Both arrays must be
// explicit [] (never null/omitted), and the first complete native observation
// stays attached to the original operation and exact withdrawal tuple.
func directReceivingUnionValid(out withdrawalReceivingUnion, record directorymail.TransferRecord) bool {
	if out.Schema != directReceivingUnionSchema || out.ReceivingKind != directReceivingKind || out.Sources == nil || len(out.Sources) != 0 ||
		out.Native.Validate() != nil || !receivingRecordScopeMatches(record, out.Native.Scope) || out.OriginalNative == nil ||
		out.OriginalNative.Validate() != nil || !receivingRecordScopeMatches(record, out.OriginalNative.Scope) || out.OriginalNative.CheckedAt.After(out.Native.CheckedAt) {
		return false
	}
	var original []withdrawalSourceVersion
	return verificationDecode(out.OriginalSources, &original, 2<<20) && original != nil && len(original) == 0
}

func receivingUnionForPolicy(policy *sourceproof.NativeReceivingPolicy, versions []withdrawalSourceVersion, native *sourceproof.NativeReceivingEvidence, original []byte, record directorymail.TransferRecord) ([]byte, error) {
	if !receivingSourceCountMatchesPolicy(policy, len(versions)) || !policy.Matches(native) || !receivingScopeMatches(record, native) {
		return nil, ErrTransferReceivingCoverage
	}
	if policy.ReceivingMode != "direct" {
		return receivingUnionBytes(versions, native, original)
	}
	out := withdrawalReceivingUnion{Schema: directReceivingUnionSchema, ReceivingKind: directReceivingKind, Sources: []withdrawalSourceVersion{}, Native: *native}
	if len(original) == 0 {
		out.OriginalSources = json.RawMessage("[]")
		copy := *native
		out.OriginalNative = &copy
	} else {
		var prior withdrawalReceivingUnion
		// A legacy empty array or a v1 cloud union is never promoted by mode.
		// Historical receipt freshness is not renewed: only next is fresh.
		if !verificationDecode(original, &prior, 4<<20) || !directReceivingUnionValid(prior, record) || receivingRefreshOrder(original, native) != nil {
			return nil, ErrTransferReceivingCoverage
		}
		out.OriginalSources, out.OriginalNative = prior.OriginalSources, prior.OriginalNative
	}
	if !directReceivingUnionValid(out, record) {
		return nil, ErrTransferReceivingCoverage
	}
	raw, err := json.Marshal(out)
	if err != nil || len(raw) > 4<<20 {
		return nil, ErrTransferReceivingCoverage
	}
	return raw, nil
}

// Callers already hold ingressReservationLock before any owner or operation
// locks. Exact whole-table membership must be zero, including inactive rows.
// The old global unsettled-cloud check still runs; zero sources is not enough.
func directReceivingSourcesCurrent(ctx context.Context, tx *sql.Tx, address string) error {
	if err := receivingSourcesCurrent(ctx, tx, nil); err != nil {
		return err
	}
	return withdrawalSourcesSettled(ctx, tx, address)
}
func (s Store) verifyWithdrawalReceiving(ctx context.Context, tx *sql.Tx, record directorymail.TransferRecord, defaultVersion string, observations map[string]VerifiedWithdrawalSource, native *sourceproof.NativeReceivingEvidence) error {
	if !receivingSourceCountMatchesPolicy(s.receivingPolicy, len(observations)) || !s.receivingPolicyMatches(native) ||
		!receivingScopeMatches(record, native) || native.RemainingDefault.ClaimVersion != defaultVersion {
		return ErrTransferReceivingCoverage
	}
	if s.receivingPolicy.ReceivingMode == "direct" {
		return directReceivingSourcesCurrent(ctx, tx, record.Address)
	}
	return verifyWithdrawalSources(ctx, tx, record, defaultVersion, observations)
}
