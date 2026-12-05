// TEST_CASES: MAILMOD-T-009, MAILMOD-T-120
package main

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/mail/cloudrelay"
	"github.com/anas-project/ANAS/modules/mail/identity"
	"github.com/anas-project/ANAS/modules/mail/ingress"
	"github.com/anas-project/ANAS/modules/mail/store"
)

// These tests execute the actual coordinator, normal-selection Store method,
// SourceClient TLS and RouteSync against a real local source HTTP handler.
// PostgreSQL query results and the final provider boundary are controlled test
// doubles. They prove the requested intent/real HTTP boundary, not a real PG or
// public provider deployment. The separate four PG functions cover Store SQL.
type normalProjectionFixture struct {
	resource identity.MailboxResource
	revision string
	applied  bool
	reason   string
}
type normalForwardFact struct {
	route                           store.IngressRoute
	state, id, fingerprint, cutover string
}
type normalSQLModel struct {
	mu           sync.Mutex
	sources      map[string]store.IngressSwitchSource
	allowed      map[string]bool
	policies     map[string]string
	known        map[string][]store.IngressRoute
	history      map[string][]store.IngressRoute
	projections  []normalProjectionFixture
	workers      map[string][]store.CloudflareRuleBinding
	forwards     map[string][]normalForwardFact
	uncertain    map[string]bool
	queryFailure string
	queryError   error
	writes       int
	readTx       int
}
type normalConnector struct{ model *normalSQLModel }
type normalDriver struct{ model *normalSQLModel }
type normalConn struct{ model *normalSQLModel }
type normalTx struct{}
type normalRows struct {
	values   [][]driver.Value
	columns  int
	position int
}

