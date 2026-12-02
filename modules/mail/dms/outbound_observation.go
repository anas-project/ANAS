package dms

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/anas-project/ANAS/internal/securefs"
	googleuuid "github.com/google/uuid"
)

const outboundObservationSchema = "anas.mail-native-outbound-read/v1"
const outboundObservationMetadataSchema = "anas.mail-native-outbound-state/v1"
const outboundObservationCursorSchema = "anas.mail-native-outbound-cursor/v1"
const outboundObservationByteLimit int64 = 256 << 10
const outboundObservationPrefixLimit int64 = 512 << 20
const outboundObservationEventLimit = 200

// OutboundObservationBatch contains only safe native result records and an
// opaque private-service cursor. Reading it never invokes a queue command.
type OutboundObservationBatch struct {
	Schema          string                     `json:"schema"`
	SourceID        string                     `json:"source_id"`
	SegmentID       string                     `json:"segment_id"`
	SourceStartedAt time.Time                  `json:"source_started_at"`
	CursorBefore    string                     `json:"cursor_before"`
	CursorAfter     string                     `json:"cursor_after"`
	ReadStartedAt   time.Time                  `json:"read_started_at"`
	CheckedAt       time.Time                  `json:"checked_at"`
	Coverage        string                     `json:"coverage"`
	GapReason       string                     `json:"gap_reason"`
	HasMore         bool                       `json:"has_more"`
	Events          []OutboundObservationEvent `json:"events"`
}

type outboundObservationMetadata struct {
	Schema       string    `json:"schema"`
	SourceID     string    `json:"source_id"`
	StartedAt    time.Time `json:"started_at"`
	SigningKey   string    `json:"signing_key"`
	SegmentID    string    `json:"segment_id"`
	FileID       string    `json:"file_id"`
	Size         int64     `json:"size"`
	PrefixBytes  int64     `json:"prefix_bytes"`
	PrefixSHA256 string    `json:"prefix_sha256"`
}

type outboundObservationCursor struct {
	Schema       string `json:"schema"`
	SourceID     string `json:"source_id"`
	SegmentID    string `json:"segment_id"`
	RuntimeID    string `json:"runtime_id"`
	Offset       int64  `json:"offset"`
	PrefixSHA256 string `json:"prefix_sha256"`
}

// OutboundObserver uses the existing DMS control volume for its small private
// identity/checkpoint file. It does not keep another copy of the mail log.
// The production constructor supplies the only native path; HTTP supplies none.
type OutboundObserver struct {
	stateDir, logPath, runtimeID string
}

func NewOutboundObserver(controlDir string) (*OutboundObserver, error) {
	return newOutboundObserver(filepath.Join(controlDir, "outbound-observation"), "/var/log/mail/mail.log")
}

func newOutboundObserver(stateDir, logPath string) (*OutboundObserver, error) {
	if !filepath.IsAbs(stateDir) || !filepath.IsAbs(logPath) || !securefs.CrossProcessLockSupported {
		return nil, ErrUnavailable
	}
	id, err := googleuuid.NewRandom()
	if err != nil {
		return nil, ErrUnavailable
	}
	return &OutboundObserver{stateDir: stateDir, logPath: logPath, runtimeID: id.String()}, nil
}

func outboundObservationUUID(value string) bool {
	parsed, err := googleuuid.Parse(value)
	return err == nil && parsed != googleuuid.Nil && parsed.String() == value
}

func outboundObservationHash(value string) bool {
	decoded, err := hex.DecodeString(value)
	return err == nil && len(decoded) == sha256.Size && hex.EncodeToString(decoded) == value
}

func decodeOutboundObservationJSON(data []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return ErrUnavailable
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return ErrUnavailable
	}
	return nil
}

