package ledger

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

const DefaultOriginalMaxBytes int64 = 20 << 20

// Leave room below PostgreSQL's single-value limit; no unbounded upload is valid.
const OriginalByteaLimit int64 = (1 << 30) - 1024

var ErrTooLarge = errors.New("original exceeds configured size limit")
var ErrInUse = errors.New("original is referenced")

type OriginalInfo struct {
	Material
	SizeBytes  int64     `json:"size_bytes"`
	SHA256     string    `json:"sha256"`
	CreatedAt  time.Time `json:"created_at"`
	References int64     `json:"references"`
}

// SaveOriginal atomically saves immutable provenance and exact original bytes.
// Public uploads choose their own material ID server-side. Mail adapters must
// separately obtain actual authorization before calling this internal method.
func (s *Store) SaveOriginal(ctx context.Context, owner string, m Material, body []byte, limit int64) (OriginalInfo, error) {
	var out OriginalInfo
	if !ValidID(owner) || m.Validate() != nil || len(body) == 0 || limit < 1 || limit > OriginalByteaLimit {
		return out, ErrInvalid
	}
	if int64(len(body)) > limit {
		return out, ErrTooLarge
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return out, ErrInvalid
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return out, storageError(err)
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `INSERT INTO bk_material VALUES ($1,$2,$3)`, owner, m.ID, raw); err != nil {
		return out, storageError(err)
	}
	sum := sha256.Sum256(body)
	hash := hex.EncodeToString(sum[:])
	var created time.Time
	err = tx.QueryRow(ctx, `INSERT INTO bk_original(ledger_id,material_id,body,size_bytes,sha256) VALUES ($1,$2,$3,$4,$5) RETURNING created_at`, owner, m.ID, body, int64(len(body)), hash).Scan(&created)
	if err != nil {
		return out, storageError(err)
	}
	if err = tx.Commit(ctx); err != nil {
		return out, storageError(err)
	}
	return OriginalInfo{Material: m, SizeBytes: int64(len(body)), SHA256: hash, CreatedAt: created}, nil
}

const originalColumns = `m.metadata,o.size_bytes,o.sha256,o.created_at,
 (SELECT count(*) FROM bk_evidence e WHERE e.ledger_id=m.ledger_id AND e.material_id=m.id)
 +(SELECT count(*) FROM bk_attachment a WHERE a.ledger_id=m.ledger_id AND a.material_id=m.id)`
const originalJoin = ` FROM bk_original o JOIN bk_material m ON m.ledger_id=o.ledger_id AND m.id=o.material_id `

func (s *Store) OriginalInfo(ctx context.Context, owner, id string) (OriginalInfo, error) {
	var out OriginalInfo
	var raw []byte
	if !ValidID(owner) || !ValidID(id) {
		return out, ErrNotFound
	}
	err := s.pool.QueryRow(ctx, `SELECT `+originalColumns+originalJoin+`WHERE m.ledger_id=$1 AND m.id=$2`, owner, id).Scan(&raw, &out.SizeBytes, &out.SHA256, &out.CreatedAt, &out.References)
	if err != nil {
		return out, storageError(err)
	}
	if json.Unmarshal(raw, &out.Material) != nil {
		return out, ErrInvalid
	}
	return out, nil
}
func (s *Store) Originals(ctx context.Context, owner string, limit int) ([]OriginalInfo, error) {
	if !ValidID(owner) || limit < 1 || limit > 100 {
		return nil, ErrInvalid
	}
	rows, err := s.pool.Query(ctx, `SELECT `+originalColumns+originalJoin+`WHERE m.ledger_id=$1 ORDER BY o.created_at DESC,m.id LIMIT $2`, owner, limit)
	if err != nil {
		return nil, storageError(err)
	}
	defer rows.Close()
	out := []OriginalInfo{}
	for rows.Next() {
		var item OriginalInfo
		var raw []byte
		if err = rows.Scan(&raw, &item.SizeBytes, &item.SHA256, &item.CreatedAt, &item.References); err != nil {
			return nil, storageError(err)
		}
		if json.Unmarshal(raw, &item.Material) != nil {
			return nil, ErrInvalid
		}
		out = append(out, item)
	}
	return out, storageError(rows.Err())
}
func (s *Store) Original(ctx context.Context, owner, id string) (Material, []byte, error) {
	var m Material
	var raw, body []byte
	var hash string
	var size int64
	if !ValidID(owner) || !ValidID(id) {
		return m, nil, ErrNotFound
	}
	err := s.pool.QueryRow(ctx, `SELECT m.metadata,o.body,o.size_bytes,o.sha256`+originalJoin+`WHERE m.ledger_id=$1 AND m.id=$2`, owner, id).Scan(&raw, &body, &size, &hash)
	if err != nil {
		return m, nil, storageError(err)
	}
	sum := sha256.Sum256(body)
	if json.Unmarshal(raw, &m) != nil || int64(len(body)) != size || hex.EncodeToString(sum[:]) != hash {
		return m, nil, errors.New("original integrity check failed")
	}
	return m, body, nil
}

// Existing foreign keys serialize deletion with new references. A rejected
// DELETE rolls back the content cascade too, including under concurrent writes.
func (s *Store) DeleteOriginal(ctx context.Context, owner, id string) error {
	if !ValidID(owner) || !ValidID(id) {
		return ErrNotFound
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM bk_material m WHERE ledger_id=$1 AND id=$2 AND EXISTS (SELECT 1 FROM bk_original o WHERE o.ledger_id=m.ledger_id AND o.material_id=m.id)`, owner, id)
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23503" {
		return ErrInUse
	}
	if err != nil {
		return storageError(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
