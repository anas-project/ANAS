package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"time"

	"github.com/anas-project/ANAS/internal/directorymail"
	"github.com/anas-project/ANAS/internal/securefs"
)

const transferJournalSchema = "anas.portal-mail-transfer-journal/v1"
const transferJournalLimit = 32 << 20
const transferJournalOperations = 1024

var errTransferJournal = errors.New("mail transfer coordination unavailable")

// Only non-password creation intent and actual observations are durable. Session
// and authority receipts live separately in memory and cannot survive restart.
type transferJournalRecord struct {
	Schema              string                             `json:"schema"`
	ID                  string                             `json:"id"`
	Revision            uint64                             `json:"revision"`
	CreatedAt           time.Time                          `json:"created_at"`
	UpdatedAt           time.Time                          `json:"updated_at"`
	Actor               string                             `json:"actor"`
	ActorGUID           string                             `json:"actor_guid"`
	PortalConfigVersion string                             `json:"portal_config_version"`
	Account             NewAccount                         `json:"account"`
	TargetOwner         string                             `json:"target_owner"`
	Phase               string                             `json:"phase"`
	Preparation         *directorymail.TransferPreparation `json:"preparation"`
	Review              *directorymail.TransferReview      `json:"review"`
	Step                string                             `json:"step"`
	Proof               *directorymail.TransferRecord      `json:"proof"`
	Result              string                             `json:"result"`
	PersonGUID          string                             `json:"person_guid"`
}

func (r transferJournalRecord) valid() bool {
	if r.Schema != transferJournalSchema || r.Revision < 1 || r.Revision > 64 || r.CreatedAt.IsZero() || r.UpdatedAt.Before(r.CreatedAt) || !directorymail.TransferUUID(r.ID) || !directorymail.TransferUUID(r.Actor) || !directorymail.TransferUUID(r.ActorGUID) || !directorymail.TransferUUID(r.TargetOwner) || !directorymail.TransferDigest(r.PortalConfigVersion) || !newUsername.MatchString(r.Account.Username) || !r.Account.Profile.valid() {
		return false
	}
	switch r.Phase {
	case "intent", "prepare-started", "prepared", "create-started", "person-observed", "confirm-started", "account-created", "complete-started", "complete", "unknown":
	default:
		return false
	}
	switch r.Step {
	case "", "prepare", "create", "confirm", "complete":
	default:
		return false
	}
	if r.Proof != nil && (!r.Proof.Valid() || r.Review == nil || !transferProofMatchesReview(*r.Proof, *r.Review)) {
		return false
	}
	switch r.Result {
	case "", "prepared", "created", "creation-observed", "not-confirmed", "conflict":
	default:
		return false
	}
	if r.PersonGUID != "" && !directorymail.TransferUUID(r.PersonGUID) {
		return false
	}
	if r.Preparation != nil && (!r.Preparation.Valid() || r.Preparation.ID != r.ID || r.Preparation.ActorGUID != r.ActorGUID || r.Preparation.ToOwner != r.TargetOwner || r.Preparation.Username != r.Account.Username || r.Preparation.DisplayName != r.Account.Profile.DisplayName || r.Preparation.PortalConfigVersion != r.PortalConfigVersion || !r.Preparation.CreatedAt.Equal(r.CreatedAt)) {
		return false
	}
	if r.Review != nil && (r.Preparation == nil || !r.Review.Valid() || r.Review.Actor != r.Actor || r.Review.ActorGUID != r.ActorGUID || r.Review.Preparation.ID != r.ID || r.Review.Preparation.ToOwner != r.TargetOwner || r.Review.Preparation.ToMailbox != r.Preparation.ToMailbox || r.Review.Preparation.ToCreationOperation != r.Preparation.ToCreationOperation) {
		return false
	}
	return true
}
func transferJournalTransition(a, b transferJournalRecord) bool {
	if !b.valid() {
		return false
	}
	if a.ID == "" {
		return b.Revision == 1 && b.Phase == "intent" && b.Preparation == nil && b.Review == nil && b.Result == "" && b.PersonGUID == ""
	}
	if b.Revision != a.Revision+1 || !b.CreatedAt.Equal(a.CreatedAt) || b.UpdatedAt.Before(a.UpdatedAt) || b.ID != a.ID || b.Actor != a.Actor || b.ActorGUID != a.ActorGUID || b.TargetOwner != a.TargetOwner || b.PortalConfigVersion != a.PortalConfigVersion || b.Account != a.Account {
		return false
	}
	if a.Review != nil && !reflect.DeepEqual(a.Review, b.Review) {
		return false
	}
	if a.Proof != nil && !reflect.DeepEqual(a.Proof, b.Proof) {
		return false
	}
	if a.Preparation != nil {
		if b.Preparation == nil {
			return false
		}
		x, y := *a.Preparation, *b.Preparation
		x.Version, y.Version = 0, 0
		x.Stage, y.Stage = "", ""
		x.ToMailboxVersion, y.ToMailboxVersion = "", ""
		if x != y || b.Preparation.Version < a.Preparation.Version {
			return false
		}
	}
	if a.PersonGUID != "" && b.PersonGUID != a.PersonGUID {
		return false
	}
	switch a.Phase {
	case "intent":
		return b.Phase == "prepare-started" && b.Preparation == nil
	case "prepare-started":
		return b.Phase == "prepared" || b.Phase == "unknown"
	case "prepared":
		return b.Phase == "prepared" || b.Phase == "create-started" && b.Step == "create" && b.Proof != nil || b.Phase == "unknown"
	case "create-started":
		return b.Phase == "person-observed" && b.PersonGUID != "" || b.Phase == "unknown"
	case "person-observed":
		return b.Phase == "confirm-started" && b.Step == "confirm"
	case "confirm-started":
		return b.Phase == "account-created" || b.Phase == "unknown"
	case "account-created":
		return b.Phase == "complete-started" && b.Step == "complete"
	case "complete-started":
		return b.Phase == "complete" || b.Phase == "unknown"
	case "unknown":
		return b.Phase == "unknown" || b.Phase == "prepared" && a.Step == "prepare" && a.Preparation == nil || b.Phase == "person-observed" && a.Step == "create" && b.PersonGUID != "" || b.Phase == "account-created" && a.Step == "confirm" || b.Phase == "complete" && a.Step == "complete" && b.PersonGUID != ""
	}
	return false
}