func (c normalConnector) Connect(context.Context) (driver.Conn, error) {
	return &normalConn{c.model}, nil
}
func (c normalConnector) Driver() driver.Driver         { return normalDriver{c.model} }
func (d normalDriver) Open(string) (driver.Conn, error) { return &normalConn{d.model}, nil }
func (*normalConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("unexpected prepare") }
func (*normalConn) Close() error                        { return nil }
func (*normalConn) Begin() (driver.Tx, error)           { return nil, errors.New("unbounded transaction") }
func (c *normalConn) BeginTx(_ context.Context, opts driver.TxOptions) (driver.Tx, error) {
	if !opts.ReadOnly || opts.Isolation != driver.IsolationLevel(sql.LevelRepeatableRead) {
		return nil, errors.New("normal selection not RR read-only")
	}
	c.model.mu.Lock()
	c.model.readTx++
	c.model.mu.Unlock()
	return normalTx{}, nil
}
func (normalTx) Commit() error   { return nil }
func (normalTx) Rollback() error { return nil }
func (r *normalRows) Columns() []string {
	out := make([]string, r.columns)
	for i := range out {
		out[i] = fmt.Sprint("c", i)
	}
	return out
}
func (*normalRows) Close() error { return nil }
func (r *normalRows) Next(dest []driver.Value) error {
	if r.position >= len(r.values) {
		return io.EOF
	}
	copy(dest, r.values[r.position])
	r.position++
	return nil
}
func normalResult(n int, values ...[]driver.Value) driver.Rows {
	return &normalRows{values: values, columns: n}
}
func (c *normalConn) ExecContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Result, error) {
	c.model.mu.Lock()
	defer c.model.mu.Unlock()
	c.model.writes++
	return nil, fmt.Errorf("unexpected SQL write: %s", query)
}
func (c *normalConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	m := c.model
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.queryFailure != "" && strings.Contains(query, m.queryFailure) {
		return nil, m.queryError
	}
	arg := func(i int) string {
		if i >= len(args) {
			return ""
		}
		v, _ := args[i].Value.(string)
		return v
	}
	source := arg(0)
	switch {
	case strings.HasPrefix(query, "SELECT active_step_id IS NULL"):
		if _, ok := m.sources[source]; !ok {
			return normalResult(1), nil
		}
		draining := len(args) > 2 && args[2].Value == true
		return normalResult(1, []driver.Value{m.allowed[source] || draining && m.policies[source] == "activated"}), nil
	case strings.HasPrefix(query, "SELECT policy FROM mail.ingress_source_activation"):
		return normalResult(1, []driver.Value{m.policies[source]}), nil
	case strings.HasPrefix(query, "SELECT mode,domains,structural_fingerprint,provenance"):
		s, ok := m.sources[source]
		if !ok || s.Generation != arg(1) {
			return normalResult(4), nil
		}
		raw, _ := json.Marshal(s.Domains)
		return normalResult(4, []driver.Value{s.Mode, raw, s.Structure, "deployed-runtime"}), nil
	case strings.HasPrefix(query, "SELECT domains FROM mail.ingress_cutover_source"):
		rows := [][]driver.Value{}
		for id, s := range m.sources {
			if id != source && s.Mode == "draining" {
				raw, _ := json.Marshal(s.Domains)
				rows = append(rows, []driver.Value{raw})
			}
		}
		return normalResult(1, rows...), nil
	case strings.HasPrefix(query, "SELECT address,mailbox_id::text,owner_anchor,claim_version::text FROM mail.ingress_binding"):
		rows := [][]driver.Value{}
		for _, r := range m.known[source] {
			rows = append(rows, []driver.Value{r.Address, r.MailboxID, r.OwnerAnchor, r.ClaimVersion})
		}
		return normalResult(4, rows...), nil
	case strings.HasPrefix(query, "SELECT id FROM mail.ingress_binding"):
		rows := [][]driver.Value{}
		for _, r := range m.known[source] {
			b := store.IngressBinding{SourceID: source, Generation: arg(1), Address: r.Address, MailboxID: r.MailboxID, OwnerAnchor: r.OwnerAnchor, ClaimVersion: r.ClaimVersion}
			rows = append(rows, []driver.Value{b.Key()})
		}
		return normalResult(1, rows...), nil
	case strings.Contains(query, "FROM mail.mailbox_projection p JOIN mail.mailbox m"):
		rows := [][]driver.Value{}
		for _, p := range m.projections {
			fp, raw, e := store.ProjectionFingerprint(p.resource)
			if e != nil {
				return nil, e
			}
			rows = append(rows, []driver.Value{p.resource.ID, p.resource.OwnerAnchor, "fixture-login", "fixture-storage", "fixture-roundcube", p.resource.State, p.resource.DefaultAddress, p.revision, fp, int64(1), raw, p.applied, p.reason})
		}
		return normalResult(13, rows...), nil
	case strings.HasPrefix(query, "SELECT policy,COALESCE(canary_id::text,'')"):
		return normalResult(8, []driver.Value{m.policies[source], "", nil, "unobserved", nil, time.Now().UTC(), time.Now().UTC()}), nil
	case strings.HasPrefix(query, "SELECT source_id,generation,address,worker,COALESCE(rule_id,'')"):
		rows := [][]driver.Value{}
		for _, v := range m.workers[source] {
			var at driver.Value
			if v.ObservedAt != nil {
				at = *v.ObservedAt
			}
			rows = append(rows, []driver.Value{v.SourceID, v.Generation, v.Address, v.Worker, v.Fact.ID, v.Fact.Fingerprint, at})
		}
		return normalResult(7, rows...), nil
	case strings.HasPrefix(query, "SELECT count(*)>0,COALESCE(bool_or(mailbox_id::text="):
		known, exact := false, false
		for _, r := range m.history[source] {
			if r.Address == arg(2) {
				known = true
				if r.MailboxID == arg(3) && r.OwnerAnchor == arg(4) && r.ClaimVersion == arg(5) {
					exact = true
				}
			}
		}
		return normalResult(2, []driver.Value{known, exact}), nil
	case strings.HasPrefix(query, "SELECT b.address,b.mailbox_id::text,b.owner_anchor,b.claim_version::text,r.state"):
		rows := [][]driver.Value{}
		for _, v := range m.forwards[source] {
			r := v.route
			rows = append(rows, []driver.Value{r.Address, r.MailboxID, r.OwnerAnchor, r.ClaimVersion, v.state, v.id, v.fingerprint, v.cutover})
		}
		return normalResult(8, rows...), nil
	case strings.HasPrefix(query, "SELECT EXISTS(SELECT 1 FROM mail.cloudflare_rule_operation WHERE source_id=$1 AND cutover_step_id"):
		return normalResult(1, []driver.Value{m.uncertain[source]}), nil
	}
	return nil, fmt.Errorf("unmodeled read query: %s", query)
}

