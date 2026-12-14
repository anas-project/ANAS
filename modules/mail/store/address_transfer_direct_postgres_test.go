// TEST_CASES: MAILMOD-T-015 MAILMOD-T-116
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/directorymail"
	"github.com/anas-project/ANAS/modules/mail/identity"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
)

// These are controlled Directory, administrator, Portal and Native observations.
// Real facts in this selector are schema43 PostgreSQL writes, fences, CAS,
// persistence and first address consumption. No public SMTP, DMS, LDAP, Full
// service grant, message-content migration or external receipt is established.
// The original private-config/fresh-model guard and overall90s context apply.
func TestPostgreSQLDirectAddressTransferZeroSources(t *testing.T) {
	if os.Getenv("MAIL_DIRECT_TRANSFER_TEST") != "1" {
		t.Skip("requires explicit isolated Direct transfer PG contract; not public acceptance")
	}
	db, ctx := testDatabase(t)
	var name string
	var absent bool
	if err := db.QueryRowContext(ctx, `SELECT current_database(),to_regnamespace('mail') IS NULL`).Scan(&name, &absent); err != nil || name != "anas_mail_model_1025" || !absent || len(migrations) < 43 {
		t.Fatal("requires fresh isolated model database and exact schema43", err)
	}
	s := Store{DB: db}
	if err := s.Migrate(ctx); err != nil {
		t.Fatal("actual schema43 migration", err)
	}
	var maximum, count int
	if err := db.QueryRowContext(ctx, `SELECT max(version),count(*) FROM mail.schema_migration`).Scan(&maximum, &count); err != nil || maximum != len(migrations) || count != len(migrations) {
		t.Fatal("exact actual schema43", err)
	}
	id := func() string {
		v, e := mailboxID()
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	policy := sourceproof.NativeReceivingPolicy{ReceivingMode: "direct", Generation: id(), ConfigurationSHA256: strings.Repeat("a", 64), Domains: []string{"example.test"}, Services: []string{"smtp/inet"}}
	current, base := strings.Repeat("c", 64), strings.Repeat("d", 64)
	s = s.WithNativeReceivingPolicy(&policy).WithAddressTransferConfigVersions(current, base)
	actor, group := id(), id()
	_, cookie, err := s.AdmitSession(ctx, VerifiedLogin{OwnerAnchor: actor, Issuer: "https://controlled-direct.example.test", SID: "controlled-direct-transfer", AuthenticatedAt: time.Now().Add(-time.Minute), Expires: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal("controlled administrator session through Store", err)
	}
	if err = s.PinAdmissionGroup(ctx, "administrator", group); err != nil {
		t.Fatal(err)
	}
	authority := SetupVerificationAuthority{Session: cookie, Owner: actor, Group: group}
	first := directTransferPG43Prepare(t, ctx, s, authority, policy, current)
	original := directTransferPG43ReadUnion(t, ctx, db, first.proof)
	if original.Schema != directReceivingUnionSchema || original.ReceivingKind != directReceivingKind || original.Sources == nil || len(original.Sources) != 0 || string(original.OriginalSources) != "[]" || !reflect.DeepEqual(original.OriginalNative, first.native) {
		t.Fatal("first real proof lost explicit zero-source/original Native history")
	}
	var sourceCount int
	if err = db.QueryRowContext(ctx, `SELECT count(*) FROM mail.ingress_route_state`).Scan(&sourceCount); err != nil || sourceCount != 0 {
		t.Fatal("Direct fixture acquired a cloud source", err)
	}

	// A separate pool and Store reconstruct from durable records and the same
	// copied policy; this is a connection/Store reopen, not a PostgreSQL restart.
	raw, err := os.ReadFile(os.Getenv("MAIL_STORE_TEST_CONFIG"))
	if err != nil {
		t.Fatal("private reconnect configuration unavailable")
	}
	var cfg struct {
		DSN string `json:"dsn"`
	}
	if json.Unmarshal(raw, &cfg) != nil || cfg.DSN == "" {
		t.Fatal("private reconnect configuration invalid")
	}
	reopened, err := sql.Open("pgx", cfg.DSN)
	if err != nil {
		t.Fatal("private reconnect failed")
	}
	t.Cleanup(func() { reopened.Close() })
	s = Store{DB: reopened}.WithNativeReceivingPolicy(&policy).WithAddressTransferConfigVersions(current, base)
	if got := directTransferPG43ReadUnion(t, ctx, reopened, first.proof); !reflect.DeepEqual(got, original) {
		t.Fatal("new connection changed persisted union")
	}
	material, err := s.ReadAddressTransfer(ctx, authority, first.review.OperationID)
	if err != nil || material.View.Review != first.review || material.Proof == nil || *material.Proof != first.proof {
		t.Fatal("reopened B operation/proof changed", err)
	}
	refreshed := *first.native
	refreshed.Sequence++
	refreshed.RetainedUnknownAdmissions = refreshed.Sequence
	refreshed.CheckedAt = time.Now().UTC()
	view, err := s.BindAddressTransferReceivingCoverage(ctx, authority, first.review.OperationID, material.View.Version, first.projection, []VerifiedWithdrawalSource{}, &refreshed)
	if err != nil {
		t.Fatal("Direct persisted coverage refresh", err)
	}
	refreshedUnion := directTransferPG43ReadUnion(t, ctx, reopened, first.proof)
	if !reflect.DeepEqual(refreshedUnion.OriginalNative, original.OriginalNative) || string(refreshedUnion.OriginalSources) != "[]" {
		t.Fatal("refresh rewrote original observation")
	}
	if _, err = s.BindAddressTransferReceivingCoverage(ctx, authority, first.review.OperationID, view.Version, first.projection, []VerifiedWithdrawalSource{}, first.native); !errors.Is(err, ErrTransferReceivingCoverage) {
		t.Fatal("persisted Native order regressed", err)
	}
	if got := directTransferPG43ReadUnion(t, ctx, reopened, first.proof); !reflect.DeepEqual(got, refreshedUnion) {
		t.Fatal("failed refresh partially changed durable proof")
	}
	drift := s.WithAddressTransferConfigVersions(strings.Repeat("e", 64), base)
	if _, err = drift.BeginAddressTransferEffect(ctx, authority, first.review.OperationID, view.Version, "transfer-claim"); !errors.Is(err, ErrTransferReceivingCoverage) {
		t.Fatal("changed current configuration reused B consent", err)
	}
	legacy := policy.Clone()
	legacy.ReceivingMode = ""
	for _, unqualified := range []Store{Store{DB: reopened}, s.WithNativeReceivingPolicy(&legacy)} {
		if _, err = unqualified.StageMailbox(ctx, first.target, ""); !errors.Is(err, ErrTransferReceivingCoverage) {
			t.Fatal("first Direct consumption lacked protected Direct policy", err)
		}
	}
	var begun AddressTransferEffect
	if err = directTransferPG43Fenced(ctx, reopened, func(run context.Context) error {
		var e error
		begun, e = s.BeginAddressTransferEffect(run, authority, first.review.OperationID, view.Version, "transfer-claim")
		return e
	}); err != nil {
		t.Fatal("Direct B effect did not serialize through source reservation fence", err)
	}
	var target Projection
	if err = directTransferPG43Fenced(ctx, reopened, func(run context.Context) error {
		var e error
		target, e = s.StageMailbox(run, first.target, "")
		return e
	}); err != nil {
		t.Fatal("first projection did not serialize through source reservation fence", err)
	}
	if target, err = s.ConfirmMailbox(ctx, target.Mailbox.ID, target.Revision, target.Fingerprint); err != nil {
		t.Fatal("actual new projection confirmation", err)
	}
	if target.Mailbox.OwnerAnchor != first.proof.ToOwner || target.Mailbox.ProtocolLogin == first.projection.Mailbox.ProtocolLogin || target.Mailbox.StorageRef == first.projection.Mailbox.StorageRef {
		t.Fatal("target reused old mailbox identity")
	}
	claimed, err := s.RecordAddressTransferEffect(ctx, authority, begun, nil, &first.proof, nil)
	if err != nil || claimed.Phase != "claim-transferred" {
		t.Fatal("actual B claim effect result", err)
	}
	var addressOwner, defaultOwner string
	if err = reopened.QueryRowContext(ctx, `SELECT mailbox_id::text FROM mail.address WHERE address=$1`, first.proof.Address).Scan(&addressOwner); err != nil || addressOwner != first.proof.ToMailbox {
		t.Fatal("address was not atomically moved to the one target", err)
	}
	if err = reopened.QueryRowContext(ctx, `SELECT mailbox_id::text FROM mail.address WHERE address=$1 AND is_default AND state='active'`, first.proof.RemainingDefault).Scan(&defaultOwner); err != nil || defaultOwner != first.proof.FromMailbox {
		t.Fatal("old different default address lost", err)
	}
	old, err := s.MailboxProjection(ctx, first.proof.FromMailbox)
	if err != nil || old.Mailbox.ProtocolLogin != first.projection.Mailbox.ProtocolLogin || old.Mailbox.StorageRef != first.projection.Mailbox.StorageRef || old.Mailbox.RoundcubeKey != first.projection.Mailbox.RoundcubeKey {
		t.Fatal("old mailbox stable keys changed", err)
	}
	saved := directTransferPG43ReadUnion(t, ctx, reopened, first.proof)
	// Exact consumed-target recovery keeps the original policy-independent rule;
	// it cannot authorize a different target or change immutable proof history.
	recovery := first.target
	recovery.Version = id()
	recovery.OperationID = id()
	again, err := (Store{DB: reopened}).StageMailbox(ctx, recovery, target.Revision)
	if err != nil || again.Mailbox.ID != target.Mailbox.ID || again.Mailbox.ProtocolLogin != target.Mailbox.ProtocolLogin || again.Mailbox.StorageRef != target.Mailbox.StorageRef {
		t.Fatal("exact consumed recovery changed target", err)
	}
	if got := directTransferPG43ReadUnion(t, ctx, reopened, first.proof); !reflect.DeepEqual(got, saved) {
		t.Fatal("consumed recovery rewrote original union")
	}

	// Prepare one other unconsumed Direct transfer while membership is still
	// truly zero. A real reservation API call then introduces an actual row.
	// No SQL-created authority, forged source id as zero-source evidence, or
	// deletion of a cloud row is used to make the positive path pass.
	second := directTransferPG43Prepare(t, ctx, s, authority, policy, current)
	secondMaterial, err := s.ReadAddressTransfer(ctx, authority, second.review.OperationID)
	if err != nil {
		t.Fatal(err)
	}
	secondView, err := s.BindAddressTransferReceivingCoverage(ctx, authority, second.review.OperationID, secondMaterial.View.Version, second.projection, []VerifiedWithdrawalSource{}, second.native)
	if err != nil {
		t.Fatal("second pre-reservation Direct coverage", err)
	}
	secondSaved := directTransferPG43ReadUnion(t, ctx, reopened, second.proof)
	reserved := IngressReservation{SourceID: id(), Generation: id(), IdentityFingerprint: strings.Repeat("b", 64), CapacityBytes: 1 << 20}
	if err = s.ReserveIngressSources(ctx, 1<<20, []IngressReservation{reserved}); err != nil {
		t.Fatal("actual changed source membership", err)
	}
	if err = reopened.QueryRowContext(ctx, `SELECT count(*) FROM mail.ingress_route_state`).Scan(&sourceCount); err != nil || sourceCount != 1 {
		t.Fatal("reservation did not persist real member", err)
	}
	if _, err = s.RecordAddressWithdrawal(ctx, second.request, second.verified); !errors.Is(err, ErrTransferReceivingCoverage) {
		t.Fatal("writer accepted zero observations after a source appeared", err)
	}
	if _, err = s.BindAddressTransferReceivingCoverage(ctx, authority, second.review.OperationID, secondView.Version, second.projection, []VerifiedWithdrawalSource{}, second.native); !errors.Is(err, ErrTransferReceivingCoverage) {
		t.Fatal("refresh omitted a persisted source", err)
	}
	if _, err = s.BeginAddressTransferEffect(ctx, authority, second.review.OperationID, secondView.Version, "transfer-claim"); !errors.Is(err, ErrTransferReceivingCoverage) {
		t.Fatal("new B claim omitted a persisted source", err)
	}
	if _, err = s.StageMailbox(ctx, second.target, ""); !errors.Is(err, ErrTransferReceivingCoverage) {
		t.Fatal("new first consumption omitted a persisted source", err)
	}
	settled := first.projection.Resource
	settled.Addresses = settled.Addresses[:0:0]
	for _, address := range first.projection.Resource.Addresses {
		if address.Address != first.proof.Address {
			settled.Addresses = append(settled.Addresses, address)
		}
	}
	if old, err = s.StageMailbox(ctx, settled, old.Revision); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ConfirmMailbox(ctx, settled.ID, old.Revision, old.Fingerprint); err != nil {
		t.Fatal(err)
	}
	if _, err = s.BeginAddressTransferEffect(ctx, authority, first.review.OperationID, claimed.Version, "create"); !errors.Is(err, ErrTransferReceivingCoverage) {
		t.Fatal("later B effect omitted a persisted source", err)
	}
	if got := directTransferPG43ReadUnion(t, ctx, reopened, second.proof); !reflect.DeepEqual(got, secondSaved) {
		t.Fatal("rejected source drift rewrote proof")
	}
	var targetExists bool
	if err = reopened.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.person WHERE anchor=$1) OR EXISTS(SELECT 1 FROM mail.mailbox WHERE id=$2)`, second.proof.ToOwner, second.proof.ToMailbox).Scan(&targetExists); err != nil || targetExists {
		t.Fatal("rejected first consume leaked target rows", err)
	}
	final, err := s.ReadAddressTransfer(ctx, authority, first.review.OperationID)
	if err != nil || final.View.Review != first.review || final.Proof == nil || *final.Proof != first.proof {
		t.Fatal("original B review and proof drifted", err)
	}
}

type directTransferPG43Fixture struct {
	review         directorymail.TransferReview
	request, proof directorymail.TransferRecord
	projection     Projection
	native         *sourceproof.NativeReceivingEvidence
	verified       VerifiedAddressWithdrawal
	target         identity.MailboxResource
}

func directTransferPG43Prepare(t *testing.T, ctx context.Context, s Store, a SetupVerificationAuthority, policy sourceproof.NativeReceivingPolicy, current string) directTransferPG43Fixture {
	t.Helper()
	id := func() string {
		v, e := mailboxID()
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	resource := projectionResource(t, "primary")
	alias := "direct-" + resource.ID + "@example.test"
	activeClaim := id()
	resource.Addresses = append(resource.Addresses, identity.AddressResource{Address: alias, Kind: "alias", State: "active", Version: activeClaim, OperationID: activeClaim, OperationState: "complete"})
	p, err := s.StageMailbox(ctx, resource, "")
	if err != nil {
		t.Fatal("actual original projection", err)
	}
	p, err = s.ConfirmMailbox(ctx, resource.ID, p.Revision, p.Fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	prep := directorymail.TransferPreparation{Schema: directorymail.TransferPreparationSchema, ID: id(), Version: 3, ActorGUID: id(), Address: alias, ToOwner: id(), ToMailbox: id(), ToCreationOperation: id(), ToMailboxVersion: id(), PortalConfigVersion: strings.Repeat("f", 64), Username: "controllednew", DisplayName: "Controlled target", Stage: "prepared", CreatedAt: time.Now().UTC()}
	review := directorymail.TransferReview{Schema: directorymail.TransferReviewSchema, OperationID: id(), Actor: a.Owner, ActorGUID: prep.ActorGUID, FromOwner: resource.OwnerAnchor, FromPersonGUID: id(), FromMailbox: resource.ID, FromKind: "alias", Address: alias, FromClaimVersion: activeClaim, FromMailboxVersion: resource.Version, FromManagementVersion: id(), RemainingDefault: resource.DefaultAddress, ReplacementClaimVersion: resource.Addresses[0].Version, MailConfigVersion: current, Preparation: prep}
	fact := directorymail.TransferClaimFact{Address: alias, Owner: resource.OwnerAnchor, PersonGUID: review.FromPersonGUID, Mailbox: directorymail.MailboxFact{ID: resource.ID, Version: resource.Version, Kind: "primary", State: "active", DefaultAddress: resource.DefaultAddress}, ClaimVersion: activeClaim, ClaimKind: "alias", ClaimState: "active", ManagementVersion: review.FromManagementVersion, DefaultClaimVersion: review.ReplacementClaimVersion}
	view, err := s.CreateAddressTransfer(ctx, a, review, fact, directorymail.AccountIntent{Username: prep.Username})
	if err != nil {
		t.Fatal("actual new B operation", err)
	}
	portal := directorymail.TransferPeerAuthority{ID: id(), ActorGUID: review.ActorGUID, PreparationID: prep.ID, PortalConfigVersion: prep.PortalConfigVersion, CheckedAt: time.Now().UTC(), ExpiresAt: time.Now().UTC().Add(time.Minute)}
	view, err = s.ConfirmAddressTransfer(ctx, a, review.OperationID, view.Version, portal, current)
	if err != nil || view.Phase != "confirmed" {
		t.Fatal("actual explicit B confirmation", err)
	}
	request := directorymail.TransferRecord{Schema: directorymail.TransferRecordSchema, OperationID: review.OperationID, Actor: a.Owner, Address: alias, FromKind: "alias", FromOwner: resource.OwnerAnchor, FromMailbox: resource.ID, FromClaimVersion: activeClaim, FromMailboxVersion: resource.Version, RemainingDefault: resource.DefaultAddress, ToOwner: prep.ToOwner, ToMailbox: prep.ToMailbox, ToCreationOperation: prep.ToCreationOperation}
	active := directTransferPG43Native(t, p, request, policy, nil)
	legacy := policy.Clone()
	legacy.ReceivingMode = ""
	if _, err = s.WithNativeReceivingPolicy(&legacy).RecordAddressTransferReplacement(ctx, a, review.OperationID, view.Version, p, []VerifiedWithdrawalSource{}, time.Now().UTC(), active); err == nil {
		t.Fatal("cloud mode accepted zero-source replacement")
	}
	view, err = s.RecordAddressTransferReplacement(ctx, a, review.OperationID, view.Version, p, []VerifiedWithdrawalSource{}, time.Now().UTC(), active)
	if err != nil {
		t.Fatal("protected Direct replacement", err)
	}
	withdrawing, err := s.BeginAddressTransferEffect(ctx, a, review.OperationID, view.Version, "withdraw")
	if err != nil {
		t.Fatal("actual B withdrawal admission", err)
	}
	resource.Version = id()
	resource.Addresses[1].Version = id()
	resource.Addresses[1].State = "retained"
	resource.Addresses[1].OperationID = withdrawing.ID
	p, err = s.StageMailbox(ctx, resource, p.Revision)
	if err != nil {
		t.Fatal("actual retained old claim", err)
	}
	fact.ClaimVersion = resource.Addresses[1].Version
	fact.ClaimState = "retained"
	fact.Mailbox.Version = resource.Version
	fact.ManagementVersion = id()
	view, err = s.RecordAddressTransferEffect(ctx, a, withdrawing, &fact, nil, nil)
	if err != nil || view.Phase != "withdrawn" {
		t.Fatal("actual B withdrawal record", err)
	}
	if _, err = s.BeginAddressTransferEffect(ctx, a, review.OperationID, view.Version, "record-proof"); !errors.Is(err, ErrTransferChanged) {
		t.Fatal("unapplied withdrawal projection carried consent", err)
	}
	p, err = s.ConfirmMailbox(ctx, resource.ID, p.Revision, p.Fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	// A lost DMS readback re-confirmed by the reconciler advances the epoch
	// again without changing the withdrawn projection.
	if err = s.InvalidateMailboxProjection(ctx, resource.ID); err != nil {
		t.Fatal(err)
	}
	if p, err = s.StageMailbox(ctx, resource, p.Revision); err != nil {
		t.Fatal(err)
	}
	if _, err = s.BeginAddressTransferEffect(ctx, a, review.OperationID, view.Version, "record-proof"); !errors.Is(err, ErrTransferChanged) {
		t.Fatal("unconfirmed re-staged projection carried consent", err)
	}
	if p, err = s.ConfirmMailbox(ctx, resource.ID, p.Revision, p.Fingerprint); err != nil {
		t.Fatal(err)
	}
	request.FromClaimVersion = fact.ClaimVersion
	request.FromMailboxVersion = fact.Mailbox.Version
	native := directTransferPG43Native(t, p, request, policy, active)
	verified := VerifiedAddressWithdrawal{MailboxID: resource.ID, Revision: p.Revision, Fingerprint: p.Fingerprint, AuthorizationEpoch: p.Epoch, Sources: []VerifiedWithdrawalSource{}, Native: native}
	if _, err = (Store{DB: s.DB}).RecordAddressWithdrawal(ctx, request, verified); err == nil {
		t.Fatal("bare Store wrote zero-source proof")
	}
	proving, err := s.BeginAddressTransferEffect(ctx, a, review.OperationID, view.Version, "record-proof")
	if err != nil {
		t.Fatal("applied withdrawal did not carry original consent", err)
	}
	if proving.Material.ReviewSHA != withdrawing.Material.ReviewSHA ||
		proving.Material.PortalAuthority != withdrawing.Material.PortalAuthority ||
		proving.Material.SessionID != withdrawing.Material.SessionID ||
		!proving.Material.ConsentUntil.Equal(withdrawing.Material.ConsentUntil) ||
		!proving.Material.PortalUntil.Equal(withdrawing.Material.PortalUntil) ||
		!proving.ExpiresAt.Equal(withdrawing.ExpiresAt) {
		t.Fatal("withdrawal changed the original authority")
	}
	var consent int64
	if err = s.DB.QueryRowContext(ctx, `SELECT consent_epoch FROM mail.address_transfer_operation WHERE id=$1`, review.OperationID).Scan(&consent); err != nil || p.Epoch < consent+2 {
		t.Fatal("original consent epoch was rewritten", err)
	}
	proof, err := s.RecordAddressWithdrawal(ctx, request, verified)
	if err != nil {
		t.Fatal("real zero-source durable proof", err)
	}
	view, err = s.RecordAddressTransferEffect(ctx, a, proving, nil, &proof, nil)
	if err != nil || view.Phase != "proof-recorded" {
		t.Fatal("actual B proof record", err)
	}
	target := projectionResource(t, "primary")
	target.ID = proof.ToMailbox
	target.OwnerAnchor = proof.ToOwner
	target.DefaultAddress = proof.Address
	target.OperationID = proof.ToCreationOperation
	body, err := json.Marshal(proof)
	if err != nil {
		t.Fatal(err)
	}
	target.Addresses = []identity.AddressResource{{Address: proof.Address, Kind: "primary", State: "active", Version: target.Version, OperationID: target.OperationID, OperationState: "complete", TransferRecord: string(body)}}
	return directTransferPG43Fixture{review, request, proof, p, native, verified, target}
}

func TestAddressTransferWithdrawalMatchesExactProjection(t *testing.T) {
	before := projectionResource(t, "primary")
	id := func() string {
		v, err := mailboxID()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	address := "withdraw@example.test"
	before.Addresses = append(before.Addresses, identity.AddressResource{
		Address: address, Kind: "alias", State: "active", Version: id(), OperationID: id(), OperationState: "complete",
	})
	effectID := id()
	fact := directorymail.TransferClaimFact{
		Address: address, Owner: before.OwnerAnchor, PersonGUID: id(),
		Mailbox:      directorymail.MailboxFact{ID: before.ID, Kind: before.Kind, DefaultAddress: before.DefaultAddress, State: before.State, Version: id()},
		ClaimVersion: id(), ClaimKind: "alias", ClaimState: "retained", DefaultClaimVersion: before.Addresses[0].Version,
	}
	v := AddressTransferMaterial{Fact: fact, View: AddressTransferView{Review: directorymail.TransferReview{
		Address: address, FromOwner: fact.Owner, FromPersonGUID: fact.PersonGUID, FromMailbox: before.ID, RemainingDefault: before.DefaultAddress,
	}}}
	observed := transferWithdrawalObservation{Before: before, Result: &fact}
	after := before
	after.Version = fact.Mailbox.Version
	after.Addresses = append([]identity.AddressResource(nil), before.Addresses...)
	after.Addresses[1].OperationID, after.Addresses[1].State, after.Addresses[1].Version = effectID, "retained", fact.ClaimVersion
	projection := func(r identity.MailboxResource, applied bool) Projection {
		fingerprint, _, err := ProjectionFingerprint(r)
		if err != nil {
			t.Fatal(err)
		}
		return Projection{Fingerprint: fingerprint, Applied: applied}
	}
	p := projection(after, true)
	if !transferWithdrawalMatches(v, effectID, observed, p) {
		t.Fatal("exact withdrawal rejected")
	}
	if transferWithdrawalMatches(v, id(), observed, p) ||
		transferWithdrawalMatches(v, effectID, transferWithdrawalObservation{Before: before}, p) ||
		transferWithdrawalMatches(v, effectID, observed, projection(after, false)) {
		t.Fatal("wrong effect, missing readback or unapplied projection was accepted")
	}
	for _, change := range []struct {
		name string
		edit func(*identity.MailboxResource)
	}{
		{"unrelated alias", func(r *identity.MailboxResource) {
			r.Addresses = append(r.Addresses, identity.AddressResource{
				Address: "other@example.test", Kind: "alias", State: "active", Version: id(), OperationID: id(), OperationState: "complete",
			})
		}},
		{"default claim version", func(r *identity.MailboxResource) { r.Addresses[0].Version = id() }},
		{"mailbox version", func(r *identity.MailboxResource) { r.Version = id() }},
		{"missing old claim", func(r *identity.MailboxResource) { r.Addresses = r.Addresses[:1] }},
		{"different claim version", func(r *identity.MailboxResource) { r.Addresses[1].Version = id() }},
	} {
		t.Run(change.name, func(t *testing.T) {
			drift := after
			drift.Addresses = append([]identity.AddressResource(nil), after.Addresses...)
			change.edit(&drift)
			if transferWithdrawalMatches(v, effectID, observed, projection(drift, true)) {
				t.Fatal("changed projection carried consent")
			}
		})
	}
}

func directTransferPG43Native(t *testing.T, p Projection, r directorymail.TransferRecord, policy sourceproof.NativeReceivingPolicy, prior *sourceproof.NativeReceivingEvidence) *sourceproof.NativeReceivingEvidence {
	t.Helper()
	out := receivingTestEvidence(t, p, r)
	out.Generation = policy.Generation
	out.ConfigurationSHA256 = policy.ConfigurationSHA256
	out.RemainingDefault.Generation = policy.Generation
	out.CheckedAt = time.Now().UTC()
	out.Contracts[0].CheckedAt = out.CheckedAt
	if prior == nil {
		out.Scope.Withdrawn = false
		out.OriginalBindings[0].Pin.Generation = policy.Generation
		out.OriginalBindings[0].Pin.ClaimVersion = r.FromClaimVersion
		out.OriginalBindings[0].ClosedSequence = nil
		out.OriginalBindings[0].ClosedBy = nil
	} else {
		out.Sequence = prior.Sequence + 1
		out.RetainedUnknownAdmissions = out.Sequence
		closed := out.Sequence
		out.OriginalBindings[0].Pin = prior.OriginalBindings[0].Pin
		out.OriginalBindings[0].ClosedSequence = &closed
	}
	if err := out.Validate(); err != nil || !policy.Matches(out) {
		t.Fatal("controlled complete Native fixture", err)
	}
	return out
}

func directTransferPG43ReadUnion(t *testing.T, ctx context.Context, db *sql.DB, proof directorymail.TransferRecord) withdrawalReceivingUnion {
	t.Helper()
	var raw []byte
	if err := db.QueryRowContext(ctx, `SELECT source_versions FROM mail.address_transfer_proof WHERE id=$1`, proof.ProofID).Scan(&raw); err != nil {
		t.Fatal("actual persisted union read", err)
	}
	out, err := decodeReceivingUnion(raw, proof)
	if err != nil {
		t.Fatal("actual persisted union decode", err)
	}
	return out
}

// One original reservation fence is held on a real transaction. The operation
// must appear as an actual advisory-lock waiter before that transaction ends.
// This checks both new B admission and the existing first-projection consumer;
// no sleep-only success condition or fabricated row lock is used.
func directTransferPG43Fenced(ctx context.Context, db *sql.DB, action func(context.Context) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = ingressReservationLock(ctx, tx); err != nil {
		return err
	}
	var blocker int
	if err = tx.QueryRowContext(ctx, `SELECT pg_backend_pid()`).Scan(&blocker); err != nil {
		return err
	}
	run, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- action(run) }()
	watch, stop := context.WithTimeout(run, 2*time.Second)
	defer stop()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	blocked := false
	for !blocked {
		err = db.QueryRowContext(watch, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock' AND wait_event='advisory' AND $1=ANY(pg_blocking_pids(pid)))`, blocker).Scan(&blocked)
		if err != nil {
			break
		}
		if !blocked {
			select {
			case early := <-done:
				tx.Rollback()
				if early != nil {
					return early
				}
				return errors.New("operation passed held reservation fence")
			case <-watch.Done():
				err = watch.Err()
			case <-ticker.C:
			}
		}
		if err != nil {
			break
		}
	}
	if err != nil || !blocked {
		tx.Rollback()
		cancel()
		<-done
		return errors.New("did not observe real reservation-lock wait")
	}
	if err = tx.Commit(); err != nil {
		cancel()
		<-done
		return err
	}
	return <-done
}
