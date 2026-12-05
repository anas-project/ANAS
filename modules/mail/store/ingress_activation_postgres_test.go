// TEST_CASES: MAILMOD-T-119
// New SQL38 component contracts. Each top-level test requires a separately
// provisioned, initially absent mail schema in anas_mail_model_1025 and a private
// role/config. Context 90s; external process timeout 120s. No network producer,
// external SMTP, actual host restart, cold restore or public DNS is asserted by
// the typed component fixtures below. The sole runtime owner runs these tests.
package store

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/modules/mail/identity"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
)

func activationPGDatabase(t *testing.T) (Store, context.Context) {
	t.Helper()
	if os.Getenv("MAIL_INGRESS_ACTIVATION_TEST") != "1" {
		t.Skip("requires dedicated fresh current-schema39 T119 PostgreSQL fixture; not a runtime pass")
	}
	db, ctx := testDatabase(t)
	var name string
	var absent bool
	if e := db.QueryRowContext(ctx, `SELECT current_database(),to_regnamespace('mail') IS NULL`).Scan(&name, &absent); e != nil || name != "anas_mail_model_1025" || !absent || len(migrations) < 39 {
		t.Fatal("T119 requires a new model database, absent mail schema and exactly schema39")
	}
	// Database/role ownership and inventory cleanup belong to the outer owner.
	// Deliberately do not reuse older row-delete fixtures with newer RESTRICT FKs.
	return Store{DB: db}, ctx
}
func activationPGID(t *testing.T) string {
	t.Helper()
	id, e := mailboxID()
	if e != nil {
		t.Fatal(e)
	}
	return id
}
func activationPGNow(t *testing.T, s Store, ctx context.Context) time.Time {
	t.Helper()
	var v time.Time
	if e := s.DB.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&v); e != nil {
		t.Fatal(e)
	}
	return v.UTC()
}
func activationPGExec(t *testing.T, s Store, ctx context.Context, q string, args ...any) {
	t.Helper()
	if _, e := s.DB.ExecContext(ctx, q, args...); e != nil {
		t.Fatal(e)
	}
}
func activationPGPrefix(t *testing.T, s Store, ctx context.Context, n int) {
	t.Helper()
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, `CREATE SCHEMA mail; CREATE TABLE mail.schema_migration(version integer PRIMARY KEY,checksum text NOT NULL)`); e != nil {
		t.Fatal(e)
	}
	for i, m := range migrations[:n] {
		if _, e = tx.ExecContext(ctx, m); e != nil {
			t.Fatalf("historical migration %d: %v", i+1, e)
		}
		if _, e = tx.ExecContext(ctx, `INSERT INTO mail.schema_migration(version,checksum) VALUES($1,$2)`, i+1, migrationChecksum(m)); e != nil {
			t.Fatal(e)
		}
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO mail.runtime_start(singleton,postgres_started_at) VALUES(true,pg_postmaster_start_time())`); e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(); e != nil {
		t.Fatal(e)
	}
}
func activationPGPerson(t *testing.T, s Store, ctx context.Context) (identity.MailboxResource, Projection, SetupVerificationAuthority) {
	t.Helper()
	resource := projectionResource(t, "primary")
	resource.DefaultAddress = strings.TrimSuffix(resource.DefaultAddress, "@example.test") + "@example.com"
	resource.Addresses[0].Address = resource.DefaultAddress
	p, e := s.StageMailbox(ctx, resource, "")
	if e != nil {
		t.Fatal(e)
	}
	p, e = s.ConfirmMailbox(ctx, resource.ID, p.Revision, p.Fingerprint)
	if e != nil {
		t.Fatal(e)
	}
	now := activationPGNow(t, s, ctx)
	_, cookie, e := s.AdmitSession(ctx, VerifiedLogin{OwnerAnchor: resource.OwnerAnchor, Issuer: "https://identity.example.com", SID: resource.ID, AuthenticatedAt: now.Add(-time.Minute), Expires: now.Add(time.Hour)})
	if e != nil {
		t.Fatal(e)
	}
	group := activationPGID(t)
	if e = s.PinAdmissionGroup(ctx, "administrator", group); e != nil {
		t.Fatal(e)
	}
	return resource, p, SetupVerificationAuthority{Session: cookie, Owner: resource.OwnerAnchor, Group: group}
}

type activationPGFixture struct {
	s                  Store
	ctx                context.Context
	authority          SetupVerificationAuthority
	resource           identity.MailboxResource
	projection         Projection
	source, generation string
	request            SetupVerificationRequest
	originalHostClaim  SetupVerificationClaim
	binding            application.MailVerificationBindingResult
	view               SetupVerificationInboundView
	prepare            SetupVerificationInboundClaim
	routes             IngressRouteResult
}

func activationPGNew(t *testing.T, mode string) *activationPGFixture {
	t.Helper()
	s, ctx := activationPGDatabase(t)
	if e := s.Migrate(ctx); e != nil {
		t.Fatal(e)
	}
	resource, p, a := activationPGPerson(t, s, ctx)
	f := &activationPGFixture{s: s, ctx: ctx, authority: a, resource: resource, projection: p, source: activationPGID(t), generation: activationPGID(t)}
	draft := SetupDraft{Inbound: "cloud-relay", Domain: "example.com", SourceURL: "https://source.example.com", IngressSecretRef: "secrets.MAIL_INGRESS_SOURCES", Outbound: SetupOutbound{Provider: "direct"}, LimitsConfirmed: true, Limits: SetupLimits{AdditionalMailboxes: 2, Aliases: 10, MailboxBytes: 1 << 30, MessagesPerMinute: 10, CloudBytes: 1 << 30, DeliveredDays: 7}}
	state, e := s.SaveSetupDraft(ctx, a.Session, a.Owner, a.Group, 0, draft)
	if e != nil {
		t.Fatal(e)
	}
	reservation := IngressReservation{SourceID: f.source, Generation: f.generation, IdentityFingerprint: strings.Repeat("a", 64), CapacityBytes: 1 << 30}
	if e = s.ReserveIngressSources(ctx, 1<<30, []IngressReservation{reservation}); e != nil {
		t.Fatal(e)
	}
	f.request = SetupVerificationRequest{OperationID: "verify-" + strings.ReplaceAll(activationPGID(t), "-", ""), Revision: state.Revision, SourceID: f.source, MailboxID: resource.ID, Address: resource.DefaultAddress, Effects: []SetupVerificationConsent{{Kind: "inbound-canary", Sender: resource.DefaultAddress, Recipient: resource.DefaultAddress, StimulusMode: mode}}}
	view, created, e := s.StartSetupVerification(ctx, a, f.request)
	if e != nil || !created {
		t.Fatal("normal verification Start", e)
	}
	claim, e := s.ClaimSetupVerification(ctx, a, f.request.OperationID, view.Version)
	if e != nil {
		t.Fatal(e)
	}
	f.originalHostClaim = claim
	now := activationPGNow(t, s, ctx)
	proof := verificationTestResult(now)
	proof.Binding.Limits.Domains = []string{"example.com"}
	proof.Binding.IngressCapacityBytes = 1 << 30
	proof.Binding.Sources = []application.MailVerificationSource{{ID: f.source, Generation: f.generation, Provider: "cloud-relay", Mode: "active", Origin: draft.SourceURL, Domains: []string{draft.Domain}, CapacityBytes: 1 << 30, DeliveredDays: 7}}
	f.binding = proof
	view, e = s.RecordSetupVerificationBinding(ctx, a, claim, proof)
	if e != nil || view.State != "waiting-producers" || view.Enabled || view.CanEnable {
		t.Fatal("component host binding not recorded", e)
	}
	f.view, e = s.SetupVerificationInboundHistory(ctx, a, f.request.OperationID)
	if e != nil || f.view.State != "awaiting-prepare" || !activationPGHas(f.view.PermittedActions, "prepare") || f.view.CanaryID != "" {
		t.Fatal("persisted pre-child action projection", e)
	}
	return f
}
func activationPGHas(xs []string, x string) bool {
	for _, v := range xs {
		if x == v {
			return true
		}
	}
	return false
}
func (f *activationPGFixture) current(t *testing.T) SetupVerificationInboundView {
	t.Helper()
	v, e := f.s.SetupVerificationInboundHistory(f.ctx, f.authority, f.request.OperationID)
	if e != nil {
		t.Fatal(e)
	}
	f.view = v
	return v
}
func (f *activationPGFixture) claim(t *testing.T, action string) SetupVerificationInboundClaim {
	t.Helper()
	v := f.current(t)
	c, e := f.s.ClaimSetupVerificationInbound(f.ctx, f.authority, f.request.OperationID, v.Version, v.GateVersion, action, f.request.Effects[0].StimulusMode)
	if e != nil {
		t.Fatalf("claim %s: %v", action, e)
	}
	return c
}
func (f *activationPGFixture) host(t *testing.T, c SetupVerificationInboundClaim) application.MailVerificationBindingResult {
	t.Helper()
	out := f.binding
	out.CheckedAt = activationPGNow(t, f.s, f.ctx)
	// Exact original receipt expiry and full binding. No fake renewal.
	out.ExpiresAt = c.Host.BindingExpiresAt
	out.Receipt = c.Host.Receipt
	out.Binding = c.Host.Binding
	return out
}
func (f *activationPGFixture) read(t *testing.T, c SetupVerificationInboundClaim) IngressActivationRead {
	t.Helper()
	started := activationPGNow(t, f.s, f.ctx)
	q := IngressRouteResult{SourceID: f.source, Generation: f.generation, Bindings: []IngressRouteBinding{}}
	if e := f.s.DB.QueryRowContext(f.ctx, `SELECT revision,sequence,fingerprint FROM mail.ingress_route_state WHERE source_id=$1 AND generation=$2`, f.source, f.generation).Scan(&q.Revision, &q.Sequence, &q.Fingerprint); e != nil {
		t.Fatal(e)
	}
	rows, e := f.s.DB.QueryContext(f.ctx, `SELECT address,mailbox_id::text,owner_anchor,claim_version::text,first_sequence,closed_sequence FROM mail.ingress_binding WHERE source_id=$1 AND generation=$2 ORDER BY id`, f.source, f.generation)
	if e != nil {
		t.Fatal(e)
	}
	for rows.Next() {
		x := IngressRouteBinding{IngressBinding: IngressBinding{SourceID: f.source, Generation: f.generation}}
		if e = rows.Scan(&x.Address, &x.MailboxID, &x.OwnerAnchor, &x.ClaimVersion, &x.FirstSequence, &x.ClosedSequence); e != nil {
			rows.Close()
			t.Fatal(e)
		}
		q.Bindings = append(q.Bindings, x)
	}
	if e = rows.Err(); e != nil {
		rows.Close()
		t.Fatal(e)
	}
	rows.Close()
	checked := activationPGNow(t, f.s, f.ctx)
	return IngressActivationRead{SourceID: f.source, Generation: f.generation, CapacityBytes: 1 << 30, DeliveredDays: 7, Notifications: "unconfigured", StatusStarted: started, StatusChecked: checked, Routes: q, RoutesStarted: started, RoutesChecked: checked, NativeMailboxID: c.Target.MailboxID, NativeRevision: c.Target.ProjectionRevision, NativeFingerprint: c.Input.ProjectionFingerprint, NativeApplied: true, NativeStarted: started, NativeChecked: checked}
}
func (f *activationPGFixture) prepared(t *testing.T) {
	t.Helper()
	c := f.claim(t, "prepare")
	f.prepare = c
	reads := f.read(t, c)
	v, e := f.s.RecordSetupVerificationInboundPreparation(f.ctx, f.authority, c, reads, f.host(t, c))
	if e != nil {
		t.Fatal(e)
	}
	if v.CanaryID != c.CanaryID || v.SourceChainVerified || v.PublicPathVerified || v.Enabled || !activationPGHas(v.PermittedActions, "source-route") {
		t.Fatal("read preparation fabricated source/public delivery")
	}
	f.view = v
}
func (f *activationPGFixture) sourceRoute(t *testing.T) {
	t.Helper()
	c := f.claim(t, "source-route")
	if e := f.s.AuthorizeIngressActivationStep(f.ctx, f.authority, c, f.host(t, c)); e != nil {
		t.Fatal(e)
	}
	ctx := IngressActivationContext(f.ctx, c)
	routes, e := f.s.SetupVerificationInboundRoutes(f.ctx, f.authority, c)
	if e != nil || len(routes) != 1 {
		t.Fatal("exact one route", e)
	}
	op, e := f.s.StageSourceRoutes(ctx, f.source, f.generation, routes, map[string]string{f.resource.ID: f.projection.Revision})
	if e != nil {
		t.Fatal(e)
	}
	if e = f.s.IssueSourceRoutes(ctx, op); e != nil {
		t.Fatal(e)
	}
	if e = f.s.IssueSourceRoutes(ctx, op); e == nil {
		t.Fatal("issued canary route permitted a second issue")
	}
	q := IngressRouteResult{SourceID: f.source, Generation: f.generation, OperationID: op.ID, Fingerprint: op.Fingerprint, Revision: op.ExpectedRevision + 1, Sequence: 0, Bindings: []IngressRouteBinding{{IngressBinding: IngressBinding{SourceID: f.source, Generation: f.generation, Address: c.Target.Address, MailboxID: c.Target.MailboxID, OwnerAnchor: c.Owner, ClaimVersion: c.Target.ClaimVersion, FirstSequence: 1}}}}
	if e = f.s.ObserveSourceRoutes(f.ctx, q); e != nil {
		t.Fatal(e)
	}
	now := activationPGNow(t, f.s, f.ctx)
	observed := IngressActivationExternalResult{SourceID: f.source, Generation: f.generation, Action: c.Action, Address: c.Target.Address, StartedAt: c.StartedAt, CheckedAt: now, Source: &q}
	f.view, e = f.s.FinishIngressActivationStep(f.ctx, f.authority, c, observed, f.host(t, c))
	if e != nil {
		t.Fatal(e)
	}
	f.routes = q
}
func (f *activationPGFixture) raw(t *testing.T) []byte {
	t.Helper()
	var raw []byte
	if e := f.s.DB.QueryRowContext(f.ctx, `SELECT raw FROM mail.setup_verification_inbound WHERE id=$1`, f.prepare.CanaryID).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	return raw
}
func (f *activationPGFixture) observation(t *testing.T, raw []byte, label string, seq int64, origin bool) IngressObservation {
	t.Helper()
	at := activationPGNow(t, f.s, f.ctx)
	o := IngressObservation{SourceID: f.source, Generation: f.generation, MessageID: label, MailboxID: f.resource.ID, OwnerAnchor: f.resource.OwnerAnchor, AcceptedAddress: f.resource.DefaultAddress, ClaimVersion: f.resource.Addresses[0].Version, EnvelopeFrom: f.resource.DefaultAddress, Sequence: seq, Bytes: int64(len(raw)), ETag: "etag-" + label, ReceivedAt: at, ExpectedSHA256: ingressHash(string(raw))}
	if origin {
		o.Origin = &sourceproof.Origin{Schema: sourceproof.OriginSchema, Kind: sourceproof.RelaySMTPKind, EntryVersion: sourceproof.RelaySMTPVersion, EventID: activationPGID(t), ObservedAt: at, RouteRevision: f.routes.Revision, RouteFingerprint: f.routes.Fingerprint, BindingID: o.binding().Key()}
	}
	return o
}
func (f *activationPGFixture) claimMessage(t *testing.T, o IngressObservation) IngressTask {
	t.Helper()
	if _, e := f.s.StageIngress(f.ctx, o); e != nil {
		t.Fatal(e)
	}
	task, e := f.s.ClaimIngress(f.ctx, f.source)
	if e != nil || task.ID != o.Key() {
		t.Fatal("claim exact staged task", e)
	}
	return task
}
func (f *activationPGFixture) native(t *testing.T, task IngressTask, raw []byte) IngressTask {
	t.Helper()
	a, e := f.s.ChooseIngressCanary(f.ctx, task, bytes.NewReader(raw))
	if e != nil || a.State != "chosen" || !a.Native {
		t.Fatal("exact raw selection", e)
	}
	task, e = f.s.AdvanceIngress(f.ctx, task, "native", a.RawSHA256, "")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.AdvanceIngress(f.ctx, task, "ack", task.SHA256, "stored"); e == nil {
		t.Fatal("ACK permitted before typed native receipt proof")
	}
	if _, e = f.s.BeginIngressCanaryNative(f.ctx, task); e != nil {
		t.Fatal(e)
	}
	return task
}
func (f *activationPGFixture) nativeObservation(t *testing.T, task IngressTask, state string) IngressCanaryNativeObservation {
	t.Helper()
	at := activationPGNow(t, f.s, f.ctx)
	return IngressCanaryNativeObservation{ID: task.ID, MailboxID: task.Observation.MailboxID, SHA256: task.SHA256, State: state, SMTPCode: 250, Check: "native-delivery", StartedAt: at, ObservedAt: at}
}
func (f *activationPGFixture) complete(t *testing.T, task IngressTask, state string) IngressTask {
	t.Helper()
	var e error
	for _, phase := range []string{"ack", "cleanup", "complete"} {
		task, e = f.s.AdvanceIngress(f.ctx, task, phase, task.SHA256, state)
		if e != nil {
			t.Fatal(phase, e)
		}
	}
	return task
}

type activationPGColumn struct {
	Name, Type, Default string
	NotNull             bool
}
type activationPGTable struct {
	Columns []activationPGColumn
	Rows    []string
}

func activationPGTables(t *testing.T, s Store, ctx context.Context) []string {
	t.Helper()
	rows, e := s.DB.QueryContext(ctx, `SELECT tablename FROM pg_tables WHERE schemaname='mail' ORDER BY tablename`)
	if e != nil {
		t.Fatal(e)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var n string
		if e = rows.Scan(&n); e != nil {
			t.Fatal(e)
		}
		out = append(out, n)
	}
	if e = rows.Err(); e != nil {
		t.Fatal(e)
	}
	return out
}
func activationPGQuote(v string) string { return `"` + strings.ReplaceAll(v, `"`, `""`) + `"` }
func activationPGColumns(t *testing.T, s Store, ctx context.Context, table string) []activationPGColumn {
	t.Helper()
	rows, e := s.DB.QueryContext(ctx, `SELECT a.attname,format_type(a.atttypid,a.atttypmod),COALESCE(pg_get_expr(d.adbin,d.adrelid),''),a.attnotnull FROM pg_attribute a JOIN pg_class c ON c.oid=a.attrelid JOIN pg_namespace n ON n.oid=c.relnamespace LEFT JOIN pg_attrdef d ON d.adrelid=a.attrelid AND d.adnum=a.attnum WHERE n.nspname='mail' AND c.relname=$1 AND a.attnum>0 AND NOT a.attisdropped ORDER BY a.attnum`, table)
	if e != nil {
		t.Fatal(e)
	}
	defer rows.Close()
	out := []activationPGColumn{}
	for rows.Next() {
		var c activationPGColumn
		if e = rows.Scan(&c.Name, &c.Type, &c.Default, &c.NotNull); e != nil {
			t.Fatal(e)
		}
		out = append(out, c)
	}
	if e = rows.Err(); e != nil {
		t.Fatal(e)
	}
	return out
}
func activationPGRows(t *testing.T, s Store, ctx context.Context, table string, columns []activationPGColumn, oldMigrationPrefix bool) []string {
	t.Helper()
	names := []string{}
	for _, c := range columns {
		names = append(names, activationPGQuote(c.Name))
	}
	predicate := ""
	if oldMigrationPrefix && table == "schema_migration" {
		predicate = " WHERE version<=37"
	}
	q := `SELECT to_jsonb(t)::text FROM (SELECT ` + strings.Join(names, ",") + ` FROM mail.` + activationPGQuote(table) + predicate + `) t ORDER BY to_jsonb(t)::text`
	rows, e := s.DB.QueryContext(ctx, q)
	if e != nil {
		t.Fatal(e)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var raw string
		if e = rows.Scan(&raw); e != nil {
			t.Fatal(e)
		}
		out = append(out, raw)
	}
	if e = rows.Err(); e != nil {
		t.Fatal(e)
	}
	return out
}
func activationPGSnapshot(t *testing.T, s Store, ctx context.Context) map[string]activationPGTable {
	t.Helper()
	out := map[string]activationPGTable{}
	for _, table := range activationPGTables(t, s, ctx) {
		cols := activationPGColumns(t, s, ctx, table)
		out[table] = activationPGTable{cols, activationPGRows(t, s, ctx, table, cols, false)}
	}
	return out
}
func activationPGChecksums(t *testing.T, s Store, ctx context.Context, n int) {
	t.Helper()
	rows, e := s.DB.QueryContext(ctx, `SELECT version,checksum FROM mail.schema_migration ORDER BY version`)
	if e != nil {
		t.Fatal(e)
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		var version int
		var sum string
		if e = rows.Scan(&version, &sum); e != nil {
			t.Fatal(e)
		}
		count++
		if version != count || version > n || sum != migrationChecksum(migrations[version-1]) {
			t.Fatal("schema prefix/checksum changed")
		}
	}
	if e = rows.Err(); e != nil || count != n {
		t.Fatal("incomplete migration count", e)
	}
}
func TestPostgreSQLIngressActivationUpgrade37PreservesAllOldData(t *testing.T) {
	s, ctx := activationPGDatabase(t)
	activationPGPrefix(t, s, ctx, 37)
	resource, p, a := activationPGPerson(t, s, ctx)
	draft := SetupDraft{Inbound: "direct", Domain: "example.com", Outbound: SetupOutbound{Provider: "direct"}, LimitsConfirmed: true, Limits: SetupLimits{AdditionalMailboxes: 2, Aliases: 10, MailboxBytes: 1 << 30, MessagesPerMinute: 10}}
	if _, e := s.SaveSetupDraft(ctx, a.Session, a.Owner, a.Group, 0, draft); e != nil {
		t.Fatal(e)
	}
	oldSources := []IngressReservation{}
	for i := 0; i < 2; i++ {
		source, generation := activationPGID(t), activationPGID(t)
		route := IngressRoute{Address: resource.DefaultAddress, MailboxID: resource.ID, OwnerAnchor: resource.OwnerAnchor, ClaimVersion: resource.Addresses[0].Version}
		fp, raw, e := IngressRoutesFingerprint([]IngressRoute{route})
		if e != nil {
			t.Fatal(e)
		}
		reservation := IngressReservation{SourceID: source, Generation: generation, IdentityFingerprint: strings.Repeat(fmt.Sprint(i+1), 64), CapacityBytes: 1 << 30}
		oldSources = append(oldSources, reservation)
		activationPGExec(t, s, ctx, `INSERT INTO mail.ingress_route_state(source_id,generation,revision,fingerprint,sequence,reserved_capacity_bytes,source_identity_fingerprint,observed_at) VALUES($1,$2,1,$3,2,$4,$5,clock_timestamp())`, source, generation, fp, reservation.CapacityBytes, reservation.IdentityFingerprint)
		binding := IngressBinding{SourceID: source, Generation: generation, Address: route.Address, MailboxID: route.MailboxID, OwnerAnchor: route.OwnerAnchor, ClaimVersion: route.ClaimVersion, FirstSequence: 1}
		activationPGExec(t, s, ctx, `INSERT INTO mail.ingress_binding(id,source_id,generation,address,claim_version,mailbox_id,owner_anchor,first_sequence) VALUES($1,$2,$3,$4,$5,$6,$7,1)`, binding.Key(), source, generation, binding.Address, binding.ClaimVersion, binding.MailboxID, binding.OwnerAnchor)
		activationPGExec(t, s, ctx, `INSERT INTO mail.ingress_route_operation(id,source_id,generation,expected_revision,fingerprint,routes,state,confirmed_at) VALUES($1,$2,$3,0,$4,$5,'confirmed',clock_timestamp())`, activationPGID(t), source, generation, fp, raw)
		o := IngressObservation{SourceID: source, Generation: generation, MessageID: fmt.Sprintf("old-copy-%d", i), MailboxID: resource.ID, OwnerAnchor: resource.OwnerAnchor, AcceptedAddress: route.Address, ClaimVersion: route.ClaimVersion, Sequence: 2, Bytes: 10, ETag: "old-etag", ReceivedAt: activationPGNow(t, s, ctx).Add(-time.Hour)}
		observed, e := json.Marshal(o)
		if e != nil {
			t.Fatal(e)
		}
		activationPGExec(t, s, ctx, `INSERT INTO mail.ingress_message(id,binding_id,source_id,generation,message_id,mailbox_id,observation,attempts,lease_token,lease_until,next_attempt) VALUES($1,$2,$3,$4,$5,$6,$7,3,$8,clock_timestamp()+interval '2 minutes',clock_timestamp()+interval '1 minute')`, o.Key(), binding.Key(), source, generation, o.MessageID, o.MailboxID, observed, activationPGID(t))
		activationPGExec(t, s, ctx, `INSERT INTO mail.ingress_poll(source_id,generation,cursor,route_revision,lease_token,lease_until,last_success,last_error,failure_count,last_attempt,next_poll,retry_after,last_interval_seconds) VALUES($1,$2,'old-exact-cursor',1,$3,clock_timestamp()+interval '2 minutes',clock_timestamp()-interval '1 hour','source-authentication',3,clock_timestamp()-interval '1 minute',clock_timestamp()+interval '4 minutes',clock_timestamp()+interval '1 minute',60)`, source, generation, activationPGID(t))
		activationPGExec(t, s, ctx, `INSERT INTO mail.ingress_observation(source_id,generation,subject_kind,subject_key,stage,category,count_unit,observations) VALUES($1,$2,'poll','poll','list','source-authentication','attempts',3)`, source, generation)
		if i == 0 {
			activationPGExec(t, s, ctx, `INSERT INTO mail.forward_source(source_id,generation,account_id,zone_id,delivery_domain) VALUES($1,$2,$3,$4,'forward.example.com')`, source, generation, strings.Repeat("1", 32), strings.Repeat("2", 32))
			activationPGExec(t, s, ctx, `INSERT INTO mail.forward_destination(binding_id,source_id,target,state,destination_id,issued_at,created_at) VALUES($1,$2,'old@forward.example.com','created',$3,clock_timestamp(),clock_timestamp())`, binding.Key(), source, strings.Repeat("3", 32))
			activationPGExec(t, s, ctx, `INSERT INTO mail.forward_rule(binding_id,source_id,address,state,rule_id,fingerprint,issued_at) VALUES($1,$2,$3,'created',$4,$5,clock_timestamp())`, binding.Key(), source, binding.Address, strings.Repeat("4", 32), strings.Repeat("5", 64))
		} else {
			activationPGExec(t, s, ctx, `INSERT INTO mail.cloudflare_rule(source_id,generation,address,worker,rule_id,fingerprint,observed_at) VALUES($1,$2,$3,'old-worker',$4,$5,clock_timestamp())`, source, generation, binding.Address, strings.Repeat("6", 32), strings.Repeat("7", 64))
			activationPGExec(t, s, ctx, `INSERT INTO mail.cloudflare_rule_operation(id,source_id,address,route_revision,action,result_id,result_fingerprint,state,lease_token,lease_until,issued_at,confirmed_at) VALUES($1,$2,$3,1,'create',$4,$5,'confirmed',$6,clock_timestamp()+interval '1 minute',clock_timestamp(),clock_timestamp())`, activationPGID(t), source, binding.Address, strings.Repeat("6", 32), strings.Repeat("7", 64), activationPGID(t))
		}
	}
	activationPGChecksums(t, s, ctx, 37)
	before := activationPGSnapshot(t, s, ctx)
	if len(before["mailbox_projection"].Rows) != 1 || p.Revision == "" || len(before["ingress_message"].Rows) != 2 || len(before["ingress_observation"].Rows) != 2 {
		t.Fatal("nonempty historical fixture not seeded")
	}
	migrateThrough(t, s, ctx, 39)
	activationPGChecksums(t, s, ctx, 39)
	newTables := []string{"ingress_source_activation", "ingress_source_staged_budget", "setup_verification_inbound", "ingress_activation_step", "ingress_admission", "setup_verification_inbound_proof", "setup_verification_public_ingress", "ingress_cutover_source", "ingress_switch_request", "ingress_switch_child", "ingress_switch_step", "ingress_switch_readback"}
	expectedTables := append([]string{}, newTables...)
	for table := range before {
		expectedTables = append(expectedTables, table)
	}
	sort.Strings(expectedTables)
	if !reflect.DeepEqual(activationPGTables(t, s, ctx), expectedTables) {
		t.Fatal("unexpected added/removed table")
	}
	extra := map[string]bool{"ingress_route_operation": true, "cloudflare_rule_operation": true, "forward_destination": true, "forward_rule": true}
	for table, old := range before {
		now := activationPGColumns(t, s, ctx, table)
		count := len(old.Columns)
		if extra[table] {
			count += 4
		}
		if len(now) != count || !reflect.DeepEqual(now[:len(old.Columns)], old.Columns) {
			t.Fatalf("historical column metadata changed: %s", table)
		}
		if !reflect.DeepEqual(activationPGRows(t, s, ctx, table, old.Columns, true), old.Rows) {
			t.Fatalf("historical rows/fields changed: %s", table)
		}
		if extra[table] {
			added := now[len(old.Columns):]
			if added[0].Name != "gate_version" || added[0].Type != "bigint" || !added[0].NotNull || added[0].Default != "0" || added[1].Name != "activation_step_id" || added[1].Type != "uuid" || added[1].NotNull || added[1].Default != "" || added[2].Name != "publication_probe_version" || added[2].Type != "bigint" || !added[2].NotNull || added[2].Default != "0" || added[3].Name != "cutover_step_id" || added[3].Type != "uuid" || added[3].NotNull || added[3].Default != "" {
				t.Fatal("new operation columns lack exact safe defaults", table)
			}
			var safe bool
			if e := s.DB.QueryRowContext(ctx, `SELECT COALESCE(bool_and(gate_version=0 AND activation_step_id IS NULL AND publication_probe_version=0 AND cutover_step_id IS NULL),false) FROM mail.`+activationPGQuote(table)).Scan(&safe); e != nil || !safe {
				t.Fatal("nonempty old operation received fabricated activation permission", table, e)
			}
		}
	}
	var legacy, staged, proven int
	if e := s.DB.QueryRowContext(ctx, `SELECT count(*) FILTER(WHERE policy='legacy-unverified'),count(*) FILTER(WHERE policy='staged'),count(*) FILTER(WHERE activated_at IS NOT NULL OR canary_id IS NOT NULL OR publication_handle IS NOT NULL OR publication_state<>'unobserved') FROM mail.ingress_source_activation`).Scan(&legacy, &staged, &proven); e != nil || legacy != 2 || staged != 0 || proven != 0 {
		t.Fatal("legacy data relabeled verified", e)
	}
	expectedCutover := map[string]map[string]any{}
	for _, original := range oldSources {
		expectedCutover[original.SourceID] = map[string]any{
			"source_id": original.SourceID, "generation": original.Generation,
			"mode": "unobserved", "domains": []any{}, "structural_fingerprint": nil,
			"provenance": "legacy-unverified", "observed_at": nil,
		}
	}
	actualCutover := map[string]map[string]any{}
	for _, raw := range activationPGRows(t, s, ctx, "ingress_cutover_source", activationPGColumns(t, s, ctx, "ingress_cutover_source"), false) {
		var row map[string]any
		if e := json.Unmarshal([]byte(raw), &row); e != nil {
			t.Fatal("invalid cutover backfill row", e)
		}
		id, ok := row["source_id"].(string)
		if !ok || actualCutover[id] != nil {
			t.Fatal("invalid or duplicate cutover backfill identity")
		}
		actualCutover[id] = row
	}
	if !reflect.DeepEqual(actualCutover, expectedCutover) {
		t.Fatal("legacy source cutover backfill changed identity or fabricated observation")
	}
	for _, table := range newTables[2:] {
		if table == "ingress_cutover_source" {
			continue
		}
		var count int
		if e := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM mail.`+activationPGQuote(table)).Scan(&count); e != nil || count != 0 {
			t.Fatal("new proof/effect history fabricated", table, e)
		}
	}
	stable := activationPGSnapshot(t, s, ctx)
	migrateThrough(t, s, ctx, 39)
	if !reflect.DeepEqual(stable, activationPGSnapshot(t, s, ctx)) {
		t.Fatal("repeated migration rewrote preserved history")
	}
	if e := s.Migrate(ctx); e != nil {
		t.Fatal(e)
	}
	activationPGChecksums(t, s, ctx, len(migrations))
	newSource := IngressReservation{SourceID: activationPGID(t), Generation: activationPGID(t), IdentityFingerprint: strings.Repeat("9", 64), CapacityBytes: 1 << 30}
	all := append(append([]IngressReservation{}, oldSources...), newSource)
	if e := s.ReserveIngressSources(ctx, 3<<30, all); e != nil {
		t.Fatal(e)
	}
	var policy string
	var outstanding int
	if e := s.DB.QueryRowContext(ctx, `SELECT a.policy,b.outstanding FROM mail.ingress_source_activation a JOIN mail.ingress_source_staged_budget b USING(source_id) WHERE source_id=$1`, newSource.SourceID).Scan(&policy, &outstanding); e != nil || policy != "staged" || outstanding != 0 {
		t.Fatal("new reservation not atomically staged", e)
	}
	stable = activationPGSnapshot(t, s, ctx)
	if e := s.ReserveIngressSources(ctx, 3<<30, all); e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(stable, activationPGSnapshot(t, s, ctx)) {
		t.Fatal("repeat reservation changed existing gate/history/budget")
	}
}

func activationPGProofCount(t *testing.T, f *activationPGFixture) int {
	t.Helper()
	var n int
	if e := f.s.DB.QueryRowContext(f.ctx, `SELECT count(*) FROM mail.setup_verification_inbound_proof`).Scan(&n); e != nil {
		t.Fatal(e)
	}
	return n
}
func activationPGBudget(t *testing.T, f *activationPGFixture) (int, int64) {
	t.Helper()
	var n int
	var raw int64
	if e := f.s.DB.QueryRowContext(f.ctx, `SELECT outstanding,raw_bytes FROM mail.ingress_source_staged_budget WHERE source_id=$1`, f.source).Scan(&n, &raw); e != nil {
		t.Fatal(e)
	}
	return n, raw
}
func (f *activationPGFixture) retain(t *testing.T, task IngressTask) {
	t.Helper()
	// Component caller stands for the trusted Consumer's already checked
	// absent/deleted+fsynced private raw; cloud object/metadata remains charged.
	if e := f.s.ReleaseIngressHeldRaw(f.ctx, task); e != nil {
		t.Fatal(e)
	}
	if e := f.s.ReleaseIngress(f.ctx, task, ""); e != nil {
		t.Fatal(e)
	}
	actual, e := f.s.IngressTask(f.ctx, task.ID)
	if e != nil || actual.Phase != "download" || actual.Error != "" || actual.NativeState != "" {
		t.Fatal("held copy changed task/ACK/native error", e)
	}
}
func activationPGBulkRetained(t *testing.T, f *activationPGFixture, count int) {
	t.Helper()
	// Bounded historical fixture, not a claimed source read: retained metadata
	// predating this arm carries no child and no native/public proof. This tests
	// the source-wide cap, independent of the current arm's lifetime count.
	type row struct {
		ID          string          `json:"id"`
		Message     string          `json:"message"`
		Observation json.RawMessage `json:"observation"`
	}
	data := make([]row, 0, count)
	prototype := f.observation(t, []byte("x"), "retained-prototype", 1000, false)
	prototype.ReceivedAt = f.prepare.StartedAt.Add(-time.Hour)
	prototype.ExpectedSHA256 = ""
	for i := 0; i < count; i++ {
		o := prototype
		o.MessageID = fmt.Sprintf("retained-before-arm-%04d", i)
		o.ETag = "etag-" + o.MessageID
		o.Sequence = int64(1000 + i)
		raw, e := json.Marshal(o)
		if e != nil {
			t.Fatal(e)
		}
		data = append(data, row{o.Key(), o.MessageID, raw})
	}
	encoded, e := json.Marshal(data)
	if e != nil {
		t.Fatal(e)
	}
	tx, e := f.s.DB.BeginTx(f.ctx, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	g, e := lockIngressGate(f.ctx, tx, f.source, f.generation)
	if e != nil {
		t.Fatal(e)
	}
	binding := IngressBinding{SourceID: f.source, Generation: f.generation, Address: f.resource.DefaultAddress, MailboxID: f.resource.ID, OwnerAnchor: f.resource.OwnerAnchor, ClaimVersion: f.resource.Addresses[0].Version, FirstSequence: 1}
	_, e = tx.ExecContext(f.ctx, `INSERT INTO mail.ingress_message(id,binding_id,source_id,generation,message_id,mailbox_id,observation) SELECT x.id,$2,$3,$4,x.message,$5,x.observation FROM jsonb_to_recordset($1::jsonb) AS x(id text,message text,observation jsonb)`, encoded, binding.Key(), f.source, f.generation, f.resource.ID)
	if e != nil {
		t.Fatal(e)
	}
	_, e = tx.ExecContext(f.ctx, `INSERT INTO mail.ingress_admission(task_id,source_id,generation,gate_version,state,reason) SELECT x.id,$2,$3,$4,'held','retained-prior-arm-fixture' FROM jsonb_to_recordset($1::jsonb) AS x(id text)`, encoded, f.source, f.generation, g.version)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = tx.ExecContext(f.ctx, `UPDATE mail.ingress_source_staged_budget SET outstanding=outstanding+$2 WHERE source_id=$1`, f.source, count); e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(); e != nil {
		t.Fatal(e)
	}
}
func TestPostgreSQLIngressActivationAdmissionCapsAndProofBeforeACK(t *testing.T) {
	f := activationPGNew(t, InboundExternalEML)
	selected := []IngressRoute{{Address: f.resource.DefaultAddress, MailboxID: f.resource.ID, OwnerAnchor: f.resource.OwnerAnchor, ClaimVersion: f.resource.Addresses[0].Version}}
	if _, e := f.s.StageSourceRoutes(f.ctx, f.source, f.generation, selected, nil); e == nil {
		t.Fatal("unarmed staged source published an ordinary route")
	}
	f.prepared(t)
	f.sourceRoute(t)
	raw, e := f.s.SetupVerificationInboundMessage(f.ctx, f.authority, f.request.OperationID)
	if e != nil || !bytes.Equal(raw, f.raw(t)) {
		t.Fatal("manual bytes not exact prepared material", e)
	}
	// Two declared 25 MiB source objects consume the raw reservation without
	// materializing them in the test. Releasing the absent local copy does not
	// erase the arm's cumulative candidate byte limit or retained metadata.
	for i := 0; i < 2; i++ {
		o := f.observation(t, []byte("x"), fmt.Sprintf("large-%d", i), int64(i+1), false)
		o.Bytes = 25 << 20
		o.ExpectedSHA256 = ""
		task := f.claimMessage(t, o)
		f.retain(t, task)
	}
	tooLarge := f.observation(t, []byte("x"), "large-over-cap", 3, false)
	tooLarge.Bytes = 25 << 20
	tooLarge.ExpectedSHA256 = ""
	if _, e = f.s.StageIngress(f.ctx, tooLarge); !errors.Is(e, ErrIngressStagedCapacity) {
		t.Fatal("cumulative 64 MiB arm cap was released/reused", e)
	}
	if _, e = f.s.IngressTask(f.ctx, tooLarge.Key()); e == nil {
		t.Fatal("capacity rejection left a partial accepted task")
	}
	for i := 0; i < 28; i++ {
		o := f.observation(t, []byte("x"), fmt.Sprintf("nonmatching-%d", i), int64(10+i), false)
		task := f.claimMessage(t, o)
		a, e := f.s.ChooseIngressCanary(f.ctx, task, bytes.NewReader([]byte("x")))
		if e != nil || a.State != "held" || a.Native || a.Download {
			t.Fatal("nonmatching copy escaped hold", e)
		}
		f.retain(t, task)
	}
	wrong := bytes.Replace(raw, []byte("ANAS inbound verification v1"), []byte("ordinary retained content v1"), 1)
	o := f.observation(t, wrong, "wrong-body", 40, false)
	task := f.claimMessage(t, o)
	a, e := f.s.ChooseIngressCanary(f.ctx, task, bytes.NewReader(wrong))
	if e != nil || a.State != "held" || a.Native || !a.DiscardRaw {
		t.Fatal("wrong challenge acquired native permission", e)
	}
	if _, e = f.s.AdvanceIngress(f.ctx, task, "native", ingressHash(string(wrong)), ""); e == nil {
		t.Fatal("held copy advanced to native")
	}
	f.retain(t, task)
	before, rawBefore := activationPGBudget(t, f)
	if before != 31 || rawBefore != 0 {
		t.Fatal("held accounting lost metadata or retained local raw")
	}
	if _, e = f.s.StageIngress(f.ctx, o); e != nil {
		t.Fatal(e)
	}
	if n, b := activationPGBudget(t, f); n != before || b != rawBefore {
		t.Fatal("duplicate immutable task double charged")
	}
	good := f.observation(t, raw, "matching-body", 41, false)
	if _, e = f.s.StageIngress(f.ctx, good); e != nil {
		t.Fatal(e)
	}
	over := f.observation(t, []byte("x"), "candidate-thirty-three", 42, false)
	if _, e = f.s.StageIngress(f.ctx, over); !errors.Is(e, ErrIngressStagedCapacity) {
		t.Fatal("32 candidate cap not atomic", e)
	}
	if _, e = f.s.IngressTask(f.ctx, over.Key()); e == nil {
		t.Fatal("rejected candidate survived rollback")
	}
	task, e = f.s.ClaimIngress(f.ctx, f.source)
	if e != nil || task.ID != good.Key() {
		t.Fatal("held copies starved exact matching candidate", e)
	}
	task = f.native(t, task, raw)
	observation := f.nativeObservation(t, task, "stored")
	foreign := observation
	foreign.ID = strings.Repeat("f", 64)
	if e = f.s.RecordIngressCanaryDelivery(f.ctx, task, foreign); e == nil {
		t.Fatal("foreign native receipt accepted")
	}
	staleLease := task
	staleLease.Lease = activationPGID(t)
	if e = f.s.RecordIngressCanaryDelivery(f.ctx, staleLease, observation); e == nil {
		t.Fatal("unknown native task lease accepted")
	}
	activationPGExec(t, f.s, f.ctx, `CREATE FUNCTION mail.reject_t119_proof() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'T119 deterministic proof write failure'; END $$; CREATE TRIGGER reject_t119_proof BEFORE INSERT ON mail.setup_verification_inbound_proof FOR EACH ROW EXECUTE FUNCTION mail.reject_t119_proof()`)
	if e = f.s.RecordIngressCanaryDelivery(f.ctx, task, observation); e == nil {
		t.Fatal("injected proof write was ignored")
	}
	if activationPGProofCount(t, f) != 0 {
		t.Fatal("failed proof transaction left a row")
	}
	if _, e = f.s.AdvanceIngress(f.ctx, task, "ack", task.SHA256, "stored"); e == nil {
		t.Fatal("ACK escaped failed durable proof")
	}
	activationPGExec(t, f.s, f.ctx, `DROP TRIGGER reject_t119_proof ON mail.setup_verification_inbound_proof; DROP FUNCTION mail.reject_t119_proof()`)
	observation = f.nativeObservation(t, task, "stored")
	if e = f.s.RecordIngressCanaryDelivery(f.ctx, task, observation); e != nil {
		t.Fatal(e)
	}
	if e = f.s.RecordIngressCanaryDelivery(f.ctx, task, observation); e != nil || activationPGProofCount(t, f) != 1 {
		t.Fatal("same receipt not idempotent", e)
	}
	changed := f.nativeObservation(t, task, "processed")
	if e = f.s.RecordIngressCanaryDelivery(f.ctx, task, changed); e == nil {
		t.Fatal("conflicting native outcome overwrote proof")
	}
	var savedLease, savedTask, savedState string
	if e = f.s.DB.QueryRowContext(f.ctx, `SELECT original_lease::text,task_id,native_state FROM mail.setup_verification_inbound_proof WHERE canary_id=$1`, f.prepare.CanaryID).Scan(&savedLease, &savedTask, &savedState); e != nil || savedLease != task.Lease || savedTask != task.ID || savedState != "stored" {
		t.Fatal("proof lost original receipt/lease", e)
	}
	complete := f.complete(t, task, "stored")
	if complete.Phase != "complete" {
		t.Fatal("normal original task did not complete")
	}
	rebuilt := Store{DB: f.s.DB}
	view, e := rebuilt.SetupVerificationInboundHistory(f.ctx, f.authority, f.request.OperationID)
	if e != nil || !view.SourceChainVerified || view.PublicPathVerified || view.NativeState != "stored" || view.Enabled || activationPGHas(view.PermittedActions, "activate") || activationPGHas(view.PermittedActions, "download-message") {
		t.Fatal("source/native-only proof became public activation", e)
	}
	// The new Store instance uses the same PG; this is a durability check, not
	// a claim that PostgreSQL or the host process was actually restarted.
	n, _ := activationPGBudget(t, f)
	activationPGBulkRetained(t, f, IngressStagedMaximum-1-n)
	n, b := activationPGBudget(t, f)
	if n != 4095 || b != 0 {
		t.Fatal("historical fixture cap precondition")
	}
	one := f.observation(t, []byte("x"), "aggregate-last-a", 10000, false)
	two := f.observation(t, []byte("x"), "aggregate-last-b", 10001, false)
	start := make(chan struct{})
	out := make(chan error, 2)
	var wg sync.WaitGroup
	for _, x := range []IngressObservation{one, two} {
		wg.Add(1)
		go func(o IngressObservation) { defer wg.Done(); <-start; _, e := f.s.StageIngress(f.ctx, o); out <- e }(x)
	}
	close(start)
	wg.Wait()
	close(out)
	wins, full := 0, 0
	for e := range out {
		if e == nil {
			wins++
		} else if errors.Is(e, ErrIngressStagedCapacity) {
			full++
		} else {
			t.Fatal(e)
		}
	}
	if wins != 1 || full != 1 {
		t.Fatal("source-wide final slot not serialized")
	}
	n, b = activationPGBudget(t, f)
	if n != 4096 || b != 0 {
		t.Fatal("source-wide cap/accounting exceeded")
	}
	var charged, rows int
	if e = f.s.DB.QueryRowContext(f.ctx, `SELECT count(*) FILTER(WHERE charged),count(*) FROM mail.ingress_admission WHERE source_id=$1`, f.source).Scan(&charged, &rows); e != nil || charged != 4096 || rows != 4097 {
		t.Fatal("charged records do not match source-wide counter", e)
	}
	reservation := IngressReservation{SourceID: f.source, Generation: f.generation, IdentityFingerprint: strings.Repeat("a", 64), CapacityBytes: 1 << 30}
	if e = f.s.ReserveIngressSources(f.ctx, 1<<30, []IngressReservation{reservation}); e != nil {
		t.Fatal(e)
	}
	if n, _ = activationPGBudget(t, f); n != 4096 {
		t.Fatal("normal reservation reset retained budget")
	}
	reservation.Generation = activationPGID(t)
	if e = f.s.ReserveIngressSources(f.ctx, 1<<30, []IngressReservation{reservation}); e == nil {
		t.Fatal("generation reuse discarded old held source history")
	}
	if activationPGProofCount(t, f) != 1 {
		t.Fatal("held metadata fabricated more native proofs")
	}
}

func (f *activationPGFixture) publicRule(t *testing.T) {
	t.Helper()
	c := f.claim(t, "public-rule")
	at := activationPGNow(t, f.s, f.ctx)
	r := IngressActivationExternalResult{SourceID: f.source, Generation: f.generation, Action: c.Action, Address: c.Target.Address, StartedAt: c.StartedAt, CheckedAt: at, NotApplicable: true}
	// Self-managed relay has no provider rule in the actual local ledger. This
	// records applicability; it is neither a public observation nor an effect.
	v, e := f.s.FinishIngressActivationStep(f.ctx, f.authority, c, r, f.host(t, c))
	if e != nil {
		t.Fatal(e)
	}
	f.view = v
}
func (f *activationPGFixture) public(t *testing.T, c SetupVerificationInboundClaim) sourceproof.PublicObservation {
	t.Helper()
	scope, e := f.s.SetupVerificationInboundPublicScope(f.ctx, f.authority, c)
	if e != nil {
		t.Fatal(e)
	}
	at := activationPGNow(t, f.s, f.ctx)
	_, out := activationPublicFixture(sourceproof.PathSelfManagedRelay, at)
	out.Scope = scope
	out.StartedAt = at
	out.CheckedAt = at
	out.ExpiresAt = at.Add(time.Minute)
	out.DNS.Fact = sourceproof.Fact{State: "observed", StartedAt: at, CheckedAt: at, ExpiresAt: out.ExpiresAt}
	return out
}
func (f *activationPGFixture) publication(t *testing.T, c SetupVerificationInboundClaim) application.MailPublicationBindingResult {
	t.Helper()
	host := f.host(t, c)
	checked := host.CheckedAt
	// Core reads the verification first and stamps the binding afterwards.
	host.CheckedAt = checked.Add(-time.Millisecond)
	expires := checked.Add(time.Minute)
	return application.MailPublicationBindingResult{Schema: "anas.mail-publication-binding/v1", State: "complete", Reason: "bound", CheckedAt: checked, ExpiresAt: &expires, Handle: "mpb-" + strings.Repeat("c", 64), Binding: host.Binding, Verification: &host}
}
func TestPostgreSQLIngressActivationPublicOnceAndRestoredAuthorityFence(t *testing.T) {
	f := activationPGNew(t, InboundAutomaticPublic)
	f.prepared(t)
	f.sourceRoute(t)
	f.publicRule(t)
	if _, e := f.s.SetupVerificationInboundMessage(f.ctx, f.authority, f.request.OperationID); e == nil {
		t.Fatal("automatic challenge exposed through manual download")
	}
	c := f.claim(t, "public-send")
	before := f.public(t, c)
	denied := before
	denied.DNS.Fact.State = "unknown"
	denied.DNS.Fact.Reason = "public-dns-unconfirmed"
	if _, e := f.s.BeginSetupVerificationPublicSend(f.ctx, f.authority, c, denied, f.host(t, c)); e == nil {
		t.Fatal("public unknown authorized SMTP intent")
	}
	var count int
	if e := f.s.DB.QueryRowContext(f.ctx, `SELECT count(*) FROM mail.setup_verification_public_ingress`).Scan(&count); e != nil || count != 0 {
		t.Fatal("failed pre-observation created an effect", e)
	}
	dispatch, e := f.s.BeginSetupVerificationPublicSend(f.ctx, f.authority, c, before, f.host(t, c))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.BeginSetupVerificationPublicSend(f.ctx, f.authority, c, before, f.host(t, c)); e == nil {
		t.Fatal("one public SMTP intent acquired twice")
	}
	// Real SMTP clocks carry nanoseconds that PostgreSQL drops.
	started := activationPGNow(t, f.s, f.ctx).Add(123 * time.Nanosecond)
	finished := activationPGNow(t, f.s, f.ctx).Add(321 * time.Nanosecond)
	result := SetupVerificationPublicSMTPResult{State: "accepted", Reason: "public-mx-accepted", Stage: "ack", SMTPCode: 250, Bytes: int64(len(dispatch.Raw)), StartedAt: started, FinishedAt: finished}
	if e = f.s.RecordSetupVerificationPublicSMTP(f.ctx, dispatch, result); e != nil {
		t.Fatal(e)
	}
	if e = f.s.RecordSetupVerificationPublicSMTP(f.ctx, dispatch, result); e != nil {
		t.Fatal("same actual response not idempotent", e)
	}
	other := result
	other.State = "unknown"
	other.Reason = "public-smtp-outcome-unknown"
	other.SMTPCode = 0
	if e = f.s.RecordSetupVerificationPublicSMTP(f.ctx, dispatch, other); e == nil {
		t.Fatal("conflicting SMTP response replaced original bytes")
	}
	after := f.public(t, c)
	if _, e = f.s.CompleteSetupVerificationPublicSend(f.ctx, f.authority, dispatch, after, f.host(t, c)); e != nil {
		t.Fatal(e)
	}
	v := f.current(t)
	if v.SourceChainVerified || v.PublicPathVerified || activationPGHas(v.PermittedActions, "activate") || activationPGHas(v.PermittedActions, "public-send") {
		t.Fatal("DATA250 fabricated source/public completion or a replay action")
	}
	if _, e = f.s.ClaimSetupVerificationInbound(f.ctx, f.authority, f.request.OperationID, v.Version, v.GateVersion, "public-send", InboundAutomaticPublic); e == nil {
		t.Fatal("recorded public step was rearmed")
	}
	raw := append([]byte{}, dispatch.Raw...)
	o := f.observation(t, raw, "actual-recipient-copy-opaque-id", 1, true)
	if o.Origin.EventID == o.MessageID {
		t.Fatal("fixture collapsed entry-event and recipient-message identity")
	}
	task := f.claimMessage(t, o)
	task = f.native(t, task, raw)
	native := f.nativeObservation(t, task, "stored")
	if e = f.s.RecordIngressCanaryDelivery(f.ctx, task, native); e != nil {
		t.Fatal(e)
	}
	task = f.complete(t, task, "stored")
	v = f.current(t)
	if !v.SourceChainVerified || v.PublicPathVerified || !activationPGHas(v.PermittedActions, "activate") || activationPGHas(v.PermittedActions, "public-send") {
		t.Fatal("exact durable original chain not reflected separately", v.State)
	}
	activate := f.claim(t, "activate")
	reads := f.read(t, activate)
	public := f.public(t, activate)
	binding := f.publication(t, activate)
	wrong := binding
	wrong.Handle = "mpb-" + strings.Repeat("e", 63)
	if _, e = f.s.ActivateSetupVerificationInbound(f.ctx, f.authority, activate, reads, public, wrong); e == nil {
		t.Fatal("unknown publication binding accepted")
	}
	missing := public
	missing.DNS.Fact.State = "unknown"
	missing.DNS.Fact.Reason = "public-dns-unconfirmed"
	if _, e = f.s.ActivateSetupVerificationInbound(f.ctx, f.authority, activate, reads, missing, binding); e == nil {
		t.Fatal("final public observation omitted")
	}
	v, e = f.s.ActivateSetupVerificationInbound(f.ctx, f.authority, activate, reads, public, binding)
	if e != nil || !v.SourceChainVerified || !v.PublicPathVerified || v.State != "activated" || v.Enabled || len(v.PermittedActions) != 0 {
		t.Fatal("full original chain did not produce only source activation", e)
	}
	if _, e = f.s.CancelSetupVerificationInbound(f.ctx, f.authority, f.request.OperationID, v.GateVersion); e == nil {
		t.Fatal("closed activated history allowed canary cancellation")
	}
	// Global first-enable is a different producer. E never changes it.
	base, e := f.s.SetupVerification(f.ctx, f.authority, f.request.OperationID)
	if e != nil || base.Enabled || base.CanEnable {
		t.Fatal("source gate became whole tutorial enable", e)
	}
	claims, e := f.s.IngressPublicationClaims(f.ctx)
	if e != nil || len(claims) != 1 {
		t.Fatal("actual activated runtime claim missing", e)
	}
	stamp, e := f.s.IngressPublicationStamp(f.ctx, f.source, f.generation)
	if e != nil || stamp.ProbeVersion != claims[0].ProbeVersion {
		t.Fatal("current machine stamp missing", e)
	}
	routes := []IngressRoute{{Address: f.resource.DefaultAddress, MailboxID: f.resource.ID, OwnerAnchor: f.resource.OwnerAnchor, ClaimVersion: f.resource.Addresses[0].Version}}
	op, e := f.s.StageSourceRoutes(f.ctx, f.source, f.generation, routes, nil)
	if e != nil {
		t.Fatal(e)
	}
	probe := binding
	probe.Verification = nil
	probe.CheckedAt = activationPGNow(t, f.s, f.ctx)
	until := probe.CheckedAt.Add(time.Minute)
	probe.ExpiresAt = &until
	if e = f.s.RecordIngressPublicationObservation(f.ctx, claims[0], probe); e != nil {
		t.Fatal(e)
	}
	if e = f.s.IssueSourceRoutes(f.ctx, op); e == nil {
		t.Fatal("staged operation reused a different machine observation version")
	}
	if e = f.s.RecordIngressPublicationObservation(f.ctx, claims[0], probe); e == nil {
		t.Fatal("old machine observation overwrote newer probe version")
	}
	// An original terminal run does not revoke an already closed activation.
	gateBefore, e := f.s.IngressGateVersion(f.ctx, f.source, f.generation)
	if e != nil {
		t.Fatal(e)
	}
	if e = f.s.FailSetupVerification(f.ctx, f.originalHostClaim, "authorization-changed"); e != nil {
		t.Fatal(e)
	}
	gateAfter, e := f.s.IngressGateVersion(f.ctx, f.source, f.generation)
	if e != nil || gateAfter != gateBefore {
		t.Fatal("terminal historical run changed closed activated gate", e)
	}
	var revoked *time.Time
	if e = f.s.DB.QueryRowContext(f.ctx, `SELECT revoked_at FROM mail.setup_verification_inbound WHERE id=$1`, f.prepare.CanaryID).Scan(&revoked); e != nil || revoked != nil {
		t.Fatal("closed activation retroactively revoked", e)
	}
	proofBefore := activationPGRows(t, f.s, f.ctx, "setup_verification_inbound_proof", activationPGColumns(t, f.s, f.ctx, "setup_verification_inbound_proof"), false)
	// Explicit restored-metadata model: the live PostgreSQL clock/epoch is not
	// changed. Populate old persisted epochs, then run normal startup Migrate.
	activationPGExec(t, f.s, f.ctx, `UPDATE mail.runtime_start SET postgres_started_at=pg_postmaster_start_time()-interval '1 second'; UPDATE mail.ingress_source_activation SET activated_postgres_at=pg_postmaster_start_time()-interval '1 second' WHERE policy='activated'`)
	if e = f.s.Migrate(f.ctx); e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.SetupVerificationInboundHistory(f.ctx, f.authority, f.request.OperationID); e == nil {
		t.Fatal("restored old administrator session remained admitted")
	}
	claims, e = f.s.IngressPublicationClaims(f.ctx)
	if e != nil || len(claims) != 0 {
		t.Fatal("restored activation gained automatic machine recapture", e)
	}
	if _, e = f.s.IngressPublicationStamp(f.ctx, f.source, f.generation); e == nil {
		t.Fatal("old PG activation stamp remained publishable")
	}
	if _, e = f.s.StageSourceRoutes(f.ctx, f.source, f.generation, routes, nil); e == nil {
		t.Fatal("old restored activation authorized a new route")
	}
	now := activationPGNow(t, f.s, f.ctx)
	_, cookie, e := f.s.AdmitSession(f.ctx, VerifiedLogin{OwnerAnchor: f.authority.Owner, Issuer: "https://identity.example.com", SID: activationPGID(t), AuthenticatedAt: now, Expires: now.Add(time.Hour)})
	if e != nil {
		t.Fatal(e)
	}
	fresh := f.authority
	fresh.Session = cookie
	history, e := f.s.SetupVerificationInboundHistory(f.ctx, fresh, f.request.OperationID)
	if e != nil || history.CanaryID != f.prepare.CanaryID || !history.SourceChainVerified || history.Enabled || len(history.PermittedActions) != 0 || !history.RequiresRevalidation {
		t.Fatal("new administrator session revived old canary authority", e)
	}
	if !reflect.DeepEqual(proofBefore, activationPGRows(t, f.s, f.ctx, "setup_verification_inbound_proof", activationPGColumns(t, f.s, f.ctx, "setup_verification_inbound_proof"), false)) {
		t.Fatal("restored authorization fencing rewrote trusted original delivery history")
	}
	actual, e := f.s.IngressTask(f.ctx, task.ID)
	if e != nil || actual.Phase != "complete" || actual.Observation.MailboxID != task.Observation.MailboxID || actual.Observation.Origin == nil || !actual.Observation.Origin.Equal(*o.Origin) {
		t.Fatal("completed original task changed across authorization fence", e)
	}
}

func activationPGDedicated(t *testing.T, ctx context.Context) (Store, int) {
	t.Helper()
	raw, e := os.ReadFile(os.Getenv("MAIL_STORE_TEST_CONFIG"))
	if e != nil {
		t.Fatal("private PG config unavailable")
	}
	var cfg struct {
		DSN string `json:"dsn"`
	}
	if json.Unmarshal(raw, &cfg) != nil || cfg.DSN == "" {
		t.Fatal("private PG config invalid")
	}
	db, e := sql.Open("pgx", cfg.DSN)
	if e != nil {
		t.Fatal("dedicated fixture connection failed")
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	t.Cleanup(func() { db.Close() })
	var name string
	var pid int
	if e = db.QueryRowContext(ctx, `SELECT current_database(),pg_backend_pid()`).Scan(&name, &pid); e != nil || name != "anas_mail_model_1025" || pid < 1 {
		t.Fatal("dedicated model connection identity invalid")
	}
	return Store{DB: db}, pid
}
func activationPGBlockedBy(t *testing.T, s Store, ctx context.Context, waiter, blocker int) {
	t.Helper()
	bounded, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		var blocked bool
		if e := s.DB.QueryRowContext(bounded, `SELECT $2=ANY(pg_blocking_pids($1))`, waiter, blocker).Scan(&blocked); e != nil {
			t.Fatal("actual PostgreSQL blocking proof unavailable", e)
		}
		if blocked {
			return
		}
		select {
		case <-bounded.Done():
			t.Fatal("expected exact PostgreSQL blocker was not observed")
		case <-tick.C:
		}
	}
}
func TestPostgreSQLIngressActivationTerminalTriggerSerializesConsumer(t *testing.T) {
	f := activationPGNew(t, InboundExternalEML)
	ctx, cancel := context.WithCancel(f.ctx)
	defer cancel()
	f.ctx = ctx
	f.prepared(t)
	f.sourceRoute(t)
	raw := f.raw(t)
	o := f.observation(t, raw, "concurrent-native-copy", 1, false)
	task := f.claimMessage(t, o)
	task = f.native(t, task, raw)
	observation := f.nativeObservation(t, task, "stored")
	native, nativePID := activationPGDedicated(t, ctx)
	negative, negativePID := activationPGDedicated(t, ctx)
	guard, e := f.s.DB.BeginTx(ctx, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer guard.Rollback()
	var guardPID int
	if e = guard.QueryRowContext(ctx, `SELECT pg_backend_pid()`).Scan(&guardPID); e != nil {
		t.Fatal(e)
	}
	key := "t119-proof-commit-" + activationPGID(t)
	if _, e = guard.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, key); e != nil {
		t.Fatal(e)
	}
	activationPGExec(t, f.s, ctx, `CREATE FUNCTION mail.pause_t119_native_proof() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN PERFORM pg_advisory_xact_lock(hashtextextended(TG_ARGV[0],0)); RETURN NEW; END $$`)
	activationPGExec(t, f.s, ctx, `CREATE TRIGGER pause_t119_native_proof BEFORE INSERT ON mail.setup_verification_inbound_proof FOR EACH ROW EXECUTE FUNCTION mail.pause_t119_native_proof('`+key+`')`)
	initialGate, e := f.s.IngressGateVersion(ctx, f.source, f.generation)
	if e != nil {
		t.Fatal(e)
	}
	nativeDone := make(chan error, 1)
	negativeDone := make(chan error, 1)
	go func() { nativeDone <- native.RecordIngressCanaryDelivery(ctx, task, observation) }()
	// This first real blocker proves Record has reached its proof INSERT while
	// holding its production source/target/child/task locks; no sleep assumption.
	activationPGBlockedBy(t, f.s, ctx, nativePID, guardPID)
	go func() {
		negativeDone <- negative.FailSetupVerification(ctx, f.originalHostClaim, "authorization-changed")
	}()
	// Fail owns the B run and is committing its deferred trigger. It must wait
	// on the actual Consumer source lock. Consumer must never wait on that run.
	activationPGBlockedBy(t, f.s, ctx, negativePID, nativePID)
	if e = guard.Commit(); e != nil {
		t.Fatal(e)
	}
	select {
	case e = <-nativeDone:
		if e != nil {
			t.Fatal("actual native proof transaction failed", e)
		}
	case <-ctx.Done():
		t.Fatal("consumer did not finish")
	}
	select {
	case e = <-negativeDone:
		if e != nil {
			t.Fatal("actual terminal transaction failed", e)
		}
	case <-ctx.Done():
		t.Fatal("terminal trigger did not finish")
	}
	activationPGExec(t, f.s, ctx, `DROP TRIGGER pause_t119_native_proof ON mail.setup_verification_inbound_proof; DROP FUNCTION mail.pause_t119_native_proof()`)
	var revoked, proved *time.Time
	var childState string
	if e = f.s.DB.QueryRowContext(ctx, `SELECT revoked_at,source_proof_at,state FROM mail.setup_verification_inbound WHERE id=$1`, f.prepare.CanaryID).Scan(&revoked, &proved, &childState); e != nil || revoked == nil || proved == nil || childState != "source-verified" || activationPGProofCount(t, f) != 1 {
		t.Fatal("terminal update erased actual already-started native evidence", e)
	}
	afterGate, e := f.s.IngressGateVersion(ctx, f.source, f.generation)
	if e != nil || afterGate != initialGate+1 {
		t.Fatal("first terminal revocation did not increment gate exactly once", e)
	}
	if e = f.s.FailSetupVerification(ctx, f.originalHostClaim, "authorization-changed"); e != nil {
		t.Fatal(e)
	}
	if gate, e := f.s.IngressGateVersion(ctx, f.source, f.generation); e != nil || gate != afterGate {
		t.Fatal("repeated terminalization incremented canary gate", e)
	}
	v := f.current(t)
	if !v.SourceChainVerified || v.PublicPathVerified || !v.RequiresRevalidation || v.Enabled || activationPGHas(v.PermittedActions, "activate") || activationPGHas(v.PermittedActions, "source-route") || !activationPGHas(v.PermittedActions, "close-source-route") {
		t.Fatal("terminal historical view revived publish authority or stranded shrink path")
	}
	task = f.complete(t, task, "stored")
	if task.Phase != "complete" || activationPGProofCount(t, f) != 1 {
		t.Fatal("old accepted exact task could not finish after revocation")
	}
	routes := []IngressRoute{{Address: f.resource.DefaultAddress, MailboxID: f.resource.ID, OwnerAnchor: f.resource.OwnerAnchor, ClaimVersion: f.resource.Addresses[0].Version}}
	if _, e = f.s.StageSourceRoutes(ctx, f.source, f.generation, routes, nil); e == nil {
		t.Fatal("terminal canary authority authorized a new publication")
	}
}