type normalRouteLedger struct {
	model              *normalSQLModel
	source, generation string
	operations         map[string]store.IngressRouteOperation
	counter            int
	failure            error
}

func (l *normalRouteLedger) StageSourceRoutes(_ context.Context, source, generation string, routes []store.IngressRoute, _ map[string]string) (store.IngressRouteOperation, error) {
	if l.failure != nil {
		return store.IngressRouteOperation{}, l.failure
	}
	fp, _, e := store.IngressRoutesFingerprint(routes)
	if e != nil {
		return store.IngressRouteOperation{}, e
	}
	l.model.mu.Lock()
	known := append([]store.IngressRoute{}, l.model.known[source]...)
	l.model.mu.Unlock()
	expected, _, _ := store.IngressRoutesFingerprint(known)
	state := "prepared"
	if fp == expected {
		state = "confirmed"
	}
	l.counter++
	id := fmt.Sprintf("a0000000-0000-4000-8000-%012x", l.counter)
	op := store.IngressRouteOperation{ID: id, SourceID: source, Generation: generation, Fingerprint: fp, Routes: append([]store.IngressRoute{}, routes...), State: state, ExpectedRevision: 1}
	l.operations[id] = op
	return op, nil
}
func (l *normalRouteLedger) IssueSourceRoutes(_ context.Context, op store.IngressRouteOperation) error {
	if _, ok := l.operations[op.ID]; !ok {
		return errors.New("unknown intent")
	}
	return nil
}
func (l *normalRouteLedger) ObserveSourceRoutes(_ context.Context, result store.IngressRouteResult) error {
	l.model.mu.Lock()
	defer l.model.mu.Unlock()
	rows := []store.IngressRoute{}
	for _, b := range result.Bindings {
		r := store.IngressRoute{Address: b.Address, MailboxID: b.MailboxID, OwnerAnchor: b.OwnerAnchor, ClaimVersion: b.ClaimVersion}
		if b.ClosedSequence == nil {
			rows = append(rows, r)
		}
	}
	l.model.known[l.source] = rows
	return nil
}
func (*normalRouteLedger) SourceRoutesFailed(context.Context, store.IngressRouteOperation, string) error {
	return nil
}

type normalForwardIO struct {
	client  *http.Client
	url     string
	failure error
}

func (p *normalForwardIO) call(ctx context.Context, operation string, routes []ingress.Route) error {
	raw, _ := json.Marshal(routes)
	request, e := http.NewRequestWithContext(ctx, http.MethodPost, p.url+"/controlled-provider/"+operation, strings.NewReader(string(raw)))
	if e != nil {
		return e
	}
	response, e := p.client.Do(request)
	if e != nil {
		return e
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, response.Body)
	if response.StatusCode != http.StatusNoContent {
		return errors.New("controlled provider response")
	}
	return p.failure
}
func (p *normalForwardIO) Synchronize(ctx context.Context, routes []ingress.Route) error {
	return p.call(ctx, "synchronize", routes)
}
func (p *normalForwardIO) PrepareDestinations(ctx context.Context, routes []ingress.Route) error {
	return p.call(ctx, "prepare-destinations", routes)
}
func (p *normalForwardIO) PreflightCutoverWithForwards(ctx context.Context, routes []ingress.Route, _ []*ingress.CloudflareRuleSync, _ []*ingress.ForwardSync) error {
	return p.call(ctx, "preflight", routes)
}

type normalSourceFixture struct {
	id              string
	client          *ingress.SourceClient
	ledger          *normalRouteLedger
	forward         *normalForwardIO
	mu              sync.Mutex
	sourceWrites    int
	providerCalls   map[string]int
	providerDesired [][]store.IngressRoute
	readStatus      int
}
type normalCoordinatorFixture struct {
	runtime *ingressRuntime
	data    store.Store
	model   *normalSQLModel
	sources []*normalSourceFixture
	routes  []store.IngressRoute
}

