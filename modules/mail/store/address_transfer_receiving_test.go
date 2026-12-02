// TEST_CASES: MAILMOD-T-015 MAILMOD-T-116
package store

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/directorymail"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
)

// DMS/CF facts below are controlled typed inputs. Only the isolated PostgreSQL
// schema migration, row locks, operation CAS and consumption are real here.
// None of these inputs is an actual native queue/public receiving witness.
func receivingTestEvidence(t *testing.T, p Projection, r directorymail.TransferRecord) *sourceproof.NativeReceivingEvidence {
	t.Helper()
	id := func() string {
		v, e := mailboxID()
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	hash := strings.Repeat("a", 64)
	generation := id()
	remainingVersion := ""
	for _, a := range p.Resource.Addresses {
		if a.Address == r.RemainingDefault {
			remainingVersion = a.Version
		}
	}
	remaining := sourceproof.NativeRecipientPin{Address: r.RemainingDefault, Managed: true, ClaimVersion: remainingVersion, MailboxID: p.Mailbox.ID, OwnerAnchor: p.Mailbox.OwnerAnchor, ProtocolLogin: p.Mailbox.ProtocolLogin, StorageRef: p.Mailbox.StorageRef, Revision: p.Revision, Fingerprint: p.Fingerprint, Epoch: p.Epoch, Generation: generation}
	original := remaining
	original.Address = r.Address
	original.ClaimVersion = id()
	closed := int64(1)
	master := sourceproof.NativeProcessIdentity{PID: 20, Birth: "200", Executable: "/usr/lib/postfix/sbin/master", SHA256: hash}
	peer := sourceproof.NativeQueuePeer{Process: sourceproof.NativeProcessIdentity{PID: 30, Birth: "300", Executable: "/usr/lib/postfix/sbin/smtpd", SHA256: hash}, Master: master, Instance: "pid:[123]:100", Service: "smtp/inet", RuntimeSHA256: hash}
	now := time.Now().UTC().Add(-time.Second)
	proof := &sourceproof.NativeReceivingEvidence{Schema: "anas.native-receiving-evidence/v1", Scope: sourceproof.NativeReceivingScope{OperationID: r.OperationID, MailboxID: r.FromMailbox, OwnerAnchor: r.FromOwner, Address: r.Address, ClaimVersion: r.FromClaimVersion, RemainingDefault: r.RemainingDefault, Revision: p.Revision, Fingerprint: p.Fingerprint, Epoch: p.Epoch, Withdrawn: true}, Generation: generation, ConfigurationSHA256: hash, Domains: []string{"example.test"}, Services: []string{"smtp/inet"}, CurrentMaster: master, CurrentRuntimeSHA256: hash, ContainerInstance: peer.Instance, InitialQueueBoundary: "pre-start-empty-or-virgin", Sequence: 1, RetainedUnknownAdmissions: 1, CompleteStateSHA256: hash, RemainingDefault: remaining, CheckedAt: now}
	proof.OriginalBindings = []sourceproof.NativeBinding{{Pin: original, FirstSequence: 1, ClosedSequence: &closed, ClosedBy: &sourceproof.NativeClosureFact{Revision: p.Revision, Fingerprint: p.Fingerprint, Epoch: p.Epoch, ResourceVersion: p.Resource.Version, ClaimVersion: r.FromClaimVersion, State: "retained"}}}
	proof.Contracts = []sourceproof.NativeQueueWitness{{Schema: "anas.native-postfix-queue-rewrite/v1", QueueID: "QUEUECONTROL1", WireSHA256: hash, Sequence: 1, Peer: peer, Arrival: 1, MessageBytes: 128, Recipients: []string{p.Mailbox.ProtocolLogin + "@mailboxes.anas.invalid"}, NonceSHA256: hash, FilteredBodySHA256: hash, NativeMessageSHA256: hash, EnvelopeSHA256: hash, EnvelopeRecords: 9, RecipientRecords: 2, PostfixVersion: "3.10.13", PostcatSHA256: hash, PostqueueSHA256: hash, CheckedAt: now}}
	if e := proof.Validate(); e != nil {
		t.Fatal("controlled complete native fixture invalid", e)
	}
	return proof
}
func receivingTestPolicy(e *sourceproof.NativeReceivingEvidence) *sourceproof.NativeReceivingPolicy {
	return &sourceproof.NativeReceivingPolicy{Generation: e.Generation, ConfigurationSHA256: e.ConfigurationSHA256, Domains: e.Domains, Services: e.Services}
}
func TestNativeReceivingSchema39To40PreservesHistory(t *testing.T) {
	if os.Getenv("MAIL_NATIVE_RECEIVING_TEST") != "1" {
		t.Skip("requires explicit isolated receiving-schema contract; not acceptance")
	}
	db, ctx := testDatabase(t)
	var name string
	var absent bool
	if e := db.QueryRowContext(ctx, `SELECT current_database(),to_regnamespace('mail') IS NULL`).Scan(&name, &absent); e != nil || name != "anas_mail_model_1025" || !absent || len(migrations) < 40 {
		t.Fatal("requires fresh isolated schema39-to40 target", e)
	}
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, `CREATE SCHEMA mail; CREATE TABLE mail.schema_migration(version integer PRIMARY KEY,checksum text NOT NULL)`); e != nil {
		t.Fatal(e)
	}
	for i, body := range migrations[:39] {
		if _, e = tx.ExecContext(ctx, body); e != nil {
			t.Fatal("original migration", i+1, e)
		}
		if _, e = tx.ExecContext(ctx, `INSERT INTO mail.schema_migration(version,checksum) VALUES($1,$2)`, i+1, migrationChecksum(body)); e != nil {
			t.Fatal(e)
		}
	}
	sentinel := "10000000-0000-4000-8000-000000000040"
	if _, e = tx.ExecContext(ctx, `INSERT INTO mail.person(anchor) VALUES($1)`, sentinel); e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		clean, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = db.ExecContext(clean, `DELETE FROM mail.person WHERE anchor=$1`, sentinel)
	})
	var before, after string
	q := `SELECT string_agg(version::text||':'||checksum,',' ORDER BY version) FROM mail.schema_migration WHERE version<=39`
	if e = db.QueryRowContext(ctx, q).Scan(&before); e != nil {
		t.Fatal(e)
	}
	migrateThrough(t, Store{DB: db}, ctx, 40)
	var count, columns int
	var retained bool
	if e = db.QueryRowContext(ctx, q).Scan(&after); e != nil || before != after {
		t.Fatal("original 39 checksums changed", e)
	}
	if e = db.QueryRowContext(ctx, `SELECT count(*) FROM mail.schema_migration`).Scan(&count); e != nil || count != 40 {
		t.Fatal("new schema version", e)
	}
	if e = db.QueryRowContext(ctx, `SELECT count(*) FROM information_schema.columns WHERE table_schema='mail' AND table_name='address_transfer_operation' AND column_name IN ('receiving_base_config_version','receiving_config_version','receiving_coverage')`).Scan(&columns); e != nil || columns != 3 {
		t.Fatal("exact durable extension missing", e)
	}
	if e = db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.person WHERE anchor=$1)`, sentinel).Scan(&retained); e != nil || !retained {
		t.Fatal("historical owner lost", e)
	}
}

// The union migration starts with an already configured historical source, not
// a newly activated source. Seed only SQL37 route state, then let the actual
// migration38 create its legacy-unverified gate and migration39 create the
// unobserved cutover record. Never write an activated/legacy gate into schema40.
// Deployment facts below are controlled Store component inputs; neither they
// nor legacy provenance assert an E activation or an actual public/native path.
func nativeReceivingLegacyWithdrawalFixture(t *testing.T) (Store, context.Context, directorymail.TransferRecord, VerifiedAddressWithdrawal) {
	t.Helper()
	db, ctx := testDatabase(t) // The caller already checked the fresh isolated T116 target.
	s := Store{DB: db}
	activationPGPrefix(t, s, ctx, 37)
	source, generation := activationPGID(t), activationPGID(t)
	empty, _, e := IngressRoutesFingerprint(nil)
	if e != nil {
		t.Fatal(e)
	}
	activationPGExec(t, s, ctx, `INSERT INTO mail.ingress_route_state(source_id,generation,fingerprint,reserved_capacity_bytes,source_identity_fingerprint) VALUES($1,$2,$3,$4,$5)`, source, generation, empty, int64(2<<30), strings.Repeat("a", 64))
	if e = s.Migrate(ctx); e != nil {
		t.Fatal("historical source migration to receiving schema", e)
	}
	gate, e := s.IngressActivation(ctx, source, generation)
	if e != nil || gate.Policy != "legacy-unverified" || gate.State != "legacy-unverified" || gate.SourceChainVerified || gate.PublicPathVerified || gate.PublicationConfirmed {
		t.Fatal("migration must preserve unverified historical provenance", e)
	}
	// Schema39's ordinary route/provider guard also needs the trusted deployed
	// source/domain binding. This structural input grants no activation or step.
	if e = s.ConfigureIngressCutoverSources(ctx, []IngressSwitchSource{{ID: source, Generation: generation, Mode: "active", Provider: "cloud-relay", Structure: strings.Repeat("b", 64), Domains: []string{"example.test"}}}); e != nil {
		t.Fatal("controlled historical deployment binding", e)
	}
	resource := projectionResource(t, "primary")
	prior, e := s.StageMailbox(ctx, resource, "")
	if e != nil {
		t.Fatal(e)
	}
	// The original owner drops this dedicated database/role after the test.
	// Do not reuse pre38 source/owner row-delete cleanup with newer RESTRICT FKs.
	return withdrawalProofFromSourceFixture(t, s, ctx, resource, prior, source, generation)
}

func TestPostgreSQLNativeReceivingUnionMigrationCASAndRecovery(t *testing.T) {
	if os.Getenv("MAIL_NATIVE_RECEIVING_TEST") != "1" {
		t.Skip("requires explicit isolated native receiving consumer contract; not acceptance")
	}
	// Existing T116 entry additionally requires MAIL_ADDRESS_TRANSFER_TEST=1,
	// private MAIL_STORE_TEST_CONFIG, and a fresh anas_mail_model_1025 schema.
	s, ctx, a, r, verified := transferPGFixtureWithWithdrawal(t, nativeReceivingLegacyWithdrawalFixture)
	p, e := s.MailboxProjection(ctx, r.FromMailbox)
	if e != nil {
		t.Fatal(e)
	}
	request := directorymail.TransferRecord{Schema: directorymail.TransferRecordSchema, OperationID: r.OperationID, Actor: r.Actor, Address: r.Address, FromKind: r.FromKind, FromOwner: r.FromOwner, FromMailbox: r.FromMailbox, FromClaimVersion: r.FromClaimVersion, FromMailboxVersion: r.FromMailboxVersion, RemainingDefault: r.RemainingDefault, ToOwner: r.Preparation.ToOwner, ToMailbox: r.Preparation.ToMailbox, ToCreationOperation: r.Preparation.ToCreationOperation}
	native := receivingTestEvidence(t, p, request)
	verified.Native = native
	base, current := r.MailConfigVersion, strings.Repeat("d", 64)
	s = s.WithNativeReceivingPolicy(receivingTestPolicy(native)).WithAddressTransferConfigVersions(current, base)
	material, e := s.ReadAddressTransfer(ctx, a, r.OperationID)
	if e != nil {
		t.Fatal(e)
	}
	portal := directorymail.TransferPeerAuthority{ID: r.Preparation.ID, ActorGUID: r.ActorGUID, PreparationID: r.Preparation.ID, PortalConfigVersion: r.Preparation.PortalConfigVersion, CheckedAt: time.Now().UTC(), ExpiresAt: time.Now().UTC().Add(time.Minute)}
	if _, e = s.ConfirmAddressTransfer(ctx, a, r.OperationID, material.View.Version, portal, strings.Repeat("e", 64)); e == nil {
		t.Fatal("client selected unprotected receiving configuration")
	}
	if _, e = s.ConfirmAddressTransfer(ctx, a, r.OperationID, material.View.Version, portal, current); e != nil {
		t.Fatal("same operation explicit legacy configuration confirmation", e)
	}
	effect, proof := transferPGBeginProof(t, s, ctx, a, r, verified)
	if _, e = s.RecordAddressTransferEffect(ctx, a, effect, nil, &proof, nil); e != nil {
		t.Fatal(e)
	}
	legacy, _ := json.Marshal(withdrawalVersions(verified.Sources, proof.Address))
	// Model the prior schema's exact cloud-only unconsumed proof, retaining its
	// immutable record/id/owner/target. Migration cannot manufacture native history.
	if _, e = s.DB.ExecContext(ctx, `UPDATE mail.address_transfer_proof SET source_versions=$2 WHERE id=$1`, proof.ProofID, legacy); e != nil {
		t.Fatal(e)
	}
	resource := preparedTransferResource(t, s, proof)
	if _, e = s.StageMailbox(ctx, resource, ""); !errors.Is(e, ErrTransferReceivingCoverage) {
		t.Fatal("legacy unconsumed proof granted without union", e)
	}
	material, e = s.ReadAddressTransfer(ctx, a, r.OperationID)
	if e != nil {
		t.Fatal(e)
	}
	bound, e := s.BindAddressTransferReceivingCoverage(ctx, a, r.OperationID, material.View.Version, p, verified.Sources, native)
	if e != nil || bound.Version != material.View.Version+1 {
		t.Fatal("reachable native union migration", e)
	}
	var migrated []byte
	if e = s.DB.QueryRowContext(ctx, `SELECT source_versions FROM mail.address_transfer_proof WHERE id=$1`, proof.ProofID).Scan(&migrated); e != nil {
		t.Fatal(e)
	}
	union, e := decodeReceivingUnion(migrated, proof)
	if e != nil || union.OriginalNative != nil {
		t.Fatal("legacy native evidence invented", e)
	}
	var oldFacts, newFacts any
	_ = json.Unmarshal(legacy, &oldFacts)
	_ = json.Unmarshal(union.OriginalSources, &newFacts)
	if !reflect.DeepEqual(oldFacts, newFacts) {
		t.Fatal("original source history changed")
	}
	type result struct {
		view AddressTransferView
		err  error
	}
	results := make(chan result, 2)
	var wg sync.WaitGroup
	for sequence := int64(2); sequence <= 3; sequence++ {
		next := *native
		next.Sequence = sequence
		next.RetainedUnknownAdmissions = sequence
		next.CheckedAt = native.CheckedAt.Add(time.Duration(sequence) * time.Millisecond)
		wg.Add(1)
		go func() {
			defer wg.Done()
			view, err := s.BindAddressTransferReceivingCoverage(ctx, a, r.OperationID, bound.Version, p, verified.Sources, &next)
			results <- result{view, err}
		}()
	}
	wg.Wait()
	close(results)
	wins := 0
	version := int64(0)
	for got := range results {
		if got.err == nil {
			wins++
			version = got.view.Version
		} else if !errors.Is(got.err, ErrTransferChanged) {
			t.Fatal("unexpected concurrent binding failure", got.err)
		}
	}
	if wins != 1 || version != bound.Version+1 {
		t.Fatal("same-version binding has multiple winners", wins)
	}
	if _, e = s.BindAddressTransferReceivingCoverage(ctx, a, r.OperationID, version, p, verified.Sources, native); !errors.Is(e, ErrTransferReceivingCoverage) {
		t.Fatal("native sequence/time regressed", e)
	}
	if _, e = s.BeginAddressTransferEffect(ctx, a, r.OperationID, bound.Version, "transfer-claim"); !errors.Is(e, ErrTransferChanged) {
		t.Fatal("old CAS began effect after different receipt", e)
	}
	drift := receivingTestPolicy(native).Clone()
	drift.Generation = r.ActorGUID
	if _, e = s.WithNativeReceivingPolicy(&drift).StageMailbox(ctx, resource, ""); !errors.Is(e, ErrTransferReceivingCoverage) {
		t.Fatal("old native configuration consumed independently", e)
	}
	if _, e = (Store{DB: s.DB}).StageMailbox(ctx, resource, ""); !errors.Is(e, ErrTransferReceivingCoverage) {
		t.Fatal("nil current native policy bypassed consume", e)
	}
	started, e := s.BeginAddressTransferEffect(ctx, a, r.OperationID, version, "transfer-claim")
	if e != nil {
		t.Fatal("fresh operation CAS cannot begin", e)
	}
	var saved []byte
	if e = s.DB.QueryRowContext(ctx, `SELECT source_versions FROM mail.address_transfer_proof WHERE id=$1`, proof.ProofID).Scan(&saved); e != nil {
		t.Fatal(e)
	}
	newer := *native
	newer.Sequence = 4
	newer.RetainedUnknownAdmissions = 4
	newer.CheckedAt = time.Now().UTC()
	if _, e = s.BindAddressTransferReceivingCoverage(ctx, a, r.OperationID, started.Material.View.Version, p, verified.Sources, &newer); !errors.Is(e, ErrTransferUnknown) {
		t.Fatal("started effect allowed receipt replacement", e)
	}
	if e = s.UnknownAddressTransferEffect(ctx, started, "not-confirmed"); e != nil {
		t.Fatal(e)
	}
	unknown, e := s.ReadAddressTransfer(ctx, a, r.OperationID)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.BindAddressTransferReceivingCoverage(ctx, a, r.OperationID, unknown.View.Version, p, verified.Sources, &newer); !errors.Is(e, ErrTransferUnknown) {
		t.Fatal("unknown effect allowed receipt replacement", e)
	}
	if _, e = s.ConfirmAddressTransfer(ctx, a, r.OperationID, unknown.View.Version, portal, current); !errors.Is(e, ErrTransferUnknown) {
		t.Fatal("confirm replayed unknown effect", e)
	}
	var after []byte
	if e = s.DB.QueryRowContext(ctx, `SELECT source_versions FROM mail.address_transfer_proof WHERE id=$1`, proof.ProofID).Scan(&after); e != nil || string(after) != string(saved) {
		t.Fatal("consumed proof history changed", e)
	}
	recovery, e := s.AddressTransferRecovery(ctx, a, r.OperationID)
	if e != nil || recovery.ID != started.ID {
		t.Fatal("original unknown recovery identity changed", e)
	}
	// A directory readback can now recover the original unknown claim effect;
	// it consumes only that exact preauthorized target, not a fresh operation.

	target, e := s.StageMailbox(ctx, resource, "")
	if e != nil {
		t.Fatal("new complete union could not consume", e)
	}
	// A changed directory revision takes the consume path again. Exact consumed
	// recovery remains valid without adopting any new native policy or proof.
	resource.Version, _ = mailboxID()
	resource.OperationID, _ = mailboxID()
	replay, e := (Store{DB: s.DB}).StageMailbox(ctx, resource, target.Revision)
	if e != nil || replay.Mailbox.ProtocolLogin != target.Mailbox.ProtocolLogin || replay.Mailbox.StorageRef != target.Mailbox.StorageRef {
		t.Fatal("exact consumed recovery changed original target", e)
	}
}
