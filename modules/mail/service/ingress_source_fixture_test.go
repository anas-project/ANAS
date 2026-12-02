// TEST_CASES: MAILMOD-T-080
package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/mail/ingress"
	"github.com/anas-project/ANAS/modules/mail/store"
)

// seedUpgradedIngressSource reproduces the rows that migrations 38 and 39
// backfill for a source that existed before activation gates. The source stays
// legacy-unverified: no activation, canary or public proof is invented. These
// tests cover receiving through an existing source, not first activation. The
// deployed binding is computed and recorded as the runtime does at startup.
func seedUpgradedIngressSource(t *testing.T, data store.Store, spec ingress.SourceSpec) {
	t.Helper()
	source, generation := spec.ID, spec.Generation
	deployed, err := ingressSwitchSourceSpec(spec)
	if err != nil {
		t.Fatal("source structure", err)
	}
	empty, err := ingress.RouteFingerprint(nil)
	if err != nil {
		t.Fatal(err)
	}
	// Registered first so that it runs after rows that reference the source
	// have been removed by the caller's own cleanup.
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		for _, table := range []string{"ingress_poll", "ingress_cutover_source", "ingress_source_staged_budget", "ingress_source_activation", "ingress_route_state"} {
			if _, err := data.DB.ExecContext(ctx, `DELETE FROM mail.`+table+` WHERE source_id=$1`, source); err != nil {
				t.Error("source fixture cleanup", table, err)
			}
		}
	})
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO mail.ingress_route_state(source_id,generation,fingerprint,reserved_capacity_bytes,source_identity_fingerprint) VALUES($1,$2,$3,$4,$5)`, []any{source, generation, empty, int64(8 << 20), strings.Repeat("a", 64)}},
		{`INSERT INTO mail.ingress_source_activation(source_id,generation,policy,reason) VALUES($1,$2,'legacy-unverified','legacy-provenance-unverified')`, []any{source, generation}},
		{`INSERT INTO mail.ingress_source_staged_budget(source_id) VALUES($1)`, []any{source}},
		{`INSERT INTO mail.ingress_cutover_source(source_id,generation,mode,provenance) VALUES($1,$2,'unobserved','legacy-unverified')`, []any{source, generation}},
	} {
		if _, err = data.DB.ExecContext(t.Context(), q.sql, q.args...); err != nil {
			t.Fatal("upgraded source fixture", err)
		}
	}
	if err = data.ConfigureIngressCutoverSources(t.Context(), []store.IngressSwitchSource{deployed}); err != nil {
		t.Fatal("deployed source binding", err)
	}
}
