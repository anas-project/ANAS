// TEST_CASES: MAILMOD-T-116
package store

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/directorymail"
	"github.com/anas-project/ANAS/modules/mail/identity"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
)

type transferClaimPG struct {
	t      *testing.T
	ctx    context.Context
	s      Store
	a      SetupVerificationAuthority
	policy sourceproof.NativeReceivingPolicy
	config string
	f      directTransferPG43Fixture
	begun  AddressTransferEffect
	view   AddressTransferView
	native *sourceproof.NativeReceivingEvidence
}

func (x *transferClaimPG) removed() identity.MailboxResource {
	r := x.f.projection.Resource
	kept := []identity.AddressResource{}
	for _, a := range r.Addresses {
		if a.Address != x.f.proof.Address {
			kept = append(kept, a)
		}
	}
	r.Addresses = kept
	return r
}
func (x *transferClaimPG) stage(r identity.MailboxResource) Projection {
	x.t.Helper()
	p, err := x.s.MailboxProjection(x.ctx, r.ID)
	if err == nil {
		p, err = x.s.StageMailbox(x.ctx, r, p.Revision)
	}
	if err != nil {
		x.t.Fatal("directory synchronization", err)
	}
	return p
}
func (x *transferClaimPG) apply(p Projection) Projection {
	x.t.Helper()
	p, err := x.s.ConfirmMailbox(x.ctx, p.Mailbox.ID, p.Revision, p.Fingerprint)
	if err != nil {
		x.t.Fatal("projection confirmation", err)
	}
	return p
}
func (x *transferClaimPG) record() {
	x.t.Helper()
	var err error
	if x.view, err = x.s.RecordAddressTransferEffect(x.ctx, x.a, x.begun, nil, &x.f.proof, nil); err != nil || x.view.Phase != "claim-transferred" {
		x.t.Fatal("claim transfer readback", err)
	}
}
func (x *transferClaimPG) bind() {
	x.t.Helper()
	p, err := x.s.MailboxProjection(x.ctx, x.f.proof.FromMailbox)
	if err != nil {
		x.t.Fatal(err)
	}
	x.native = directTransferPG43Native(x.t, p, x.f.request, x.policy, x.native)
	if x.view, err = x.s.BindAddressTransferReceivingCoverage(x.ctx, x.a, x.view.ID, x.view.Version, p, []VerifiedWithdrawalSource{}, x.native); err != nil {
		x.t.Fatal("fresh receiving coverage", err)
	}
}
func (x *transferClaimPG) begin(step string) (AddressTransferEffect, error) {
	return x.s.BeginAddressTransferEffect(x.ctx, x.a, x.view.ID, x.view.Version, step)
}

// A refused step must leave no effect, so it can never become unknown.
func (x *transferClaimPG) refused(want error) {
	x.t.Helper()
	if _, err := x.begin("create"); !errors.Is(err, want) {
		x.t.Fatalf("create admission: got %v, want %v", err, want)
	}
	m, err := x.s.ReadAddressTransfer(x.ctx, x.a, x.view.ID)
	if err != nil || m.View.Version != x.view.Version {
		x.t.Fatal("refused step changed the operation", err)
	}
	for _, e := range m.View.Effects {
		if e.Step == "create" {
			x.t.Fatal("refused step recorded an effect")
		}
	}
}
func (x *transferClaimPG) callback(e AddressTransferEffect) error {
	r := x.f.review
	_, err := x.s.AddressTransferAuthority(x.ctx, directorymail.TransferAuthorityRequest{Schema: "anas.mail-address-transfer-authority-request/v1",
		OperationID: r.OperationID, EffectID: e.ID, Step: e.Step, ActorGUID: r.ActorGUID, PreparationID: r.Preparation.ID,
		PortalAuthorizationID: e.Material.PortalAuthority, ReviewSHA256: e.Material.ReviewSHA, ExpiresAt: e.ExpiresAt})
	return err
}