func loadOutboundObservationMetadata(dir string, started time.Time) (outboundObservationMetadata, bool, error) {
	path := filepath.Join(dir, "state.json")
	_, inspectErr := os.Lstat(path)
	if errors.Is(inspectErr, os.ErrNotExist) {
		id, err := googleuuid.NewRandom()
		var key [32]byte
		if err != nil {
			return outboundObservationMetadata{}, false, ErrUnavailable
		}
		if _, err = rand.Read(key[:]); err != nil {
			return outboundObservationMetadata{}, false, ErrUnavailable
		}
		return outboundObservationMetadata{Schema: outboundObservationMetadataSchema, SourceID: id.String(), StartedAt: started, SigningKey: hex.EncodeToString(key[:])}, true, nil
	}
	if inspectErr != nil {
		return outboundObservationMetadata{}, false, ErrUnavailable
	}
	file, err := securefs.OpenExistingNamedFileReadOnly(path, "outbound observation state")
	if err != nil {
		return outboundObservationMetadata{}, false, ErrUnavailable
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 4097))
	var state outboundObservationMetadata
	if err != nil || len(data) > 4096 || decodeOutboundObservationJSON(data, &state) != nil || securefs.VerifyOpenNamedFile(file, path, "outbound observation state") != nil {
		return state, false, ErrUnavailable
	}
	if state.Schema != outboundObservationMetadataSchema || !outboundObservationUUID(state.SourceID) || !outboundObservationUUID(state.SegmentID) || !outboundObservationHash(state.SigningKey) || !outboundObservationHash(state.PrefixSHA256) || state.StartedAt.IsZero() || state.StartedAt.After(started) || state.FileID == "" || len(state.FileID) > 96 || state.Size < state.PrefixBytes || state.PrefixBytes < 0 || state.PrefixBytes > outboundObservationPrefixLimit || state.Size > outboundObservationPrefixLimit {
		return state, false, ErrUnavailable
	}
	return state, false, nil
}

