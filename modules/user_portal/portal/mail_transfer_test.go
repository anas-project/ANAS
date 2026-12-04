// TEST_CASES: MAILMOD-T-116
package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/directorymail"
	"github.com/go-ldap/ldap/v3"
)

func portalTransferTestID(t *testing.T) string {
	t.Helper()
	id, e := newTransferUUID()
	if e != nil {
		t.Fatal(e)
	}
	return id
}
func portalTransferRecordFixture(t *testing.T) transferJournalRecord {
	t.Helper()
	now := time.Now().UTC()
	return transferJournalRecord{Schema: transferJournalSchema, ID: portalTransferTestID(t), Revision: 1, CreatedAt: now, UpdatedAt: now, Actor: portalTransferTestID(t), ActorGUID: portalTransferTestID(t), PortalConfigVersion: strings.Repeat("a", 64), Account: NewAccount{Username: "new", Profile: Profile{DisplayName: "New account"}, ForceChange: true}, TargetOwner: portalTransferTestID(t), Phase: "intent"}
}
func portalTransferPreparedFixture(t *testing.T, r transferJournalRecord) transferJournalRecord {
	t.Helper()
	r.Revision = 3
	r.UpdatedAt = r.UpdatedAt.Add(2 * time.Nanosecond)
	r.Phase = "prepared"
	r.Step = "prepare"
	r.Result = "prepared"
	r.Preparation = &directorymail.TransferPreparation{Schema: directorymail.TransferPreparationSchema, ID: r.ID, Version: 3, ActorGUID: r.ActorGUID, Address: "new@example.test", ToOwner: r.TargetOwner, ToMailbox: portalTransferTestID(t), ToCreationOperation: portalTransferTestID(t), ToMailboxVersion: portalTransferTestID(t), PortalConfigVersion: r.PortalConfigVersion, Username: r.Account.Username, DisplayName: r.Account.Profile.DisplayName, Stage: "prepared", CreatedAt: r.CreatedAt}
	r.Review = &directorymail.TransferReview{Schema: directorymail.TransferReviewSchema, OperationID: portalTransferTestID(t), Actor: r.Actor, ActorGUID: r.ActorGUID, FromOwner: portalTransferTestID(t), FromPersonGUID: portalTransferTestID(t), FromMailbox: portalTransferTestID(t), FromKind: "alias", Address: r.Preparation.Address, FromClaimVersion: portalTransferTestID(t), FromMailboxVersion: portalTransferTestID(t), FromManagementVersion: portalTransferTestID(t), RemainingDefault: "old@example.test", ReplacementClaimVersion: portalTransferTestID(t), MailConfigVersion: strings.Repeat("b", 64), Preparation: *r.Preparation}
	return r
}
func TestPortalTransferJournalDurableOnceAndCorruptionRefusal(t *testing.T) {
	for _, mode := range []string{"restart", "unknown-no-replay", "concurrent-start", "truncated", "rewritten-identity"} {
		t.Run(mode, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "private")
			j, e := openTransferJournal(root)
			if e != nil {
				t.Fatal(e)
			}
			r := portalTransferRecordFixture(t)
			if e = j.append(0, r); e != nil {
				t.Fatal(e)
			}
			started := r
			started.Revision++
			started.UpdatedAt = started.UpdatedAt.Add(time.Nanosecond)
			started.Phase = "prepare-started"
			started.Step = "prepare"
			if mode == "concurrent-start" {
				var wg sync.WaitGroup
				out := make(chan error, 8)
				for range 8 {
					wg.Add(1)
					go func() { defer wg.Done(); out <- j.append(1, started) }()
				}
				wg.Wait()
				close(out)
				wins := 0
				for e := range out {
					if e == nil {
						wins++
					}
				}
				if wins != 1 {
					t.Fatal("more than one durable writer")
				}
			} else if e = j.append(1, started); e != nil {
				t.Fatal(e)
			}
			unknown := started
			unknown.Revision++
			unknown.UpdatedAt = unknown.UpdatedAt.Add(time.Nanosecond)
			unknown.Phase = "unknown"
			unknown.Result = "not-confirmed"
			if e = j.append(2, unknown); e != nil {
				t.Fatal(e)
			}
			if mode == "unknown-no-replay" {
				replay := unknown
				replay.Revision++
				replay.UpdatedAt = replay.UpdatedAt.Add(time.Nanosecond)
				replay.Phase = "prepare-started"
				if j.append(3, replay) == nil {
					t.Fatal("unknown preparation elected a second effect")
				}
			}
			path := j.path
			j.close()
			info, e := os.Stat(path)
			if e != nil || info.Mode().Perm() != 0600 {
				t.Fatal("private journal permission")
			}
			if mode == "truncated" {
				f, e := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
				if e != nil {
					t.Fatal(e)
				}
				_, _ = f.WriteString(`{"partial":`)
				_ = f.Close()
			}
			reopened, e := openTransferJournal(root)
			if e != nil {
				t.Fatal(e)
			}
			defer reopened.close()
			if mode == "rewritten-identity" {
				if os.Rename(path, path+".old") != nil || os.WriteFile(path, []byte{}, 0600) != nil {
					t.Fatal("fixture replace")
				}
			}
			actual, e := reopened.read(r.ID)
			if mode == "truncated" || mode == "rewritten-identity" {
				if e == nil {
					t.Fatal("uncertain journal accepted")
				}
				return
			}
			if e != nil || actual.Phase != "unknown" || actual.TargetOwner != r.TargetOwner || actual.Revision != 3 {
				t.Fatal("restart changed one-time intent")
			}
			actual.Account.Username = "changed"
			again, e := reopened.read(r.ID)
			if e != nil || again.Account.Username != "new" {
				t.Fatal("returned record mutated journal")
			}
			data, _ := os.ReadFile(path)
			for _, word := range []string{"password", "cookie", "access_token", "service_token"} {
				if strings.Contains(string(data), word) {
					t.Fatal("private credentials persisted")
				}
			}
		})
	}
}

