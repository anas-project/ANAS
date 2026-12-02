package store

import (
	"context"
	"database/sql"
	"sort"
	"time"
)

// Cutover has exactly two independently owned sources. All advisory locks
// precede every route/gate/budget row; mailbox and child locks come later.
// No caller holding a source lock may acquire an administrator/session lock.
type ingressGateKey struct{ source, generation string }

func orderedIngressGateKeys(keys []ingressGateKey) ([]ingressGateKey, error) {
	if len(keys) < 1 || len(keys) > 8 {
		return nil, ErrIngressChanged
	}
	unique := map[string]string{}
	for _, k := range keys {
		if !verificationUUID(k.source) || !verificationUUID(k.generation) {
			return nil, ErrIngressChanged
		}
		if old, ok := unique[k.source]; ok && old != k.generation {
			return nil, ErrIngressChanged
		}
		unique[k.source] = k.generation
	}
	out := make([]ingressGateKey, 0, len(unique))
	for source, generation := range unique {
		out = append(out, ingressGateKey{source, generation})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].source < out[j].source })
	return out, nil
}

func lockIngressGates(ctx context.Context, tx *sql.Tx, keys []ingressGateKey) (map[string]ingressGate, error) {
	ordered, e := orderedIngressGateKeys(keys)
	if e != nil {
		return nil, e
	}
	for _, key := range ordered {
		if e = sourceRouteLock(ctx, tx, key.source); e != nil {
			return nil, e
		}
	}
	out := make(map[string]ingressGate, len(ordered))
	for _, key := range ordered {
		g, e := lockIngressGateRows(ctx, tx, key.source, key.generation)
		if e != nil {
			return nil, e
		}
		out[key.source] = g
	}
	// Waiting on a later source must not make the first source's clock or
	// permit appear fresh. Core observations keep their original CheckedAt.
	var now, postgres time.Time
	if e = tx.QueryRowContext(ctx, `SELECT clock_timestamp(),pg_postmaster_start_time()`).Scan(&now, &postgres); e != nil {
		return nil, e
	}
	for source, g := range out {
		g.now, g.postgres = now, postgres
		out[source] = g
	}
	return out, nil
}
