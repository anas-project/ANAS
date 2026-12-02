// TEST_CASES: MAILMOD-T-012
package store

import (
	"context"
	"strings"
	"testing"
	"time"
)

// migrateThrough runs the production migrator with only the first n registered
// migrations. Upgrade tests can then compare one exact schema step before
// continuing to the current schema. Store tests do not run in parallel.
func migrateThrough(t *testing.T, s Store, ctx context.Context, n int) {
	t.Helper()
	all := migrations
	if n < 1 || n > len(all) {
		t.Fatal("invalid migration target", n)
	}
	migrations = all[:n:n]
	defer func() { migrations = all }()
	if err := s.Migrate(ctx); err != nil {
		t.Fatalf("migration through %d: %v", n, err)
	}
}

// seedUpgradedIngressSource reproduces the rows that migrations 38 and 39
// backfill for a source that existed before activation gates. It keeps the
// source legacy-unverified: no activation, canary or public proof is invented.
// The actual backfill is covered by the Upgrade37 and Upgrade38 tests. The
// deployed binding is then recorded through its normal Store method.
func seedUpgradedIngressSource(t *testing.T, s Store, ctx context.Context, source, generation string) {
	t.Helper()
	empty, _, err := IngressRoutesFingerprint(nil)
	if err != nil {
		t.Fatal(err)
	}
	removeIngressSourceAfterTest(t, s, source)
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO mail.ingress_route_state(source_id,generation,fingerprint,reserved_capacity_bytes,source_identity_fingerprint) VALUES($1,$2,$3,$4,$5)`, []any{source, generation, empty, int64(2 << 30), strings.Repeat("a", 64)}},
		{`INSERT INTO mail.ingress_source_activation(source_id,generation,policy,reason) VALUES($1,$2,'legacy-unverified','legacy-provenance-unverified')`, []any{source, generation}},
		{`INSERT INTO mail.ingress_source_staged_budget(source_id) VALUES($1)`, []any{source}},
		{`INSERT INTO mail.ingress_cutover_source(source_id,generation,mode,provenance) VALUES($1,$2,'unobserved','legacy-unverified')`, []any{source, generation}},
	} {
		if _, err = s.DB.ExecContext(ctx, q.sql, q.args...); err != nil {
			t.Fatal("upgraded source fixture", err)
		}
	}
	if err = s.ConfigureIngressCutoverSources(ctx, []IngressSwitchSource{{ID: source, Generation: generation, Mode: "active", Provider: "cloud-relay", Structure: strings.Repeat("b", 64), Domains: []string{"example.test"}}}); err != nil {
		t.Fatal("deployed source binding", err)
	}
}

// markRouteClaimMissing uses the coordinator's own record for a resource that
// the directory no longer returns. Only then may ordinary source coordination
// remove its route; a current claim needs an explicit administrator switch.
func markRouteClaimMissing(t *testing.T, s Store, ctx context.Context, p Projection) {
	t.Helper()
	if err := s.ProjectionFailed(ctx, p.Mailbox.ID, p.Revision, "directory-resource-missing"); err != nil {
		t.Fatal("missing directory resource", err)
	}
}

// Register before rows that reference the source: cleanups run in reverse
// order, so those rows are removed first and the source rows last.
func removeIngressSourceAfterTest(t *testing.T, s Store, source string) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		for _, table := range []string{"ingress_poll", "ingress_cutover_source", "ingress_source_staged_budget", "ingress_source_activation", "ingress_route_state"} {
			if _, err := s.DB.ExecContext(ctx, `DELETE FROM mail.`+table+` WHERE source_id=$1`, source); err != nil {
				t.Error("source fixture cleanup", table, err)
			}
		}
	})
}

// SeedUpgradedIngressSource serves the external store_test package.
var SeedUpgradedIngressSource = seedUpgradedIngressSource
