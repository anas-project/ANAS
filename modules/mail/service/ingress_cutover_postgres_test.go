// TEST_CASES: MAILMOD-T-080
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/modules/mail/cloudrelay"
	"github.com/anas-project/ANAS/modules/mail/identity"
	"github.com/anas-project/ANAS/modules/mail/ingress"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
	"github.com/anas-project/ANAS/modules/mail/store"
)

// Real PostgreSQL and the production source/provider TLS adapters are used.
// Core, public DNS/SMTP and DMS observations below are explicitly controlled
// component prerequisites. They are not public delivery or native acceptance
// evidence. No production authorization table is manufactured by SQL writes.
// The original three directions and six safety areas are now driven by
// explicit Start/Step/once/Finish and exact-ID readback, never mode inference.
func TestPostgreSQLWorkerToForwardCutoverPreservesOldUntilVerified(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Minute)
	defer cancel()
	db := t080FreshDatabase(t, ctx)
	data := store.Store{DB: db}
	owner, box, version, aliasVersion := directFixtureID(t), directFixtureID(t), directFixtureID(t), directFixtureID(t)
	address, alias := "main-"+box+"@example.com", "alias-"+box+"@example.com"
	resource := identity.MailboxResource{ID: box, OwnerAnchor: owner, Kind: "primary", DefaultAddress: address, State: "active", Version: version, OperationID: version, OperationState: "complete", Addresses: []identity.AddressResource{
		{Address: address, Kind: "primary", State: "active", Version: version, OperationID: version, OperationState: "complete"},
		{Address: alias, Kind: "alias", State: "active", Version: aliasVersion, OperationID: aliasVersion, OperationState: "complete"},
	}}
	projection, err := data.StageMailbox(ctx, resource, "")
	if err != nil {
		t.Fatal(err)
	}
	projection, err = data.ConfirmMailbox(ctx, box, projection.Revision, projection.Fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	oldID, oldGeneration, newID, newGeneration := directFixtureID(t), directFixtureID(t), directFixtureID(t), directFixtureID(t)
	returnID, returnGeneration := directFixtureID(t), directFixtureID(t)
	secondID, secondGeneration := directFixtureID(t), directFixtureID(t)
	directID, directGeneration := directFixtureID(t), directFixtureID(t)
	// The owner creates one fresh model DB/random role for this top-level test
	// and drops it normally after clients/processes reach zero. Do not partially
	// DELETE the new history ledgers or use CASCADE/FORCE as test cleanup.
	readerOld, controlOld := strings.Repeat("a", 64), strings.Repeat("b", 64)
	readerNew, controlNew := strings.Repeat("c", 64), strings.Repeat("d", 64)
	readerReturn, controlReturn := strings.Repeat("e", 64), strings.Repeat("f", 64)
	readerSecond, controlSecond := strings.Repeat("1", 64), strings.Repeat("2", 64)
	readerDirect, controlDirect := strings.Repeat("3", 64), strings.Repeat("4", 64)
	makeHandler := func(id, gen, reader, control string) http.Handler {
		dir := t.TempDir()
		if err := os.Chmod(dir, 0700); err != nil {
			t.Fatal(err)
		}
		ledger, err := cloudrelay.InitializeRouteLedger(dir, id, gen, []string{"example.com"})
		if err != nil {
			t.Fatal(err)
		}
		originals, err := cloudrelay.InitializeOriginalStore(ledger, 8<<20, 7)
		if err != nil {
			t.Fatal(err)
		}
		handler, err := cloudrelay.NewSourceHandler(originals, reader, control, nil)
		if err != nil {
			t.Fatal(err)
		}
		return handler
	}
	oldHandler := makeHandler(oldID, oldGeneration, readerOld, controlOld)
	newHandler := makeHandler(newID, newGeneration, readerNew, controlNew)
	returnHandler := makeHandler(returnID, returnGeneration, readerReturn, controlReturn)
	secondHandler := makeHandler(secondID, secondGeneration, readerSecond, controlSecond)
	directHandler := makeHandler(directID, directGeneration, readerDirect, controlDirect)
	var mu sync.Mutex
	rules := map[string]ingress.CloudflareRule{}
	destinations := map[string]string{}
	pendingDestinations := map[string]bool{}
	verified := true
	newDestinationsPending := false
	writes, deletes := 0, 0
	selectedWrites, selectedDeletes, destinationPosts := 0, 0, 0
	requests := []string{}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests = append(requests, r.Method+" "+r.URL.Path)
		mu.Unlock()
		if strings.HasPrefix(r.URL.Path, "/v1/") {
			auth := r.Header.Get("Authorization")
			if auth == "Bearer "+readerOld || auth == "Bearer "+controlOld {
				oldHandler.ServeHTTP(w, r)
				return
			}
			if auth == "Bearer "+readerNew || auth == "Bearer "+controlNew {
				if r.URL.Path == "/v1/status" {
					_ = json.NewEncoder(w).Encode(ingress.SourceStatus{Schema: "anas.mail-source/v1", SourceID: newID, Generation: newGeneration, CapacityBytes: 8 << 20, DeliveredDays: 7, AccountQuota: "unknown", Notifications: "unconfigured", ForwardDomain: "in.example.com"})
				} else {
					newHandler.ServeHTTP(w, r)
				}
				return
			}
			if auth == "Bearer "+readerReturn || auth == "Bearer "+controlReturn {
				returnHandler.ServeHTTP(w, r)
				return
			}
			if auth == "Bearer "+readerSecond || auth == "Bearer "+controlSecond {
				if r.URL.Path == "/v1/status" {
					_ = json.NewEncoder(w).Encode(ingress.SourceStatus{Schema: "anas.mail-source/v1", SourceID: secondID, Generation: secondGeneration, CapacityBytes: 8 << 20, DeliveredDays: 7, AccountQuota: "unknown", Notifications: "unconfigured", ForwardDomain: "in.example.com"})
				} else {
					secondHandler.ServeHTTP(w, r)
				}
				return
			}
			if auth == "Bearer "+readerDirect || auth == "Bearer "+controlDirect {
				directHandler.ServeHTTP(w, r)
				return
			}
			http.Error(w, "bad token", http.StatusUnauthorized)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		emit := func(value any, list bool) {
			out := map[string]any{"success": true, "result": value}
			if list {
				n := 0
				switch v := value.(type) {
				case []ingress.CloudflareRule:
					n = len(v)
				case []map[string]any:
					n = len(v)
				}
				out["result_info"] = map[string]int{"page": 1, "per_page": 50, "count": n, "total_count": n}
			}
			_ = json.NewEncoder(w).Encode(out)
		}
		if strings.Contains(r.URL.Path, "/accounts/") {
			if r.Method == http.MethodPost {
				var in struct {
					Email string `json:"email"`
				}
				if json.NewDecoder(r.Body).Decode(&in) != nil {
					http.Error(w, "invalid", 400)
					return
				}
				destinationPosts++
				id := fmt.Sprintf("%032x", len(destinations)+100)
				destinations[id] = in.Email
				pendingDestinations[id] = newDestinationsPending
				emit(map[string]any{"id": id, "email": in.Email, "verified": nil}, false)
				return
			}
			if strings.HasSuffix(r.URL.Path, "/addresses") {
				rows := []map[string]any{}
				for id, email := range destinations {
					rows = append(rows, map[string]any{"id": id, "email": email})
				}
				emit(rows, true)
				return
			}
			id := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
			email, ok := destinations[id]
			if !ok {
				http.NotFound(w, r)
				return
			}
			var when any
			if verified && !pendingDestinations[id] {
				when = "2026-01-01T00:00:00Z"
			}
			emit(map[string]any{"id": id, "email": email, "verified": when}, false)
			return
		}
		if strings.Contains(r.URL.Path, "/email/routing/rules") {
			if r.Method == http.MethodPost {
				var rule ingress.CloudflareRule
				if json.NewDecoder(r.Body).Decode(&rule) != nil || len(rule.Matchers) != 1 {
					http.Error(w, "invalid", 400)
					return
				}
				for _, existing := range rules {
					if existing.Matchers[0].Value == rule.Matchers[0].Value {
						http.Error(w, "duplicate", 409)
						return
					}
				}
				writes++
				if rule.Matchers[0].Value == address || rule.Matchers[0].Value == alias {
					selectedWrites++
				}
				rule.ID = fmt.Sprintf("%032x", writes)
				rules[rule.ID] = rule
				emit(rule, false)
				return
			}
			if strings.HasSuffix(r.URL.Path, "/rules") {
				rows := []ingress.CloudflareRule{}
				for _, rule := range rules {
					rows = append(rows, rule)
				}
				emit(rows, true)
				return
			}
			id := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
			rule, ok := rules[id]
			if !ok {
				http.NotFound(w, r)
				return
			}
			if r.Method == http.MethodPut {
				// Cloudflare updates the rule in place: same ID and origin.
				var in ingress.CloudflareRule
				if json.NewDecoder(r.Body).Decode(&in) != nil || len(in.Matchers) != 1 || in.Matchers[0].Value != rule.Matchers[0].Value {
					http.Error(w, "invalid", 400)
					return
				}
				in.ID, in.Source, in.Priority = id, rule.Source, rule.Priority
				rules[id] = in
				writes++
				if in.Matchers[0].Value == address || in.Matchers[0].Value == alias {
					selectedWrites++
				}
				emit(in, false)
				return
			}
			if r.Method == http.MethodDelete {
				delete(rules, id)
				deletes++
				if rule.Matchers[0].Value == address || rule.Matchers[0].Value == alias {
					selectedDeletes++
				}
				emit(map[string]string{"id": id}, false)
				return
			}
			emit(rule, false)
			return
		}
		http.NotFound(w, r)
	})
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	template := &x509.Certificate{SerialNumber: big.NewInt(100), Subject: pkix.Name{CommonName: "api.cloudflare.com"}, DNSNames: []string{"api.cloudflare.com"}, NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, IsCA: true, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	cert, err := tls.X509KeyPair(ca, pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}))
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(handler)
	server.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
	server.StartTLS()
	defer server.Close()
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect || r.Host != "api.cloudflare.com:443" {
			http.Error(w, "unexpected host", 403)
			return
		}
		target, err := net.Dial("tcp", server.Listener.Addr().String())
		if err != nil {
			http.Error(w, "unavailable", 503)
			return
		}
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			target.Close()
			return
		}
		_, _ = io.WriteString(conn, "HTTP/1.1 200 Connection Established\r\n\r\n")
		go func() { defer conn.Close(); defer target.Close(); _, _ = io.Copy(target, conn) }()
		go func() { defer conn.Close(); defer target.Close(); _, _ = io.Copy(conn, target) }()
	}))
	defer proxy.Close()
	makeClient := func(id, gen, reader, control string) *ingress.SourceClient {
		c, err := ingress.NewSourceClient(ingress.SourceConfig{ID: id, Generation: gen, Origin: "https://api.cloudflare.com", Token: reader, ControlToken: control, Domains: []string{"example.com"}, Proxy: proxy.URL, AdditionalCA: ca})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(c.Close)
		return c
	}
	oldClient, newClient := makeClient(oldID, oldGeneration, readerOld, controlOld), makeClient(newID, newGeneration, readerNew, controlNew)
	returnClient := makeClient(returnID, returnGeneration, readerReturn, controlReturn)
	secondClient := makeClient(secondID, secondGeneration, readerSecond, controlSecond)
	directClient := makeClient(directID, directGeneration, readerDirect, controlDirect)
	zone, account := strings.Repeat("1", 32), strings.Repeat("2", 32)
	oldRules, err := ingress.NewCloudflareRules(oldClient, zone, "old-worker", strings.Repeat("r", 40))
	if err != nil {
		t.Fatal(err)
	}
	newRules, err := ingress.NewCloudflareForwardRules(newClient, account, zone, "in.example.com", strings.Repeat("s", 40), strings.Repeat("t", 40))
	if err != nil {
		t.Fatal(err)
	}

	returnRules, err := ingress.NewCloudflareRules(returnClient, zone, "returned-worker", strings.Repeat("u", 40))
	if err != nil {
		t.Fatal(err)
	}
	secondRules, err := ingress.NewCloudflareForwardRules(secondClient, account, zone, "in.example.com", strings.Repeat("v", 40), strings.Repeat("w", 40))
	if err != nil {
		t.Fatal(err)
	}
	spec := func(id, gen, provider string) ingress.SourceSpec {
		return ingress.SourceSpec{ID: id, Generation: gen, Provider: provider, Mode: "active", Origin: "https://api.cloudflare.com", Domains: []string{"example.com"}, CapacityBytes: 8 << 20, DeliveredDays: 7}
	}
	oldSpec, newSpec, returnSpec, secondSpec, directSpec := spec(oldID, oldGeneration, "worker-r2"), spec(newID, newGeneration, "cloud-relay"), spec(returnID, returnGeneration, "worker-r2"), spec(secondID, secondGeneration, "cloud-relay"), spec(directID, directGeneration, "cloud-relay")
	oldSpec.Cloudflare = &ingress.CloudflareRuleSpec{ZoneID: zone, Worker: "old-worker"}
	returnSpec.Cloudflare = &ingress.CloudflareRuleSpec{ZoneID: zone, Worker: "returned-worker"}
	newSpec.CloudflareForward = &ingress.CloudflareForwardSpec{AccountID: account, ZoneID: zone, Domain: "in.example.com"}
	secondSpec.CloudflareForward = &ingress.CloudflareForwardSpec{AccountID: account, ZoneID: zone, Domain: "in.example.com"}
	entry := func(c *ingress.SourceClient, s ingress.SourceSpec) ingressEntry {
		return ingressEntry{client: c, spec: s, routes: &ingress.RouteSync{Ledger: data, Source: c, ID: s.ID, Generation: s.Generation}}
	}
	old, next, returned, second, direct := entry(oldClient, oldSpec), entry(newClient, newSpec), entry(returnClient, returnSpec), entry(secondClient, secondSpec), entry(directClient, directSpec)
	old.public = &ingress.CloudflareRuleSync{Ledger: data, Client: oldRules}
	returned.public = &ingress.CloudflareRuleSync{Ledger: data, Client: returnRules}
	next.forwardReader = newRules
	next.forward = &ingress.ForwardSync{Ledger: data, Client: newRules}
	second.forwardReader = secondRules
	second.forward = &ingress.ForwardSync{Ledger: data, Client: secondRules}
	f := &t080ExplicitFixture{t: t, ctx: ctx, data: data, resource: resource, projection: projection, entries: map[string]ingressEntry{oldID: old, newID: next, returnID: returned, secondID: second, directID: direct}, bindings: map[string]*application.MailVerificationPublicBinding{}, selected: []string{address, alias}, original: map[string]ingress.Route{address: {Address: address, MailboxID: box, OwnerAnchor: owner, ClaimVersion: version}, alias: {Address: alias, MailboxID: box, OwnerAnchor: owner, ClaimVersion: aliasVersion}}, probeAddresses: map[string]bool{}}
	at := f.now()
	_, session, err := data.AdmitSession(ctx, store.VerifiedLogin{OwnerAnchor: owner, Issuer: "https://identity.example.com", SID: box, AuthenticatedAt: at.Add(-time.Minute), Expires: at.Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	group := directFixtureID(t)
	if err = data.PinAdmissionGroup(ctx, "administrator", group); err != nil {
		t.Fatal(err)
	}
	f.authority = store.SetupVerificationAuthority{Session: session, Owner: owner, Group: group}
	f.networkCalls = func() []string { mu.Lock(); defer mu.Unlock(); return append([]string{}, requests...) }
	f.configure()
	f.activate(oldID, address)
	if err = f.runtime(oldID).Synchronize(ctx, f.ready()); err != nil {
		t.Fatal("initial verified worker", err)
	}
	f.assertLocal(oldID, true)
	selectedRuleSnapshot := func(action string) map[string]ingress.CloudflareRule {
		t.Helper()
		mu.Lock()
		defer mu.Unlock()
		out := map[string]ingress.CloudflareRule{}
		for id, r := range rules {
			if len(r.Matchers) != 1 || len(r.Actions) != 1 || len(r.Actions[0].Value) != 1 {
				t.Fatal("unexpected provider rule shape")
			}
			a := r.Matchers[0].Value
			if a == address || a == alias {
				if r.Actions[0].Type != action || !r.Enabled {
					t.Fatal("selected public route differs")
				}
				out[id] = r
			} else if !f.probeAddresses[a] {
				t.Fatal("unaccounted provider rule")
			}
		}
		if len(out) != 2 {
			t.Fatal("selected public route cardinality", len(out))
		}
		return out
	}
	initialRules := selectedRuleSnapshot("worker")
	assertSelectedRulesSame := func(expected map[string]ingress.CloudflareRule) {
		t.Helper()
		mu.Lock()
		defer mu.Unlock()
		for id, r := range expected {
			if !reflect.DeepEqual(rules[id], r) {
				t.Fatal("old selected public rule changed before explicit step")
			}
		}
	}
	counters := func() [3]int {
		mu.Lock()
		defer mu.Unlock()
		return [3]int{selectedWrites, selectedDeletes, destinationPosts}
	}
	assertNoAutomatic := func(from, target string) {
		t.Helper()
		before := counters()
		beforeCalls := len(f.networkCalls())
		oldRoutes := f.readRoutes(from)
		newRoutes := f.readRoutes(target)
		runtime := f.runtime(from, target)
		_ = runtime.Synchronize(ctx, f.ready())                 // explicit pending is allowed; never interpreted as public success
		_ = f.runtime(from, target).Synchronize(ctx, f.ready()) // a fresh runtime still has no switch consent
		if _, err := data.IngressSwitchHistory(ctx, f.authority); err != nil {
			t.Fatal(err)
		}
		if counters() != before || !reflect.DeepEqual(oldRoutes, f.readRoutes(from)) || !reflect.DeepEqual(newRoutes, f.readRoutes(target)) {
			t.Fatal("mode/order/rebuild/history performed an implicit switch")
		}
		f.assertOnlyGET(beforeCalls)
		if runtime.cutoverReady {
			t.Fatal("ordinary synchronization claimed explicit switch completion")
		}
	}
	// Safety 1: no missing public/source proof may open a replacement. Unlike
	// the old automatic direct preparation, saved active mode is not authority.
	f.setMode(oldID, "draining")
	directDescription, _ := ingressSwitchSourceSpec(f.entries[directID].spec)
	oldDescription, _ := ingressSwitchSourceSpec(f.entries[oldID].spec)
	missing := store.IngressSwitchRequest{OperationID: t080Operation(t), FromSource: oldID, FromGeneration: oldGeneration, TargetSource: directID, TargetGeneration: directGeneration, Addresses: append([]string{}, f.selected...)}
	if _, created, e := data.StartIngressSwitch(ctx, f.authority, missing, store.IngressSwitchDeployment{From: oldDescription, Target: directDescription, CheckedAt: f.now()}); e == nil || created {
		t.Fatal("unproved direct replacement admitted")
	}
	assertNoAutomatic(oldID, directID)
	assertSelectedRulesSame(initialRules)
	f.assertLocal(oldID, true)
	f.assertLocal(directID, false)
	// All later target source gates use an isolated canary alias. Its actual
	// retained-address transition permits safety cleanup; it is never selected
	// as part of the main+alias switch and its destination history is accounted.
	f.prepareTarget(newID)
	assertSelectedRulesSame(initialRules)
	assertNoAutomatic(oldID, newID)
	op := f.start(oldID, newID)
	for _, a := range f.selected {
		f.step(op, a, "target-local")
	}
	f.assertLocal(oldID, true)
	f.assertLocal(newID, true)
	// Safety 2: destination validation failure retains original local/public
	// reception. The original destination ID is read back, not recreated.
	mu.Lock()
	newDestinationsPending = true
	beforeDest := destinationPosts
	mu.Unlock()
	pending := []store.IngressSwitchClaim{}
	for _, a := range f.selected {
		pending = append(pending, f.failedStep(op, a, "destination", ingress.ErrDestinationPending))
	}
	mu.Lock()
	if destinationPosts != beforeDest+2 {
		t.Fatal("exactly two selected destinations were not created")
	}
	mu.Unlock()
	assertSelectedRulesSame(initialRules)
	f.assertLocal(oldID, true)
	for _, a := range f.selected {
		f.rejectPremature(op, a, "close-old-public")
	}
	mu.Lock()
	newDestinationsPending = false
	for id := range pendingDestinations {
		pendingDestinations[id] = false
	}
	mu.Unlock()
	for _, c := range pending {
		f.reconcile(c)
	}
	mu.Lock()
	if destinationPosts != beforeDest+2 {
		t.Fatal("destination readback resent CREATE")
	}
	mu.Unlock()
	// Safety 3: drift of the exact old public rule rejects handing it over
	// (target-public rewrites only the recorded, unchanged old rule in place).
	// Correct current readback permits only a new explicit step, never a retry.
	var driftID string
	mu.Lock()
	for id, r := range rules {
		if r.Matchers[0].Value == address {
			driftID = id
			r.Enabled = false
			rules[id] = r
			break
		}
	}
	mu.Unlock()
	f.failedStep(op, address, "target-public", ingress.ErrRuleConflict)
	f.assertLocal(oldID, true)
	mu.Lock()
	r := rules[driftID]
	r.Enabled = true
	rules[driftID] = r
	mu.Unlock()
	for _, a := range f.selected {
		for _, action := range []string{"target-public", "close-old-public", "verify-public", "close-old-local"} {
			f.step(op, a, action)
		}
	}
	f.complete(op)
	f.assertLocal(oldID, false)
	f.assertLocal(newID, true)
	firstForwardRules := selectedRuleSnapshot("forward")
	// Safety 4: provider verification loss and runtime rebuild do not resurrect
	// the closed old local bindings or manufacture a successful public readback.
	closedOld := f.readRoutes(oldID)
	mu.Lock()
	verified = false
	mu.Unlock()
	route := f.selectedRoute(address)
	var destinationID string
	if err = data.DB.QueryRowContext(ctx, `SELECT d.destination_id FROM mail.forward_destination d JOIN mail.ingress_binding b ON b.id=d.binding_id WHERE d.source_id=$1 AND b.address=$2`, newID, address).Scan(&destinationID); err != nil {
		t.Fatal(err)
	}
	if e := newRules.VerifyDestination(ctx, destinationID, route); !errors.Is(e, ingress.ErrDestinationPending) {
		t.Fatal("lost provider verification was accepted", e)
	}
	assertNoAutomatic(oldID, newID)
	if !reflect.DeepEqual(closedOld, f.readRoutes(oldID)) {
		t.Fatal("old source was reopened after provider verification loss")
	}
	mu.Lock()
	verified = true
	mu.Unlock()
	assertSelectedRulesSame(firstForwardRules)
	if c := counters(); c[0] != 4 || c[1] != 0 {
		t.Fatal("first direction selected write/delete count", c)
	}
	assertSameRuleIDs := func(got map[string]ingress.CloudflareRule) {
		t.Helper()
		for id := range initialRules {
			if _, ok := got[id]; !ok {
				t.Fatal("public rule was not handed over in place", id)
			}
		}
	}
	assertSameRuleIDs(firstForwardRules)
	// Positive direction 2: forward -> forward. Both sources record the same
	// provider rule ID until the old one closes; nothing is deleted.
	f.setMode(newID, "draining")
	f.prepareTarget(secondID)
	assertSelectedRulesSame(firstForwardRules)
	assertNoAutomatic(newID, secondID)
	op2 := f.start(newID, secondID)
	for _, a := range f.selected {
		f.step(op2, a, "target-local")
	}
	mu.Lock()
	newDestinationsPending = true
	beforeDest = destinationPosts
	mu.Unlock()
	pending = nil
	for _, a := range f.selected {
		pending = append(pending, f.failedStep(op2, a, "destination", ingress.ErrDestinationPending))
	}
	assertSelectedRulesSame(firstForwardRules)
	f.assertLocal(newID, true)
	for _, a := range f.selected {
		f.rejectPremature(op2, a, "close-old-public")
	}
	mu.Lock()
	newDestinationsPending = false
	for id := range pendingDestinations {
		pendingDestinations[id] = false
	}
	mu.Unlock()
	for _, c := range pending {
		f.reconcile(c)
	}
	mu.Lock()
	if destinationPosts != beforeDest+2 {
		t.Fatal("second direction destination was recreated")
	}
	mu.Unlock()
	for _, a := range f.selected {
		for _, action := range []string{"target-public", "close-old-public", "verify-public", "close-old-local"} {
			f.step(op2, a, action)
		}
	}
	f.complete(op2)
	f.assertLocal(newID, false)
	f.assertLocal(secondID, true)
	secondForwardRules := selectedRuleSnapshot("forward")
	if c := counters(); c[0] != 6 || c[1] != 0 {
		t.Fatal("second direction selected write/delete count", c)
	}
	assertSameRuleIDs(secondForwardRules)
	// Safety 5 and positive direction 3: forward -> Worker. After the handover
	// a drifted rule at the old ID is not accepted as handed over.
	f.setMode(secondID, "draining")
	f.prepareTarget(returnID)
	assertSelectedRulesSame(secondForwardRules)
	assertNoAutomatic(secondID, returnID)
	op3 := f.start(secondID, returnID)
	for _, a := range f.selected {
		f.step(op3, a, "target-local")
		f.step(op3, a, "destination")
	}
	f.step(op3, address, "target-public")
	mu.Lock()
	for id, r := range rules {
		if r.Matchers[0].Value == address {
			driftID = id
			r.Enabled = false
			rules[id] = r
			break
		}
	}
	mu.Unlock()
	f.failedStep(op3, address, "close-old-public", ingress.ErrRuleConflict)
	f.assertLocal(secondID, true)
	mu.Lock()
	r = rules[driftID]
	r.Enabled = true
	rules[driftID] = r
	mu.Unlock()
	for _, action := range []string{"close-old-public", "verify-public", "close-old-local"} {
		f.step(op3, address, action)
	}
	for _, action := range []string{"target-public", "close-old-public", "verify-public", "close-old-local"} {
		f.step(op3, alias, action)
	}
	f.complete(op3)
	f.assertLocal(secondID, false)
	f.assertLocal(returnID, true)
	finalRules := selectedRuleSnapshot("worker")
	for _, r := range finalRules {
		if r.Actions[0].Value[0] != "returned-worker" {
			t.Fatal("wrong final Worker")
		}
	}
	if c := counters(); c[0] != 8 || c[1] != 0 {
		t.Fatal("all three selected directions were not exact", c)
	}
	assertSameRuleIDs(finalRules)
	for _, id := range []string{oldID, newID, secondID} {
		f.assertLocal(id, false)
	}
	f.assertOriginalClaims()
	mu.Lock()
	defer mu.Unlock()
	if writes != selectedWrites+3 || deletes != selectedDeletes+3 {
		t.Fatal("unaccounted canary rule writes or retained canary cleanup", writes, deletes)
	}
	if len(rules) != 2 || len(destinations) != 6 || len(requests) == 0 {
		t.Fatal("unexpected final provider inventory or absent real TLS requests")
	}
}

type t080ExplicitFixture struct {
	t              *testing.T
	ctx            context.Context
	data           store.Store
	resource       identity.MailboxResource
	projection     store.Projection
	authority      store.SetupVerificationAuthority
	entries        map[string]ingressEntry
	bindings       map[string]*application.MailVerificationPublicBinding
	selected       []string
	original       map[string]ingress.Route
	probeAddresses map[string]bool
	networkCalls   func() []string
}

func t080Operation(t *testing.T) string {
	return "verify-" + strings.ReplaceAll(directFixtureID(t), "-", "")
}
func (f *t080ExplicitFixture) now() time.Time {
	f.t.Helper()
	var at time.Time
	if e := f.data.DB.QueryRowContext(f.ctx, `SELECT clock_timestamp()`).Scan(&at); e != nil {
		f.t.Fatal(e)
	}
	return at.UTC()
}
func (f *t080ExplicitFixture) ready() map[string]string {
	return map[string]string{f.resource.ID: f.projection.Revision}
}
func (f *t080ExplicitFixture) runtime(ids ...string) *ingressRuntime {
	out := &ingressRuntime{store: f.data, entries: map[string]ingressEntry{}}
	for _, id := range ids {
		out.entries[id] = f.entries[id]
	}
	return out
}
func (f *t080ExplicitFixture) configure() {
	f.t.Helper()
	ids := []string{}
	for id := range f.entries {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	reservations := []store.IngressReservation{}
	descriptions := []store.IngressSwitchSource{}
	for _, id := range ids {
		e := f.entries[id]
		reservations = append(reservations, e.spec.Reservation())
		d, err := ingressSwitchSourceSpec(e.spec)
		if err != nil {
			f.t.Fatal(err)
		}
		descriptions = append(descriptions, d)
	}
	if err := f.data.ReserveIngressSources(f.ctx, int64(len(ids))*(8<<20), reservations); err != nil {
		f.t.Fatal("real source reservation", err)
	}
	if err := f.data.ConfigureIngressCutoverSources(f.ctx, descriptions); err != nil {
		f.t.Fatal("deployed source description", err)
	}
}
func (f *t080ExplicitFixture) setMode(id, mode string) {
	e := f.entries[id]
	e.spec.Mode = mode
	f.entries[id] = e
	f.configure()
}
func (f *t080ExplicitFixture) readRoutes(id string) ingress.RouteState {
	f.t.Helper()
	out, e := f.entries[id].client.ReadRoutes(f.ctx)
	if e != nil {
		f.t.Fatal("actual source readback", e)
	}
	return out
}
func t080RouteResult(s ingress.RouteState) store.IngressRouteResult {
	out := store.IngressRouteResult{SourceID: s.SourceID, Generation: s.Generation, OperationID: s.OperationID, Fingerprint: s.Fingerprint, Revision: s.Revision, Sequence: s.Sequence, Bindings: []store.IngressRouteBinding{}}
	for _, b := range s.Bindings {
		out.Bindings = append(out.Bindings, store.IngressRouteBinding{IngressBinding: store.IngressBinding{SourceID: s.SourceID, Generation: s.Generation, Address: b.Address, MailboxID: b.MailboxID, OwnerAnchor: b.OwnerAnchor, ClaimVersion: b.ClaimVersion, FirstSequence: b.FirstSequence}, ClosedSequence: b.ClosedSequence})
	}
	return out
}
func (f *t080ExplicitFixture) selectedRoute(address string) ingress.Route {
	f.t.Helper()
	if original, ok := f.original[address]; ok {
		return original
	}
	for _, a := range f.resource.Addresses {
		if a.Address == address {
			return ingress.Route{Address: address, MailboxID: f.resource.ID, OwnerAnchor: f.resource.OwnerAnchor, ClaimVersion: a.Version}
		}
	}
	f.t.Fatal("missing exact local claim")
	return ingress.Route{}
}
func (f *t080ExplicitFixture) assertLocal(id string, open bool) {
	f.t.Helper()
	s := f.readRoutes(id)
	found := map[string]bool{}
	for _, b := range s.Bindings {
		selected := b.Address == f.selected[0] || b.Address == f.selected[1]
		if !selected {
			if !f.probeAddresses[b.Address] || b.ClosedSequence == nil {
				f.t.Fatal("unaccounted or reopened canary binding")
			}
			continue
		}
		if found[b.Address] || b.Route != f.selectedRoute(b.Address) || (b.ClosedSequence == nil) != open {
			f.t.Fatal("selected original tuple/open state changed", id, b.Address)
		}
		found[b.Address] = true
	}
	if open && len(found) != 2 {
		f.t.Fatal("selected open bindings missing")
	}
	// A staged direct source has no selected history yet; closed old sources
	// must retain both rows. All callers that expect historical closure verify
	// their pre-existing exact rows separately through the positive chain.
	if !open && len(found) != 2 {
		gate, e := f.data.IngressActivation(f.ctx, id, f.entries[id].spec.Generation)
		if e != nil || gate.Policy != "staged" || len(s.Bindings) != 0 {
			f.t.Fatal("closed original binding history missing", e)
		}
	}
}
func (f *t080ExplicitFixture) assertOriginalClaims() {
	f.t.Helper()
	p, e := f.data.MailboxProjection(f.ctx, f.resource.ID)
	if e != nil {
		f.t.Fatal(e)
	}
	if p.Mailbox.ID != f.resource.ID || p.Mailbox.OwnerAnchor != f.resource.OwnerAnchor || !p.Applied {
		f.t.Fatal("original mailbox identity/projection changed")
	}
	for _, address := range f.selected {
		expected := f.original[address]
		found := false
		for _, a := range p.Resource.Addresses {
			if a.Address == address {
				if found || a.State != "active" || a.Version != expected.ClaimVersion || a.OperationState != "complete" {
					f.t.Fatal("switch changed original address claim")
				}
				found = true
			}
		}
		if !found {
			f.t.Fatal("original address disappeared")
		}
	}
}
func (f *t080ExplicitFixture) stageResource() {
	f.t.Helper()
	f.resource.Version = directFixtureID(f.t)
	f.resource.OperationID = f.resource.Version
	p, e := f.data.StageMailbox(f.ctx, f.resource, f.projection.Revision)
	if e != nil {
		f.t.Fatal(e)
	}
	p, e = f.data.ConfirmMailbox(f.ctx, f.resource.ID, p.Revision, p.Fingerprint)
	if e != nil {
		f.t.Fatal(e)
	}
	f.projection = p
}
func (f *t080ExplicitFixture) prepareTarget(id string) {
	f.t.Helper()
	probe := "canary-" + directFixtureID(f.t) + "@example.com"
	claim := directFixtureID(f.t)
	f.probeAddresses[probe] = true
	f.resource.Addresses = append(f.resource.Addresses, identity.AddressResource{Address: probe, Kind: "alias", State: "active", Version: claim, OperationID: claim, OperationState: "complete"})
	f.stageResource()
	f.activate(id, probe)
	// Only actual directory retention makes this test-created probe removable.
	// The selected valid main/alias still have no background cutover permission.
	for i := range f.resource.Addresses {
		if f.resource.Addresses[i].Address == probe {
			f.resource.Addresses[i].State = "retained"
		}
	}
	f.stageResource()
	f.refresh(id)
	if e := f.entries[id].routes.Synchronize(f.ctx, []ingress.Route{}, nil); e != nil {
		f.t.Fatal("retained canary safety cleanup", e)
	}
	for _, b := range f.readRoutes(id).Bindings {
		if b.Address != probe || b.ClosedSequence == nil {
			f.t.Fatal("target opened noncanary route without explicit selection")
		}
	}
	if forward := f.entries[id].forward; forward != nil {
		if e := forward.Synchronize(f.ctx, []ingress.Route{}); e != nil {
			f.t.Fatal("retained canary forwarding cleanup", e)
		}
	} else if public := f.entries[id].public; public != nil {
		if e := public.Synchronize(f.ctx, []ingress.Route{}); e != nil {
			f.t.Fatal("retained canary worker rule cleanup", e)
		}
	}
}
func (f *t080ExplicitFixture) hostBinding() *application.MailVerificationPublicBinding {
	ids := []string{}
	for id := range f.entries {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	b := &application.MailVerificationPublicBinding{DesiredConfigVersion: "cfgv-" + strings.Repeat("a", 64), DeploymentID: "deploy-20261115-example", MailArtifactID: "deploy-20261115-example", MailVersion: "0.1.0", MailRevision: 1, MailOrigin: "https://mail.example.com", WebmailOrigin: "https://webmail.example.com", Limits: application.MailVerificationLimits{Domains: []string{"example.com"}, MaxAdditional: 2, MaxAliases: 10, CapacityBytes: 1 << 30, SendPerMinute: 10}, IngressCapacityBytes: int64(len(ids)) * (8 << 20), Sources: []application.MailVerificationSource{}, Outbound: application.MailVerificationOutbound{Default: "direct", Profiles: []application.MailVerificationOutboundProfile{{ID: "direct", Provider: "direct"}}, Domains: map[string]string{}}}
	for _, id := range ids {
		s := f.entries[id].spec
		b.Sources = append(b.Sources, application.MailVerificationSource{ID: s.ID, Generation: s.Generation, Provider: s.Provider, Mode: s.Mode, Origin: s.Origin, Domains: append([]string{}, s.Domains...), CapacityBytes: s.CapacityBytes, DeliveredDays: s.DeliveredDays, Notifications: s.Notifications})
	}
	return b
}
func (f *t080ExplicitFixture) inboundRead(c store.SetupVerificationInboundClaim) store.IngressActivationRead {
	f.t.Helper()
	e := f.entries[c.SourceID]
	start := f.now()
	status, err := e.client.Status(f.ctx)
	if err != nil {
		f.t.Fatal(err)
	}
	statusAt := f.now()
	routeStart := f.now()
	routes := f.readRoutes(c.SourceID)
	routeAt := f.now()
	forward := ""
	if e.spec.CloudflareForward != nil {
		forward = e.spec.CloudflareForward.Domain
	}
	// Native projection completion is an explicit typed component prerequisite,
	// not a DMS/IMAP acceptance claim. The DB projection was really confirmed.
	nativeAt := f.now()
	return store.IngressActivationRead{SourceID: c.SourceID, Generation: c.Generation, CapacityBytes: status.CapacityBytes, UsedBytes: status.UsedBytes, DeliveredDays: status.DeliveredDays, PendingReservations: status.PendingReservations, Notifications: status.Notifications, ForwardDomain: status.ForwardDomain, ExpectedForwardDomain: forward, PressureScan: status.PressureScan, Alert: status.Alert != nil, StatusStarted: start, StatusChecked: statusAt, Routes: t080RouteResult(routes), RoutesStarted: routeStart, RoutesChecked: routeAt, NativeMailboxID: c.Target.MailboxID, NativeRevision: c.Target.ProjectionRevision, NativeFingerprint: c.Input.ProjectionFingerprint, NativeApplied: true, NativeStarted: nativeAt, NativeChecked: nativeAt}
}
func (f *t080ExplicitFixture) activate(id, address string) {
	f.t.Helper()
	entry := f.entries[id]
	saved, e := f.data.SetupDraft(f.ctx, f.authority.Session, f.authority.Owner, f.authority.Group)
	if e != nil {
		f.t.Fatal(e)
	}
	draft := store.SetupDraft{Inbound: entry.spec.Provider, Domain: "example.com", SourceURL: entry.spec.Origin, IngressSecretRef: "secrets.MAIL_INGRESS_SOURCES", Outbound: store.SetupOutbound{Provider: "direct"}, LimitsConfirmed: true, Limits: store.SetupLimits{AdditionalMailboxes: 2, Aliases: 10, MailboxBytes: 1 << 30, MessagesPerMinute: 10, CloudBytes: 8 << 20, DeliveredDays: 7}}
	saved, e = f.data.SaveSetupDraft(f.ctx, f.authority.Session, f.authority.Owner, f.authority.Group, saved.Revision, draft)
	if e != nil {
		f.t.Fatal(e)
	}
	req := store.SetupVerificationRequest{OperationID: t080Operation(f.t), Revision: saved.Revision, SourceID: id, MailboxID: f.resource.ID, Address: address, Effects: []store.SetupVerificationConsent{{Kind: "inbound-canary", Sender: address, Recipient: address, StimulusMode: store.InboundAutomaticPublic}}}
	v, created, e := f.data.StartSetupVerification(f.ctx, f.authority, req)
	if e != nil || !created {
		f.t.Fatal("E prerequisite Start", e)
	}
	original, e := f.data.ClaimSetupVerification(f.ctx, f.authority, req.OperationID, v.Version)
	if e != nil {
		f.t.Fatal(e)
	}
	at := f.now()
	expiry := at.Add(15 * time.Minute)
	host := application.MailVerificationBindingResult{Schema: "anas.mail-runtime-binding/v1", State: "complete", Reason: "bound", CheckedAt: at, ExpiresAt: &expiry, Receipt: "mvr-" + strings.ReplaceAll(directFixtureID(f.t), "-", "") + strings.ReplaceAll(directFixtureID(f.t), "-", ""), Binding: f.hostBinding()}
	if v, e = f.data.RecordSetupVerificationBinding(f.ctx, f.authority, original, host); e != nil || v.State != "waiting-producers" {
		f.t.Fatal("typed Core prerequisite", e)
	}
	claim := func(action string) store.SetupVerificationInboundClaim {
		f.t.Helper()
		v, e := f.data.SetupVerificationInboundHistory(f.ctx, f.authority, req.OperationID)
		if e != nil {
			f.t.Fatal(e)
		}
		c, e := f.data.ClaimSetupVerificationInbound(f.ctx, f.authority, req.OperationID, v.Version, v.GateVersion, action, store.InboundAutomaticPublic)
		if e != nil {
			f.t.Fatal("E claim", action, e)
		}
		return c
	}
	currentHost := func(c store.SetupVerificationInboundClaim) application.MailVerificationBindingResult {
		h := host
		h.CheckedAt = f.now()
		h.ExpiresAt = c.Host.BindingExpiresAt
		h.Receipt = c.Host.Receipt
		h.Binding = c.Host.Binding
		return h
	}
	authorize := func(c store.SetupVerificationInboundClaim) ingress.ActivationAuthorize {
		return func(ctx context.Context) error {
			return f.data.AuthorizeIngressActivationStep(ctx, f.authority, c, currentHost(c))
		}
	}
	c := claim("prepare")
	if _, e = f.data.RecordSetupVerificationInboundPreparation(f.ctx, f.authority, c, f.inboundRead(c), currentHost(c)); e != nil {
		f.t.Fatal("E actual source reads", e)
	}
	c = claim("source-route")
	routes, e := f.data.SetupVerificationInboundRoutes(f.ctx, f.authority, c)
	if e != nil {
		f.t.Fatal(e)
	}
	result, e := entry.client.ApplyActivationRoutes(store.IngressActivationContext(f.ctx, c), f.data, c, routes, authorize(c))
	if e != nil {
		f.t.Fatal("E actual source route", e)
	}
	if _, e = f.data.FinishIngressActivationStep(f.ctx, f.authority, c, result, currentHost(c)); e != nil {
		f.t.Fatal(e)
	}
	if entry.forwardReader != nil {
		cfg := entry.spec.CloudflareForward
		if e = f.data.EnsureForwardSource(f.ctx, id, entry.spec.Generation, cfg.AccountID, cfg.ZoneID, cfg.Domain); e != nil {
			f.t.Fatal(e)
		}
		c = claim("destination")
		result, e = entry.forwardReader.ApplyActivationDestination(store.IngressActivationContext(f.ctx, c), f.data, c, authorize(c))
		if e != nil {
			f.t.Fatal("E actual destination", e)
		}
		if _, e = f.data.FinishIngressActivationStep(f.ctx, f.authority, c, result, currentHost(c)); e != nil {
			f.t.Fatal(e)
		}
	}
	c = claim("public-rule")
	routes, e = f.data.SetupVerificationInboundRoutes(f.ctx, f.authority, c)
	if e != nil {
		f.t.Fatal(e)
	}
	if entry.public != nil {
		result, e = entry.public.ApplyActivationRule(store.IngressActivationContext(f.ctx, c), f.data, c, routes, authorize(c))
	} else if entry.forwardReader != nil {
		result, e = entry.forwardReader.ApplyActivationForward(store.IngressActivationContext(f.ctx, c), f.data, c, authorize(c))
	} else {
		f.t.Fatal("test prerequisite has no provider route")
	}
	if e != nil {
		f.t.Fatal("E actual provider rule", e)
	}
	if _, e = f.data.FinishIngressActivationStep(f.ctx, f.authority, c, result, currentHost(c)); e != nil {
		f.t.Fatal(e)
	}
	c = claim("public-send")
	scope, e := f.data.SetupVerificationInboundPublicScope(f.ctx, f.authority, c)
	if e != nil {
		f.t.Fatal(e)
	}
	observer := t080PublicPrerequisite{f: f}
	before, e := observer.ObservePublicIngress(f.ctx, scope, nil)
	if e != nil {
		f.t.Fatal(e)
	}
	dispatch, e := f.data.BeginSetupVerificationPublicSend(f.ctx, f.authority, c, before, currentHost(c))
	if e != nil {
		f.t.Fatal(e)
	}
	at = f.now()
	// No SMTP or DNS packet is sent: this is the named controlled producer seam.
	if e = f.data.RecordSetupVerificationPublicSMTP(f.ctx, dispatch, store.SetupVerificationPublicSMTPResult{State: "accepted", Reason: "public-mx-accepted", Stage: "ack", SMTPCode: 250, Bytes: int64(len(dispatch.Raw)), StartedAt: at, FinishedAt: at}); e != nil {
		f.t.Fatal(e)
	}
	after, e := observer.ObservePublicIngress(f.ctx, scope, &before.Peer)
	if e != nil {
		f.t.Fatal(e)
	}
	if _, e = f.data.CompleteSetupVerificationPublicSend(f.ctx, f.authority, dispatch, after, currentHost(c)); e != nil {
		f.t.Fatal(e)
	}
	raw := append([]byte{}, dispatch.Raw...)
	rawHash := sha256.Sum256(raw)
	exact := f.selectedRoute(address)
	state := f.readRoutes(id)
	at = f.now()
	kind, abi := sourceproof.WorkerEmailKind, sourceproof.WorkerEmailVersion
	if entry.spec.Provider == "cloud-relay" {
		kind, abi = sourceproof.RelaySMTPKind, sourceproof.RelaySMTPVersion
	}
	binding := store.IngressBinding{SourceID: id, Generation: entry.spec.Generation, Address: address, MailboxID: exact.MailboxID, OwnerAnchor: exact.OwnerAnchor, ClaimVersion: exact.ClaimVersion}
	observation := store.IngressObservation{SourceID: id, Generation: entry.spec.Generation, MessageID: "component-" + directFixtureID(f.t), MailboxID: exact.MailboxID, OwnerAnchor: exact.OwnerAnchor, AcceptedAddress: address, ClaimVersion: exact.ClaimVersion, EnvelopeFrom: address, Sequence: 1, Bytes: int64(len(raw)), ETag: "component-etag", ReceivedAt: at, ExpectedSHA256: hex.EncodeToString(rawHash[:]), Origin: &sourceproof.Origin{Schema: sourceproof.OriginSchema, Kind: kind, EntryVersion: abi, EventID: directFixtureID(f.t), ObservedAt: at, RouteRevision: state.Revision, RouteFingerprint: state.Fingerprint, BindingID: binding.Key()}}
	if _, e = f.data.StageIngress(f.ctx, observation); e != nil {
		f.t.Fatal("typed original source prerequisite", e)
	}
	task, e := f.data.ClaimIngress(f.ctx, id)
	if e != nil || task.ID != observation.Key() {
		f.t.Fatal("exact prerequisite task", e)
	}
	admission, e := f.data.ChooseIngressCanary(f.ctx, task, bytes.NewReader(raw))
	if e != nil || admission.State != "chosen" || !admission.Native {
		f.t.Fatal("original challenge raw", e)
	}
	task, e = f.data.AdvanceIngress(f.ctx, task, "native", admission.RawSHA256, "")
	if e != nil {
		f.t.Fatal(e)
	}
	if _, e = f.data.AdvanceIngress(f.ctx, task, "ack", task.SHA256, "stored"); e == nil {
		f.t.Fatal("missing native proof allowed ACK")
	}
	if _, e = f.data.BeginIngressCanaryNative(f.ctx, task); e != nil {
		f.t.Fatal(e)
	}
	at = f.now()
	if e = f.data.RecordIngressCanaryDelivery(f.ctx, task, store.IngressCanaryNativeObservation{ID: task.ID, MailboxID: task.Observation.MailboxID, SHA256: task.SHA256, State: "stored", SMTPCode: 250, Check: "native-delivery", StartedAt: at, ObservedAt: at}); e != nil {
		f.t.Fatal(e)
	}
	for _, phase := range []string{"ack", "cleanup", "complete"} {
		task, e = f.data.AdvanceIngress(f.ctx, task, phase, task.SHA256, "stored")
		if e != nil {
			f.t.Fatal(phase, e)
		}
	}
	c = claim("activate")
	scope, e = f.data.SetupVerificationInboundPublicScope(f.ctx, f.authority, c)
	if e != nil {
		f.t.Fatal(e)
	}
	actual, e := observer.ObservePublicIngress(f.ctx, scope, nil)
	if e != nil {
		f.t.Fatal(e)
	}
	reads := f.inboundRead(c)
	h := currentHost(c)
	until := h.CheckedAt.Add(time.Minute)
	publication := application.MailPublicationBindingResult{Schema: "anas.mail-publication-binding/v1", State: "complete", Reason: "bound", CheckedAt: h.CheckedAt, ExpiresAt: &until, Handle: "mpb-" + strings.ReplaceAll(directFixtureID(f.t), "-", "") + strings.ReplaceAll(directFixtureID(f.t), "-", ""), Binding: h.Binding, Verification: &h}
	active, e := f.data.ActivateSetupVerificationInbound(f.ctx, f.authority, c, reads, actual, publication)
	if e != nil || active.State != "activated" || !active.SourceChainVerified || !active.PublicPathVerified || active.Enabled {
		f.t.Fatal("typed E prerequisite failed", e)
	}
	f.bindings[id] = host.Binding
}

// DNS, Worker artifact and public peer facts are controlled component inputs;
// Rule/Destination facts are always read through the actual protected TLS API.
// This observer cannot convert a pending/foreign/drifted provider response to
// observed and is never installed in a production runtime.
type t080PublicPrerequisite struct{ f *t080ExplicitFixture }

func (o t080PublicPrerequisite) ObservePublicIngress(ctx context.Context, s sourceproof.Scope, expected *sourceproof.PublicPeer) (sourceproof.PublicObservation, error) {
	f := o.f
	entry, ok := f.entries[s.SourceID]
	if !ok || s.Validate() != nil || s.Generation != entry.spec.Generation || s.Provider != entry.spec.Provider {
		return sourceproof.PublicObservation{}, ingress.ErrConfiguration
	}
	start := f.now()
	route := ingress.Route{Address: s.Address, MailboxID: s.MailboxID, OwnerAnchor: s.OwnerAnchor, ClaimVersion: s.ClaimVersion}
	var rule ingress.CloudflareRule
	var e error
	if s.Path == sourceproof.PathWorker {
		if entry.public == nil {
			return sourceproof.PublicObservation{}, ingress.ErrConfiguration
		}
		rule, e = entry.public.Client.Read(ctx, s.RuleID)
	} else if s.Path == sourceproof.PathCloudflareForward {
		if entry.forwardReader == nil {
			return sourceproof.PublicObservation{}, ingress.ErrConfiguration
		}
		rule, e = entry.forwardReader.Read(ctx, s.RuleID, route)
		if e == nil {
			e = entry.forwardReader.VerifyDestination(ctx, s.DestinationID, route)
		}
	}
	if e != nil {
		return sourceproof.PublicObservation{}, e
	}
	if s.Path != sourceproof.PathSelfManagedRelay && (!rule.Enabled || rule.ID != s.RuleID || len(rule.Matchers) != 1 || rule.Matchers[0].Value != s.Address || len(rule.Actions) != 1 || len(rule.Actions[0].Value) != 1) {
		return sourceproof.PublicObservation{}, ingress.ErrRuleConflict
	}
	checked := f.now()
	fact := sourceproof.Fact{State: "observed", StartedAt: start, CheckedAt: checked, ExpiresAt: checked.Add(time.Minute)}
	na := sourceproof.Fact{State: "not-applicable"}
	peer := sourceproof.PublicPeer{Host: "mx.example.com", Address: netip.MustParseAddr("8.8.8.8")}
	if expected != nil && *expected != peer {
		return sourceproof.PublicObservation{}, ingress.ErrConfiguration
	}
	dns := sourceproof.DNSObservation{Fact: fact, Domain: "example.com", AddressHost: peer.Host, MX: []sourceproof.MXRecord{{Host: peer.Host, Preference: 10, TTL: 60}}, Addresses: []sourceproof.AddressRecord{{Address: peer.Address, TTL: 60}}}
	result := sourceproof.PublicObservation{Scope: s, StartedAt: start, CheckedAt: checked, ExpiresAt: fact.ExpiresAt, Peer: peer, DNS: dns, ProviderDNS: na, ProviderMX: []sourceproof.MXRecord{}, Rule: sourceproof.RuleObservation{Fact: na}, Destination: sourceproof.DestinationObservation{Fact: na}, Artifact: sourceproof.ArtifactObservation{Fact: na}, ForwardDNS: sourceproof.DNSObservation{MX: []sourceproof.MXRecord{}, Addresses: []sourceproof.AddressRecord{}}}
	if s.Path == sourceproof.PathWorker {
		if rule.Actions[0].Type != "worker" || entry.spec.Cloudflare == nil || rule.Actions[0].Value[0] != entry.spec.Cloudflare.Worker {
			return result, ingress.ErrRuleConflict
		}
		result.ProviderDNS = fact
		result.ProviderMX = append([]sourceproof.MXRecord{}, dns.MX...)
		result.Rule = sourceproof.RuleObservation{Fact: fact, ID: rule.ID, Address: s.Address, Action: "worker", Target: rule.Actions[0].Value[0]}
		result.Artifact = sourceproof.ArtifactObservation{Fact: fact, WorkerID: strings.Repeat("2", 32), WorkerName: rule.Actions[0].Value[0], VersionID: strings.Repeat("3", 32), Bucket: "component-source-bucket", EntryVersion: sourceproof.WorkerEmailVersion}
	} else if s.Path == sourceproof.PathCloudflareForward {
		if rule.Actions[0].Type != "forward" {
			return result, ingress.ErrRuleConflict
		}
		target := rule.Actions[0].Value[0]
		result.ProviderDNS = fact
		result.ProviderMX = append([]sourceproof.MXRecord{}, dns.MX...)
		result.Rule = sourceproof.RuleObservation{Fact: fact, ID: rule.ID, Address: s.Address, Action: "forward", Target: target}
		result.Destination = sourceproof.DestinationObservation{Fact: fact, ID: s.DestinationID, Address: target}
		forward := sourceproof.PublicPeer{Host: "smtp.example.com", Address: netip.MustParseAddr("1.1.1.1")}
		result.ForwardPeer = &forward
		result.ForwardDNS = sourceproof.DNSObservation{Fact: fact, Domain: entry.spec.CloudflareForward.Domain, AddressHost: forward.Host, MX: []sourceproof.MXRecord{{Host: forward.Host, Preference: 10, TTL: 60}}, Addresses: []sourceproof.AddressRecord{{Address: forward.Address, TTL: 60}}}
	}
	return result, nil
}
func (f *t080ExplicitFixture) refresh(id string) store.IngressPublicationClaim {
	f.t.Helper()
	claims, e := f.data.IngressPublicationClaims(f.ctx)
	if e != nil {
		f.t.Fatal(e)
	}
	var c store.IngressPublicationClaim
	for _, x := range claims {
		if x.SourceID == id {
			c = x
		}
	}
	if c.SourceID == "" || !reflect.DeepEqual(c.Binding, f.bindings[id]) {
		f.t.Fatal("exact activated publication prerequisite absent")
	}
	at := f.now()
	until := at.Add(time.Minute)
	result := application.MailPublicationBindingResult{Schema: "anas.mail-publication-binding/v1", State: "complete", Reason: "bound", Handle: c.Handle, Binding: c.Binding, CheckedAt: at, ExpiresAt: &until}
	if e = f.data.RecordIngressPublicationObservation(f.ctx, c, result); e != nil {
		f.t.Fatal(e)
	}
	c.ProbeVersion++
	return c
}
func (f *t080ExplicitFixture) deployment(from, target string) store.IngressSwitchDeployment {
	f.t.Helper()
	c := f.refresh(target)
	a, e := ingressSwitchSourceSpec(f.entries[from].spec)
	if e != nil {
		f.t.Fatal(e)
	}
	b, e := ingressSwitchSourceSpec(f.entries[target].spec)
	if e != nil {
		f.t.Fatal(e)
	}
	var checked time.Time
	if e = f.data.DB.QueryRowContext(f.ctx, `SELECT publication_checked_at FROM mail.ingress_source_activation WHERE source_id=$1`, target).Scan(&checked); e != nil {
		f.t.Fatal(e)
	}
	return store.IngressSwitchDeployment{From: a, Target: b, Publication: c, Binding: c.Binding, CheckedAt: checked}
}
func (f *t080ExplicitFixture) start(from, target string) string {
	f.t.Helper()
	req := store.IngressSwitchRequest{OperationID: t080Operation(f.t), FromSource: from, FromGeneration: f.entries[from].spec.Generation, TargetSource: target, TargetGeneration: f.entries[target].spec.Generation, Addresses: append([]string{}, f.selected...)}
	view, created, e := f.data.StartIngressSwitch(f.ctx, f.authority, req, f.deployment(from, target))
	if e != nil || !created || len(view.Children) != 2 {
		f.t.Fatal("explicit fixed selection Start", e)
	}
	if _, created, e = f.data.StartIngressSwitch(f.ctx, f.authority, req, f.deployment(from, target)); e != nil || created {
		f.t.Fatal("duplicate Start returned execution capability", e)
	}
	return req.OperationID
}
func (f *t080ExplicitFixture) view(operation string) store.IngressSwitchView {
	f.t.Helper()
	v, e := f.data.IngressSwitch(f.ctx, f.authority, operation)
	if e != nil {
		f.t.Fatal(e)
	}
	return v
}
func (f *t080ExplicitFixture) prepare(operation, address, action string) (store.IngressSwitchClaim, store.IngressSwitchStepRequest) {
	f.t.Helper()
	v := f.view(operation)
	input := store.IngressSwitchStepRequest{OperationID: operation, Version: v.Version, Address: address, Action: action, StepOperationID: t080Operation(f.t)}
	deployment := f.deployment(v.FromSource, v.TargetSource)
	c, _, created, e := f.data.PrepareIngressSwitchStep(f.ctx, f.authority, input, deployment)
	if e != nil || !created {
		f.t.Fatal("explicit step", action, e)
	}
	if _, _, created, e = f.data.PrepareIngressSwitchStep(f.ctx, f.authority, input, deployment); e != nil || created {
		f.t.Fatal("duplicate step returned capability", e)
	}
	return c, input
}
func (f *t080ExplicitFixture) execute(c store.IngressSwitchClaim) (store.IngressSwitchExternalResult, error) {
	authorize := func(ctx context.Context) error {
		if _, e := f.data.SetupDraft(ctx, f.authority.Session, f.authority.Owner, f.authority.Group); e != nil {
			return e
		}
		return f.data.AuthorizeIngressSwitchStep(ctx, c, f.deployment(c.FromSource, c.TargetSource))
	}
	// Only the read-only public fact producer is controlled. All mutation
	// actions use exactly the normal runtime driver and its original clients.
	if c.Action == "verify-public" {
		// The concrete production public observer cannot be replaced in a runtime.
		// This named component seam uses its actual Store scope/once protocol; only
		// the DNS/SMTP/artifact inputs are controlled and are never an e2e claim.
		out := store.IngressSwitchExternalResult{SourceID: c.SourceID, Generation: c.Generation, Action: c.Action, Address: c.Target.Address, OperationID: c.StepID}
		work, done := context.WithDeadline(f.ctx, c.LeaseUntil)
		defer done()
		read, readDone := context.WithTimeout(work, 3*time.Second)
		scope, e := f.data.IngressSwitchPublicScope(read, c)
		readDone()
		if e != nil {
			return out, e
		}
		if e = authorize(work); e != nil {
			return out, e
		}
		issue, issueDone := context.WithTimeout(work, 3*time.Second)
		e = f.data.IssueIngressSwitchObservation(issue, c)
		issueDone()
		if e != nil {
			return out, e
		}
		out.StartedAt = f.now()
		observed, e := (t080PublicPrerequisite{f: f}).ObservePublicIngress(work, scope, nil)
		if e != nil {
			return out, e
		}
		out.Public = &observed
		out.CheckedAt = observed.CheckedAt
		return out, nil
	}
	return (&ingressSwitchRuntimeDriver{runtime: f.runtime(c.FromSource, c.TargetSource)}).ExecuteIngressSwitchStep(f.ctx, c, authorize)
}
func (f *t080ExplicitFixture) step(operation, address, action string) {
	f.t.Helper()
	c, _ := f.prepare(operation, address, action)
	r, e := f.execute(c)
	if e != nil {
		f.t.Fatal("actual explicit adapter", action, e)
	}
	if _, e = f.data.FinishIngressSwitchStep(f.ctx, c, r, f.deployment(c.FromSource, c.TargetSource)); e != nil {
		f.t.Fatal("durable explicit Finish", action, e)
	}
	v := f.view(operation)
	found := false
	for _, child := range v.Children {
		for _, step := range child.Steps {
			if step.ID == c.StepID {
				if step.State != "observed" {
					f.t.Fatal("success was not recorded")
				}
				found = true
			}
		}
	}
	if !found {
		f.t.Fatal("exact acknowledged step disappeared")
	}
	if action == "target-public" {
		f.rejectPremature(operation, address, "close-old-local")
	}
}
func (f *t080ExplicitFixture) failedStep(operation, address, action string, expected error) store.IngressSwitchClaim {
	f.t.Helper()
	c, input := f.prepare(operation, address, action)
	_, e := f.execute(c)
	if e == nil || expected != nil && !errors.Is(e, expected) {
		f.t.Fatal("original safety rejection absent", action, e)
	}
	if e = f.data.FailIngressSwitchStep(f.ctx, c, "original-outcome-unknown"); e != nil {
		f.t.Fatal(e)
	}
	var state, reason string
	var issued *time.Time
	if e = f.data.DB.QueryRowContext(f.ctx, `SELECT state,reason,issued_at FROM mail.ingress_switch_step WHERE id=$1`, c.StepID).Scan(&state, &reason, &issued); e != nil {
		f.t.Fatal(e)
	}
	wantReason := "original-outcome-unknown"
	if expected == ingress.ErrRuleConflict {
		if issued != nil || state != "failed" {
			f.t.Fatal("preflight conflict became an issued effect")
		}
		wantReason = "external-unavailable"
	} else if issued == nil || state != "unknown" {
		f.t.Fatal("actual once-issued failure did not stay unknown")
	}
	if reason != wantReason {
		f.t.Fatalf("%s failure reason = %q, want %q", action, reason, wantReason)
	}
	v := f.view(operation)
	exact := 0
	for _, child := range v.Children {
		for _, step := range child.Steps {
			if step.ID == c.StepID {
				exact++
				if child.Address != c.Target.Address || child.MailboxID != c.Target.MailboxID || step.OperationID != c.StepOperationID || step.Action != c.Action || step.State != state || step.Reason != reason || !step.StartedAt.Equal(c.StartedAt) || step.FinishedAt == nil {
					f.t.Fatal("public failure diagnostic is not the exact durable original step")
				}
			}
		}
	}
	if exact != 1 {
		f.t.Fatal("public failure diagnostic missing or duplicate")
	}
	calls := len(f.networkCalls())
	if _, _, created, e := f.data.PrepareIngressSwitchStep(f.ctx, f.authority, input, f.deployment(v.FromSource, v.TargetSource)); e != nil || created {
		f.t.Fatal("unknown/failed original operation was redispatched", e)
	}
	if len(f.networkCalls()) != calls {
		f.t.Fatal("duplicate mutation invoked external IO")
	}
	return c
}
func (f *t080ExplicitFixture) reconcile(c store.IngressSwitchClaim) {
	f.t.Helper()
	calls := len(f.networkCalls())
	var leaseBefore string
	if e := f.data.DB.QueryRowContext(f.ctx, `SELECT json_build_array(started_at,lease_until,lease_token)::text FROM mail.ingress_switch_step WHERE id=$1`, c.StepID).Scan(&leaseBefore); e != nil {
		f.t.Fatal(e)
	}
	v := f.view(c.OperationID)
	input := store.IngressSwitchStepRequest{OperationID: c.OperationID, Version: v.Version, Address: c.Target.Address, Action: "reconcile", StepOperationID: c.StepOperationID}
	rb, _, created, e := f.data.PrepareIngressSwitchReadback(f.ctx, f.authority, input)
	if e != nil || !created || rb.StepID != c.StepID || rb.StepOperationID != c.StepOperationID || rb.Deadline.Sub(rb.StartedAt) != 180*time.Second {
		f.t.Fatal("independent exact original read intent", e)
	}
	if _, _, created, e = f.data.PrepareIngressSwitchReadback(f.ctx, f.authority, input); e != nil || created {
		f.t.Fatal("duplicate read intent dispatched twice", e)
	}
	if (c.Action == "destination" && rb.DestinationID == "") || (c.Action == "close-old-public" && rb.Rule.ID == "") {
		f.t.Fatal("lost original identity cannot be adopted from list")
	}
	entry := f.entries[rb.SourceID]
	executor := ingress.SwitchExecutor{Store: f.data, Source: entry.client, Worker: entry.public, Forward: entry.forwardReader, Spec: entry.spec}
	result, e := executor.Readback(f.ctx, rb)
	if e != nil {
		f.t.Fatal("actual original-ID GET", e)
	}
	if _, e = f.data.RecordIngressSwitchReadback(f.ctx, rb, result, f.deployment(c.FromSource, c.TargetSource)); e != nil {
		f.t.Fatal("record original-ID readback", e)
	}
	var leaseAfter, state string
	if e = f.data.DB.QueryRowContext(f.ctx, `SELECT json_build_array(started_at,lease_until,lease_token)::text,state FROM mail.ingress_switch_step WHERE id=$1`, c.StepID).Scan(&leaseAfter, &state); e != nil {
		f.t.Fatal(e)
	}
	if leaseBefore != leaseAfter || state != "observed" {
		f.t.Fatal("readback changed mutation lease or failed to settle original effect")
	}
	f.assertOnlyGET(calls)
	actual := f.networkCalls()[calls:]
	if len(actual) != 1 {
		f.t.Fatal("readback was not exactly one original-ID GET", len(actual))
	}
	id := rb.Rule.ID
	if c.Action == "destination" {
		id = rb.DestinationID
	}
	if id == "" || !strings.HasSuffix(actual[0], "/"+id) {
		f.t.Fatal("readback used a collection or foreign ID")
	}
}
func (f *t080ExplicitFixture) complete(operation string) {
	f.t.Helper()
	v := f.view(operation)
	if v.State != "complete" || len(v.Children) != 2 {
		f.t.Fatal("explicit selected switch not complete")
	}
	for _, c := range v.Children {
		if c.State != "complete" || c.CompletedAt == nil || c.MailboxID != f.resource.ID {
			f.t.Fatal("selected child completion missing")
		}
	}
}

func (f *t080ExplicitFixture) assertOnlyGET(before int) {
	f.t.Helper()
	for _, request := range f.networkCalls()[before:] {
		if !strings.HasPrefix(request, "GET ") {
			f.t.Fatal("read-only/background boundary sent a mutation", request)
		}
	}
}
func (f *t080ExplicitFixture) rejectPremature(operation, address, action string) {
	f.t.Helper()
	v := f.view(operation)
	calls := len(f.networkCalls())
	input := store.IngressSwitchStepRequest{OperationID: operation, Version: v.Version, Address: address, Action: action, StepOperationID: t080Operation(f.t)}
	if _, _, created, e := f.data.PrepareIngressSwitchStep(f.ctx, f.authority, input, f.deployment(v.FromSource, v.TargetSource)); e == nil || created {
		f.t.Fatal("unproved premature action admitted", action, e)
	}
	if len(f.networkCalls()) != calls || f.view(operation).Version != v.Version {
		f.t.Fatal("rejected premature action wrote or advanced request")
	}
}

// This top-level retains durable E/cutover history for the owner to export and
// then normally DROP the complete isolated database. It must never run merely
// because a generic shared MAIL_STORE_TEST_CONFIG happens to be present.
// All checks below occur before Migrate or any data write. The explicit owner
// file binds the fresh database/role OIDs and PG epoch; the SQL verifies those
// facts independently with the same non-superuser connection that is retained
// for migration and the test. No DELETE/CASCADE/FORCE cleanup is introduced.
func t080FreshDatabase(t *testing.T, parent context.Context) *sql.DB {
	t.Helper()
	path := os.Getenv("MAIL_STORE_TEST_CONFIG")
	if path == "" {
		t.Skip("owned fresh PostgreSQL fixture required; not a live-host pass")
	}
	if os.Getenv("MAIL_INGRESS_EXPLICIT_CUTOVER_TEST") != "1" {
		t.Fatal("T080 explicit isolated selection required before database access")
	}
	info, e := os.Lstat(path)
	if e != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || info.Size() < 2 || info.Size() > 8192 {
		t.Fatal("T080 private owner fixture required")
	}
	input, e := os.Open(path)
	if e != nil {
		t.Fatal("T080 private owner fixture unreadable")
	}
	same, e := input.Stat()
	if e != nil || !os.SameFile(info, same) {
		input.Close()
		t.Fatal("T080 private owner fixture changed")
	}
	raw, e := io.ReadAll(io.LimitReader(input, 8193))
	closeErr := input.Close()
	if e != nil || closeErr != nil || len(raw) > 8192 {
		t.Fatal("T080 private owner fixture unreadable")
	}
	var v struct {
		DSN   string `json:"dsn"`
		Owner struct {
			Schema            string    `json:"schema"`
			CaseID            string    `json:"case_id"`
			Function          string    `json:"function"`
			Database          string    `json:"database"`
			DatabaseOID       uint32    `json:"database_oid"`
			Role              string    `json:"role"`
			RoleOID           uint32    `json:"role_oid"`
			PostgresStartedAt time.Time `json:"postgres_started_at"`
		} `json:"t080_owned_fresh_pg"`
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&v) != nil {
		t.Fatal("T080 private owner fixture invalid")
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		t.Fatal("T080 trailing owner fixture data")
	}
	if v.Owner.Schema != "anas.mail-T080-owned-fresh-pg/v1" || v.Owner.CaseID != "MAILMOD-T-080" || v.Owner.Function != "TestPostgreSQLWorkerToForwardCutoverPreservesOldUntilVerified" || v.Owner.Database != "anas_mail_model_1025" || v.Owner.DatabaseOID == 0 || v.Owner.RoleOID == 0 || !regexp.MustCompile(`^anas_mail_t080_[a-f0-9]{32}$`).MatchString(v.Owner.Role) || v.Owner.PostgresStartedAt.IsZero() {
		t.Fatal("T080 exact fresh owner identity absent")
	}
	config, e := pgx.ParseConfig(v.DSN)
	if e != nil || config.Database != v.Owner.Database || config.User != v.Owner.Role || config.Password == "" {
		t.Fatal("T080 DSN is not the exact owned role/database")
	}
	db, e := sql.Open("pgx", v.DSN)
	if e != nil {
		t.Fatal("T080 database open failed")
	}
	t.Cleanup(func() {
		if e := db.Close(); e != nil {
			t.Error("T080 database close failed")
		}
	})
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	conn, e := db.Conn(ctx)
	if e != nil {
		t.Fatal("T080 owner preflight connection failed")
	}
	defer conn.Close()
	tx, e := conn.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if e != nil {
		t.Fatal("T080 read-only owner preflight failed")
	}
	defer tx.Rollback()
	var name, user, session string
	var dbOID, roleOID, dbOwner uint32
	var epoch time.Time
	var login, super, createDB, createRole, replication, bypass bool
	e = tx.QueryRowContext(ctx, `SELECT current_database(),current_user,session_user,d.oid,r.oid,d.datdba,pg_postmaster_start_time(),r.rolcanlogin,r.rolsuper,r.rolcreatedb,r.rolcreaterole,r.rolreplication,r.rolbypassrls FROM pg_database d JOIN pg_roles r ON r.rolname=current_user WHERE d.datname=current_database()`).Scan(&name, &user, &session, &dbOID, &roleOID, &dbOwner, &epoch, &login, &super, &createDB, &createRole, &replication, &bypass)
	if e != nil || name != v.Owner.Database || user != v.Owner.Role || session != user || dbOID != v.Owner.DatabaseOID || roleOID != v.Owner.RoleOID || dbOwner != roleOID || !epoch.Equal(v.Owner.PostgresStartedAt) || !login || super || createDB || createRole || replication || bypass {
		t.Fatal("T080 actual database/role/epoch differs from fresh owner identity")
	}
	var emptySchema, noOtherClients, noMemberships, noOtherOwnedDB bool
	e = tx.QueryRowContext(ctx, `SELECT NOT EXISTS(SELECT 1 FROM pg_namespace WHERE nspname NOT IN ('public','information_schema') AND left(nspname,3)<>'pg_') AND NOT EXISTS(SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='public'), NOT EXISTS(SELECT 1 FROM pg_stat_activity WHERE datid=$1 AND pid<>pg_backend_pid()), NOT EXISTS(SELECT 1 FROM pg_auth_members WHERE member=$2 OR roleid=$2), NOT EXISTS(SELECT 1 FROM pg_database WHERE datdba=$2 AND oid<>$1)`, dbOID, roleOID).Scan(&emptySchema, &noOtherClients, &noMemberships, &noOtherOwnedDB)
	if e != nil || !emptySchema || !noOtherClients || !noMemberships || !noOtherOwnedDB {
		t.Fatal("T080 database is not an unused exclusive fixture")
	}
	if e = tx.Commit(); e != nil {
		t.Fatal("T080 read-only preflight outcome unknown; owner inspection required")
	}
	// Return this checked connection to the same pool. The database stays open
	// until the test cleanup, so a different recreated database is not adopted.
	if e = conn.Close(); e != nil {
		t.Fatal("T080 preflight connection release failed")
	}
	if e = (store.Store{DB: db}).Migrate(parent); e != nil {
		t.Fatal("T080 normal migration failed")
	}
	return db
}