// Directory, Portal and Native inputs are controlled. PostgreSQL writes, row
// locks, epochs, effects and projections are real.
func TestPostgreSQLAddressTransferClaimRemovalCarriesConsent(t *testing.T) {
	if os.Getenv("MAIL_DIRECT_TRANSFER_TEST") != "1" {
		t.Skip("requires an isolated transfer PostgreSQL contract; not acceptance")
	}
	db, ctx := testDatabase(t)
	s := Store{DB: db}
	if err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	id := func() string { return activationPGID(t) }
	policy := sourceproof.NativeReceivingPolicy{ReceivingMode: "direct", Generation: id(), ConfigurationSHA256: strings.Repeat("a", 64), Domains: []string{"example.test"}, Services: []string{"smtp/inet"}}
	config := strings.Repeat("c", 64)
	s = s.WithNativeReceivingPolicy(&policy).WithAddressTransferConfigVersions(config, strings.Repeat("d", 64))
	actor, group := id(), id()
	_, cookie, err := s.AdmitSession(ctx, VerifiedLogin{OwnerAnchor: actor, Issuer: "https://claim-removal.example.test", SID: "claim-removal", AuthenticatedAt: time.Now().Add(-time.Minute), Expires: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.PinAdmissionGroup(ctx, "administrator", group); err != nil {
		t.Fatal(err)
	}
	a := SetupVerificationAuthority{Session: cookie, Owner: actor, Group: group}
	prepare := func(t *testing.T) *transferClaimPG {
		x := &transferClaimPG{t: t, ctx: ctx, s: s, a: a, policy: policy, config: config, f: directTransferPG43Prepare(t, ctx, s, a, policy, config)}
		m, err := s.ReadAddressTransfer(ctx, a, x.f.review.OperationID)
		if err != nil {
			t.Fatal(err)
		}
		x.view, x.native = m.View, x.f.verified.Native
		x.bind()
		return x
	}
	start := func(t *testing.T) *transferClaimPG {
		x := prepare(t)
		var err error
		if x.begun, err = x.begin("transfer-claim"); err != nil {
			t.Fatal("claim transfer admission", err)
		}
		return x
	}

	for _, order := range []string{"record-then-sync", "sync-then-record", "unknown-then-readback"} {
		t.Run(order, func(t *testing.T) {
			x := start(t)
			var p Projection
			switch order {
			case "record-then-sync":
				x.record()
				x.refused(ErrTransferPending)
				staged := x.stage(x.removed())
				x.refused(ErrTransferPending)
				p = x.apply(staged)
			case "sync-then-record":
				p = x.apply(x.stage(x.removed()))
				x.record()
			case "unknown-then-readback":
				if err := s.UnknownAddressTransferEffect(ctx, x.begun, "not-confirmed"); err != nil {
					t.Fatal(err)
				}
				p = x.apply(x.stage(x.removed()))
				m, err := s.ReadAddressTransfer(ctx, a, x.view.ID)
				if err != nil {
					t.Fatal(err)
				}
				x.view = m.View
				x.refused(ErrTransferChanged)
				x.record()
			}
			var consent int64
			if err := db.QueryRowContext(ctx, `SELECT consent_epoch FROM mail.address_transfer_operation WHERE id=$1`, x.view.ID).Scan(&consent); err != nil || p.Epoch < consent+2 {
				t.Fatal("original consent changed or epoch not advanced twice", consent, p.Epoch, err)
			}
			// Old receiving evidence names the previous projection and is not reused.
			x.refused(ErrTransferReceivingCoverage)
			person := id()
			for _, step := range []struct{ name, phase string }{{"create", "person-observed"}, {"confirm", "account-created"}, {"complete", "complete"}} {
				x.bind()
				e, err := x.begin(step.name)
				if err != nil {
					t.Fatal(step.name, "not admitted after claim removal", err)
				}
				if !e.ExpiresAt.Equal(x.begun.ExpiresAt) || !e.Material.ConsentUntil.Equal(x.begun.Material.ConsentUntil) || e.Material.SessionID != x.begun.Material.SessionID {
					t.Fatal(step.name, "extended or replaced the original consent")
				}
				if err = x.callback(e); err != nil {
					t.Fatal(step.name, "callback denied", err)
				}
				prep := x.f.review.Preparation
				if x.view, err = s.RecordAddressTransferEffect(ctx, a, e, nil, nil, &directorymail.TransferPeerResult{Schema: "anas.mail-address-transfer-result/v1", PreparationID: prep.ID, Phase: step.phase, Preparation: &prep, PersonGUID: person}); err != nil || x.view.Phase != step.phase {
					t.Fatal(step.name, "result not recorded", err)
				}
			}
			if _, err := s.StageMailbox(ctx, x.f.target, ""); err != nil {
				t.Fatal("refreshed proof did not admit its exact target", err)
			}
		})
	}

	for _, drift := range []struct {
		name string
		edit func(*identity.MailboxResource)
	}{
		{"added-alias", func(r *identity.MailboxResource) {
			r.Addresses = append(r.Addresses, identity.AddressResource{Address: "extra-" + r.ID + "@example.test", Kind: "alias", State: "active", Version: id(), OperationID: id(), OperationState: "complete"})
		}},
		{"default-claim", func(r *identity.MailboxResource) { r.Addresses[0].Version = id() }},
		{"mailbox-version", func(r *identity.MailboxResource) { r.Version = id() }},
		{"disabled", func(r *identity.MailboxResource) { r.State = "disabled" }},
	} {
		t.Run("drift-"+drift.name, func(t *testing.T) {
			x := start(t)
			x.record()
			r := x.removed()
			drift.edit(&r)
			x.apply(x.stage(r))
			x.refused(ErrTransferChanged)
		})
	}
	t.Run("another-epoch-with-the-same-resource-admitted", func(t *testing.T) {
		x := start(t)
		x.record()
		x.apply(x.stage(x.removed()))
		if err := s.InvalidateMailboxProjection(ctx, x.f.proof.FromMailbox); err != nil {
			t.Fatal(err)
		}
		x.refused(ErrTransferChanged)
		// Re-confirming the same removed resource advances the epoch again;
		// the exact applied projection, not the epoch count, is the authority.
		x.apply(x.stage(x.removed()))
		x.bind()
		if _, err := x.begin("create"); err != nil {
			t.Fatal("re-confirmed identical projection refused", err)
		}
	})
	t.Run("withheld-mailbox", func(t *testing.T) {
		x := start(t)
		x.record()
		x.apply(x.stage(x.removed()))
		if err := s.WithholdMailbox(ctx, x.f.proof.FromMailbox); err != nil {
			t.Fatal(err)
		}
		x.refused(ErrTransferChanged)
	})
	t.Run("observation-tampered-or-missing", func(t *testing.T) {
		x := start(t)
		x.record()
		x.apply(x.stage(x.removed()))
		var original []byte
		if err := db.QueryRowContext(ctx, `SELECT observation FROM mail.address_transfer_effect WHERE id=$1`, x.begun.ID).Scan(&original); err != nil {
			t.Fatal(err)
		}
		write := func(v any) {
			raw, _ := json.Marshal(v)
			if _, err := db.ExecContext(ctx, `UPDATE mail.address_transfer_effect SET observation=$2 WHERE id=$1`, x.begun.ID, raw); err != nil {
				t.Fatal(err)
			}
		}
		for _, edit := range []func(*transferClaimObservation){
			func(o *transferClaimObservation) { o.Epoch++ }, func(o *transferClaimObservation) { o.Consent++ },
			func(o *transferClaimObservation) { o.Result = nil },
			func(o *transferClaimObservation) { other := *o.Result; other.ProofID = id(); o.Result = &other },
		} {
			var o transferClaimObservation
			if err := json.Unmarshal(original, &o); err != nil {
				t.Fatal(err)
			}
			edit(&o)
			write(o)
			x.refused(ErrTransferChanged)
		}
		// Operations from before this change stored only the proof. They need
		// a fresh dual confirmation, which names the settled projection itself.
		write(x.f.proof)
		x.refused(ErrTransferChanged)
		portal := directorymail.TransferPeerAuthority{ID: id(), ActorGUID: x.f.review.ActorGUID, PreparationID: x.f.review.Preparation.ID, PortalConfigVersion: x.f.review.Preparation.PortalConfigVersion, CheckedAt: time.Now().UTC(), ExpiresAt: time.Now().UTC().Add(time.Minute)}
		var err error
		if x.view, err = s.ConfirmAddressTransfer(ctx, a, x.view.ID, x.view.Version, portal, config); err != nil {
			t.Fatal("fresh dual confirmation", err)
		}
		x.bind()
		if _, err = x.begin("create"); err != nil {
			t.Fatal("fresh confirmation of the settled projection refused", err)
		}
	})
	t.Run("expired-consent", func(t *testing.T) {
		x := start(t)
		x.record()
		x.apply(x.stage(x.removed()))
		x.bind()
		if _, err := db.ExecContext(ctx, `UPDATE mail.address_transfer_operation SET consent_until=clock_timestamp()-interval '1 second' WHERE id=$1`, x.view.ID); err != nil {
			t.Fatal(err)
		}
		x.refused(ErrTransferChanged)
	})
	t.Run("change-during-create-denies-callback", func(t *testing.T) {
		x := start(t)
		x.record()
		x.apply(x.stage(x.removed()))
		x.bind()
		e, err := x.begin("create")
		if err != nil {
			t.Fatal(err)
		}
		if err = x.callback(e); err != nil {
			t.Fatal(err)
		}
		r := x.removed()
		r.Version = id()
		staged := x.stage(r)
		if err = x.callback(e); err == nil {
			t.Fatal("unapplied projection kept callback authority")
		}
		x.apply(staged)
		if err = x.callback(e); err == nil {
			t.Fatal("drifted projection kept callback authority")
		}
	})
	for _, step := range []string{"transfer-claim", "create"} {
		t.Run("concurrent-change-before-"+step, func(t *testing.T) {
			x := prepare(t)
			if step == "create" {
				var err error
				if x.begun, err = x.begin("transfer-claim"); err != nil {
					t.Fatal(err)
				}
				x.record()
				x.apply(x.stage(x.removed()))
				x.bind()
			}
			gate, err := db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer gate.Rollback()
			var pid int
			if err = gate.QueryRowContext(ctx, `SELECT pg_backend_pid()`).Scan(&pid); err != nil {
				t.Fatal(err)
			}
			if _, err = gate.ExecContext(ctx, `UPDATE mail.mailbox SET authorization_epoch=authorization_epoch+1 WHERE id=$1`, x.f.proof.FromMailbox); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { _, e := x.begin(step); done <- e }()
			deadline := time.Now().Add(5 * time.Second)
			for blocked := false; !blocked; {
				if err = db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE $1=ANY(pg_blocking_pids(pid)))`, pid).Scan(&blocked); err != nil || time.Now().After(deadline) {
					t.Fatal("admission did not wait for the concurrent change", err)
				}
				select {
				case e := <-done:
					t.Fatal("admission ignored the concurrent change", e)
				case <-time.After(10 * time.Millisecond):
				}
			}
			if err = gate.Commit(); err != nil {
				t.Fatal(err)
			}
			if err = <-done; !errors.Is(err, ErrTransferChanged) {
				t.Fatal("admission used authority from before the change", err)
			}
		})
	}
	// Keep this last: the session is shared by the cases above.
	t.Run("revoked-session", func(t *testing.T) {
		x := start(t)
		x.record()
		x.apply(x.stage(x.removed()))
		x.bind()
		e, err := x.begin("create")
		if err != nil {
			t.Fatal(err)
		}
		if err = s.RevokeSession(ctx, a.Session); err != nil {
			t.Fatal(err)
		}
		if err = x.callback(e); err == nil {
			t.Fatal("revoked session kept callback authority")
		}
		if _, err = x.begin("confirm"); err == nil {
			t.Fatal("revoked session began another step")
		}
	})
}
