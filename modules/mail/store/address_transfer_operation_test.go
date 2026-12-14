// TEST_CASES: MAILMOD-T-116
// Directory, native and provider observations are typed controlled inputs here;
// only PostgreSQL persistence, locking, source fences and cleanup are real.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/directorymail"
)

func TestAddressTransferPrivateMaterialAndPhaseBoundaries(t *testing.T) {
	private := AddressTransferEffect{ID: "private-effect", Step: "create", Material: AddressTransferMaterial{SessionID: "private-session", Group: "private-group", PortalAuthority: "private-authority", ReviewSHA: strings.Repeat("a", 64)}}
	for _, v := range []any{private, private.Material} {
		raw, e := json.Marshal(v)
		if e != nil || string(raw) != "{}" {
			t.Fatal("private material serialized")
		}
		for _, text := range []string{fmt.Sprint(v), fmt.Sprintf("%#v", v)} {
			if strings.Contains(text, "private-session") || strings.Contains(text, "private-authority") {
				t.Fatal("private material in formatting")
			}
		}
	}
	for _, phase := range []string{"review", "unknown", "cancelled", "complete"} {
		for _, step := range []string{"default", "withdraw", "record-proof", "transfer-claim", "create", "confirm", "complete"} {
			v := AddressTransferMaterial{View: AddressTransferView{Phase: phase}, Proof: &directorymail.TransferRecord{}}
			if transferEffectPhase(v, step) {
				t.Fatal("terminal or unconfirmed phase authorizes effect")
			}
		}
	}
	if len(migrations) != 44 || migrations[43] != forwardRuleHandoverSchema || migrations[36] != addressTransferOperationSchema || migrations[37] != ingressActivationSchema || migrations[38] != ingressSwitchSchema || migrations[39] != addressTransferReceivingSchema || migrations[40] != setupReceiverSchema || migrations[41] != setupNotificationSchema || migrations[42] != setupDirectSchema {
		t.Fatal("actual schema37 through schema43 registrations missing")
	}
	for n, want := range deliveryLegacyMigrationChecksums {
		if migrationChecksum(migrations[n]) != want {
			t.Fatal("old schema prefix changed", n+1)
		}
	}
	for n, want := range []string{"f213de52d4b07961edb92cb6210f0f57586d789b37f270077ae0041ed6ab159a", "d431bab9bdffabce329eff2788be2eab86bf2265ceb162f77d37a6fcdd6fa76f"} {
		if migrationChecksum(migrations[34+n]) != want {
			t.Fatal("schema35/36 changed", 35+n)
		}
	}
}
func transferPGFresh(t *testing.T) (*sql.DB, context.Context) {
	t.Helper()
	if os.Getenv("MAIL_ADDRESS_TRANSFER_TEST") != "1" {
		t.Skip("requires isolated T116 PostgreSQL contract; not acceptance")
	}
	db, ctx := testDatabase(t)
	var name string
	var absent bool
	if e := db.QueryRowContext(ctx, `SELECT current_database(),to_regnamespace('mail') IS NULL`).Scan(&name, &absent); e != nil || name != "anas_mail_model_1025" || !absent || len(migrations) < 40 {
		t.Fatal("T116 requires fresh isolated model DB and schema37")
	}
	return db, ctx
}
func transferPGFixture(t *testing.T) (Store, context.Context, SetupVerificationAuthority, directorymail.TransferReview, VerifiedAddressWithdrawal) {
	t.Helper()
	return transferPGFixtureWithWithdrawal(t, withdrawalProofFixture)
}