func normalID(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012x", n) }
func normalFixture(t *testing.T, modes ...string) *normalCoordinatorFixture {
	t.Helper()
	resource := identity.MailboxResource{ID: normalID(100), OwnerAnchor: normalID(101), Kind: "primary", DefaultAddress: "first@example.test", State: "active", Version: normalID(102), OperationID: normalID(102), OperationState: "complete", Addresses: []identity.AddressResource{
		{Address: "first@example.test", Kind: "primary", State: "active", Version: normalID(103), OperationID: normalID(103), OperationState: "complete"},
		{Address: "second@example.test", Kind: "alias", State: "active", Version: normalID(104), OperationID: normalID(104), OperationState: "complete"},
	}}
	m := &normalSQLModel{sources: map[string]store.IngressSwitchSource{}, allowed: map[string]bool{}, policies: map[string]string{}, known: map[string][]store.IngressRoute{}, history: map[string][]store.IngressRoute{}, workers: map[string][]store.CloudflareRuleBinding{}, forwards: map[string][]normalForwardFact{}, uncertain: map[string]bool{}, projections: []normalProjectionFixture{{resource: resource, revision: normalID(105), applied: true}}}
	db := sql.OpenDB(normalConnector{m})
	t.Cleanup(func() { _ = db.Close() })
	f := &normalCoordinatorFixture{model: m, data: store.Store{DB: db}, runtime: &ingressRuntime{store: store.Store{DB: db}, entries: map[string]ingressEntry{}}}
	for _, address := range resource.Addresses {
		f.routes = append(f.routes, store.IngressRoute{Address: address.Address, MailboxID: resource.ID, OwnerAnchor: resource.OwnerAnchor, ClaimVersion: address.Version})
	}
	for index, mode := range modes {
		id, generation := normalID(index+1), normalID(index+11)
		dir := t.TempDir()
		if e := os.Chmod(dir, 0700); e != nil {
			t.Fatal(e)
		}
		ledger, e := cloudrelay.InitializeRouteLedger(dir, id, generation, []string{"example.test"})
		if e != nil {
			t.Fatal(e)
		}
		originals, e := cloudrelay.InitializeOriginalStore(ledger, 8<<20, 7)
		if e != nil {
			t.Fatal(e)
		}
		reader, control := strings.Repeat(string(rune('a'+2*index)), 64), strings.Repeat(string(rune('b'+2*index)), 64)
		handler, e := cloudrelay.NewSourceHandler(originals, reader, control, nil)
		if e != nil {
			t.Fatal(e)
		}
		v := &normalSourceFixture{id: id, providerCalls: map[string]int{}}
		server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/controlled-provider/") {
				var routes []store.IngressRoute
				if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&routes) != nil {
					http.Error(w, "bad controlled request", 400)
					return
				}
				v.mu.Lock()
				v.providerCalls[strings.TrimPrefix(r.URL.Path, "/controlled-provider/")]++
				v.providerDesired = append(v.providerDesired, routes)
				v.mu.Unlock()
				w.WriteHeader(http.StatusNoContent)
				return
			}
			v.mu.Lock()
			status := v.readStatus
			if r.URL.Path == "/v1/routes" && r.Method == http.MethodPost {
				v.sourceWrites++
			}
			v.mu.Unlock()
			if status != 0 && r.URL.Path == "/v1/routes" && r.Method == http.MethodGet {
				w.WriteHeader(status)
				return
			}
			if r.URL.Path == "/v1/status" {
				if r.Header.Get("Authorization") != "Bearer "+reader {
					w.WriteHeader(401)
					return
				}
				_ = json.NewEncoder(w).Encode(ingress.SourceStatus{Schema: "anas.mail-source/v1", SourceID: id, Generation: generation, CapacityBytes: 8 << 20, DeliveredDays: 7, AccountQuota: "unknown", Notifications: "unconfigured", ForwardDomain: "in.example.test"})
				return
			}
			handler.ServeHTTP(w, r)
		}))
		t.Cleanup(server.Close)
		ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
		client, e := ingress.NewSourceClient(ingress.SourceConfig{ID: id, Generation: generation, Origin: server.URL, Domains: []string{"example.test"}, Token: reader, ControlToken: control, AdditionalCA: ca})
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(client.Close)
		// Seed exact owned source state through the real protected source API.
		initial := []store.IngressRoute{f.routes[0]}
		if index > 0 {
			initial = []store.IngressRoute{}
		}
		if _, e = client.ReplaceRoutes(t.Context(), 0, normalID(index+21), initial); e != nil {
			t.Fatal(e)
		}
		m.known[id] = append([]store.IngressRoute{}, initial...)
		m.history[id] = append([]store.IngressRoute{}, initial...)
		if len(initial) > 0 {
			m.forwards[id] = []normalForwardFact{{route: initial[0], state: "created", id: strings.Repeat("1", 32), fingerprint: strings.Repeat("2", 64)}}
		}
		rl := &normalRouteLedger{model: m, source: id, generation: generation, operations: map[string]store.IngressRouteOperation{}}
		provider := &normalForwardIO{client: server.Client(), url: server.URL}
		spec := ingress.SourceSpec{ID: id, Generation: generation, Origin: server.URL, Provider: "cloud-relay", Mode: mode, Domains: []string{"example.test"}, CapacityBytes: 8 << 20, DeliveredDays: 7, CloudflareForward: &ingress.CloudflareForwardSpec{AccountID: strings.Repeat("3", 32), ZoneID: strings.Repeat("4", 32), Domain: "in.example.test"}}
		scope, e := ingressSwitchSourceSpec(spec)
		if e != nil {
			t.Fatal(e)
		}
		m.sources[id] = scope
		m.allowed[id] = true
		m.policies[id] = "legacy-unverified"
		f.runtime.entries[id] = ingressEntry{client: client, spec: spec, routes: &ingress.RouteSync{Ledger: rl, Source: client, ID: id, Generation: generation}, forward: provider}
		v.client, v.ledger, v.forward = client, rl, provider
		v.sourceWrites = 0
		f.sources = append(f.sources, v)
	}
	return f
}
func normalOpen(t *testing.T, v *normalSourceFixture) []store.IngressRoute {
	t.Helper()
	state, e := v.client.ReadRoutes(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	out := []store.IngressRoute{}
	for _, b := range state.Bindings {
		if b.ClosedSequence == nil {
			out = append(out, b.Route)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Address < out[j].Address })
	return out
}
func normalSelection(t *testing.T, f *normalCoordinatorFixture, index int) store.IngressNormalRoutes {
	t.Helper()
	v := f.sources[index]
	scope := f.model.sources[v.id]
	out, e := f.data.IngressNormalRouteSelection(t.Context(), scope, nil, normalOpen(t, v))
	if e != nil {
		t.Fatal(e)
	}
	return out
}

// Negative control uses only the original coordinator overlay with these same
// assertions. Its empty desired set for a single draining source actually
// reaches the controlled source HTTPS POST and closes a still-current tuple.
func TestIngressNormalCoordinatorNoImplicitDrain(t *testing.T) {
	for _, state := range []string{"active", "disabled", "pending"} {
		t.Run(state, func(t *testing.T) {
			f := normalFixture(t, "draining")
			f.model.projections[0].resource.State = state
			if state == "pending" {
				f.model.projections[0].applied = false
			}
			e := f.runtime.Synchronize(t.Context(), nil)
			if e != nil {
				t.Fatalf("valid old receiving maintenance: %v", e)
			}
			got := normalOpen(t, f.sources[0])
			want := []store.IngressRoute{f.routes[0]}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("mode inferred withdrawal of current tuple: got %v want %v", got, want)
			}
			if f.sources[0].sourceWrites != 0 {
				t.Fatalf("source mutation without explicit switch: %d", f.sources[0].sourceWrites)
			}
			if f.runtime.cutoverReady {
				t.Fatal("ordinary maintenance marked cutover complete")
			}
			if f.model.writes != 0 || f.model.readTx == 0 {
				t.Fatal("normal selector did not remain read-only", f.model.writes, f.model.readTx)
			}
			if f.sources[0].providerCalls["prepare-destinations"] != 0 || f.sources[0].providerCalls["preflight"] != 0 {
				t.Fatal("implicit cutover provider preparation")
			}
		})
	}
}

