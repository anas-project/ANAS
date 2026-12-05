// TEST_CASES: MAILMOD-T-120
// New schema39 PostgreSQL contracts, not an external cutover acceptance test.
// Each top-level function needs its OWN fresh anas_mail_model_1025 and random
// role, private 0600 configuration, 90s fixture context / 120s test / 150s owner.
// Core, directory, source and provider observations below are explicit typed
// component inputs. SQL/transactions/locks/COMMIT are real PostgreSQL. No LDAP,
// provider HTTP, source write, SMTP, host restart or physical restore is run.
package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/modules/mail/identity"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

func switchPGDatabase(t *testing.T) (Store, context.Context) {
	t.Helper()
	if os.Getenv("MAIL_INGRESS_SWITCH_TEST") != "1" {
		t.Skip("requires dedicated fresh T120 schema39 PostgreSQL fixture; not runtime acceptance")
	}
	db, ctx := testDatabase(t)
	var name string
	var absent bool
	if e := db.QueryRowContext(ctx, `SELECT current_database(),to_regnamespace('mail') IS NULL`).Scan(&name, &absent); e != nil || name != "anas_mail_model_1025" || !absent || len(migrations) < 39 {
		t.Fatal("T120 requires absent mail schema, model database and exact schema39")
	}
	return Store{DB: db}, ctx
}
func switchPGOperation(t *testing.T) string {
	t.Helper()
	return "verify-" + strings.ReplaceAll(activationPGID(t), "-", "")
}
func switchPGRoutes(r identity.MailboxResource) []IngressRoute {
	out := []IngressRoute{}
	for _, a := range r.Addresses {
		out = append(out, IngressRoute{Address: a.Address, MailboxID: r.ID, OwnerAnchor: r.OwnerAnchor, ClaimVersion: a.Version})
	}
	return out
}
func switchPGPerson(t *testing.T, s Store, ctx context.Context) (identity.MailboxResource, Projection, SetupVerificationAuthority) {
	t.Helper()
	r, p, a := activationPGPerson(t, s, ctx)
	for i := 0; i < 6; i++ {
		id := activationPGID(t)
		r.Addresses = append(r.Addresses, identity.AddressResource{Address: fmt.Sprintf("alias%d-%s@example.com", i, strings.ReplaceAll(r.ID, "-", "")), Kind: "alias", State: "active", Version: id, OperationID: id, OperationState: "complete"})
	}
	r.Version = activationPGID(t)
	var e error
	p, e = s.StageMailbox(ctx, r, p.Revision)
	if e != nil {
		t.Fatal(e)
	}
	p, e = s.ConfirmMailbox(ctx, r.ID, p.Revision, p.Fingerprint)
	if e != nil {
		t.Fatal(e)
	}
	return r, p, a
}

// This is a historical SQL37 route fixture, before E's migration backfill. It
// preserves old provenance; it never marks a new source as activated by SQL.
func switchPGSeedLegacyRoute(t *testing.T, s Store, ctx context.Context, source, generation string, r identity.MailboxResource) {
	t.Helper()
	routes := switchPGRoutes(r)
	fp, raw, e := IngressRoutesFingerprint(routes)
	if e != nil {
		t.Fatal(e)
	}
	activationPGExec(t, s, ctx, `INSERT INTO mail.ingress_route_state(source_id,generation,revision,fingerprint,sequence,reserved_capacity_bytes,source_identity_fingerprint,observed_at)VALUES($1,$2,1,$3,2,$4,$5,clock_timestamp())`, source, generation, fp, int64(1<<30), strings.Repeat("a", 64))
	for _, route := range routes {
		b := forwardBinding(source, generation, route)
		activationPGExec(t, s, ctx, `INSERT INTO mail.ingress_binding(id,source_id,generation,address,claim_version,mailbox_id,owner_anchor,first_sequence)VALUES($1,$2,$3,$4,$5,$6,$7,1)`, b.Key(), source, generation, route.Address, route.ClaimVersion, route.MailboxID, route.OwnerAnchor)
	}
	activationPGExec(t, s, ctx, `INSERT INTO mail.ingress_route_operation(id,source_id,generation,expected_revision,fingerprint,routes,state,confirmed_at)VALUES($1,$2,$3,0,$4,$5,'confirmed',clock_timestamp())`, activationPGID(t), source, generation, fp, raw)
}

type switchPGFixture struct {
	*activationPGFixture
	from, fromGeneration, provider     string
	fromDescription, targetDescription IngressSwitchSource
}

