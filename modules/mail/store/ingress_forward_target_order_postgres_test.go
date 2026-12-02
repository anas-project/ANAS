// TEST_CASES: MAILMOD-T-119 targeted real-PG lock observation; execution pending.
// One fresh anas_mail_model_1025/schema38 database; original90s context/120s ELF.
package store

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"sort"
	"strings"
	"testing"
	"time"
)

func TestPostgreSQLIngressForwardTargetsLockBeforeSelectedBinding(t *testing.T) {
	if os.Getenv("MAIL_INGRESS_FORWARD_ORDER_TEST") != "1" {
		t.Skip("requires fresh dedicated forward-target-order PG fixture")
	}
	s, ctx := activationPGDatabase(t)
	if e := s.Migrate(ctx); e != nil {
		t.Fatal(e)
	}
	routes := []IngressRoute{}
	for i := 0; i < 2; i++ {
		resource := projectionResource(t, "primary")
		p, e := s.StageMailbox(ctx, resource, "")
		if e != nil {
			t.Fatal(e)
		}
		if _, e = s.ConfirmMailbox(ctx, resource.ID, p.Revision, p.Fingerprint); e != nil {
			t.Fatal(e)
		}
		a := resource.Addresses[0]
		routes = append(routes, IngressRoute{Address: a.Address, MailboxID: resource.ID, OwnerAnchor: resource.OwnerAnchor, ClaimVersion: a.Version})
	}
	sort.Slice(routes, func(i, j int) bool { return routes[i].MailboxID < routes[j].MailboxID })
	if routes[0].MailboxID == routes[1].MailboxID {
		t.Fatal("fixture identities were not distinct")
	}
	source, generation := activationPGID(t), activationPGID(t)
	if e := s.ReserveIngressSources(ctx, 1<<30, []IngressReservation{{SourceID: source, Generation: generation, IdentityFingerprint: strings.Repeat("a", 64), CapacityBytes: 1 << 30}}); e != nil {
		t.Fatal(e)
	}
	// This typed component fixture represents an already recorded permission set.
	// It does not activate/publicly publish the staged source or contact providers.
	fp, _, e := IngressRoutesFingerprint(routes)
	if e != nil {
		t.Fatal(e)
	}
	activationPGExec(t, s, ctx, `UPDATE mail.ingress_route_state SET revision=1,sequence=0,fingerprint=$2,observed_at=clock_timestamp() WHERE source_id=$1`, source, fp)
	for _, r := range routes {
		b := forwardBinding(source, generation, r)
		activationPGExec(t, s, ctx, `INSERT INTO mail.ingress_binding(id,source_id,generation,address,mailbox_id,owner_anchor,claim_version,first_sequence) VALUES($1,$2,$3,$4,$5,$6,$7,1)`, b.Key(), source, generation, r.Address, r.MailboxID, r.OwnerAnchor, r.ClaimVersion)
	}
	blocker, blockerPID := activationPGDedicated(t, ctx)
	worker, workerPID := activationPGDedicated(t, ctx)
	probe, _ := activationPGDedicated(t, ctx)
	held, e := blocker.DB.BeginTx(ctx, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer held.Rollback()
	var id string
	if e = held.QueryRowContext(ctx, `SELECT id::text FROM mail.mailbox WHERE id=$1 FOR UPDATE`, routes[0].MailboxID).Scan(&id); e != nil {
		t.Fatal(e)
	}
	result := make(chan error, 1)
	go func() {
		tx, e := worker.DB.BeginTx(ctx, nil)
		if e != nil {
			result <- e
			return
		}
		defer tx.Rollback()
		_, e = forwardPermission(ctx, tx, ForwardDestinationIntent{Source: source, Generation: generation, Route: routes[1], BindingID: forwardBinding(source, generation, routes[1]).Key()}, "destination")
		result <- e
	}()
	activationPGBlockedBy(t, s, ctx, workerPID, blockerPID)
	check, e := probe.DB.BeginTx(ctx, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer check.Rollback()
	if _, e = check.ExecContext(ctx, `SET LOCAL lock_timeout='200ms'`); e != nil {
		t.Fatal(e)
	}
	if e = check.QueryRowContext(ctx, `SELECT id::text FROM mail.mailbox WHERE id=$1 FOR UPDATE`, routes[1].MailboxID).Scan(&id); e != nil {
		t.Fatal("selected mailbox was held before the lower UUID target lock", e)
	}
	if e = check.QueryRowContext(ctx, `SELECT mailbox_id::text FROM mail.mailbox_projection WHERE mailbox_id=$1 FOR UPDATE`, routes[1].MailboxID).Scan(&id); e != nil {
		t.Fatal("selected projection was held before complete target locking", e)
	}
	if e = check.Rollback(); e != nil && !errors.Is(e, sql.ErrTxDone) {
		t.Fatal(e)
	}
	if e = held.Rollback(); e != nil && !errors.Is(e, sql.ErrTxDone) {
		t.Fatal(e)
	}
	wait, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	select {
	case e = <-result:
		if !errors.Is(e, ErrIngressActivationRequired) {
			t.Fatalf("staged source must still reject ordinary publication: %v", e)
		}
	case <-wait.Done():
		t.Fatal("original forward query did not terminate after exact fixture lock release")
	}
	var facts int
	if e = s.DB.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM mail.forward_destination)+(SELECT count(*) FROM mail.forward_rule)+(SELECT count(*) FROM mail.cloudflare_rule_operation)`).Scan(&facts); e != nil || facts != 0 {
		t.Fatal("lock observation unexpectedly changed provider operation inventory", e)
	}
}