func TestIngressNormalCoordinatorSelectionAndSafety(t *testing.T) {
	t.Run("paired-new-target-does-not-publish-or-prepare", func(t *testing.T) {
		f := normalFixture(t, "draining", "active")
		e := f.runtime.Synchronize(t.Context(), nil)
		var pending forwardPublicPending
		if !errors.As(e, &pending) || !onlyForwardPending(e) {
			t.Fatal("explicit switch wait not preserved", e)
		}
		if !reflect.DeepEqual(normalOpen(t, f.sources[0]), []store.IngressRoute{f.routes[0]}) || len(normalOpen(t, f.sources[1])) != 0 {
			t.Fatal("configuration expanded or closed a source")
		}
		if f.sources[0].sourceWrites != 0 || f.sources[1].sourceWrites != 0 {
			t.Fatal("mode inferred local write")
		}
		if f.sources[1].providerCalls["prepare-destinations"] != 0 || f.sources[1].providerCalls["preflight"] != 0 {
			t.Fatal("mode inferred provider preparation")
		}
		if f.runtime.cutoverReady {
			t.Fatal("pending marked cutover complete")
		}
	})
	t.Run("target-local-without-public-fact-holds-whole-provider", func(t *testing.T) {
		f := normalFixture(t, "draining", "active")
		target := f.sources[1]
		if _, e := target.client.ReplaceRoutes(t.Context(), 1, normalID(40), []store.IngressRoute{f.routes[0]}); e != nil {
			t.Fatal(e)
		}
		f.model.known[target.id] = []store.IngressRoute{f.routes[0]}
		f.model.history[target.id] = []store.IngressRoute{f.routes[0]}
		target.sourceWrites = 0
		selection := normalSelection(t, f, 1)
		if !selection.PublicHeld || len(selection.Local) != 1 || len(selection.Public) != 0 || selection.Reason != "explicit-switch-pending" {
			t.Fatal("local fact became public authority", selection)
		}
		e := f.runtime.Synchronize(t.Context(), nil)
		if !onlyForwardPending(e) || target.providerCalls["synchronize"] != 0 || target.sourceWrites != 0 {
			t.Fatal("held provider ran", e, target.providerCalls, target.sourceWrites)
		}
	})
	t.Run("closed-old-local-keeps-valid-public-without-delete", func(t *testing.T) {
		f := normalFixture(t, "draining")
		old := f.sources[0]
		if _, e := old.client.ReplaceRoutes(t.Context(), 1, normalID(41), []store.IngressRoute{}); e != nil {
			t.Fatal(e)
		}
		f.model.known[old.id] = []store.IngressRoute{}
		old.sourceWrites = 0
		selection := normalSelection(t, f, 0)
		if !selection.PublicHeld || len(selection.Local) != 0 || len(selection.Public) != 1 {
			t.Fatal("valid old public fact became removal", selection)
		}
		e := f.runtime.Synchronize(t.Context(), nil)
		if !onlyForwardPending(e) || old.providerCalls["synchronize"] != 0 || old.sourceWrites != 0 {
			t.Fatal("valid public route deleted or local reopened", e)
		}
	})
	for _, reason := range []string{"retained-address", "removed-address", "claim-version", "owner-reassigned", "directory-resource-missing"} {
		t.Run("real-revocation-"+reason, func(t *testing.T) {
			f := normalFixture(t, "draining")
			p := &f.model.projections[0]
			switch reason {
			case "retained-address":
				p.resource.DefaultAddress = "second@example.test"
				p.resource.Addresses[1].Kind = "primary"
				p.resource.Addresses[0].Kind = "alias"
				p.resource.Addresses[0].State = "retained"
			case "removed-address":
				p.resource.DefaultAddress = "second@example.test"
				p.resource.Addresses = p.resource.Addresses[1:]
				p.resource.Addresses[0].Kind = "primary"
			case "claim-version":
				p.resource.Addresses[0].Version = normalID(199)
			case "owner-reassigned":
				p.resource.OwnerAnchor = normalID(198)
			case "directory-resource-missing":
				p.reason = reason
			}
			e := f.runtime.Synchronize(t.Context(), nil)
			if e != nil {
				t.Fatal("actual claim revocation not cleaned", e)
			}
			if len(normalOpen(t, f.sources[0])) != 0 || f.sources[0].sourceWrites != 1 {
				t.Fatal("revoked receive tuple survived", f.sources[0].sourceWrites)
			}
			if f.sources[0].providerCalls["synchronize"] != 1 || len(f.sources[0].providerDesired[0]) != 0 {
				t.Fatal("safe public cleanup did not receive exact empty set")
			}
		})
	}
	t.Run("ordinary-active-unpaired-keeps-new-address-sync", func(t *testing.T) {
		f := normalFixture(t, "active")
		e := f.runtime.Synchronize(t.Context(), nil)
		if e != nil || !reflect.DeepEqual(normalOpen(t, f.sources[0]), f.routes) || f.sources[0].sourceWrites != 1 {
			t.Fatal("ordinary independent source publication lost", e)
		}
	})
	t.Run("staged-target-does-not-block-old-maintenance", func(t *testing.T) {
		f := normalFixture(t, "draining", "active")
		f.model.allowed[f.sources[1].id] = false
		f.model.policies[f.sources[1].id] = "staged"
		e := f.runtime.Synchronize(t.Context(), nil)
		if !onlyActivationSourcePending(e) || f.sources[0].providerCalls["synchronize"] != 1 || f.sources[1].providerCalls["synchronize"] != 0 {
			t.Fatal("staged target changed ordinary old-source scope", e)
		}
		if !reflect.DeepEqual(normalOpen(t, f.sources[0]), []store.IngressRoute{f.routes[0]}) {
			t.Fatal("staged source closed old tuple")
		}
	})
	t.Run("lapsed-publication-draining-source-still-withdraws", func(t *testing.T) {
		// Installing a replacement applies a new deployment, which ends the old
		// source's publication probe. Withdrawal of a revoked address must still run.
		f := normalFixture(t, "draining")
		f.model.allowed[f.sources[0].id] = false
		f.model.policies[f.sources[0].id] = "activated"
		p := &f.model.projections[0]
		p.resource.DefaultAddress = "second@example.test"
		p.resource.Addresses = p.resource.Addresses[1:]
		p.resource.Addresses[0].Kind = "primary"
		e := f.runtime.Synchronize(t.Context(), nil)
		if e != nil || len(normalOpen(t, f.sources[0])) != 0 || f.sources[0].providerCalls["synchronize"] != 1 {
			t.Fatal("lapsed draining source kept a revoked tuple", e)
		}
	})
	t.Run("lapsed-publication-active-source-holds-only-itself", func(t *testing.T) {
		f := normalFixture(t, "draining", "active")
		f.model.allowed[f.sources[1].id] = false
		f.model.policies[f.sources[1].id] = "activated"
		e := f.runtime.Synchronize(t.Context(), nil)
		if !onlyActivationSourcePending(e) || f.sources[0].providerCalls["synchronize"] != 1 || f.sources[1].providerCalls["synchronize"] != 0 || f.sources[1].sourceWrites != 0 {
			t.Fatal("lapsed active source blocked others or published", e)
		}
	})
	t.Run("missing-activation-policy-still-fails", func(t *testing.T) {
		f := normalFixture(t, "active")
		f.model.allowed[f.sources[0].id] = false
		f.model.policies[f.sources[0].id] = "unknown"
		e := f.runtime.Synchronize(t.Context(), nil)
		if e == nil || onlyActivationSourcePending(e) || !errors.Is(e, store.ErrIngressActivationRequired) {
			t.Fatal("unknown gate downgraded to pending", e)
		}
	})
	t.Run("unknown-source-readback-not-adopted", func(t *testing.T) {
		f := normalFixture(t, "draining")
		f.model.known[f.sources[0].id] = []store.IngressRoute{}
		_, e := f.data.IngressNormalRouteSelection(t.Context(), f.model.sources[f.sources[0].id], nil, normalOpen(t, f.sources[0]))
		if !errors.Is(e, store.ErrIngressSwitchUnknown) || f.sources[0].sourceWrites != 0 {
			t.Fatal("unknown cloud route adopted", e)
		}
	})
	t.Run("source-structure-drift-rejected", func(t *testing.T) {
		f := normalFixture(t, "draining")
		scope := f.model.sources[f.sources[0].id]
		scope.Structure = strings.Repeat("a", 64)
		_, e := f.data.IngressNormalRouteSelection(t.Context(), scope, nil, normalOpen(t, f.sources[0]))
		if !errors.Is(e, store.ErrIngressSwitchConflict) {
			t.Fatal("unknown configuration accepted", e)
		}
	})
}