func transferPGFixtureWithWithdrawal(t *testing.T, withdrawal func(*testing.T) (Store, context.Context, directorymail.TransferRecord, VerifiedAddressWithdrawal)) (Store, context.Context, SetupVerificationAuthority, directorymail.TransferReview, VerifiedAddressWithdrawal) {
	t.Helper()
	pre, _ := transferPGFresh(t)
	if e := pre.Close(); e != nil {
		t.Fatal("guard close")
	}
	s, ctx, request, verified := withdrawal(t)
	completeWithdrawalFixtureKicks(t, s, ctx, request.FromMailbox)
	_, cookie, e := s.AdmitSession(ctx, VerifiedLogin{OwnerAnchor: request.Actor, Issuer: "https://transfer.example.test", SID: "transfer-real-model", AuthenticatedAt: time.Now().Add(-time.Minute), Expires: time.Now().Add(time.Hour)})
	if e != nil {
		t.Fatal(e)
	}
	group, _ := mailboxID()
	if e = s.PinAdmissionGroup(ctx, "administrator", group); e != nil {
		t.Fatal(e)
	}
	a := SetupVerificationAuthority{Session: cookie, Owner: request.Actor, Group: group}
	p, e := s.MailboxProjection(ctx, request.FromMailbox)
	if e != nil {
		t.Fatal(e)
	}
	id := func() string {
		x, e := mailboxID()
		if e != nil {
			t.Fatal(e)
		}
		return x
	}
	prep := directorymail.TransferPreparation{Schema: directorymail.TransferPreparationSchema, ID: id(), Version: 3, ActorGUID: id(), Address: request.Address, ToOwner: request.ToOwner, ToMailbox: request.ToMailbox, ToCreationOperation: request.ToCreationOperation, ToMailboxVersion: id(), PortalConfigVersion: strings.Repeat("b", 64), Username: "new", DisplayName: "New target", Stage: "prepared", CreatedAt: time.Now().UTC()}
	r := directorymail.TransferReview{Schema: directorymail.TransferReviewSchema, OperationID: request.OperationID, Actor: a.Owner, ActorGUID: prep.ActorGUID, FromOwner: request.FromOwner, FromPersonGUID: id(), FromMailbox: request.FromMailbox, FromKind: request.FromKind, Address: request.Address, FromClaimVersion: request.FromClaimVersion, FromMailboxVersion: request.FromMailboxVersion, FromManagementVersion: id(), RemainingDefault: request.RemainingDefault, ReplacementClaimVersion: p.Resource.Addresses[0].Version, MailConfigVersion: strings.Repeat("c", 64), Preparation: prep}
	fact := directorymail.TransferClaimFact{Address: r.Address, Owner: r.FromOwner, PersonGUID: r.FromPersonGUID, Mailbox: directorymail.MailboxFact{ID: r.FromMailbox, Version: r.FromMailboxVersion, Kind: "primary", State: "active", DefaultAddress: r.RemainingDefault}, ClaimVersion: r.FromClaimVersion, ClaimKind: "alias", ClaimState: "retained", ManagementVersion: r.FromManagementVersion, DefaultClaimVersion: r.ReplacementClaimVersion}
	intent := directorymail.AccountIntent{Username: "new"}
	// The exact directory intent is a controlled input to this Store-only contract.
	v, e := s.CreateAddressTransfer(ctx, a, r, fact, intent)
	if e != nil {
		t.Fatal("create ledger", e)
	}
	t.Cleanup(func() {
		clean, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		for _, q := range []string{`DELETE FROM mail.address_transfer_effect WHERE operation_id=$1`, `DELETE FROM mail.address_transfer_step WHERE operation_id=$1`, `DELETE FROM mail.address_transfer_operation WHERE id=$1`} {
			if _, e := s.DB.ExecContext(clean, q, r.OperationID); e != nil {
				t.Error("new ledger cleanup", e)
				return
			}
		}
	})
	portal := directorymail.TransferPeerAuthority{ID: id(), ActorGUID: r.ActorGUID, PreparationID: prep.ID, PortalConfigVersion: prep.PortalConfigVersion, CheckedAt: time.Now().UTC(), ExpiresAt: time.Now().UTC().Add(time.Minute)}
	v, e = s.ConfirmAddressTransfer(ctx, a, r.OperationID, v.Version, portal)
	if e != nil || v.Phase != "withdrawn" {
		t.Fatal("explicit dual confirmation", e)
	}
	return s, ctx, a, r, verified
}
func transferPGBeginProof(t *testing.T, s Store, ctx context.Context, a SetupVerificationAuthority, r directorymail.TransferReview, verified VerifiedAddressWithdrawal) (AddressTransferEffect, directorymail.TransferRecord) {
	t.Helper()
	m, e := s.ReadAddressTransfer(ctx, a, r.OperationID)
	if e != nil {
		t.Fatal(e)
	}
	effect, e := s.BeginAddressTransferEffect(ctx, a, r.OperationID, m.View.Version, "record-proof")
	if e != nil {
		t.Fatal(e)
	}
	request := directorymail.TransferRecord{Schema: directorymail.TransferRecordSchema, OperationID: r.OperationID, Actor: r.Actor, Address: r.Address, FromKind: r.FromKind, FromOwner: r.FromOwner, FromMailbox: r.FromMailbox, FromClaimVersion: r.FromClaimVersion, FromMailboxVersion: r.FromMailboxVersion, RemainingDefault: r.RemainingDefault, ToOwner: r.Preparation.ToOwner, ToMailbox: r.Preparation.ToMailbox, ToCreationOperation: r.Preparation.ToCreationOperation}
	proof, e := s.RecordAddressWithdrawal(ctx, request, verified)
	if e != nil {
		t.Fatal("existing actual PG withdrawal proof", e)
	}
	return effect, proof
}
func TestPostgreSQLAddressTransferOnceUnknownAndReconnect(t *testing.T) {
	s, ctx, a, r, _ := transferPGFixture(t)
	m, e := s.ReadAddressTransfer(ctx, a, r.OperationID)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.AddressTransferRecovery(ctx, a, r.OperationID); !errors.Is(e, ErrTransferChanged) {
		t.Fatal("recovery without a started effect must report nothing to recover", e)
	}
	type result struct {
		effect AddressTransferEffect
		err    error
	}
	out := make(chan result, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, e := s.BeginAddressTransferEffect(ctx, a, r.OperationID, m.View.Version, "record-proof")
			out <- result{v, e}
		}()
	}
	wg.Wait()
	close(out)
	var chosen AddressTransferEffect
	wins := 0
	for v := range out {
		if v.err == nil {
			wins++
			chosen = v.effect
		}
	}
	if wins != 1 {
		t.Fatal("concurrent operation elected more than one effect")
	}
	if e = s.UnknownAddressTransferEffect(ctx, chosen, "private raw upstream failure"); e != nil {
		t.Fatal(e)
	}
	if e = s.Migrate(ctx); e != nil {
		t.Fatal("normal same PG reconnect", e)
	}
	reopened := Store{DB: s.DB}
	actual, e := reopened.ReadAddressTransfer(ctx, a, r.OperationID)
	if e != nil || actual.View.Phase != "unknown" || len(actual.View.Effects) != 1 || actual.View.Effects[0].State != "unknown" || actual.View.Effects[0].Reason != "not-confirmed" {
		t.Fatal("unknown outcome not durable", e)
	}
	if _, e = reopened.BeginAddressTransferEffect(ctx, a, r.OperationID, actual.View.Version, "record-proof"); e == nil {
		t.Fatal("unknown external effect replayed")
	}
	recovered, e := reopened.AddressTransferRecovery(ctx, a, r.OperationID)
	if e != nil || recovered.ID != chosen.ID || recovered.Step != chosen.Step {
		t.Fatal("readonly recovery changed effect identity")
	}
	var oldOwner, box, state string
	if e = s.DB.QueryRowContext(ctx, `SELECT b.owner_anchor::text,a.mailbox_id::text,a.state FROM mail.address a JOIN mail.mailbox b ON b.id=a.mailbox_id WHERE a.address=$1`, r.Address).Scan(&oldOwner, &box, &state); e != nil || oldOwner != r.FromOwner || box != r.FromMailbox || state != "retained" {
		t.Fatal("coordination moved old mailbox/address")
	}
}
func TestPostgreSQLAddressTransferCallbackExactSessionEpochAndProof(t *testing.T) {
	s, ctx, a, r, verified := transferPGFixture(t)
	// The original consent must also name the running receiving configuration.
	base, current := r.MailConfigVersion, strings.Repeat("d", 64)
	s = s.WithAddressTransferConfigVersions(current, base)
	material, e := s.ReadAddressTransfer(ctx, a, r.OperationID)
	if e != nil {
		t.Fatal(e)
	}
	portal := directorymail.TransferPeerAuthority{ID: r.Preparation.ID, ActorGUID: r.ActorGUID, PreparationID: r.Preparation.ID, PortalConfigVersion: r.Preparation.PortalConfigVersion, CheckedAt: time.Now().UTC(), ExpiresAt: time.Now().UTC().Add(time.Minute)}
	if _, e = s.ConfirmAddressTransfer(ctx, a, r.OperationID, material.View.Version, portal, current); e != nil {
		t.Fatal("receiving configuration confirmation", e)
	}
	effect, proof := transferPGBeginProof(t, s, ctx, a, r, verified)
	v, e := s.RecordAddressTransferEffect(ctx, a, effect, nil, &proof, nil)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.BeginAddressTransferEffect(ctx, a, r.OperationID, v.Version, "transfer-claim"); !errors.Is(e, ErrTransferReceivingCoverage) {
		t.Fatal("claim transfer began without current receiving coverage", e)
	}
	p, e := s.MailboxProjection(ctx, r.FromMailbox)
	if e != nil {
		t.Fatal(e)
	}
	if v, e = s.BindAddressTransferReceivingCoverage(ctx, a, r.OperationID, v.Version, p, verified.Sources, verified.Native); e != nil {
		t.Fatal("current receiving coverage", e)
	}
	transfer, e := s.BeginAddressTransferEffect(ctx, a, r.OperationID, v.Version, "transfer-claim")
	if e != nil {
		t.Fatal(e)
	}
	// This records a controlled directory producer result; it is not actual AD transfer.
	v, e = s.RecordAddressTransferEffect(ctx, a, transfer, nil, &proof, nil)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.BeginAddressTransferEffect(ctx, a, r.OperationID, v.Version, "create"); !errors.Is(e, ErrTransferPending) {
		t.Fatal("create began before the old projection lost the address", e)
	}
	// The claim was already retained at consent, so only its removal advances
	// the epoch. No withdraw effect exists in this operation.
	resource := p.Resource
	resource.Addresses = nil
	for _, address := range p.Resource.Addresses {
		if address.Address != r.Address {
			resource.Addresses = append(resource.Addresses, address)
		}
	}
	if p, e = s.StageMailbox(ctx, resource, p.Revision); e != nil {
		t.Fatal(e)
	}
	if p, e = s.ConfirmMailbox(ctx, resource.ID, p.Revision, p.Fingerprint); e != nil {
		t.Fatal(e)
	}
	native := *verified.Native
	native.Scope.Revision, native.Scope.Fingerprint, native.Scope.Epoch = p.Revision, p.Fingerprint, p.Epoch
	native.RemainingDefault.Revision, native.RemainingDefault.Fingerprint, native.RemainingDefault.Epoch = p.Revision, p.Fingerprint, p.Epoch
	native.CheckedAt = time.Now().UTC()
	if v, e = s.BindAddressTransferReceivingCoverage(ctx, a, r.OperationID, v.Version, p, verified.Sources, &native); e != nil {
		t.Fatal("receiving coverage after claim removal", e)
	}
	create, e := s.BeginAddressTransferEffect(ctx, a, r.OperationID, v.Version, "create")
	if e != nil {
		t.Fatal(e)
	}
	q := directorymail.TransferAuthorityRequest{Schema: "anas.mail-address-transfer-authority-request/v1", OperationID: r.OperationID, EffectID: create.ID, Step: "create", ActorGUID: r.ActorGUID, PreparationID: r.Preparation.ID, PortalAuthorizationID: create.Material.PortalAuthority, ReviewSHA256: create.Material.ReviewSHA, ExpiresAt: create.ExpiresAt}
	actual, e := s.AddressTransferAuthority(ctx, q)
	if e != nil || actual.Material.SessionID != create.Material.SessionID {
		t.Fatal("exact original session callback", e)
	}
	for _, change := range []func(*directorymail.TransferAuthorityRequest){func(v *directorymail.TransferAuthorityRequest) { v.EffectID, _ = mailboxID() }, func(v *directorymail.TransferAuthorityRequest) { v.PortalAuthorizationID, _ = mailboxID() }, func(v *directorymail.TransferAuthorityRequest) { v.ActorGUID, _ = mailboxID() }, func(v *directorymail.TransferAuthorityRequest) { v.ExpiresAt = v.ExpiresAt.Add(time.Second) }, func(v *directorymail.TransferAuthorityRequest) { v.Step = "complete" }} {
		bad := q
		change(&bad)
		if _, e = s.AddressTransferAuthority(ctx, bad); e == nil {
			t.Fatal("foreign or renewed callback accepted")
		}
	}
	if _, e = s.DB.ExecContext(ctx, `UPDATE mail.mailbox_projection SET authorization_epoch=authorization_epoch+1 WHERE mailbox_id=$1`, r.FromMailbox); e != nil {
		t.Fatal(e)
	}
	if _, e = s.AddressTransferAuthority(ctx, q); e == nil {
		t.Fatal("old epoch callback accepted")
	}
	if e = s.RevokeSession(ctx, a.Session); e != nil {
		t.Fatal(e)
	}
	if _, e = s.AddressTransferAuthority(ctx, q); e == nil {
		t.Fatal("revoked original session revived")
	}
	if e = s.UnknownAddressTransferEffect(ctx, create, "authorization-changed"); e != nil {
		t.Fatal(e)
	}
	var count int
	if e = s.DB.QueryRowContext(ctx, `SELECT count(*) FROM mail.person WHERE anchor=$1`, r.Preparation.ToOwner).Scan(&count); e != nil || count != 0 {
		t.Fatal("proof callback created target person")
	}
}
func TestPostgreSQLAddressTransferOwnerBeforeSessionAndEffect(t *testing.T) {
	s, ctx, a, r, _ := transferPGFixture(t)
	m, e := s.ReadAddressTransfer(ctx, a, r.OperationID)
	if e != nil {
		t.Fatal(e)
	}
	worker, _ := testDatabase(t)
	worker.SetMaxOpenConns(1)
	worker.SetMaxIdleConns(1)
	var pid int
	if e = worker.QueryRowContext(ctx, `SELECT pg_backend_pid()`).Scan(&pid); e != nil {
		t.Fatal(e)
	}
	gate, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer gate.Rollback()
	var blocker int
	if e = gate.QueryRowContext(ctx, `SELECT pg_backend_pid()`).Scan(&blocker); e != nil {
		t.Fatal(e)
	}
	if e = transferOwners(ctx, gate, a.Owner, r.FromOwner, r.Preparation.ToOwner); e != nil {
		t.Fatal(e)
	}
	work, cancel := context.WithCancel(ctx)
	defer cancel()
	out := make(chan error, 1)
	pending := true
	defer func() {
		cancel()
		_ = gate.Rollback()
		if pending {
			select {
			case <-out:
			case <-time.After(5 * time.Second):
				t.Error("pending worker not stopped; owner inspection required")
			}
		}
	}()
	go func() {
		_, e := (Store{DB: worker}).BeginAddressTransferEffect(work, a, r.OperationID, m.View.Version, "record-proof")
		out <- e
	}()
	wait, stop := context.WithTimeout(ctx, 3*time.Second)
	defer stop()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		var blocked bool
		e = s.DB.QueryRowContext(wait, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE pid=$1 AND wait_event_type='Lock' AND $2=ANY(pg_blocking_pids($1)) AND query LIKE '%pg_advisory_xact_lock%')`, pid, blocker).Scan(&blocked)
		if e != nil {
			t.Fatal("actual owner lock observation", e)
		}
		if blocked {
			break
		}
		select {
		case <-wait.Done():
			t.Fatal("begin did not wait owner first")
		case <-tick.C:
		}
	}
	narrow, done := context.WithTimeout(ctx, time.Second)
	_, e = gate.ExecContext(narrow, `UPDATE mail.web_session SET revoked_at=clock_timestamp() WHERE id=$1`, m.SessionID)
	done()
	if e != nil {
		t.Fatal("session was locked before owner", e)
	}
	if e = gate.Commit(); e != nil {
		t.Fatal("commit acknowledgement unknown; no retry")
	}
	select {
	case e = <-out:
		pending = false
	case <-ctx.Done():
		t.Fatal("blocked begin did not return")
	}
	if e == nil {
		t.Fatal("revoked session elected effect")
	}
	var count int
	if e = s.DB.QueryRowContext(ctx, `SELECT count(*) FROM mail.address_transfer_effect WHERE operation_id=$1`, r.OperationID).Scan(&count); e != nil || count != 0 {
		t.Fatal("denied begin wrote effect")
	}
}
func transferUpgradeSnapshot(t *testing.T, db *sql.DB, ctx context.Context) map[string][]string {
	t.Helper()
	rows, e := db.QueryContext(ctx, `SELECT tablename FROM pg_tables WHERE schemaname='mail' ORDER BY tablename`)
	if e != nil {
		t.Fatal(e)
	}
	names := []string{}
	for rows.Next() {
		var n string
		if e = rows.Scan(&n); e != nil || !regexp.MustCompile(`^[a-z_]+$`).MatchString(n) {
			t.Fatal("unsafe table")
		}
		names = append(names, n)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		t.Fatal(e)
	}
	out := map[string][]string{}
	for _, n := range names {
		where := ""
		if n == "schema_migration" {
			where = " WHERE version<=36"
		}
		rs, e := db.QueryContext(ctx, `SELECT to_jsonb(t)::text FROM mail."`+n+`" t`+where+` ORDER BY to_jsonb(t)::text`)
		if e != nil {
			t.Fatal(e)
		}
		out[n] = []string{}
		for rs.Next() {
			var v string
			if e = rs.Scan(&v); e != nil {
				t.Fatal(e)
			}
			out[n] = append(out[n], v)
		}
		e = rs.Err()
		rs.Close()
		if e != nil {
			t.Fatal(e)
		}
	}
	return out
}
func TestPostgreSQLAddressTransferUpgrade36PreservesEveryOldRow(t *testing.T) {
	if os.Getenv("MAIL_ADDRESS_TRANSFER_UPGRADE") != "1" {
		t.Skip("requires explicit fresh v36 upgrade fixture")
	}
	db, ctx := transferPGFresh(t)
	s := Store{DB: db}
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, `CREATE SCHEMA mail;CREATE TABLE mail.schema_migration(version integer PRIMARY KEY,checksum text NOT NULL)`); e != nil {
		t.Fatal(e)
	}
	for n, m := range migrations[:36] {
		if _, e = tx.ExecContext(ctx, m); e != nil {
			t.Fatal(e)
		}
		if _, e = tx.ExecContext(ctx, `INSERT INTO mail.schema_migration(version,checksum) VALUES($1,$2)`, n+1, migrationChecksum(m)); e != nil {
			t.Fatal(e)
		}
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO mail.runtime_start(singleton,postgres_started_at) VALUES(true,pg_postmaster_start_time())`); e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(); e != nil {
		t.Fatal(e)
	}
	identity, _ := deliveryPGIdentity(t, s, ctx)
	if e = s.AuthorizeSubmission(ctx, identity, strings.Repeat("c", 32), "PRETRANSFER36", identity.Grant.DefaultAddress, identity.Grant.DefaultAddress, 100); e != nil {
		t.Fatal("real old authorization seed", e)
	}
	source, _ := mailboxID()
	gen, _ := mailboxID()
	if e = s.RecordIngressStatus(ctx, source, gen, time.Now(), "source-authentication", IngressFailureDetails{}); e != nil {
		t.Fatal(e)
	}
	before := transferUpgradeSnapshot(t, db, ctx)
	saveHistoryUpgradeSnapshot(t, "t116-before-v36", before)
	if e = s.Migrate(ctx); e != nil {
		t.Fatal(e)
	}
	after := transferUpgradeSnapshot(t, db, ctx)
	saveHistoryUpgradeSnapshot(t, "t116-after-v37", after)
	if !upgradeSnapshotsPreserveExistingRows(before, after, migrations[36:]) {
		t.Fatal("old tables/columns/full rows/checksums changed")
	}
	for _, name := range []string{"address_transfer_operation", "address_transfer_effect", "address_transfer_step"} {
		if rows, ok := after[name]; !ok || len(rows) != 0 {
			t.Fatal("old data fabricated transfer state")
		}
	}
	if e = s.Migrate(ctx); e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(after, transferUpgradeSnapshot(t, db, ctx)) {
		t.Fatal("same-start repeat migration changed history")
	}
	var n, max int
	if e = db.QueryRowContext(ctx, `SELECT count(*),max(version) FROM mail.schema_migration`).Scan(&n, &max); e != nil || n != len(migrations) || max != len(migrations) {
		t.Fatal("actual migration37 missing")
	}
}
