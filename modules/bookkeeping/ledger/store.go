package ledger

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed schema.sql
var schema string

//go:embed originals.sql
var originalSchema string

//go:embed mail.sql
var mailSchema string

//go:embed mail_delivery.sql
var mailDeliverySchema string

type Store struct{ pool *pgxpool.Pool }

func Open(ctx context.Context, dsn string) (*Store, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, errors.New("bookkeeping database configuration invalid")
	}
	s := &Store{pool: pool}
	if err = s.migrate(ctx); err != nil {
		pool.Close()
		return nil, errors.New("bookkeeping database initialization failed")
	}
	return s, nil
}
func (s *Store) Close() { s.pool.Close() }
func (s *Store) migrate(ctx context.Context) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(428109506312)`); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS bk_schema (version integer PRIMARY KEY, checksum text NOT NULL)`); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `SELECT version,checksum FROM bk_schema ORDER BY version`)
	if err != nil {
		return err
	}
	migrations := []string{schema, originalSchema, mailSchema, mailDeliverySchema}
	applied := 0
	for rows.Next() {
		var version int
		var checksum string
		if err = rows.Scan(&version, &checksum); err != nil {
			rows.Close()
			return err
		}
		if version != applied+1 || version > len(migrations) || checksum != digest(migrations[version-1]) {
			rows.Close()
			return errors.New("bookkeeping migration mismatch")
		}
		applied++
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}
	for i := applied; i < len(migrations); i++ {
		if _, err = tx.Exec(ctx, migrations[i]); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO bk_schema VALUES ($1,$2)`, i+1, digest(migrations[i])); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
func storageError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var p *pgconn.PgError
	if errors.As(err, &p) {
		switch p.Code {
		case "23503":
			return ErrNotFound
		case "23505", "40001":
			return ErrConflict
		case "23514", "22P02":
			return ErrInvalid
		}
	}
	return errors.New("bookkeeping storage unavailable")
}

// RegisterMaterial is an internal metadata operation, not an upload endpoint.
// Immutable IDs prevent later imports from silently replacing source provenance.
func (s *Store) RegisterMaterial(ctx context.Context, owner string, m Material) error {
	if !ValidID(owner) || m.Validate() != nil {
		return ErrInvalid
	}
	raw, _ := json.Marshal(m)
	_, err := s.pool.Exec(ctx, `INSERT INTO bk_material (ledger_id,id,metadata) VALUES ($1,$2,$3)`, owner, m.ID, raw)
	return storageError(err)
}
func (s *Store) Material(ctx context.Context, owner, id string) (Material, error) {
	var m Material
	var raw []byte
	if !ValidID(owner) || !ValidID(id) {
		return m, ErrNotFound
	}
	err := s.pool.QueryRow(ctx, `SELECT metadata FROM bk_material WHERE ledger_id=$1 AND id=$2`, owner, id).Scan(&raw)
	if err != nil {
		return m, storageError(err)
	}
	if json.Unmarshal(raw, &m) != nil {
		return m, ErrInvalid
	}
	return m, nil
}

// Save atomically replaces an internal transaction snapshot. expected=0 creates
// a new transaction; all other writes require the current content version.
// No public arbitrary editing endpoint is exposed during M1.
func (s *Store) Save(ctx context.Context, owner string, t Transaction, expected int64) (int64, error) {
	if !ValidID(owner) || expected < 0 || expected == int64(^uint64(0)>>1) || t.Validate() != nil {
		return 0, ErrInvalid
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, storageError(err)
	}
	defer tx.Rollback(ctx)
	version := expected + 1
	if expected == 0 {
		_, err = tx.Exec(ctx, `INSERT INTO bk_transaction VALUES ($1,$2,$3,$4,1)`, owner, t.ID, t.Kind, t.Description)
	} else {
		var tag pgconn.CommandTag
		tag, err = tx.Exec(ctx, `UPDATE bk_transaction SET kind=$3,description=$4,version=version+1 WHERE ledger_id=$1 AND id=$2 AND version=$5`, owner, t.ID, t.Kind, t.Description, expected)
		if err == nil && tag.RowsAffected() != 1 {
			return 0, ErrConflict
		}
	}
	if err != nil {
		return 0, storageError(err)
	}
	if _, err = tx.Exec(ctx, `DELETE FROM bk_evidence WHERE ledger_id=$1 AND transaction_id=$2`, owner, t.ID); err != nil {
		return 0, storageError(err)
	}
	if _, err = tx.Exec(ctx, `DELETE FROM bk_fund WHERE ledger_id=$1 AND transaction_id=$2`, owner, t.ID); err != nil {
		return 0, storageError(err)
	}
	for _, f := range t.Funds {
		_, err = tx.Exec(ctx, `INSERT INTO bk_fund VALUES ($1,$2,$3,$4,$5::text::numeric,$6,$7::text::date,$8::text::date)`, owner, t.ID, f.ID, f.Kind, f.Money.Amount, f.Money.Currency, optional(f.OccurredOn), optional(f.BookedOn))
		if err != nil {
			return 0, storageError(err)
		}
	}
	for _, e := range t.Evidence {
		fields := e.Fields
		if fields == nil {
			fields = map[string]json.RawMessage{}
		}
		raw, _ := json.Marshal(fields)
		_, err = tx.Exec(ctx, `INSERT INTO bk_evidence VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`, owner, t.ID, e.ID, e.Category, optional(e.FundID), e.MaterialID, e.Locator, raw)
		if err != nil {
			return 0, storageError(err)
		}
		for _, id := range e.AttachmentIDs {
			if _, err = tx.Exec(ctx, `INSERT INTO bk_attachment VALUES ($1,$2,$3,$4)`, owner, t.ID, e.ID, id); err != nil {
				return 0, storageError(err)
			}
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return 0, storageError(err)
	}
	return version, nil
}
func optional(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (s *Store) Get(ctx context.Context, owner, id string) (Transaction, error) {
	t := Transaction{Funds: []Fund{}, Evidence: []Evidence{}}
	if !ValidID(owner) || !ValidID(id) {
		return t, ErrNotFound
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return t, storageError(err)
	}
	defer tx.Rollback(ctx)
	err = tx.QueryRow(ctx, `SELECT id,kind,description,version FROM bk_transaction WHERE ledger_id=$1 AND id=$2`, owner, id).Scan(&t.ID, &t.Kind, &t.Description, &t.Version)
	if err != nil {
		return t, storageError(err)
	}
	rows, err := tx.Query(ctx, `SELECT id,kind,amount::text,currency,COALESCE(occurred_on::text,''),COALESCE(booked_on::text,'') FROM bk_fund WHERE ledger_id=$1 AND transaction_id=$2 ORDER BY id`, owner, id)
	if err != nil {
		return t, storageError(err)
	}
	for rows.Next() {
		var f Fund
		if err = rows.Scan(&f.ID, &f.Kind, &f.Money.Amount, &f.Money.Currency, &f.OccurredOn, &f.BookedOn); err != nil {
			rows.Close()
			return t, storageError(err)
		}
		t.Funds = append(t.Funds, f)
	}
	rows.Close()
	if rows.Err() != nil {
		return t, storageError(rows.Err())
	}
	rows, err = tx.Query(ctx, `SELECT id,category,COALESCE(fund_id,''),material_id,locator,fields FROM bk_evidence WHERE ledger_id=$1 AND transaction_id=$2 ORDER BY id`, owner, id)
	if err != nil {
		return t, storageError(err)
	}
	for rows.Next() {
		var e Evidence
		var raw []byte
		e.AttachmentIDs = []string{}
		if err = rows.Scan(&e.ID, &e.Category, &e.FundID, &e.MaterialID, &e.Locator, &raw); err != nil {
			rows.Close()
			return t, storageError(err)
		}
		if json.Unmarshal(raw, &e.Fields) != nil {
			rows.Close()
			return t, ErrInvalid
		}
		t.Evidence = append(t.Evidence, e)
	}
	rows.Close()
	if rows.Err() != nil {
		return t, storageError(rows.Err())
	}
	for i := range t.Evidence {
		rows, err = tx.Query(ctx, `SELECT material_id FROM bk_attachment WHERE ledger_id=$1 AND transaction_id=$2 AND evidence_id=$3 ORDER BY material_id`, owner, id, t.Evidence[i].ID)
		if err != nil {
			return t, storageError(err)
		}
		for rows.Next() {
			var a string
			if err = rows.Scan(&a); err != nil {
				rows.Close()
				return t, storageError(err)
			}
			t.Evidence[i].AttachmentIDs = append(t.Evidence[i].AttachmentIDs, a)
		}
		rows.Close()
		if rows.Err() != nil {
			return t, storageError(rows.Err())
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return t, storageError(err)
	}
	return t, nil
}

// List returns bounded summaries, with details loaded separately under ownership.
func (s *Store) List(ctx context.Context, owner string, limit int) ([]Transaction, error) {
	if !ValidID(owner) || limit < 1 || limit > 100 {
		return nil, ErrInvalid
	}
	rows, err := s.pool.Query(ctx, `SELECT id,kind,description,version FROM bk_transaction WHERE ledger_id=$1 ORDER BY id LIMIT $2`, owner, limit)
	if err != nil {
		return nil, storageError(err)
	}
	defer rows.Close()
	out := []Transaction{}
	for rows.Next() {
		var t Transaction
		if err = rows.Scan(&t.ID, &t.Kind, &t.Description, &t.Version); err != nil {
			return nil, storageError(err)
		}
		out = append(out, t)
	}
	return out, storageError(rows.Err())
}

func (s *Store) Ping(ctx context.Context) error {
	if err := s.pool.Ping(ctx); err != nil {
		return fmt.Errorf("bookkeeping database unavailable")
	}
	return nil
}