func TestIngressNormalCoordinatorPendingNeverMasksFailure(t *testing.T) {
	for _, failure := range []struct {
		name string
		err  error
	}{
		{"authentication", ingress.ErrAuthentication}, {"network", ingress.ErrUnavailable}, {"storage", errors.New("controlled storage failure")},
	} {
		t.Run(failure.name, func(t *testing.T) {
			f := normalFixture(t, "draining", "active")
			f.sources[0].forward.failure = errors.Join(ingress.ErrDestinationPending, failure.err)
			e := f.runtime.Synchronize(t.Context(), nil)
			if !errors.Is(e, failure.err) || onlyForwardPending(e) || onlyActivationSourcePending(e) {
				t.Fatal("real failure downgraded to pending", e)
			}
			if f.runtime.cutoverReady {
				t.Fatal("failure marked cutover complete")
			}
		})
	}
	for _, status := range []int{http.StatusUnauthorized, http.StatusServiceUnavailable} {
		t.Run(fmt.Sprint("source-HTTP-", status), func(t *testing.T) {
			f := normalFixture(t, "draining", "active")
			f.sources[0].readStatus = status
			e := f.runtime.Synchronize(t.Context(), nil)
			if e == nil || onlyForwardPending(e) || onlyActivationSourcePending(e) || f.sources[0].sourceWrites != 0 || f.sources[0].providerCalls["synchronize"] != 0 {
				t.Fatal("source failure treated as permission", e)
			}
		})
	}
	t.Run("held-public-cannot-conceal-malformed-forward-binding", func(t *testing.T) {
		f := normalFixture(t, "draining", "active")
		target := f.sources[1]
		if _, e := target.client.ReplaceRoutes(t.Context(), 1, normalID(42), []store.IngressRoute{f.routes[0]}); e != nil {
			t.Fatal(e)
		}
		f.model.known[target.id] = []store.IngressRoute{f.routes[0]}
		f.model.history[target.id] = []store.IngressRoute{f.routes[0]}
		entry := f.runtime.entries[target.id]
		entry.spec.CloudflareForward = nil
		f.runtime.entries[target.id] = entry
		f.model.sources[target.id], _ = ingressSwitchSourceSpec(entry.spec)
		// The source identity read also observes the now-direct descriptor.
		// Use a worker provider here to isolate the malformed forward adapter
		// guard from the independent relay-mode protocol check.
		entry.spec.Provider = "worker-r2"
		f.runtime.entries[target.id] = entry
		f.model.sources[target.id], _ = ingressSwitchSourceSpec(entry.spec)
		e := f.runtime.Synchronize(t.Context(), nil)
		if e == nil || onlyForwardPending(e) || onlyActivationSourcePending(e) || target.providerCalls["synchronize"] != 0 {
			t.Fatal("held set concealed an invalid provider adapter", e)
		}
	})
	t.Run("read-only-database-failure", func(t *testing.T) {
		f := normalFixture(t, "draining")
		fault := errors.New("controlled SQL read failure")
		f.model.queryFailure = "SELECT mode,domains"
		f.model.queryError = fault
		e := f.runtime.Synchronize(t.Context(), nil)
		if !errors.Is(e, fault) || onlyForwardPending(e) || f.sources[0].sourceWrites != 0 || f.sources[0].providerCalls["synchronize"] != 0 {
			t.Fatal("DB failure converted to empty desired", e)
		}
	})
}
