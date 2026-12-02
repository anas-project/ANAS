// TEST_CASES: MAILMOD-T-119 targeted lock-order delta; no provider/PG claim.
package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

var errForwardOrderBoundary = errors.New("controlled boundary before original binding validation")
var forwardOrderRegistry sync.Map
var forwardOrderRegister sync.Once

type forwardOrderControl struct {
	source, generation, address, canary, canaryMailbox string
	known, addressMailboxes                            []string
	advisories                                         int
	held                                               []string
}
type forwardOrderDriver struct{}

func (forwardOrderDriver) Open(name string) (driver.Conn, error) {
	v, ok := forwardOrderRegistry.Load(name)
	if !ok {
		return nil, errors.New("unknown controlled connection")
	}
	return &forwardOrderConn{v.(*forwardOrderControl)}, nil
}

type forwardOrderConn struct{ s *forwardOrderControl }

func (c *forwardOrderConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("unexpected Prepare")
}
func (c *forwardOrderConn) Close() error              { return nil }
func (c *forwardOrderConn) Begin() (driver.Tx, error) { return forwardOrderTx{}, nil }
func (c *forwardOrderConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	return forwardOrderTx{}, nil
}

type forwardOrderTx struct{}

func (forwardOrderTx) Commit() error   { return nil }
func (forwardOrderTx) Rollback() error { return nil }
func (c *forwardOrderConn) ExecContext(_ context.Context, q string, _ []driver.NamedValue) (driver.Result, error) {
	if !strings.Contains(q, "pg_advisory_xact_lock") {
		return nil, fmt.Errorf("unexpected exec %s", q)
	}
	c.s.advisories++
	if c.s.advisories == 2 {
		return nil, errForwardOrderBoundary
	}
	return driver.RowsAffected(1), nil
}

type forwardOrderRows struct {
	cols []string
	rows [][]driver.Value
	i    int
}

func (r *forwardOrderRows) Columns() []string { return r.cols }
func (r *forwardOrderRows) Close() error      { return nil }
func (r *forwardOrderRows) Next(dst []driver.Value) error {
	if r.i >= len(r.rows) {
		return io.EOF
	}
	copy(dst, r.rows[r.i])
	r.i++
	return nil
}
func forwardOrderRow(v ...driver.Value) driver.Rows {
	cols := make([]string, len(v))
	for i := range cols {
		cols[i] = fmt.Sprint(i)
	}
	return &forwardOrderRows{cols: cols, rows: [][]driver.Value{v}}
}
func (c *forwardOrderConn) QueryContext(_ context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	now := time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC)
	switch {
	case strings.HasPrefix(q, "SELECT generation::text,revision,"):
		return forwardOrderRow(c.s.generation, int64(1), ""), nil
	case strings.HasPrefix(q, "SELECT source_id::text,generation::text,policy,"):
		return forwardOrderRow(c.s.source, c.s.generation, "staged", int64(1), c.s.canary, "", "", nil, nil, int64(0), "unobserved", nil, now, now), nil
	case strings.HasPrefix(q, "SELECT outstanding,raw_bytes"):
		return forwardOrderRow(int64(0), int64(0)), nil
	case strings.HasPrefix(q, "SELECT address,mailbox_id::text,owner_anchor,claim_version::text FROM mail.ingress_binding"):
		rows := [][]driver.Value{}
		for i, id := range c.s.known {
			rows = append(rows, []driver.Value{fmt.Sprintf("a%d@example.com", i), id, id, id})
		}
		return &forwardOrderRows{cols: []string{"address", "mailbox", "owner", "claim"}, rows: rows}, nil
	case strings.HasPrefix(q, "SELECT DISTINCT mailbox_id::text FROM mail.ingress_binding"):
		if len(args) != 3 || args[0].Value != c.s.source || args[1].Value != c.s.generation || args[2].Value != c.s.address {
			return nil, errors.New("address history query is not bound to the selected route")
		}
		rows := [][]driver.Value{}
		for _, id := range c.s.addressMailboxes {
			rows = append(rows, []driver.Value{id})
		}
		return &forwardOrderRows{cols: []string{"mailbox"}, rows: rows}, nil
	case strings.HasPrefix(q, "SELECT mailbox_id::text FROM mail.setup_verification_inbound"):
		return forwardOrderRow(c.s.canaryMailbox), nil
	case strings.HasPrefix(q, "SELECT id::text FROM mail.mailbox WHERE"):
		id := args[0].Value.(string)
		c.s.held = append(c.s.held, "mailbox:"+id)
		return forwardOrderRow(id), nil
	case strings.HasPrefix(q, "SELECT mailbox_id::text FROM mail.mailbox_projection WHERE"):
		id := args[0].Value.(string)
		c.s.held = append(c.s.held, "projection:"+id)
		return forwardOrderRow(id), nil
	}
	return nil, fmt.Errorf("unexpected controlled query %s", q)
}
func TestIngressForwardPermissionLocksCompleteTargetsBeforeBinding(t *testing.T) {
	forwardOrderRegister.Do(func() { sql.Register("anas-forward-target-order-control", forwardOrderDriver{}) })
	low := "00000000-0000-0000-0000-000000000001"
	mid := "00000000-0000-0000-0000-000000000002"
	high := "00000000-0000-0000-0000-000000000003"
	cases := []struct {
		name, selected, canaryMailbox string
		known, addressMailboxes       []string
	}{
		{"selected-high", high, "", []string{high, low}, nil},
		{"selected-low", low, "", []string{high, low}, nil},
		{"closed-canary-outside-current-routes", high, mid, []string{high, low}, nil},
		{"historical-address-owner-outside-current-routes", high, "", []string{high, low}, []string{mid, high}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			state := &forwardOrderControl{source: "10000000-0000-0000-0000-000000000001", generation: "20000000-0000-0000-0000-000000000001", address: "selected@example.com", known: tc.known, addressMailboxes: tc.addressMailboxes, canaryMailbox: tc.canaryMailbox}
			if tc.canaryMailbox != "" {
				state.canary = "30000000-0000-0000-0000-000000000001"
			}
			name := t.Name()
			forwardOrderRegistry.Store(name, state)
			defer forwardOrderRegistry.Delete(name)
			db, e := sql.Open("anas-forward-target-order-control", name)
			if e != nil {
				t.Fatal(e)
			}
			defer db.Close()
			tx, e := db.BeginTx(context.Background(), nil)
			if e != nil {
				t.Fatal(e)
			}
			defer tx.Rollback()
			_, e = forwardPermission(context.Background(), tx, ForwardDestinationIntent{Source: state.source, Generation: state.generation, Route: IngressRoute{Address: state.address, MailboxID: tc.selected}}, "destination")
			if !errors.Is(e, errForwardOrderBoundary) {
				t.Fatalf("original selected-binding boundary not reached: %v", e)
			}
			ids := append(append([]string{}, tc.known...), tc.selected)
			ids = append(ids, tc.addressMailboxes...)
			if tc.canaryMailbox != "" {
				ids = append(ids, tc.canaryMailbox)
			}
			sort.Strings(ids)
			expected := []string{}
			previous := ""
			for _, id := range ids {
				if id != previous {
					expected = append(expected, "mailbox:"+id, "projection:"+id)
					previous = id
				}
			}
			if !reflect.DeepEqual(state.held, expected) {
				t.Fatalf("complete sorted target locks must precede selected binding: actual=%v expected=%v", state.held, expected)
			}
		})
	}
}