type transferWriteCounter struct{ adds, modifies, reads int }

func (f *transferWriteCounter) Add(*ldap.AddRequest) error       { f.adds++; return nil }
func (f *transferWriteCounter) Modify(*ldap.ModifyRequest) error { f.modifies++; return nil }
func (f *transferWriteCounter) Search(*ldap.SearchRequest) (*ldap.SearchResult, error) {
	f.reads++
	return &ldap.SearchResult{}, nil
}
func TestPortalTransferEveryLDAPWriteRechecksCurrentAuthority(t *testing.T) {
	for _, mode := range []string{"all-current", "revoked-first", "revoked-after-CAS", "cancelled-after-check", "nil-check"} {
		t.Run(mode, func(t *testing.T) {
			raw := &transferWriteCounter{}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			checks := 0
			check := func() error {
				checks++
				if mode == "cancelled-after-check" {
					cancel()
				}
				if mode == "revoked-first" || mode == "revoked-after-CAS" && checks == 2 {
					return errors.New("permission removed")
				}
				return nil
			}
			if mode == "nil-check" {
				check = nil
			}
			guarded := &transferGuardedLDAP{raw, ctx, check}
			_, _ = guarded.Search(ldap.NewSearchRequest("DC=example", ldap.ScopeBaseObject, ldap.NeverDerefAliases, 1, 10, false, "(objectClass=*)", nil, nil))
			first := guarded.Modify(ldap.NewModifyRequest("CN=prepared,DC=example", nil))
			second := guarded.Add(ldap.NewAddRequest("CN=new,DC=example", nil))
			wantModify, wantAdd := 0, 0
			if mode == "all-current" {
				wantModify, wantAdd = 1, 1
				if first != nil || second != nil {
					t.Fatal("current guard denied")
				}
			}
			if mode == "revoked-after-CAS" {
				wantModify = 1
			}
			if raw.modifies != wantModify || raw.adds != wantAdd || raw.reads != 1 {
				t.Fatal("directory write bypassed immediate authority")
			}
			if mode != "all-current" && second == nil {
				t.Fatal("revoked or cancelled Add allowed")
			}
		})
	}
}
func TestPortalTransferReviewConsentBindsActualStoredTuple(t *testing.T) {
	r := portalTransferPreparedFixture(t, portalTransferRecordFixture(t))
	s := &Server{config: Config{RecentWindow: 5 * time.Minute}, digest: r.PortalConfigVersion, transfers: newPortalTransferCoordinator(nil)}
	v := Session{ID: "private-session", DirectoryGUID: r.ActorGUID, Authentication: Authentication{Subject: r.Actor, AuthTime: time.Now()}, Expires: time.Now().Add(time.Hour)}
	if e := s.bindTransferSession(r, v, false); e != nil {
		t.Fatal(e)
	}
	first := s.transfers.authority[r.ID]
	if s.transferReviewConfirmed(r, first.ID) {
		t.Fatal("prepare replay implicitly confirmed a newly published review")
	}
	if e := s.bindTransferSession(r, v, true); e != nil {
		t.Fatal(e)
	}
	confirmed := s.transfers.authority[r.ID]
	if first.ID == confirmed.ID || !s.transferReviewConfirmed(r, confirmed.ID) || s.transferReviewConfirmed(r, first.ID) {
		t.Fatal("explicit review confirmation did not replace authority")
	}
	changed := cloneTransferRecord(r)
	changed.Review.RemainingDefault = "different@example.test"
	if s.transferReviewConfirmed(changed, confirmed.ID) {
		t.Fatal("different stored tuple reused consent")
	}
	rraw, _ := json.Marshal(transferPublicResult(r))
	for _, private := range []string{v.ID, confirmed.ID, "cookie", "service_token"} {
		if strings.Contains(string(rraw), private) {
			t.Fatal("private authority in public preparation")
		}
	}
	confirmed.Expires = time.Now().Add(-time.Second)
	s.transfers.authority[r.ID] = confirmed
	if s.transferReviewConfirmed(r, confirmed.ID) {
		t.Fatal("expired explicit consent revived")
	}
}

func TestPortalTransferUsernameConflictIsFinalRefusal(t *testing.T) {
	start := portalTransferRecordFixture(t)
	step := func(r transferJournalRecord, phase, result string) transferJournalRecord {
		next := cloneTransferRecord(r)
		next.Revision++
		next.UpdatedAt = next.UpdatedAt.Add(time.Nanosecond)
		next.Phase, next.Step, next.Result = phase, "prepare", result
		if !transferJournalTransition(r, next) {
			t.Fatal("journal refused", r.Phase, "->", phase, result)
		}
		return next
	}
	started := step(start, "prepare-started", "")
	refused := step(started, "unknown", "conflict")
	if !transferPrepareRefused(refused) {
		t.Fatal("username conflict before any write is not final")
	}
	if transferPrepareRefused(step(started, "unknown", "not-confirmed")) || transferPrepareRefused(started) {
		t.Fatal("an unconfirmed preparation was reported as refused")
	}
	prepared := portalTransferPreparedFixture(t, start)
	prepared.Phase, prepared.Result, prepared.Review = "unknown", "conflict", nil
	if transferPrepareRefused(prepared) {
		t.Fatal("a preparation with a reserved target was reported as refused")
	}
}