func encodeOutboundObservationCursor(cursor outboundObservationCursor, key string) (string, error) {
	data, err := json.Marshal(cursor)
	secret, keyErr := hex.DecodeString(key)
	if err != nil || keyErr != nil || len(secret) != 32 {
		return "", ErrUnavailable
	}
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write(data)
	return base64.RawURLEncoding.EncodeToString(data) + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

func decodeOutboundObservationCursor(value string, state outboundObservationMetadata) (outboundObservationCursor, error) {
	var cursor outboundObservationCursor
	if len(value) > 2048 {
		return cursor, ErrConflict
	}
	parts := strings.Split(value, ".")
	if len(parts) != 2 {
		return cursor, ErrConflict
	}
	data, err := base64.RawURLEncoding.Strict().DecodeString(parts[0])
	signature, sigErr := base64.RawURLEncoding.Strict().DecodeString(parts[1])
	if err != nil || sigErr != nil || len(signature) != sha256.Size || decodeOutboundObservationJSON(data, &cursor) != nil || cursor.Schema != outboundObservationCursorSchema || !outboundObservationUUID(cursor.SourceID) || !outboundObservationUUID(cursor.SegmentID) || !outboundObservationUUID(cursor.RuntimeID) || !outboundObservationHash(cursor.PrefixSHA256) || cursor.Offset < 0 || cursor.Offset > outboundObservationPrefixLimit {
		return cursor, ErrConflict
	}
	// A missing/replaced private identity has no key with which to verify the old
	// source. It causes an explicit new-source gap and never trusts its offset.
	if cursor.SourceID != state.SourceID {
		return cursor, nil
	}
	secret, err := hex.DecodeString(state.SigningKey)
	if err != nil {
		return cursor, ErrUnavailable
	}
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write(data)
	if !hmac.Equal(signature, mac.Sum(nil)) {
		return cursor, ErrConflict
	}
	return cursor, nil
}

// Native log files are small under the fixed producer's rotation policy. Full
// prefix verification also detects a same-inode truncate-and-regrow/rewrite;
// inode and length alone cannot establish continuity. The hard cap and request
// deadline produce unavailable, never a successful empty result, if exceeded.
func outboundObservationPrefixes(ctx context.Context, file *os.File, points ...int64) (map[int64]string, error) {
	points = append([]int64(nil), points...)
	sort.Slice(points, func(i, j int) bool { return points[i] < points[j] })
	result := make(map[int64]string)
	hash := sha256.New()
	buffer := make([]byte, 64<<10)
	var offset int64
	for _, target := range points {
		if target < 0 || target > outboundObservationPrefixLimit {
			return nil, ErrUnavailable
		}
		for offset < target {
			if ctx.Err() != nil {
				return nil, ErrUnavailable
			}
			length := min(int64(len(buffer)), target-offset)
			n, err := file.ReadAt(buffer[:length], offset)
			if err != nil || int64(n) != length {
				return nil, ErrUnavailable
			}
			_, _ = hash.Write(buffer[:n])
			offset += int64(n)
		}
		result[target] = hex.EncodeToString(hash.Sum(nil))
	}
	return result, nil
}

func addOutboundObservationGap(batch *OutboundObservationBatch, reason string) {
	batch.Coverage = "gap"
	if batch.GapReason == "" || batch.GapReason == reason {
		batch.GapReason = reason
	} else {
		batch.GapReason = "multiple-gaps"
	}
}

func outboundObservationExpectedPrefix(ctx context.Context, file *os.File, offset int64, prefix string, tail []byte) (string, error) {
	hash := sha256.New()
	buffer := make([]byte, 64<<10)
	var at int64
	for at < offset {
		if ctx.Err() != nil {
			return "", ErrUnavailable
		}
		length := min(int64(len(buffer)), offset-at)
		n, err := file.ReadAt(buffer[:length], at)
		if err != nil || int64(n) != length {
			return "", ErrUnavailable
		}
		_, _ = hash.Write(buffer[:n])
		at += int64(n)
	}
	if hex.EncodeToString(hash.Sum(nil)) != prefix {
		return "", ErrUnavailable
	}
	_, _ = hash.Write(tail)
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// Read takes one bounded snapshot under the metadata lock. A lost response or
// failed database commit can repeat the same cursor: source/segment/offset keys
// remain stable, and the database owns idempotent event+cursor persistence.
func (o *OutboundObserver) Read(ctx context.Context, before string) (OutboundObservationBatch, error) {
	if o == nil || len(before) > 2048 {
		return OutboundObservationBatch{}, ErrConflict
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if ctx.Err() != nil {
		return OutboundObservationBatch{}, ErrUnavailable
	}
	started := time.Now().UTC()
	batch := OutboundObservationBatch{Schema: outboundObservationSchema, CursorBefore: before, ReadStartedAt: started, Coverage: "continuous", Events: []OutboundObservationEvent{}}
	dir, created, err := securefs.OpenDirectory(o.stateDir, "outbound observation directory")
	if err != nil {
		return OutboundObservationBatch{}, ErrUnavailable
	}
	defer dir.Close()
	if securefs.SyncCreatedDirectoryEntries(created) != nil {
		return OutboundObservationBatch{}, ErrUnavailable
	}
	lockPath := filepath.Join(o.stateDir, "lock")
	lock, lockCreated, err := securefs.OpenNamedFileForRandomAccess(lockPath, "outbound observation lock")
	if err != nil {
		return OutboundObservationBatch{}, ErrUnavailable
	}
	defer lock.Close()
	if lockCreated && dir.Sync() != nil {
		return OutboundObservationBatch{}, ErrUnavailable
	}
	if securefs.Lock(ctx, nil, lock, ErrUnavailable) != nil {
		return OutboundObservationBatch{}, ErrUnavailable
	}
	defer securefs.Unlock(lock)
	if securefs.VerifyOpenDirectory(dir, o.stateDir, "outbound observation directory") != nil || securefs.VerifyOpenNamedFile(lock, lockPath, "outbound observation lock") != nil {
		return OutboundObservationBatch{}, ErrUnavailable
	}
	state, fresh, err := loadOutboundObservationMetadata(o.stateDir, started)
	if err != nil {
		return OutboundObservationBatch{}, err
	}
	var cursor outboundObservationCursor
	if before != "" {
		cursor, err = decodeOutboundObservationCursor(before, state)
		if err != nil {
			return OutboundObservationBatch{}, err
		}
	}
	file, identity, size, err := openOutboundObservationLog(o.logPath)
	if err != nil || size > outboundObservationPrefixLimit {
		if file != nil {
			_ = file.Close()
		}
		return OutboundObservationBatch{}, ErrUnavailable
	}
	defer file.Close()
	newSegment := fresh
	switch {
	case fresh:
		addOutboundObservationGap(&batch, "observer-started")
	case state.FileID != identity:
		newSegment = true
		addOutboundObservationGap(&batch, "native-log-replaced")
	case size < state.Size:
		newSegment = true
		addOutboundObservationGap(&batch, "native-log-truncated")
	default:
		hashes, hashErr := outboundObservationPrefixes(ctx, file, state.PrefixBytes)
		if hashErr != nil {
			return OutboundObservationBatch{}, ErrUnavailable
		}
		if hashes[state.PrefixBytes] != state.PrefixSHA256 {
			newSegment = true
			addOutboundObservationGap(&batch, "native-log-rewritten")
		}
	}
	if newSegment {
		id, err := googleuuid.NewRandom()
		if err != nil {
			return OutboundObservationBatch{}, ErrUnavailable
		}
		state.SegmentID, state.FileID, state.PrefixBytes = id.String(), identity, 0
		zero := sha256.Sum256(nil)
		state.PrefixSHA256 = hex.EncodeToString(zero[:])
	}
	var offset int64
	if before == "" {
		addOutboundObservationGap(&batch, "observer-started")
	} else if cursor.SourceID != state.SourceID {
		addOutboundObservationGap(&batch, "observer-source-changed")
	} else if cursor.SegmentID != state.SegmentID || cursor.Offset > size {
		if batch.GapReason == "" {
			addOutboundObservationGap(&batch, "cursor-segment-unavailable")
		}
	} else {
		hashes, err := outboundObservationPrefixes(ctx, file, cursor.Offset)
		if err != nil {
			return OutboundObservationBatch{}, ErrUnavailable
		}
		if hashes[cursor.Offset] != cursor.PrefixSHA256 {
			return OutboundObservationBatch{}, ErrUnavailable
		}
		offset = cursor.Offset
		if cursor.RuntimeID != o.runtimeID {
			addOutboundObservationGap(&batch, "observer-restarted")
		}
	}
	// Save the prior verification points to compare again after parsing. A
	// concurrent rewrite or rotation must not publish records from mixed bytes.
	verified, err := outboundObservationPrefixes(ctx, file, state.PrefixBytes, offset)
	if err != nil || verified[state.PrefixBytes] != state.PrefixSHA256 {
		return OutboundObservationBatch{}, ErrUnavailable
	}
	length := min(size-offset, outboundObservationByteLimit)
	data := make([]byte, length)
	if length > 0 {
		n, err := file.ReadAt(data, offset)
		if err != nil || int64(n) != length {
			return OutboundObservationBatch{}, ErrUnavailable
		}
	}
	consumed := 0
	for consumed < len(data) && len(batch.Events) < outboundObservationEventLimit {
		if ctx.Err() != nil {
			return OutboundObservationBatch{}, ErrUnavailable
		}
		lineEnd := bytes.IndexByte(data[consumed:], '\n')
		if lineEnd < 0 {
			// Never advance into an incomplete record. An overlong record that
			// cannot fit one bounded read is unavailable instead of a green stall.
			if len(data)-consumed > outboundObservationLineLimit {
				return OutboundObservationBatch{}, ErrUnavailable
			}
			break
		}
		line := data[consumed : consumed+lineEnd]
		event, unsupported := parseNativeOutboundLine(line, offset+int64(consumed))
		if unsupported {
			addOutboundObservationGap(&batch, "native-layout-unsupported")
		}
		if event != nil {
			batch.Events = append(batch.Events, *event)
		}
		consumed += lineEnd + 1
	}
	after := offset + int64(consumed)
	// More complete bytes beyond this bounded page must be drained before the
	// store advances its actual caught-up-through timestamp. A trailing partial
	// line is retained at its start and is not yet a complete native record.
	batch.HasMore = int64(len(data)) < size-offset || bytes.IndexByte(data[consumed:], '\n') >= 0
	// Bind the checkpoint to the exact bytes parsed above, not just to a later
	// reread. A rewrite of the newly consumed bytes must not silently assign
	// old parsed events the hash of different current bytes.
	expectedAfter, err := outboundObservationExpectedPrefix(ctx, file, offset, verified[offset], data[:consumed])
	if err != nil {
		return OutboundObservationBatch{}, ErrUnavailable
	}
	points, err := outboundObservationPrefixes(ctx, file, state.PrefixBytes, offset, after)
	if err != nil || points[state.PrefixBytes] != verified[state.PrefixBytes] || points[offset] != verified[offset] || points[after] != expectedAfter || verifyOutboundObservationLog(file, o.logPath, identity, size) != nil {
		return OutboundObservationBatch{}, ErrUnavailable
	}
	state.Size = size
	if after >= state.PrefixBytes {
		state.PrefixBytes, state.PrefixSHA256 = after, points[after]
	}
	if securefs.VerifyOpenDirectory(dir, o.stateDir, "outbound observation directory") != nil || securefs.VerifyOpenNamedFile(lock, lockPath, "outbound observation lock") != nil {
		return OutboundObservationBatch{}, ErrUnavailable
	}
	metadata, err := json.Marshal(state)
	if err != nil || securefs.ReplaceFile(o.stateDir, "state.json", metadata) != nil {
		return OutboundObservationBatch{}, ErrUnavailable
	}
	batch.SourceID, batch.SegmentID, batch.SourceStartedAt = state.SourceID, state.SegmentID, state.StartedAt
	batch.CursorAfter, err = encodeOutboundObservationCursor(outboundObservationCursor{Schema: outboundObservationCursorSchema, SourceID: state.SourceID, SegmentID: state.SegmentID, RuntimeID: o.runtimeID, Offset: after, PrefixSHA256: points[after]}, state.SigningKey)
	batch.CheckedAt = time.Now().UTC()
	if err != nil || ctx.Err() != nil {
		return OutboundObservationBatch{}, ErrUnavailable
	}
	return batch, nil
}