type transferJournal struct {
	mu              sync.Mutex
	file, directory *os.File
	root, path      string
	records         map[string]transferJournalRecord
	broken          bool
	size            int64
}

func openTransferJournal(root string) (*transferJournal, error) {
	d, created, e := securefs.OpenDirectory(root, "portal transfer directory")
	if e != nil {
		return nil, errTransferJournal
	}
	if securefs.SyncCreatedDirectoryEntries(created) != nil {
		d.Close()
		return nil, errTransferJournal
	}
	path := filepath.Join(root, "operations.jsonl")
	f, newFile, e := securefs.OpenNamedFile(path, "portal transfer journal")
	if e != nil {
		d.Close()
		return nil, errTransferJournal
	}
	j := &transferJournal{file: f, directory: d, root: root, path: path, records: map[string]transferJournalRecord{}}
	locked, e := securefs.TryLock(f)
	if e != nil || !locked {
		j.close()
		return nil, errTransferJournal
	}
	if newFile && (f.Sync() != nil || securefs.SyncParentDirectory(path) != nil) {
		j.close()
		return nil, errTransferJournal
	}
	info, e := f.Stat()
	if e != nil || info.Size() > transferJournalLimit {
		j.close()
		return nil, errTransferJournal
	}
	j.size = info.Size()
	reader := bufio.NewReaderSize(io.LimitReader(f, transferJournalLimit+1), 32769)
	for {
		raw, e := reader.ReadBytes('\n')
		if e == io.EOF && len(raw) == 0 {
			break
		}
		if e != nil || len(raw) > 32768 || len(raw) < 2 || raw[len(raw)-1] != '\n' {
			j.broken = true
			break
		}
		body := raw[:len(raw)-1]
		var r transferJournalRecord
		dec := json.NewDecoder(bytes.NewReader(body))
		dec.DisallowUnknownFields()
		if dec.Decode(&r) != nil {
			j.broken = true
			break
		}
		canonical, _ := json.Marshal(r)
		if !bytes.Equal(body, canonical) || !transferJournalTransition(j.records[r.ID], r) || len(j.records) >= transferJournalOperations && j.records[r.ID].ID == "" {
			j.broken = true
			break
		}
		j.records[r.ID] = r
	}
	return j, nil
}
func (j *transferJournal) close() {
	if j.file != nil {
		j.file.Close()
	}
	if j.directory != nil {
		j.directory.Close()
	}
}
func cloneTransferRecord(r transferJournalRecord) transferJournalRecord {
	if r.Preparation != nil {
		v := *r.Preparation
		r.Preparation = &v
	}
	if r.Review != nil {
		v := *r.Review
		r.Review = &v
	}
	if r.Proof != nil {
		v := *r.Proof
		r.Proof = &v
	}
	return r
}
func (j *transferJournal) read(id string) (transferJournalRecord, error) {
	if j == nil {
		return transferJournalRecord{}, errTransferJournal
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if !j.intact() {
		return transferJournalRecord{}, errTransferJournal
	}
	r, ok := j.records[id]
	if !ok {
		return transferJournalRecord{}, os.ErrNotExist
	}
	return cloneTransferRecord(r), nil
}
func (j *transferJournal) intact() bool {
	if j.broken || securefs.VerifyOpenDirectory(j.directory, j.root, "portal transfer directory") != nil || securefs.VerifyOpenNamedFile(j.file, j.path, "portal transfer journal") != nil {
		j.broken = true
		return false
	}
	i, e := j.file.Stat()
	if e != nil || i.Size() != j.size {
		j.broken = true
		return false
	}
	return true
}

// The expected revision and durable started record elect a single writer. An
// unknown write/fsync disables this journal; it never retries or repairs bytes.
func (j *transferJournal) append(expected uint64, r transferJournalRecord) error {
	if j == nil {
		return errTransferJournal
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if !j.intact() {
		return errTransferJournal
	}
	old := j.records[r.ID]
	if old.Revision != expected || !transferJournalTransition(old, r) || old.ID == "" && len(j.records) >= transferJournalOperations {
		return errTransferJournal
	}
	raw, e := json.Marshal(r)
	if e != nil || len(raw)+1 > 32768 || j.size+int64(len(raw)+1) > transferJournalLimit {
		return errTransferJournal
	}
	raw = append(raw, '\n')
	if securefs.WriteAll(j.file, raw) != nil || j.file.Sync() != nil {
		j.broken = true
		return errTransferJournal
	}
	j.size += int64(len(raw))
	j.records[r.ID] = cloneTransferRecord(r)
	return nil
}