// The target prerequisite is built through actual E Store methods, including
// durable source/native proof and Activate. Typed external inputs are fixtures,
// not evidence of real provider/public-MX/native execution.
func switchPGNew(t *testing.T, provider string) *switchPGFixture {
	t.Helper()
	s, ctx := switchPGDatabase(t)
	activationPGPrefix(t, s, ctx, 37)
	r, p, a := switchPGPerson(t, s, ctx)
	from, fg := activationPGID(t), activationPGID(t)
	switchPGSeedLegacyRoute(t, s, ctx, from, fg, r)
	if e := s.Migrate(ctx); e != nil {
		t.Fatal(e)
	}
	f := &activationPGFixture{s: s, ctx: ctx, authority: a, resource: r, projection: p, source: activationPGID(t), generation: activationPGID(t)}
	draft := SetupDraft{Inbound: provider, Domain: "example.com", SourceURL: "https://source.example.com", IngressSecretRef: "secrets.MAIL_INGRESS_SOURCES", Outbound: SetupOutbound{Provider: "direct"}, LimitsConfirmed: true, Limits: SetupLimits{AdditionalMailboxes: 2, Aliases: 10, MailboxBytes: 1 << 30, MessagesPerMinute: 10, CloudBytes: 1 << 30, DeliveredDays: 7}}
	state, e := s.SaveSetupDraft(ctx, a.Session, a.Owner, a.Group, 0, draft)
	if e != nil {
		t.Fatal(e)
	}
	reservations := []IngressReservation{{SourceID: from, Generation: fg, IdentityFingerprint: strings.Repeat("a", 64), CapacityBytes: 1 << 30}, {SourceID: f.source, Generation: f.generation, IdentityFingerprint: strings.Repeat("b", 64), CapacityBytes: 1 << 30}}
	if e = s.ReserveIngressSources(ctx, 2<<30, reservations); e != nil {
		t.Fatal(e)
	}
	f.request = SetupVerificationRequest{OperationID: switchPGOperation(t), Revision: state.Revision, SourceID: f.source, MailboxID: r.ID, Address: r.DefaultAddress, Effects: []SetupVerificationConsent{{Kind: "inbound-canary", Sender: r.DefaultAddress, Recipient: r.DefaultAddress, StimulusMode: InboundAutomaticPublic}}}
	v, created, e := s.StartSetupVerification(ctx, a, f.request)
	if e != nil || !created {
		t.Fatal("E prerequisite Start", e)
	}
	claim, e := s.ClaimSetupVerification(ctx, a, f.request.OperationID, v.Version)
	if e != nil {
		t.Fatal(e)
	}
	f.originalHostClaim = claim
	host := verificationTestResult(activationPGNow(t, s, ctx))
	host.Binding.Limits.Domains = []string{"example.com"}
	host.Binding.IngressCapacityBytes = 2 << 30
	host.Binding.Sources = []application.MailVerificationSource{{ID: from, Generation: fg, Provider: "cloud-relay", Mode: "draining", Origin: "https://old-source.example.com", Domains: []string{"example.com"}, CapacityBytes: 1 << 30, DeliveredDays: 7}, {ID: f.source, Generation: f.generation, Provider: provider, Mode: "active", Origin: draft.SourceURL, Domains: []string{"example.com"}, CapacityBytes: 1 << 30, DeliveredDays: 7}}
	f.binding = host
	if v, e = s.RecordSetupVerificationBinding(ctx, a, claim, host); e != nil || v.State != "waiting-producers" {
		t.Fatal("E prerequisite binding", e)
	}
	f.prepared(t)
	f.sourceRoute(t)
	sf := &switchPGFixture{activationPGFixture: f, from: from, fromGeneration: fg, provider: provider}
	if provider == "cloud-relay" {
		f.publicRule(t)
	} else {
		c := f.claim(t, "public-rule")
		if e = s.AuthorizeIngressActivationStep(ctx, a, c, f.host(t, c)); e != nil {
			t.Fatal(e)
		}
		pc := IngressActivationContext(ctx, c)
		routes := []IngressRoute{{Address: r.DefaultAddress, MailboxID: r.ID, OwnerAnchor: r.OwnerAnchor, ClaimVersion: r.Addresses[0].Version}}
		if e = s.PrepareCloudflareRules(pc, f.source, f.generation, "actual-worker-script", routes); e != nil {
			t.Fatal(e)
		}
		op, e := s.ClaimCloudflareRuleForAddress(ctx, f.source, r.DefaultAddress)
		if e != nil {
			t.Fatal(e)
		}
		if e = s.IssueCloudflareRule(pc, op); e != nil {
			t.Fatal(e)
		}
		fact := CloudflareRuleFact{ID: strings.ReplaceAll(activationPGID(t), "-", ""), Fingerprint: strings.Repeat("d", 64)}
		if e = s.ConfirmCloudflareRule(ctx, op, fact); e != nil {
			t.Fatal(e)
		}
		at := activationPGNow(t, s, ctx)
		result := IngressActivationExternalResult{SourceID: f.source, Generation: f.generation, Action: c.Action, Address: c.Target.Address, StartedAt: at, CheckedAt: at, Rule: &fact}
		if _, e = s.FinishIngressActivationStep(ctx, a, c, result, f.host(t, c)); e != nil {
			t.Fatal(e)
		}
	}
	send := f.claim(t, "public-send")
	before := sf.public(t, send)
	dispatch, e := s.BeginSetupVerificationPublicSend(ctx, a, send, before, f.host(t, send))
	if e != nil {
		t.Fatal(e)
	}
	at := activationPGNow(t, s, ctx)
	if e = s.RecordSetupVerificationPublicSMTP(ctx, dispatch, SetupVerificationPublicSMTPResult{State: "accepted", Reason: "public-mx-accepted", Stage: "ack", SMTPCode: 250, Bytes: int64(len(dispatch.Raw)), StartedAt: at, FinishedAt: at}); e != nil {
		t.Fatal(e)
	}
	if _, e = s.CompleteSetupVerificationPublicSend(ctx, a, dispatch, sf.public(t, send), f.host(t, send)); e != nil {
		t.Fatal(e)
	}
	raw := append([]byte{}, dispatch.Raw...)
	o := f.observation(t, raw, "component-original-copy", 1, true)
	if provider == "worker-r2" {
		o.Origin.Kind = sourceproof.WorkerEmailKind
		o.Origin.EntryVersion = sourceproof.WorkerEmailVersion
	}
	task := f.claimMessage(t, o)
	task = f.native(t, task, raw)
	if e = s.RecordIngressCanaryDelivery(ctx, task, f.nativeObservation(t, task, "stored")); e != nil {
		t.Fatal(e)
	}
	f.complete(t, task, "stored")
	activate := f.claim(t, "activate")
	view, e := s.ActivateSetupVerificationInbound(ctx, a, activate, f.read(t, activate), sf.public(t, activate), f.publication(t, activate))
	if e != nil || view.State != "activated" || !view.SourceChainVerified || !view.PublicPathVerified || view.Enabled {
		t.Fatal("typed E component prerequisite failed", e)
	}
	sf.fromDescription = IngressSwitchSource{ID: from, Generation: fg, Mode: "draining", Provider: "cloud-relay", Structure: strings.Repeat("1", 64), Domains: []string{"example.com"}}
	sf.targetDescription = IngressSwitchSource{ID: f.source, Generation: f.generation, Mode: "active", Provider: provider, Structure: strings.Repeat("2", 64), Domains: []string{"example.com"}}
	if e = s.ConfigureIngressCutoverSources(ctx, []IngressSwitchSource{sf.fromDescription, sf.targetDescription}); e != nil {
		t.Fatal(e)
	}
	return sf
}
func (f *switchPGFixture) public(t *testing.T, c SetupVerificationInboundClaim) sourceproof.PublicObservation {
	t.Helper()
	scope, e := f.s.SetupVerificationInboundPublicScope(f.ctx, f.authority, c)
	if e != nil {
		t.Fatal(e)
	}
	at := activationPGNow(t, f.s, f.ctx)
	_, v := activationPublicFixture(scope.Path, at)
	fact := sourceproof.Fact{State: "observed", StartedAt: at, CheckedAt: at, ExpiresAt: at.Add(time.Minute)}
	v.Scope = scope
	v.StartedAt = at
	v.CheckedAt = at
	v.ExpiresAt = fact.ExpiresAt
	v.DNS.Fact = fact
	if scope.Path == sourceproof.PathWorker {
		v.ProviderDNS = fact
		v.Rule.Fact = fact
		v.Rule.ID = scope.RuleID
		v.Rule.Address = scope.Address
		v.Artifact.Fact = fact
	}
	return v
}
func (f *switchPGFixture) deployment(t *testing.T) IngressSwitchDeployment {
	t.Helper()
	claims, e := f.s.IngressPublicationClaims(f.ctx)
	if e != nil {
		t.Fatal(e)
	}
	var c IngressPublicationClaim
	for _, x := range claims {
		if x.SourceID == f.source {
			c = x
		}
	}
	if c.SourceID == "" {
		t.Fatal("component target publication absent")
	}
	// Core reports nanoseconds while PostgreSQL stores microseconds; the
	// switch must still match its own committed observation.
	at := activationPGNow(t, f.s, f.ctx).Add(-211 * time.Nanosecond)
	until := at.Add(time.Minute)
	result := application.MailPublicationBindingResult{Schema: "anas.mail-publication-binding/v1", State: "complete", Reason: "bound", Handle: c.Handle, Binding: c.Binding, CheckedAt: at, ExpiresAt: &until}
	if e = f.s.RecordIngressPublicationObservation(f.ctx, c, result); e != nil {
		t.Fatal(e)
	}
	c.ProbeVersion++
	return IngressSwitchDeployment{From: f.fromDescription, Target: f.targetDescription, Publication: c, Binding: c.Binding, CheckedAt: at}
}
func (f *switchPGFixture) request(t *testing.T, addresses ...string) IngressSwitchRequest {
	t.Helper()
	return IngressSwitchRequest{OperationID: switchPGOperation(t), FromSource: f.from, FromGeneration: f.fromGeneration, TargetSource: f.source, TargetGeneration: f.generation, Addresses: append([]string{}, addresses...)}
}
func (f *switchPGFixture) start(t *testing.T, addresses ...string) IngressSwitchView {
	t.Helper()
	v, created, e := f.s.StartIngressSwitch(f.ctx, f.authority, f.request(t, addresses...), f.deployment(t))
	if e != nil || !created || v.State != "pending" || len(v.Children) != len(addresses) {
		t.Fatal("explicit switch Start", e)
	}
	return v
}
func (f *switchPGFixture) view(t *testing.T, operation string) IngressSwitchView {
	t.Helper()
	v, e := f.s.IngressSwitch(f.ctx, f.authority, operation)
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func (f *switchPGFixture) prepareStep(t *testing.T, operation, address, action string) IngressSwitchClaim {
	t.Helper()
	v := f.view(t, operation)
	in := IngressSwitchStepRequest{OperationID: operation, Version: v.Version, Address: address, Action: action, StepOperationID: switchPGOperation(t)}
	c, _, created, e := f.s.PrepareIngressSwitchStep(f.ctx, f.authority, in, f.deployment(t))
	if e != nil || !created || !ingressSwitchClaimValid(c) {
		t.Fatal("once step prepare", e)
	}
	return c
}
func (f *switchPGFixture) authorize(t *testing.T, c IngressSwitchClaim) {
	t.Helper()
	if e := f.s.AuthorizeIngressSwitchStep(f.ctx, c, f.deployment(t)); e != nil {
		t.Fatal(e)
	}
}
func (f *switchPGFixture) sourceState(t *testing.T, source, generation string) IngressRouteResult {
	t.Helper()
	q := IngressRouteResult{SourceID: source, Generation: generation, Bindings: []IngressRouteBinding{}}
	if e := f.s.DB.QueryRowContext(f.ctx, `SELECT revision,sequence,fingerprint FROM mail.ingress_route_state WHERE source_id=$1 AND generation=$2`, source, generation).Scan(&q.Revision, &q.Sequence, &q.Fingerprint); e != nil {
		t.Fatal(e)
	}
	if e := f.s.DB.QueryRowContext(f.ctx, `SELECT id::text FROM mail.ingress_route_operation WHERE source_id=$1 AND generation=$2 AND expected_revision=$3-1 AND fingerprint=$4 AND state='confirmed' ORDER BY id LIMIT 1`, source, generation, q.Revision, q.Fingerprint).Scan(&q.OperationID); e != nil {
		t.Fatal(e)
	}
	rows, e := f.s.DB.QueryContext(f.ctx, `SELECT address,mailbox_id::text,owner_anchor,claim_version::text,first_sequence,closed_sequence FROM mail.ingress_binding WHERE source_id=$1 AND generation=$2 ORDER BY id`, source, generation)
	if e != nil {
		t.Fatal(e)
	}
	for rows.Next() {
		b := IngressRouteBinding{IngressBinding: IngressBinding{SourceID: source, Generation: generation}}
		if e = rows.Scan(&b.Address, &b.MailboxID, &b.OwnerAnchor, &b.ClaimVersion, &b.FirstSequence, &b.ClosedSequence); e != nil {
			rows.Close()
			t.Fatal(e)
		}
		q.Bindings = append(q.Bindings, b)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		t.Fatal(e)
	}
	return q
}
func (f *switchPGFixture) existingIssued(t *testing.T, operation string) (IngressSwitchClaim, IngressSwitchExternalResult) {
	t.Helper()
	c := f.prepareStep(t, operation, f.resource.DefaultAddress, "target-local")
	f.authorize(t, c)
	q := f.sourceState(t, c.SourceID, c.Generation)
	at := activationPGNow(t, f.s, f.ctx)
	result := IngressSwitchExternalResult{SourceID: c.SourceID, Generation: c.Generation, Action: c.Action, Address: c.Target.Address, OperationID: q.OperationID, Source: &q, StartedAt: at, CheckedAt: at}
	if e := f.s.IssueIngressSwitchExistingObservation(f.ctx, c, result); e != nil {
		t.Fatal(e)
	}
	result.StartedAt = activationPGNow(t, f.s, f.ctx)
	result.CheckedAt = result.StartedAt
	return c, result
}
func (f *switchPGFixture) finish(t *testing.T, c IngressSwitchClaim, r IngressSwitchExternalResult) IngressSwitchView {
	t.Helper()
	r.StartedAt = activationPGNow(t, f.s, f.ctx)
	r.CheckedAt = r.StartedAt
	v, e := f.s.FinishIngressSwitchStep(f.ctx, c, r, f.deployment(t))
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func (f *switchPGFixture) noProvider(t *testing.T, operation, address, action string) IngressSwitchClaim {
	t.Helper()
	c := f.prepareStep(t, operation, address, action)
	f.authorize(t, c)
	if e := f.s.IssueIngressSwitchObservation(f.ctx, c); e != nil {
		t.Fatal(e)
	}
	at := activationPGNow(t, f.s, f.ctx)
	r := IngressSwitchExternalResult{SourceID: c.SourceID, Generation: c.Generation, Action: action, Address: address, OperationID: c.StepID, StartedAt: at, CheckedAt: at, NotApplicable: true, Removed: action == "close-old-public"}
	f.finish(t, c, r)
	return c
}
func switchPGLease(t *testing.T, s Store, ctx context.Context, id string) string {
	t.Helper()
	var raw string
	if e := s.DB.QueryRowContext(ctx, `SELECT jsonb_build_object('started',started_at,'until',lease_until,'token',lease_token,'epoch',postgres_started_at,'actor',actor,'session',session_id,'request_version',request_version)::text FROM mail.ingress_switch_step WHERE id=$1`, id).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	return raw
}
func switchPGCount(t *testing.T, s Store, ctx context.Context, q string, args ...any) int {
	t.Helper()
	var n int
	if e := s.DB.QueryRowContext(ctx, q, args...).Scan(&n); e != nil {
		t.Fatal(e)
	}
	return n
}
func switchPGOnlyChild(t *testing.T, v IngressSwitchView) IngressSwitchChildView {
	t.Helper()
	if len(v.Children) != 1 {
		t.Fatal("single fixed child expected")
	}
	return v.Children[0]
}
func switchPGOnlyReadback(t *testing.T, v IngressSwitchView, step, id string) IngressSwitchReadbackView {
	t.Helper()
	var out IngressSwitchReadbackView
	n := 0
	for _, c := range v.Children {
		for _, s := range c.Steps {
			if s.ID == step {
				for _, r := range s.Readbacks {
					if r.ID == id {
						out = r
						n++
					}
				}
			}
		}
	}
	if n != 1 {
		t.Fatal("exact readback history absent or duplicated")
	}
	return out
}
func (f *switchPGFixture) readIntent(t *testing.T, c IngressSwitchClaim) (IngressSwitchReadbackClaim, IngressSwitchStepRequest) {
	t.Helper()
	v := f.view(t, c.OperationID)
	in := IngressSwitchStepRequest{OperationID: c.OperationID, Version: v.Version, Address: c.Target.Address, Action: "reconcile", StepOperationID: c.StepOperationID}
	rb, _, created, e := f.s.PrepareIngressSwitchReadback(f.ctx, f.authority, in)
	if e != nil || !created || !ValidateIngressSwitchReadbackClaim(rb) || !rb.Deadline.Equal(rb.StartedAt.Add(180*time.Second)) {
		t.Fatal("independent original-operation GET intent", e)
	}
	return rb, in
}

func switchPGRows38(t *testing.T, s Store, ctx context.Context, table string, cols []activationPGColumn) []string {
	t.Helper()
	if table != "schema_migration" {
		return activationPGRows(t, s, ctx, table, cols, false)
	}
	rows, e := s.DB.QueryContext(ctx, `SELECT to_jsonb(t)::text FROM(SELECT version,checksum FROM mail.schema_migration WHERE version<=38)t ORDER BY to_jsonb(t)::text`)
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
func TestPostgreSQLIngressSwitchUpgrade38PreservesAllOldData(t *testing.T) {
	s, ctx := switchPGDatabase(t)
	activationPGPrefix(t, s, ctx, 37)
	r, p, a := switchPGPerson(t, s, ctx)
	sources := []string{activationPGID(t), activationPGID(t)}
	gens := []string{activationPGID(t), activationPGID(t)}
	for i, source := range sources {
		generation := gens[i]
		switchPGSeedLegacyRoute(t, s, ctx, source, generation, r)
		route := switchPGRoutes(r)[0]
		binding := forwardBinding(source, generation, route)
		o := IngressObservation{SourceID: source, Generation: generation, MessageID: fmt.Sprintf("old-copy-%d", i), MailboxID: r.ID, OwnerAnchor: r.OwnerAnchor, AcceptedAddress: route.Address, ClaimVersion: route.ClaimVersion, Sequence: 2, Bytes: 10, ETag: "old-etag", ReceivedAt: activationPGNow(t, s, ctx).Add(-time.Hour)}
		raw, e := json.Marshal(o)
		if e != nil {
			t.Fatal(e)
		}
		activationPGExec(t, s, ctx, `INSERT INTO mail.ingress_message(id,binding_id,source_id,generation,message_id,mailbox_id,observation,attempts,lease_token,lease_until,next_attempt)VALUES($1,$2,$3,$4,$5,$6,$7,3,$8,clock_timestamp()+interval '2 minutes',clock_timestamp()+interval '1 minute')`, o.Key(), binding.Key(), source, generation, o.MessageID, r.ID, raw, activationPGID(t))
		activationPGExec(t, s, ctx, `INSERT INTO mail.ingress_poll(source_id,generation,cursor,route_revision,lease_token,lease_until,last_success,last_error,failure_count,last_attempt,next_poll,retry_after,last_interval_seconds)VALUES($1,$2,'old-exact-cursor',1,$3,clock_timestamp()+interval '2 minutes',clock_timestamp()-interval '1 hour','source-authentication',3,clock_timestamp()-interval '1 minute',clock_timestamp()+interval '4 minutes',clock_timestamp()+interval '1 minute',60)`, source, generation, activationPGID(t))
		activationPGExec(t, s, ctx, `INSERT INTO mail.ingress_observation(source_id,generation,subject_kind,subject_key,stage,category,count_unit,observations)VALUES($1,$2,'poll','poll','list','source-authentication','attempts',3)`, source, generation)
		if i == 0 {
			activationPGExec(t, s, ctx, `INSERT INTO mail.forward_source(source_id,generation,account_id,zone_id,delivery_domain)VALUES($1,$2,$3,$4,'forward.example.com')`, source, generation, strings.Repeat("1", 32), strings.Repeat("2", 32))
			activationPGExec(t, s, ctx, `INSERT INTO mail.forward_destination(binding_id,source_id,target,state,destination_id,issued_at,created_at)VALUES($1,$2,'old@forward.example.com','created',$3,clock_timestamp(),clock_timestamp())`, binding.Key(), source, strings.Repeat("3", 32))
			activationPGExec(t, s, ctx, `INSERT INTO mail.forward_rule(binding_id,source_id,address,state,rule_id,fingerprint,issued_at)VALUES($1,$2,$3,'created',$4,$5,clock_timestamp())`, binding.Key(), source, route.Address, strings.Repeat("4", 32), strings.Repeat("5", 64))
		} else {
			activationPGExec(t, s, ctx, `INSERT INTO mail.cloudflare_rule(source_id,generation,address,worker,rule_id,fingerprint,observed_at)VALUES($1,$2,$3,'old-worker',$4,$5,clock_timestamp())`, source, generation, route.Address, strings.Repeat("6", 32), strings.Repeat("7", 64))
			activationPGExec(t, s, ctx, `INSERT INTO mail.cloudflare_rule_operation(id,source_id,address,route_revision,action,result_id,result_fingerprint,state,lease_token,lease_until,issued_at,confirmed_at)VALUES($1,$2,$3,1,'create',$4,$5,'confirmed',$6,clock_timestamp()+interval '1 minute',clock_timestamp(),clock_timestamp())`, activationPGID(t), source, route.Address, strings.Repeat("6", 32), strings.Repeat("7", 64), activationPGID(t))
		}
	}
	// Apply the exact prior migration, not today's Migrate; this is the nonempty
	// SQL38 preimage. Every old checksum/column/row is compared after SQL39.
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = tx.ExecContext(ctx, migrations[37]); e != nil {
		tx.Rollback()
		t.Fatal(e)
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO mail.schema_migration(version,checksum)VALUES(38,$1)`, migrationChecksum(migrations[37])); e != nil {
		tx.Rollback()
		t.Fatal(e)
	}
	if e = tx.Commit(); e != nil {
		t.Fatal(e)
	}
	draft := SetupDraft{Inbound: "cloud-relay", Domain: "example.com", SourceURL: "https://source.example.com", IngressSecretRef: "secrets.MAIL_INGRESS_SOURCES", Outbound: SetupOutbound{Provider: "direct"}, LimitsConfirmed: true, Limits: SetupLimits{AdditionalMailboxes: 2, Aliases: 10, MailboxBytes: 1 << 30, MessagesPerMinute: 10, CloudBytes: 1 << 30, DeliveredDays: 7}}
	state, e := s.SaveSetupDraft(ctx, a.Session, a.Owner, a.Group, 0, draft)
	if e != nil {
		t.Fatal(e)
	}
	_, created, e := s.StartSetupVerification(ctx, a, SetupVerificationRequest{OperationID: switchPGOperation(t), Revision: state.Revision, SourceID: sources[0], MailboxID: r.ID, Address: r.DefaultAddress, Effects: []SetupVerificationConsent{}})
	if e != nil || !created {
		t.Fatal("old verification ledger fixture", e)
	}
	activationPGChecksums(t, s, ctx, 38)
	before := activationPGSnapshot(t, s, ctx)
	if p.Revision == "" || len(before["ingress_message"].Rows) != 2 || len(before["ingress_source_activation"].Rows) != 2 || len(before["setup_verification_run"].Rows) != 1 {
		t.Fatal("old fixture was not nonempty")
	}
	migrateThrough(t, s, ctx, 39)
	activationPGChecksums(t, s, ctx, 39)
	expected := []string{"ingress_cutover_source", "ingress_switch_request", "ingress_switch_child", "ingress_switch_step", "ingress_switch_readback"}
	for table := range before {
		expected = append(expected, table)
	}
	sort.Strings(expected)
	if !reflect.DeepEqual(expected, activationPGTables(t, s, ctx)) {
		t.Fatal("unexpected table addition/removal")
	}
	extra := map[string]bool{"ingress_route_operation": true, "cloudflare_rule_operation": true, "forward_destination": true, "forward_rule": true}
	for table, old := range before {
		now := activationPGColumns(t, s, ctx, table)
		want := len(old.Columns)
		if extra[table] {
			want++
		}
		if len(now) != want || !reflect.DeepEqual(now[:len(old.Columns)], old.Columns) {
			t.Fatalf("old column metadata changed: %s", table)
		}
		if extra[table] {
			x := now[len(old.Columns)]
			if x.Name != "cutover_step_id" || x.Type != "uuid" || x.NotNull || x.Default != "" {
				t.Fatal("unexpected added cutover metadata")
			}
		}
		if extra[table] && switchPGCount(t, s, ctx, `SELECT count(*) FROM mail.`+table+` WHERE cutover_step_id IS NOT NULL`) != 0 {
			t.Fatalf("upgrade attached a current cutover to old provider rows: %s", table)
		}
		if !reflect.DeepEqual(switchPGRows38(t, s, ctx, table, old.Columns), old.Rows) {
			t.Fatalf("old full rows/columns changed: %s", table)
		}
	}
	if switchPGCount(t, s, ctx, `SELECT count(*) FROM mail.ingress_cutover_source WHERE mode='unobserved' AND provenance='legacy-unverified' AND domains='[]'::jsonb AND structural_fingerprint IS NULL AND observed_at IS NULL`) != 2 {
		t.Fatal("upgrade fabricated deployed selection/provenance")
	}
	legacyRows, e := s.DB.QueryContext(ctx, `SELECT source_id::text,generation::text FROM mail.ingress_cutover_source ORDER BY source_id`)
	if e != nil {
		t.Fatal(e)
	}
	legacy := map[string]string{}
	for legacyRows.Next() {
		var source, generation string
		if e = legacyRows.Scan(&source, &generation); e != nil {
			legacyRows.Close()
			t.Fatal(e)
		}
		legacy[source] = generation
	}
	e = legacyRows.Err()
	legacyRows.Close()
	if e != nil || !reflect.DeepEqual(legacy, map[string]string{sources[0]: gens[0], sources[1]: gens[1]}) {
		t.Fatal("legacy cutover source/generation set changed", e)
	}
	for _, table := range []string{"ingress_switch_request", "ingress_switch_child", "ingress_switch_step", "ingress_switch_readback"} {
		if switchPGCount(t, s, ctx, `SELECT count(*) FROM mail.`+table) != 0 {
			t.Fatal("upgrade fabricated administrator intent")
		}
	}
	once := activationPGSnapshot(t, s, ctx)
	migrateThrough(t, s, ctx, 39)
	if !reflect.DeepEqual(once, activationPGSnapshot(t, s, ctx)) {
		t.Fatal("repeat Migrate changed acknowledged old/new state")
	}
	if e = s.Migrate(ctx); e != nil {
		t.Fatal(e)
	}
	activationPGChecksums(t, s, ctx, len(migrations))
}

func TestPostgreSQLIngressSwitchFixedSelectionAndCurrentAuthority(t *testing.T) {
	f := switchPGNew(t, "cloud-relay")
	s, ctx := f.s, f.ctx
	t.Run("normal-selection-is-read-only-and-retains-current-draining", func(t *testing.T) {
		_ = f.deployment(t)
		before := activationPGSnapshot(t, s, ctx)
		open := switchPGOpen(f.sourceState(t, f.from, f.fromGeneration))
		got, e := s.IngressNormalRouteSelection(ctx, f.fromDescription, nil, open)
		if e != nil || !reflect.DeepEqual(switchPGSorted(got.Local), switchPGSorted(open)) {
			t.Fatal("normal draining selector withdrew current claims", e)
		}
		closed, e := s.IngressNormalRouteSelection(ctx, f.fromDescription, nil, []IngressRoute{})
		if e != nil || len(closed.Local) != 0 {
			t.Fatal("normal draining selector reopened remotely closed claims", e)
		}
		targetOpen := switchPGOpen(f.sourceState(t, f.source, f.generation))
		target, e := s.IngressNormalRouteSelection(ctx, f.targetDescription, nil, targetOpen)
		if e != nil || len(target.Local) != 1 || target.Local[0].Address != f.resource.DefaultAddress || !target.LocalPending {
			t.Fatal("paired active selector expanded fixed receiving scope", e)
		}
		wrong := f.fromDescription
		wrong.Structure = strings.Repeat("f", 64)
		if _, e = s.IngressNormalRouteSelection(ctx, wrong, nil, open); e == nil {
			t.Fatal("normal selection accepted unknown deployed structure")
		}
		if !reflect.DeepEqual(before, activationPGSnapshot(t, s, ctx)) {
			t.Fatal("normal selection/history read changed database state")
		}
		// Person disable is not withdrawal of already accepted incoming claims.
		activationPGExec(t, s, ctx, `UPDATE mail.person SET directory_state='disabled' WHERE anchor=$1`, f.resource.OwnerAnchor)
		disabled, e := s.IngressNormalRouteSelection(ctx, f.fromDescription, nil, open)
		activationPGExec(t, s, ctx, `UPDATE mail.person SET directory_state='enabled' WHERE anchor=$1`, f.resource.OwnerAnchor)
		if e != nil || !reflect.DeepEqual(switchPGSorted(disabled.Local), switchPGSorted(open)) {
			t.Fatal("disabled person was treated as incoming revocation", e)
		}
		// A real authoritative address retention excludes only that old tuple.
		original := f.resource
		changed := original
		changed.Addresses = append([]identity.AddressResource{}, original.Addresses...)
		index := len(changed.Addresses) - 1
		retained := changed.Addresses[index].Address
		changed.Addresses[index].State = "retained"
		changed.Version = activationPGID(t)
		projection, e := s.StageMailbox(ctx, changed, f.projection.Revision)
		if e != nil {
			t.Fatal(e)
		}
		projection, e = s.ConfirmMailbox(ctx, changed.ID, projection.Revision, projection.Fingerprint)
		if e != nil {
			t.Fatal(e)
		}
		selected, e := s.IngressNormalRouteSelection(ctx, f.fromDescription, nil, open)
		if e != nil || len(selected.Local) != len(open)-1 {
			t.Fatal("retained address did not narrow normal scope", e)
		}
		for _, r := range selected.Local {
			if r.Address == retained {
				t.Fatal("retained old claim survived selection")
			}
		}
		// Restore the authoritative fixture through the same Store projection
		// path; no source rule, request, step or original lease is renewed.
		original.Version = activationPGID(t)
		projection, e = s.StageMailbox(ctx, original, projection.Revision)
		if e != nil {
			t.Fatal(e)
		}
		projection, e = s.ConfirmMailbox(ctx, original.ID, projection.Revision, projection.Fingerprint)
		if e != nil {
			t.Fatal(e)
		}
		f.resource, f.projection = original, projection
	})
	t.Run("live-mailbox-epoch-mismatch", func(t *testing.T) {
		d := f.deployment(t)
		in := f.request(t, f.resource.DefaultAddress)
		activationPGExec(t, s, ctx, `UPDATE mail.mailbox SET authorization_epoch=authorization_epoch+1 WHERE id=$1`, f.resource.ID)
		before := switchPGCount(t, s, ctx, `SELECT count(*) FROM mail.ingress_switch_request`)
		_, created, e := s.StartIngressSwitch(ctx, f.authority, in, d)
		if e == nil || created || switchPGCount(t, s, ctx, `SELECT count(*) FROM mail.ingress_switch_request`) != before {
			t.Fatal("stale projection epoch accepted as current fixed selection")
		}
		// Restore only the test perturbation, not an execution permission.
		activationPGExec(t, s, ctx, `UPDATE mail.mailbox m SET authorization_epoch=p.authorization_epoch FROM mail.mailbox_projection p WHERE m.id=$1 AND p.mailbox_id=m.id`, f.resource.ID)
	})
	t.Run("current-session-group-and-machine-facts", func(t *testing.T) {
		for _, kind := range []string{"group", "session", "core-time", "private-structure", "generation", "missing-address"} {
			t.Run(kind, func(t *testing.T) {
				d := f.deployment(t)
				a := f.authority
				in := f.request(t, f.resource.DefaultAddress)
				switch kind {
				case "group":
					a.Group = activationPGID(t)
				case "session":
					a.Session = "invalid-cookie"
				case "core-time":
					d.CheckedAt = d.CheckedAt.Add(-6 * time.Second)
				case "private-structure":
					d.Target.Structure = strings.Repeat("9", 64)
				case "generation":
					d.Target.Generation = activationPGID(t)
				case "missing-address":
					in.Addresses = []string{"unowned@example.com"}
				}
				n := switchPGCount(t, s, ctx, `SELECT count(*) FROM mail.ingress_switch_request`)
				if _, created, e := s.StartIngressSwitch(ctx, a, in, d); e == nil || created {
					t.Fatal("invalid current selection/authority accepted")
				}
				if switchPGCount(t, s, ctx, `SELECT count(*) FROM mail.ingress_switch_request`) != n {
					t.Fatal("rejected selection persisted intent")
				}
			})
		}
	})
	t.Run("fixed-selection-and-duplicate-start", func(t *testing.T) {
		in := f.request(t, f.resource.Addresses[2].Address, f.resource.DefaultAddress)
		d := f.deployment(t)
		v, created, e := s.StartIngressSwitch(ctx, f.authority, in, d)
		if e != nil || !created || len(v.Children) != 2 {
			t.Fatal(e)
		}
		rawBefore := activationPGRows(t, s, ctx, "ingress_switch_child", activationPGColumns(t, s, ctx, "ingress_switch_child"), false)
		// A different current directory address never expands the persisted request.
		newer := f.resource
		newer.Addresses = append(append([]identity.AddressResource{}, newer.Addresses...), identity.AddressResource{Address: "late-" + strings.ReplaceAll(f.resource.ID, "-", "") + "@example.com", Kind: "alias", State: "active", Version: activationPGID(t), OperationID: activationPGID(t), OperationState: "complete"})
		newer.Version = activationPGID(t)
		p, e := s.StageMailbox(ctx, newer, f.projection.Revision)
		if e != nil {
			t.Fatal(e)
		}
		p, e = s.ConfirmMailbox(ctx, newer.ID, p.Revision, p.Fingerprint)
		if e != nil {
			t.Fatal(e)
		}
		history, e := s.IngressSwitch(ctx, f.authority, in.OperationID)
		if e != nil || len(history.Children) != 2 {
			t.Fatal(e)
		}
		duplicate, created, e := s.StartIngressSwitch(ctx, f.authority, in, f.deployment(t))
		if e != nil || created || duplicate.OperationID != v.OperationID || duplicate.Version != v.Version {
			t.Fatal("duplicate Start reacquired intent", e)
		}
		altered := in
		altered.Addresses = []string{f.resource.Addresses[1].Address}
		if _, created, e = s.StartIngressSwitch(ctx, f.authority, altered, f.deployment(t)); e == nil || created {
			t.Fatal("same operation changed fixed selection")
		}
		if !reflect.DeepEqual(rawBefore, activationPGRows(t, s, ctx, "ingress_switch_child", activationPGColumns(t, s, ctx, "ingress_switch_child"), false)) {
			t.Fatal("GET/duplicate expanded or rewrote fixed children")
		}
		// The old revision remains stale, so it must not authorize a new step.
		req := IngressSwitchStepRequest{OperationID: in.OperationID, Version: v.Version, Address: f.resource.DefaultAddress, Action: "target-local", StepOperationID: switchPGOperation(t)}
		if _, _, created, e := s.PrepareIngressSwitchStep(ctx, f.authority, req, f.deployment(t)); e == nil || created {
			t.Fatal("old fixed projection silently rebound")
		}
		f.resource = newer
		f.projection = p
	})
	t.Run("concurrent-one-step-and-current-epoch", func(t *testing.T) {
		v := f.start(t, f.resource.DefaultAddress)
		d := f.deployment(t)
		req := IngressSwitchStepRequest{OperationID: v.OperationID, Version: v.Version, Address: f.resource.DefaultAddress, Action: "target-local", StepOperationID: switchPGOperation(t)}
		type answer struct {
			c       IngressSwitchClaim
			created bool
			e       error
		}
		out := make(chan answer, 2)
		start := make(chan struct{})
		var wg sync.WaitGroup
		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				c, _, made, e := s.PrepareIngressSwitchStep(ctx, f.authority, req, d)
				out <- answer{c, made, e}
			}()
		}
		close(start)
		wg.Wait()
		close(out)
		wins := 0
		var c IngressSwitchClaim
		for x := range out {
			if x.e != nil {
				t.Fatal(x.e)
			}
			if x.created {
				wins++
				c = x.c
			} else if x.c.StepID != "" {
				t.Fatal("duplicate returned an execution capability")
			}
		}
		if wins != 1 || switchPGCount(t, s, ctx, `SELECT count(*) FROM mail.ingress_switch_step WHERE client_operation_id=$1`, req.StepOperationID) != 1 {
			t.Fatal("once claim not serialized")
		}
		lease := switchPGLease(t, s, ctx, c.StepID)
		activationPGExec(t, s, ctx, `UPDATE mail.mailbox SET authorization_epoch=authorization_epoch+1 WHERE id=$1`, f.resource.ID)
		if e := s.AuthorizeIngressSwitchStep(ctx, c, f.deployment(t)); e == nil {
			t.Fatal("prepared child ignored current mailbox epoch")
		}
		if switchPGCount(t, s, ctx, `SELECT count(*) FROM mail.ingress_switch_step WHERE id=$1 AND authorized_at IS NOT NULL`, c.StepID) != 0 {
			t.Fatal("stale epoch wrote positive authorization")
		}
		activationPGExec(t, s, ctx, `UPDATE mail.mailbox m SET authorization_epoch=p.authorization_epoch FROM mail.mailbox_projection p WHERE m.id=$1 AND p.mailbox_id=m.id`, f.resource.ID)
		f.authorize(t, c)
		if switchPGLease(t, s, ctx, c.StepID) != lease {
			t.Fatal("current authority refreshed original lease")
		}
	})
	t.Run("actual-lock-wait-passes-proof-deadline", func(t *testing.T) {
		v := f.start(t, f.resource.Addresses[1].Address)
		c := f.prepareStep(t, v.OperationID, f.resource.Addresses[1].Address, "target-local")
		f.authorize(t, c)
		routes, e := s.IngressSwitchRoutes(ctx, c)
		if e != nil {
			t.Fatal(e)
		}
		op, e := s.StageSourceRoutes(IngressSwitchContext(ctx, c), c.SourceID, c.Generation, routes, nil)
		if e != nil {
			t.Fatal(e)
		}
		// All time below is the real DB clock. Neither proof nor lease is rewritten.
		var proofAt time.Time
		if e = s.DB.QueryRowContext(ctx, `SELECT authorized_at FROM mail.ingress_switch_step WHERE id=$1`, c.StepID).Scan(&proofAt); e != nil {
			t.Fatal(e)
		}
		blocker, bpid := activationPGDedicated(t, ctx)
		waiter, wpid := activationPGDedicated(t, ctx)
		tx, e := blocker.DB.BeginTx(ctx, nil)
		if e != nil {
			t.Fatal(e)
		}
		defer tx.Rollback()
		if _, e = tx.ExecContext(ctx, `SELECT id FROM mail.mailbox WHERE id=$1 FOR UPDATE`, c.Target.MailboxID); e != nil {
			t.Fatal(e)
		}
		switchPGWaitDB(t, s, ctx, proofAt.Add(4*time.Second))
		ledger, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		done := make(chan error, 1)
		go func() { done <- waiter.IssueSourceRoutes(IngressSwitchContext(ledger, c), op) }()
		activationPGBlockedBy(t, s, ctx, wpid, bpid)
		switchPGWaitDB(t, s, ctx, proofAt.Add(5100*time.Millisecond))
		if e = tx.Commit(); e != nil {
			t.Fatal(e)
		}
		select {
		case e = <-done:
			if e == nil {
				t.Fatal("proof expired while target locked but Issue succeeded")
			}
		case <-ctx.Done():
			t.Fatal("bounded issue did not return")
		}
		if switchPGCount(t, s, ctx, `SELECT count(*) FROM mail.ingress_route_operation WHERE id=$1 AND state='issued'`, op.ID) != 0 || switchPGCount(t, s, ctx, `SELECT count(*) FROM mail.ingress_switch_step WHERE id=$1 AND issued_at IS NOT NULL`, c.StepID) != 0 {
			t.Fatal("late Issue left committed effect intent")
		}
	})
}
func switchPGWaitDB(t *testing.T, s Store, ctx context.Context, until time.Time) {
	t.Helper()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		if !activationPGNow(t, s, ctx).Before(until) {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatal("DB clock wait exceeded fixture deadline")
		case <-tick.C:
		}
	}
}

func (f *switchPGFixture) issueSource(t *testing.T, operation, address string) (IngressSwitchClaim, IngressRouteOperation, IngressSwitchExternalResult) {
	t.Helper()
	c := f.prepareStep(t, operation, address, "target-local")
	f.authorize(t, c)
	before := f.sourceState(t, c.SourceID, c.Generation)
	routes, e := f.s.IngressSwitchRoutes(f.ctx, c)
	if e != nil {
		t.Fatal(e)
	}
	op, e := f.s.StageSourceRoutes(IngressSwitchContext(f.ctx, c), c.SourceID, c.Generation, routes, nil)
	if e != nil {
		t.Fatal(e)
	}
	if e = f.s.IssueSourceRoutes(IngressSwitchContext(f.ctx, c), op); e != nil {
		t.Fatal(e)
	}
	q := before
	q.OperationID = op.ID
	q.Revision = op.ExpectedRevision + 1
	q.Fingerprint = op.Fingerprint
	q.Bindings = append([]IngressRouteBinding{}, before.Bindings...)
	seen := map[string]bool{}
	for _, b := range q.Bindings {
		seen[b.Key()] = true
	}
	for _, r := range op.Routes {
		b := forwardBinding(c.SourceID, c.Generation, r)
		if !seen[b.Key()] {
			b.FirstSequence = before.Sequence + 1
			q.Bindings = append(q.Bindings, IngressRouteBinding{IngressBinding: b})
		}
	}
	at := activationPGNow(t, f.s, f.ctx)
	return c, op, IngressSwitchExternalResult{SourceID: c.SourceID, Generation: c.Generation, Action: c.Action, Address: address, OperationID: op.ID, Source: &q, StartedAt: at, CheckedAt: at}
}
func TestPostgreSQLIngressSwitchOnceUnknownAndExactProviderIdentity(t *testing.T) {
	f := switchPGNew(t, "worker-r2")
	s, ctx := f.s, f.ctx
	t.Run("existing-route-is-read-receipt-not-another-write", func(t *testing.T) {
		v := f.start(t, f.resource.DefaultAddress)
		routesBefore := activationPGRows(t, s, ctx, "ingress_route_operation", activationPGColumns(t, s, ctx, "ingress_route_operation"), false)
		c, result := f.existingIssued(t, v.OperationID)
		lease := switchPGLease(t, s, ctx, c.StepID)
		var kind string
		if e := s.DB.QueryRowContext(ctx, `SELECT readback_kind FROM mail.ingress_switch_step WHERE id=$1`, c.StepID).Scan(&kind); e != nil || kind != "existing-state" {
			t.Fatal("old receipt confused with mutation", e)
		}
		if e := s.IssueIngressSwitchExistingObservation(ctx, c, result); e == nil {
			t.Fatal("existing receipt issued twice")
		}
		bad := result
		q := *result.Source
		q.OperationID = c.StepID
		bad.OperationID = c.StepID
		bad.Source = &q
		if _, e := s.FinishIngressSwitchStep(ctx, c, bad, f.deployment(t)); e == nil {
			t.Fatal("unrelated operation ID borrowed old route result")
		}
		out := f.finish(t, c, result)
		if switchPGOnlyChild(t, out).State != "target-local-confirmed" || switchPGLease(t, s, ctx, c.StepID) != lease {
			t.Fatal("exact existing route did not advance without renewal")
		}
		if !reflect.DeepEqual(routesBefore, activationPGRows(t, s, ctx, "ingress_route_operation", activationPGColumns(t, s, ctx, "ingress_route_operation"), false)) {
			t.Fatal("existing route observation fabricated another source operation")
		}
	})
	address := f.resource.Addresses[1].Address
	v := f.start(t, address)
	c, op, result := f.issueSource(t, v.OperationID, address)
	lease := switchPGLease(t, s, ctx, c.StepID)
	t.Run("single-source-issue-and-fixed-unselected-routes", func(t *testing.T) {
		if e := s.IssueSourceRoutes(IngressSwitchContext(ctx, c), op); e == nil {
			t.Fatal("same source operation issued twice")
		}
		if len(op.Routes) != 2 {
			t.Fatal("fixed selected address expanded from directory enumeration")
		}
		want := map[string]bool{f.resource.DefaultAddress: true, address: true}
		for _, r := range op.Routes {
			if !want[r.Address] {
				t.Fatal("unselected address entered mutation")
			}
		}
		if e := s.ObserveSourceRoutes(ctx, *result.Source); e != nil {
			t.Fatal(e)
		}
		if out := f.finish(t, c, result); switchPGOnlyChild(t, out).State != "target-local-confirmed" {
			t.Fatal("source result did not advance exact child")
		}
		if switchPGLease(t, s, ctx, c.StepID) != lease {
			t.Fatal("source completion extended original lease")
		}
	})
	t.Run("normal-public-selection-does-not-expand-from-target-local", func(t *testing.T) {
		_ = f.deployment(t)
		before := activationPGSnapshot(t, s, ctx)
		selection, e := s.IngressNormalRouteSelection(ctx, f.targetDescription, nil, switchPGOpen(f.sourceState(t, f.source, f.generation)))
		if e != nil || len(selection.Local) != 2 || len(selection.Public) != 1 || selection.Public[0].Address != f.resource.DefaultAddress || !selection.PublicHeld || selection.Reason != "explicit-switch-pending" {
			t.Fatal("target-local receipt became implicit provider publication", e)
		}
		if !reflect.DeepEqual(before, activationPGSnapshot(t, s, ctx)) {
			t.Fatal("held normal selection fabricated provider intent")
		}
	})
	f.noProvider(t, v.OperationID, address, "destination")
	f.noProvider(t, v.OperationID, address, "close-old-public")
	pc := f.prepareStep(t, v.OperationID, address, "target-public")
	f.authorize(t, pc)
	routes, e := s.IngressSwitchRoutes(ctx, pc)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.PrepareCloudflareRules(IngressSwitchContext(ctx, pc), pc.SourceID, pc.Generation, "actual-worker-script", routes); e != nil {
		t.Fatal(e)
	}
	cop, e := s.ClaimCloudflareRuleForAddress(ctx, pc.SourceID, address)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.IssueCloudflareRule(IngressSwitchContext(ctx, pc), cop); e != nil {
		t.Fatal(e)
	}
	originalLease := switchPGLease(t, s, ctx, pc.StepID)
	fact := CloudflareRuleFact{ID: strings.ReplaceAll(activationPGID(t), "-", ""), Fingerprint: strings.Repeat("e", 64)}
	t.Run("lost-create-id-cannot-be-adopted-by-generic-observer", func(t *testing.T) {
		if e := s.FailIngressSwitchStep(ctx, pc, "external-unavailable"); e != nil {
			t.Fatal(e)
		}
		// A retained older non-cutover issued create in the same namespace must not
		// bypass the newer exact cutover's missing-response fence.
		activationPGExec(t, s, ctx, `INSERT INTO mail.cloudflare_rule_operation(id,source_id,address,route_revision,action,state,issued_at)VALUES($1,$2,$3,$4,'create','cancelled',clock_timestamp())`, activationPGID(t), pc.SourceID, address, cop.RouteRevision)
		before := activationPGRows(t, s, ctx, "cloudflare_rule", activationPGColumns(t, s, ctx, "cloudflare_rule"), false)
		if e := s.ObserveCloudflareRule(ctx, pc.SourceID, pc.Generation, address, cop.Worker, fact); !errors.Is(e, ErrIngressSwitchUnknown) {
			t.Fatal("lost CREATE identity adopted by generic observation", e)
		}
		if !reflect.DeepEqual(before, activationPGRows(t, s, ctx, "cloudflare_rule", activationPGColumns(t, s, ctx, "cloudflare_rule"), false)) {
			t.Fatal("rejected generic observation changed provider binding")
		}
		rb, _ := f.readIntent(t, pc)
		if rb.Kind != "unavailable" || rb.Rule.ID != "" {
			t.Fatal("lost CREATE read intent guessed provider identity")
		}
		if e := s.FailIngressSwitchReadback(ctx, rb, "external-unavailable"); e != nil {
			t.Fatal(e)
		}
		vv := f.view(t, pc.OperationID)
		input := IngressSwitchStepRequest{OperationID: pc.OperationID, Version: vv.Version, Address: address, Action: "target-public", StepOperationID: switchPGOperation(t)}
		if _, _, created, e := s.PrepareIngressSwitchStep(ctx, f.authority, input, f.deployment(t)); !errors.Is(e, ErrIngressSwitchUnknown) || created {
			t.Fatal("unknown effect returned a new mutation capability", e)
		}
		if e := s.IssueCloudflareRule(IngressSwitchContext(ctx, pc), cop); e == nil {
			t.Fatal("failure cleanup reissued unknown CREATE")
		}
	})
	t.Run("exact-private-response-and-original-id-only", func(t *testing.T) {
		if e := s.RecordIngressSwitchRuleResponse(ctx, pc, cop, fact); e != nil {
			t.Fatal(e)
		}
		if e := s.RecordIngressSwitchRuleResponse(ctx, pc, cop, fact); e != nil {
			t.Fatal("same acknowledged CREATE response not idempotent", e)
		}
		other := fact
		other.ID = strings.ReplaceAll(activationPGID(t), "-", "")
		if e := s.RecordIngressSwitchRuleResponse(ctx, pc, cop, other); e == nil {
			t.Fatal("different CREATE ID replaced immutable response")
		}
		if e := s.ObserveCloudflareRule(ctx, pc.SourceID, pc.Generation, address, cop.Worker, other); e == nil {
			t.Fatal("wrong ID adopted despite exact original response")
		}
		other = fact
		other.Fingerprint = strings.Repeat("f", 64)
		if e := s.ObserveCloudflareRule(ctx, pc.SourceID, pc.Generation, address, cop.Worker, other); e == nil {
			t.Fatal("wrong fingerprint adopted despite exact original response")
		}
		if e := s.ObserveCloudflareRule(ctx, pc.SourceID, pc.Generation, address, cop.Worker, fact); e != nil {
			t.Fatal("exact original CREATE identity not recorded", e)
		}
		rb, _ := f.readIntent(t, pc)
		if rb.Kind != "worker" || rb.Rule != fact || rb.OriginalOperationID != cop.ID {
			t.Fatal("readback not bound to immutable original CREATE")
		}
		at := activationPGNow(t, s, ctx)
		got := IngressSwitchExternalResult{SourceID: pc.SourceID, Generation: pc.Generation, Action: pc.Action, Address: address, OperationID: cop.ID, StartedAt: at, CheckedAt: at, Rule: &fact}
		out, e := s.RecordIngressSwitchReadback(ctx, rb, got, f.deployment(t))
		if e != nil {
			t.Fatal(e)
		}
		r := switchPGOnlyReadback(t, out, pc.StepID, rb.ID)
		if r.State != "observed" || !r.AdvancedChild || switchPGOnlyChild(t, out).State != "target-public-confirmed" {
			t.Fatal("exact original outcome not settled")
		}
		if switchPGLease(t, s, ctx, pc.StepID) != originalLease {
			t.Fatal("original CREATE lease changed during independent GET settlement")
		}
	})
	t.Run("non-cutover-issued-history-keeps-original-observation-semantics", func(t *testing.T) {
		// A distinct namespace with no cutover step retains the original behavior;
		// it cannot be used as evidence for any R062 request/child.
		address := f.resource.Addresses[3].Address
		id := activationPGID(t)
		activationPGExec(t, s, ctx, `INSERT INTO mail.cloudflare_rule(source_id,generation,address,worker)VALUES($1,$2,$3,'legacy-worker')`, f.from, f.fromGeneration, address)
		activationPGExec(t, s, ctx, `INSERT INTO mail.cloudflare_rule_operation(id,source_id,address,route_revision,action,state,issued_at)VALUES($1,$2,$3,1,'create','issued',clock_timestamp())`, id, f.from, address)
		oldFact := CloudflareRuleFact{ID: strings.ReplaceAll(activationPGID(t), "-", ""), Fingerprint: strings.Repeat("8", 64)}
		if e := s.ObserveCloudflareRule(ctx, f.from, f.fromGeneration, address, "legacy-worker", oldFact); e != nil {
			t.Fatal("non-cutover observation contract changed", e)
		}
		if switchPGCount(t, s, ctx, `SELECT count(*) FROM mail.cloudflare_rule_operation WHERE id=$1 AND cutover_step_id IS NULL AND state='confirmed' AND result_id=$2`, id, oldFact.ID) != 1 {
			t.Fatal("legacy original observation not retained")
		}
	})
}

var errSwitchPGCommitAckLost = errors.New("controlled PostgreSQL COMMIT acknowledgement lost")

type switchPGCommitFault struct {
	commits atomic.Int64
	loseAt  int64
	after   func(int64) error
}
type switchPGConnector struct {
	base  driver.Connector
	fault *switchPGCommitFault
}

func (c *switchPGConnector) Driver() driver.Driver { return c.base.Driver() }
func (c *switchPGConnector) Connect(ctx context.Context) (driver.Conn, error) {
	x, e := c.base.Connect(ctx)
	if e != nil {
		return nil, e
	}
	return &switchPGConn{Conn: x, fault: c.fault}, nil
}

type switchPGConn struct {
	driver.Conn
	fault *switchPGCommitFault
}

func (c *switchPGConn) Begin() (driver.Tx, error) {
	x, e := c.Conn.Begin()
	if e != nil {
		return nil, e
	}
	return &switchPGTx{Tx: x, fault: c.fault}, nil
}
func (c *switchPGConn) BeginTx(ctx context.Context, o driver.TxOptions) (driver.Tx, error) {
	x, e := c.Conn.(driver.ConnBeginTx).BeginTx(ctx, o)
	if e != nil {
		return nil, e
	}
	return &switchPGTx{Tx: x, fault: c.fault}, nil
}
func (c *switchPGConn) ExecContext(ctx context.Context, q string, a []driver.NamedValue) (driver.Result, error) {
	return c.Conn.(driver.ExecerContext).ExecContext(ctx, q, a)
}
func (c *switchPGConn) QueryContext(ctx context.Context, q string, a []driver.NamedValue) (driver.Rows, error) {
	return c.Conn.(driver.QueryerContext).QueryContext(ctx, q, a)
}
func (c *switchPGConn) CheckNamedValue(v *driver.NamedValue) error {
	return c.Conn.(driver.NamedValueChecker).CheckNamedValue(v)
}
func (c *switchPGConn) ResetSession(ctx context.Context) error {
	return c.Conn.(driver.SessionResetter).ResetSession(ctx)
}
func (c *switchPGConn) Ping(ctx context.Context) error { return c.Conn.(driver.Pinger).Ping(ctx) }

type switchPGTx struct {
	driver.Tx
	fault *switchPGCommitFault
}

func (x *switchPGTx) Commit() error {
	// The real driver's COMMIT happens first. This is not a mock transaction.
	if e := x.Tx.Commit(); e != nil {
		return e
	}
	n := x.fault.commits.Add(1)
	if x.fault.after != nil {
		if e := x.fault.after(n); e != nil {
			return e
		}
	}
	if n == x.fault.loseAt {
		return errSwitchPGCommitAckLost
	}
	return nil
}
func switchPGFaultStore(t *testing.T, ctx context.Context, fault *switchPGCommitFault) Store {
	t.Helper()
	raw, e := os.ReadFile(os.Getenv("MAIL_STORE_TEST_CONFIG"))
	if e != nil {
		t.Fatal("private PG configuration unavailable")
	}
	var input struct {
		DSN string `json:"dsn"`
	}
	if json.Unmarshal(raw, &input) != nil || input.DSN == "" {
		t.Fatal("private PG configuration invalid")
	}
	cfg, e := pgx.ParseConfig(input.DSN)
	if e != nil {
		t.Fatal("private PG connection rejected")
	}
	db := sql.OpenDB(&switchPGConnector{base: stdlib.GetConnector(*cfg), fault: fault})
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	t.Cleanup(func() { db.Close() })
	var name string
	if e = db.QueryRowContext(ctx, `SELECT current_database()`).Scan(&name); e != nil || name != "anas_mail_model_1025" {
		t.Fatal("fault connector not bound to dedicated model DB")
	}
	return Store{DB: db}
}
func switchPGAgeMutation(t *testing.T, f *switchPGFixture, c *IngressSwitchClaim) {
	t.Helper()
	// A persisted expired-lease fixture, not a changed live clock or a lease
	// renewal. All original mutation times move together before taking read intent.
	activationPGExec(t, f.s, f.ctx, `UPDATE mail.ingress_switch_step SET started_at=started_at-interval '10 minutes',lease_until=lease_until-interval '10 minutes',authorized_at=authorized_at-interval '10 minutes',issued_at=issued_at-interval '10 minutes' WHERE id=$1`, c.StepID)
	activationPGExec(t, f.s, f.ctx, `UPDATE mail.ingress_switch_request SET created_at=created_at-interval '10 minutes' WHERE id=$1`, c.RequestID)
	c.StartedAt = c.StartedAt.Add(-10 * time.Minute)
	c.LeaseUntil = c.LeaseUntil.Add(-10 * time.Minute)
	if !ingressSwitchClaimValid(*c) || !activationPGNow(t, f.s, f.ctx).After(c.LeaseUntil) {
		t.Fatal("expired mutation preimage invalid")
	}
}

func switchPGProviderRows(t *testing.T, s Store, ctx context.Context) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	for _, table := range []string{"ingress_route_operation", "ingress_route_state", "ingress_binding", "cloudflare_rule", "cloudflare_rule_operation", "forward_destination", "forward_rule"} {
		out[table] = activationPGRows(t, s, ctx, table, activationPGColumns(t, s, ctx, table), false)
	}
	return out
}
func switchPGActualRead(t *testing.T, f *switchPGFixture, c IngressSwitchReadbackClaim) IngressSwitchExternalResult {
	t.Helper()
	q := f.sourceState(t, c.SourceID, c.Generation)
	at := activationPGNow(t, f.s, f.ctx)
	return IngressSwitchExternalResult{SourceID: c.SourceID, Generation: c.Generation, Action: c.Action, Address: c.Target.Address, OperationID: c.OriginalOperationID, StartedAt: at, CheckedAt: at, Source: &q}
}
func TestPostgreSQLIngressSwitchReadbackHistoryAndRestoredReaderFence(t *testing.T) {
	f := switchPGNew(t, "cloud-relay")
	s, ctx := f.s, f.ctx
	t.Run("finite-get-duplicate-and-expired-mutation-no-renewal", func(t *testing.T) {
		v := f.start(t, f.resource.DefaultAddress)
		c, _ := f.existingIssued(t, v.OperationID)
		switchPGAgeMutation(t, f, &c)
		before := switchPGLease(t, s, ctx, c.StepID)
		rb, in := f.readIntent(t, c)
		if _, _, created, e := s.PrepareIngressSwitchReadback(ctx, f.authority, in); e != nil || created {
			t.Fatal("same version/original step started a second GET intent", e)
		}
		if switchPGCount(t, s, ctx, `SELECT count(*) FROM mail.ingress_switch_readback WHERE step_id=$1`, c.StepID) != 1 {
			t.Fatal("duplicate read intent multiplied")
		}
		got := switchPGActualRead(t, f, rb)
		out, e := s.RecordIngressSwitchReadback(ctx, rb, got, IngressSwitchDeployment{})
		if e != nil {
			t.Fatal(e)
		}
		history := switchPGOnlyReadback(t, out, c.StepID, rb.ID)
		if history.State != "history-only" || history.AdvancedChild || switchPGOnlyChild(t, out).State != "pending" {
			t.Fatal("Core unknown converted history into a provider confirmation")
		}
		// The same explicit input remains a no-op even after its first GET finished.
		if _, _, created, e := s.PrepareIngressSwitchReadback(ctx, f.authority, in); e != nil || created {
			t.Fatal("old version resumed a new GET", e)
		}
		rb2, _ := f.readIntent(t, c)
		if rb2.ID == rb.ID || rb2.Version <= rb.Version {
			t.Fatal("new read did not require new current version")
		}
		got2 := switchPGActualRead(t, f, rb2)
		out, e = s.RecordIngressSwitchReadback(ctx, rb2, got2, f.deployment(t))
		if e != nil {
			t.Fatal(e)
		}
		current := switchPGOnlyReadback(t, out, c.StepID, rb2.ID)
		if current.State != "observed" || !current.AdvancedChild || switchPGOnlyChild(t, out).State != "target-local-confirmed" {
			t.Fatal("independent current GET failed to settle exact expired original outcome")
		}
		if switchPGLease(t, s, ctx, c.StepID) != before {
			t.Fatal("readback extended or replaced expired mutation lease")
		}
		if e = s.IssueIngressSwitchExistingObservation(ctx, c, got2); e == nil {
			t.Fatal("history settlement revived original mutation claim")
		}
	})
	for _, kind := range []string{"core-unavailable", "private-binding", "gate", "probe", "mailbox-epoch", "claim", "postgres-epoch", "administrator", "five-second-proof"} {
		t.Run("first-commit-then-"+kind+"-is-history-only", func(t *testing.T) {
			v := f.start(t, f.resource.DefaultAddress)
			c, _ := f.existingIssued(t, v.OperationID)
			rb, _ := f.readIntent(t, c)
			got := switchPGActualRead(t, f, rb)
			d := f.deployment(t)
			lease := switchPGLease(t, s, ctx, c.StepID)
			providers := switchPGProviderRows(t, s, ctx)
			var originalSnapshot []byte
			var originalFingerprint string
			var originalEpoch int64
			if e := s.DB.QueryRowContext(ctx, `SELECT m.authorization_epoch,p.snapshot,p.fingerprint FROM mail.mailbox m JOIN mail.mailbox_projection p ON p.mailbox_id=m.id WHERE m.id=$1`, f.resource.ID).Scan(&originalEpoch, &originalSnapshot, &originalFingerprint); e != nil {
				t.Fatal(e)
			}
			originalGroup := f.authority.Group
			var originalPG time.Time
			if e := s.DB.QueryRowContext(ctx, `SELECT postgres_started_at FROM mail.ingress_switch_request WHERE id=$1`, c.RequestID).Scan(&originalPG); e != nil {
				t.Fatal(e)
			}
			restore := func() {
				switch kind {
				case "gate":
					activationPGExec(t, s, ctx, `UPDATE mail.ingress_source_activation SET gate_version=$2 WHERE source_id=$1`, f.source, d.Publication.GateVersion)
				case "probe":
					activationPGExec(t, s, ctx, `UPDATE mail.ingress_source_activation SET publication_probe_version=$2 WHERE source_id=$1`, f.source, d.Publication.ProbeVersion)
				case "mailbox-epoch":
					activationPGExec(t, s, ctx, `UPDATE mail.mailbox SET authorization_epoch=$2 WHERE id=$1`, f.resource.ID, originalEpoch)
				case "claim":
					activationPGExec(t, s, ctx, `UPDATE mail.mailbox_projection SET snapshot=$2::jsonb,fingerprint=$3 WHERE mailbox_id=$1`, f.resource.ID, originalSnapshot, originalFingerprint)
				case "postgres-epoch":
					activationPGExec(t, s, ctx, `UPDATE mail.ingress_switch_request SET postgres_started_at=$2 WHERE id=$1`, c.RequestID, originalPG)
				case "administrator":
					activationPGExec(t, s, ctx, `UPDATE mail.admission_group SET anchor=$1 WHERE role='administrator'`, originalGroup)
				}
			}
			defer restore()
			if kind == "private-binding" {
				raw, _ := json.Marshal(d.Binding)
				var changed application.MailVerificationPublicBinding
				if json.Unmarshal(raw, &changed) != nil {
					t.Fatal("binding fixture")
				}
				changed.DesiredConfigVersion = "cfgv-" + strings.Repeat("9", 64)
				d.Binding = &changed
			}
			if kind == "core-unavailable" {
				d = IngressSwitchDeployment{}
			}
			fault := &switchPGCommitFault{}
			fault.after = func(n int64) error {
				if n != 1 {
					return nil
				}
				// Real COMMIT has finished. Observe acknowledged first-phase SQL before
				// the controlled competing write, not a sleep or a mocked row result.
				if switchPGCount(t, s, ctx, `SELECT count(*) FROM mail.ingress_switch_readback WHERE id=$1 AND state='history-only' AND observed IS NOT NULL AND NOT advanced_child`, rb.ID) != 1 {
					t.Fatal("history was not committed before current-proof revalidation")
				}
				switch kind {
				case "gate":
					activationPGExec(t, s, ctx, `UPDATE mail.ingress_source_activation SET gate_version=gate_version+1 WHERE source_id=$1`, f.source)
				case "probe":
					activationPGExec(t, s, ctx, `UPDATE mail.ingress_source_activation SET publication_probe_version=publication_probe_version+1 WHERE source_id=$1`, f.source)
				case "mailbox-epoch":
					activationPGExec(t, s, ctx, `UPDATE mail.mailbox SET authorization_epoch=authorization_epoch+1 WHERE id=$1`, f.resource.ID)
				case "claim":
					var snapshot projectionSnapshot
					if json.Unmarshal(originalSnapshot, &snapshot) != nil || snapshot.Schema != "anas.mailbox-projection/v1" {
						t.Fatal("claim drift original snapshot invalid")
					}
					snapshot.Resource.Addresses = append([]identity.AddressResource(nil), snapshot.Resource.Addresses...)
					nextVersion := activationPGID(t)
					matches := 0
					for i := range snapshot.Resource.Addresses {
						if snapshot.Resource.Addresses[i].Address == c.Target.Address {
							if snapshot.Resource.Addresses[i].Version != c.Target.ClaimVersion {
								t.Fatal("claim drift original target version changed")
							}
							snapshot.Resource.Addresses[i].Version = nextVersion
							matches++
						}
					}
					if matches != 1 || nextVersion == c.Target.ClaimVersion {
						t.Fatal("claim drift requires one target and a new version")
					}
					fingerprint, raw, e := ProjectionFingerprint(snapshot.Resource)
					if e != nil || fingerprint == originalFingerprint {
						t.Fatal("claim drift did not produce a new valid projection", e)
					}
					activationPGExec(t, s, ctx, `UPDATE mail.mailbox_projection SET snapshot=$2::jsonb,fingerprint=$3 WHERE mailbox_id=$1`, f.resource.ID, raw, fingerprint)
					projection, e := s.MailboxProjection(ctx, f.resource.ID)
					if e != nil || projection.Fingerprint != fingerprint {
						t.Fatal("claim drift produced an unreadable projection", e)
					}
				case "postgres-epoch":
					activationPGExec(t, s, ctx, `UPDATE mail.ingress_switch_request SET postgres_started_at=postgres_started_at-interval '1 second' WHERE id=$1`, c.RequestID)
				case "administrator":
					activationPGExec(t, s, ctx, `UPDATE mail.admission_group SET anchor=$1 WHERE role='administrator'`, activationPGID(t))
				case "five-second-proof":
					switchPGWaitDB(t, s, ctx, d.CheckedAt.Add(5100*time.Millisecond))
				}
				return nil
			}
			injected := switchPGFaultStore(t, ctx, fault)
			callCtx := ctx
			cancel := func() {}
			if kind == "five-second-proof" {
				switchPGWaitDB(t, s, ctx, d.CheckedAt.Add(4*time.Second))
				callCtx, cancel = context.WithTimeout(ctx, 3*time.Second)
			}
			defer cancel()
			out, e := injected.RecordIngressSwitchReadback(callCtx, rb, got, d)
			if e != nil {
				t.Fatal("known second-phase rejection lost acknowledged history", e)
			}
			history := switchPGOnlyReadback(t, out, c.StepID, rb.ID)
			if history.State != "history-only" || history.AdvancedChild || switchPGOnlyChild(t, out).State != "pending" {
				t.Fatal("new drift advanced a child from stale proof")
			}
			if fault.commits.Load() != 1 {
				t.Fatal("rejected second phase committed additional state")
			}
			if switchPGLease(t, s, ctx, c.StepID) != lease || !reflect.DeepEqual(providers, switchPGProviderRows(t, s, ctx)) {
				t.Fatal("history-only revalidation changed lease/provider/source state")
			}
		})
	}
	for _, lostAt := range []int64{1, 2} {
		t.Run(fmt.Sprintf("real-commit-%d-ack-unknown-no-replay", lostAt), func(t *testing.T) {
			v := f.start(t, f.resource.DefaultAddress)
			c, _ := f.existingIssued(t, v.OperationID)
			rb, _ := f.readIntent(t, c)
			got := switchPGActualRead(t, f, rb)
			d := f.deployment(t)
			lease := switchPGLease(t, s, ctx, c.StepID)
			fault := &switchPGCommitFault{loseAt: lostAt}
			injected := switchPGFaultStore(t, ctx, fault)
			out, e := injected.RecordIngressSwitchReadback(ctx, rb, got, d)
			if !errors.Is(e, errSwitchPGCommitAckLost) || out.OperationID != "" || fault.commits.Load() != lostAt {
				t.Fatal("unknown COMMIT converted into acknowledgement or automatic retry")
			}
			// Only independent SELECTs inspect the actually committed DB; the failed
			// Record/Prepare/issue is never replayed to discover or repair its outcome.
			var state, child string
			var advanced bool
			if e = s.DB.QueryRowContext(ctx, `SELECT rb.state,rb.advanced_child,c.state FROM mail.ingress_switch_readback rb JOIN mail.ingress_switch_step st ON st.id=rb.step_id JOIN mail.ingress_switch_child c ON c.id=st.child_id WHERE rb.id=$1`, rb.ID).Scan(&state, &advanced, &child); e != nil {
				t.Fatal(e)
			}
			if lostAt == 1 && (state != "history-only" || advanced || child != "pending") {
				t.Fatal("first real COMMIT fault unexpectedly advanced original outcome")
			}
			if lostAt == 2 && (state != "observed" || !advanced || child != "target-local-confirmed") {
				t.Fatal("second COMMIT was not a real acknowledged-by-DB transaction")
			}
			if switchPGCount(t, s, ctx, `SELECT count(*) FROM mail.ingress_switch_readback WHERE step_id=$1`, c.StepID) != 1 || switchPGLease(t, s, ctx, c.StepID) != lease {
				t.Fatal("commit fault changed original lease or multiplied read intents")
			}
		})
	}
	t.Run("new-source-operation-exact-original-readback", func(t *testing.T) {
		v := f.start(t, f.resource.Addresses[1].Address)
		c, op, got := f.issueSource(t, v.OperationID, f.resource.Addresses[1].Address)
		if e := s.FailIngressSwitchStep(ctx, c, "external-unavailable"); e != nil {
			t.Fatal(e)
		}
		original := switchPGLease(t, s, ctx, c.StepID)
		rb, _ := f.readIntent(t, c)
		got.StartedAt = activationPGNow(t, s, ctx)
		got.CheckedAt = got.StartedAt
		out, e := s.RecordIngressSwitchReadback(ctx, rb, got, f.deployment(t))
		if e != nil {
			t.Fatal(e)
		}
		r := switchPGOnlyReadback(t, out, c.StepID, rb.ID)
		if r.State != "observed" || !r.AdvancedChild || switchPGOnlyChild(t, out).State != "target-local-confirmed" || switchPGCount(t, s, ctx, `SELECT count(*) FROM mail.ingress_route_operation WHERE id=$1 AND state='confirmed' AND cutover_step_id=$2`, op.ID, c.StepID) != 1 {
			t.Fatal("exact issued source operation did not settle atomically")
		}
		if switchPGLease(t, s, ctx, c.StepID) != original {
			t.Fatal("readback changed original mutation time authority")
		}
	})
	t.Run("restored-metadata-fences-old-reader-preserves-history", func(t *testing.T) {
		v := f.start(t, f.resource.DefaultAddress)
		c, _ := f.existingIssued(t, v.OperationID)
		rb, _ := f.readIntent(t, c)
		got := switchPGActualRead(t, f, rb)
		var livePG time.Time
		if e := s.DB.QueryRowContext(ctx, `SELECT pg_postmaster_start_time()`).Scan(&livePG); e != nil {
			t.Fatal(e)
		}
		proofBefore := activationPGRows(t, s, ctx, "setup_verification_inbound_proof", activationPGColumns(t, s, ctx, "setup_verification_inbound_proof"), false)
		oldTasks := activationPGRows(t, s, ctx, "ingress_message", activationPGColumns(t, s, ctx, "ingress_message"), false)
		// Restored persisted-metadata model only: the live PostgreSQL process and
		// clock stay unchanged. Normal Migrate must fence these saved authorizations.
		activationPGExec(t, s, ctx, `UPDATE mail.runtime_start SET postgres_started_at=pg_postmaster_start_time()-interval '1 second'; UPDATE mail.ingress_source_activation SET activated_postgres_at=pg_postmaster_start_time()-interval '1 second' WHERE policy='activated'; UPDATE mail.ingress_switch_request SET postgres_started_at=pg_postmaster_start_time()-interval '1 second'; UPDATE mail.ingress_switch_step SET postgres_started_at=pg_postmaster_start_time()-interval '1 second'`)
		if e := s.Migrate(ctx); e != nil {
			t.Fatal(e)
		}
		var afterPG time.Time
		if e := s.DB.QueryRowContext(ctx, `SELECT pg_postmaster_start_time()`).Scan(&afterPG); e != nil || !livePG.Equal(afterPG) {
			t.Fatal("fixture claimed a process restart instead of restored metadata")
		}
		if _, e := s.IngressSwitch(ctx, f.authority, c.OperationID); e == nil {
			t.Fatal("old reader session survived restore fencing")
		}
		if _, e := s.RecordIngressSwitchReadback(ctx, rb, got, IngressSwitchDeployment{}); e == nil {
			t.Fatal("old in-flight reader committed after session fencing")
		}
		if switchPGCount(t, s, ctx, `SELECT count(*) FROM mail.ingress_switch_readback WHERE id=$1 AND observed IS NOT NULL`, rb.ID) != 0 {
			t.Fatal("revoked old reader produced positive history")
		}
		if e := s.FailIngressSwitchReadback(ctx, rb, "authorization-changed"); e != nil {
			t.Fatal("negative reader cleanup after revocation", e)
		}
		if claims, e := s.IngressPublicationClaims(ctx); e != nil || len(claims) != 0 {
			t.Fatal("restored PG authority automatically recaptured publication", e)
		}
		if _, e := s.IngressPublicationStamp(ctx, f.source, f.generation); e == nil {
			t.Fatal("old activation stamp remained current")
		}
		now := activationPGNow(t, s, ctx)
		_, cookie, e := s.AdmitSession(ctx, VerifiedLogin{OwnerAnchor: f.authority.Owner, Issuer: "https://identity.example.com", SID: activationPGID(t), AuthenticatedAt: now, Expires: now.Add(time.Hour)})
		if e != nil {
			t.Fatal(e)
		}
		fresh := f.authority
		fresh.Session = cookie
		history, e := s.IngressSwitch(ctx, fresh, c.OperationID)
		if e != nil || history.State != "blocked" || history.Reason != "postgres-restarted" || !history.RequiresRevalidation {
			t.Fatal("fresh reader revived restored request authority", e)
		}
		next := IngressSwitchStepRequest{OperationID: c.OperationID, Version: history.Version, Address: c.Target.Address, Action: "reconcile", StepOperationID: c.StepOperationID}
		nextRead, _, created, e := s.PrepareIngressSwitchReadback(ctx, fresh, next)
		if e != nil || !created {
			t.Fatal("new current administrator could not read original outcome", e)
		}
		exact := switchPGActualRead(t, f, nextRead)
		history, e = s.RecordIngressSwitchReadback(ctx, nextRead, exact, IngressSwitchDeployment{})
		if e != nil {
			t.Fatal(e)
		}
		r := switchPGOnlyReadback(t, history, c.StepID, nextRead.ID)
		if r.State != "history-only" || r.AdvancedChild {
			t.Fatal("restored history-only GET renewed activation")
		}
		mutated := IngressSwitchStepRequest{OperationID: c.OperationID, Version: history.Version, Address: c.Target.Address, Action: "target-local", StepOperationID: switchPGOperation(t)}
		if _, _, created, e = s.PrepareIngressSwitchStep(ctx, fresh, mutated, IngressSwitchDeployment{}); e == nil || created {
			t.Fatal("fresh person session supplied missing current Core/PG publication")
		}
		if !reflect.DeepEqual(proofBefore, activationPGRows(t, s, ctx, "setup_verification_inbound_proof", activationPGColumns(t, s, ctx, "setup_verification_inbound_proof"), false)) || !reflect.DeepEqual(oldTasks, activationPGRows(t, s, ctx, "ingress_message", activationPGColumns(t, s, ctx, "ingress_message"), false)) {
			t.Fatal("authorization restore changed already accepted source/native history")
		}
	})
}

// Read-only fixture adapters preserve the complete exact tuple; neither sorts
// away a field nor claims these typed source facts came from an external API.
func switchPGOpen(state IngressRouteResult) []IngressRoute {
	out := []IngressRoute{}
	for _, binding := range state.Bindings {
		if binding.ClosedSequence == nil {
			out = append(out, IngressRoute{Address: binding.Address, MailboxID: binding.MailboxID, OwnerAnchor: binding.OwnerAnchor, ClaimVersion: binding.ClaimVersion})
		}
	}
	return out
}
func switchPGSorted(routes []IngressRoute) []IngressRoute {
	out := append([]IngressRoute{}, routes...)
	sort.Slice(out, func(i, j int) bool { return out[i].Address < out[j].Address })
	return out
}
