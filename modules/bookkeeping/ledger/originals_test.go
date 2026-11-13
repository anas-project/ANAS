package ledger

// TEST_CASES: BOOK-T-005

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
)

func TestPostgresOriginals(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	_, a := authenticated(t, s, "original-owner")
	_, b := authenticated(t, s, "other-owner")
	body := []byte{0, 1, 255, 13, 10}
	m := Material{ID: NewID(), Origin: "upload", Name: "receipt.pdf", MediaType: "application/pdf", SourceLocator: "upload:test"}
	info, err := s.SaveOriginal(ctx, a.LedgerID, m, body, 5)
	if err != nil || info.SizeBytes != 5 || info.SHA256 != digest(string(body)) || info.CreatedAt.IsZero() {
		t.Fatal("original metadata mismatch", err)
	}
	check := func() {
		t.Helper()
		got, raw, err := s.Original(ctx, a.LedgerID, m.ID)
		if err != nil || got != m || !bytes.Equal(raw, body) {
			t.Fatal("original changed", err)
		}
	}
	check()
	if _, err = s.SaveOriginal(ctx, a.LedgerID, m, []byte("other"), 5); !errors.Is(err, ErrConflict) {
		t.Fatal("overwrite accepted", err)
	}
	check()
	tooBig := m
	tooBig.ID = NewID()
	if _, err = s.SaveOriginal(ctx, a.LedgerID, tooBig, body, 4); !errors.Is(err, ErrTooLarge) {
		t.Fatal("limit ignored", err)
	}
	if _, err = s.Material(ctx, a.LedgerID, tooBig.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("oversized row left behind")
	}
	if _, _, err = s.Original(ctx, b.LedgerID, m.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("cross-owner download", err)
	}
	if err = s.DeleteOriginal(ctx, b.LedgerID, m.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("cross-owner delete", err)
	}
	if list, err := s.Originals(ctx, b.LedgerID, 100); err != nil || len(list) != 0 {
		t.Fatal("cross-owner list", err)
	}
	if _, err = s.pool.Exec(ctx, `UPDATE bk_original SET sha256=$1 WHERE ledger_id=$2 AND material_id=$3`, strings.Repeat("0", 64), a.LedgerID, m.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.Original(ctx, a.LedgerID, m.ID); err == nil {
		t.Fatal("corruption undetected")
	}
	if _, err = s.pool.Exec(ctx, `UPDATE bk_original SET sha256=$1 WHERE ledger_id=$2 AND material_id=$3`, info.SHA256, a.LedgerID, m.ID); err != nil {
		t.Fatal(err)
	}
	// Both direct evidence and attachment references must prevent deletion.
	other := m
	other.ID = NewID()
	if _, err = s.SaveOriginal(ctx, a.LedgerID, other, body, 5); err != nil {
		t.Fatal(err)
	}
	tr := Transaction{ID: NewID(), Kind: "expense", Evidence: []Evidence{{ID: NewID(), Category: "receipt", MaterialID: m.ID, AttachmentIDs: []string{other.ID}}}}
	if _, err = s.Save(ctx, a.LedgerID, tr, 0); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{m.ID, other.ID} {
		if err = s.DeleteOriginal(ctx, a.LedgerID, id); !errors.Is(err, ErrInUse) {
			t.Fatal("referenced deletion accepted", err)
		}
		got, err := s.OriginalInfo(ctx, a.LedgerID, id)
		if err != nil || got.References != 1 {
			t.Fatal("reference lost", err)
		}
		if _, raw, err := s.Original(ctx, a.LedgerID, id); err != nil || !bytes.Equal(raw, body) {
			t.Fatal("rejected deletion lost bytes", err)
		}
	}
	got, err := s.Get(ctx, a.LedgerID, tr.ID)
	if err != nil || len(got.Evidence) != 1 || len(got.Evidence[0].AttachmentIDs) != 1 {
		t.Fatal("rejected deletion damaged transaction", err)
	}
	free := m
	free.ID = NewID()
	if _, err = s.SaveOriginal(ctx, a.LedgerID, free, body, 5); err != nil {
		t.Fatal(err)
	}
	if err = s.DeleteOriginal(ctx, a.LedgerID, free.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Material(ctx, a.LedgerID, free.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("metadata retained")
	}
	if _, _, err = s.Original(ctx, a.LedgerID, free.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("bytes retained")
	}
}

func TestPostgresOriginalDeleteRace(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	_, a := authenticated(t, s, "race-owner")
	for range 8 {
		m := Material{ID: NewID(), Origin: "upload", Name: "receipt.pdf", MediaType: "application/pdf", SourceLocator: "upload:test"}
		if _, err := s.SaveOriginal(ctx, a.LedgerID, m, []byte("original"), 8); err != nil {
			t.Fatal(err)
		}
		tr := Transaction{ID: NewID(), Kind: "expense", Evidence: []Evidence{{ID: NewID(), Category: "receipt", MaterialID: m.ID}}}
		start := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(2)
		var save, del error
		go func() { defer wg.Done(); <-start; _, save = s.Save(ctx, a.LedgerID, tr, 0) }()
		go func() { defer wg.Done(); <-start; del = s.DeleteOriginal(ctx, a.LedgerID, m.ID) }()
		close(start)
		wg.Wait()
		if save == nil && errors.Is(del, ErrInUse) {
			if _, _, err := s.Original(ctx, a.LedgerID, m.ID); err != nil {
				t.Fatal("reference survived without bytes", err)
			}
		} else if del == nil && errors.Is(save, ErrNotFound) {
			if _, err := s.Get(ctx, a.LedgerID, tr.ID); !errors.Is(err, ErrNotFound) {
				t.Fatal("failed reference left transaction")
			}
		} else {
			t.Fatal("unsafe race outcome", save, del)
		}
	}
}

func TestPostgresOriginalMigration(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	_, a := authenticated(t, s, "migration-owner")
	m := Material{ID: NewID(), Origin: "upload", Name: "old.pdf", MediaType: "application/pdf", SourceLocator: "upload:old"}
	if err := s.RegisterMaterial(ctx, a.LedgerID, m); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, `DROP TABLE bk_mail_inbox,bk_mail_source,bk_mail_progress,bk_original,bk_mail_flow,bk_mail_binding; DELETE FROM bk_schema WHERE version>=2`); err != nil {
		t.Fatal(err)
	}
	if err := s.migrate(ctx); err != nil {
		t.Fatal("v1 upgrade failed", err)
	}
	if got, err := s.Material(ctx, a.LedgerID, m.ID); err != nil || got != m {
		t.Fatal("upgrade lost v1 data", err)
	}
	if _, err := s.SaveOriginal(ctx, a.LedgerID, Material{ID: NewID(), Origin: "upload", Name: "new.pdf", MediaType: "application/pdf", SourceLocator: "upload:new"}, []byte("new"), 3); err != nil {
		t.Fatal("upgraded storage unavailable", err)
	}
	if err := s.migrate(ctx); err != nil {
		t.Fatal("repeat upgrade failed", err)
	}
	for _, sql := range []string{`UPDATE bk_schema SET version=5 WHERE version=2`, `DELETE FROM bk_schema WHERE version=1`} {
		tx, err := s.pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		// Restore the preceding corruption before testing a different kind.
		if _, err = tx.Exec(ctx, `DELETE FROM bk_schema`); err != nil {
			tx.Rollback(ctx)
			t.Fatal(err)
		}
		if _, err = tx.Exec(ctx, `INSERT INTO bk_schema VALUES(1,$1),(2,$2),(3,$3),(4,$4)`, digest(schema), digest(originalSchema), digest(mailSchema), digest(mailDeliverySchema)); err != nil {
			tx.Rollback(ctx)
			t.Fatal(err)
		}
		if _, err = tx.Exec(ctx, sql); err != nil {
			tx.Rollback(ctx)
			t.Fatal(err)
		}
		if err = tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		if err = s.migrate(ctx); err == nil {
			t.Fatal("invalid migration history accepted")
		}
	}
}
