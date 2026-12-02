// TEST_CASES: MAILMOD-T-114
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
)

var deliveryLegacyMigrationChecksums = []string{
	"17e72354a801bd8b1ed0539243ea1a849490703a5e8cfcec1b0cfa54d67f3b2b",
	"10ee5657b1d1f236cd1195913c6988ceb954539436b633c48dd84c03c6f183a2",
	"13bf022c0dcccf7fada4b7f9ea840e3b8a230ce2f74cdcf5ea012594d2be902f",
	"9fb7e09e939bb6914e9d18098f1d6ee789b8e7e49907503aa7ed0e6efad516ab",
	"1d8808be55afbf05b49360ce78d0b483cdf20a9fcb73f8d42d0de921d5365c1a",
	"7681cf86c5a8935eac68b9c3347984cf503ea7d24f23b5837426f8cabff88025",
	"a1846af00f4788fab6525ed6297f30ee923da021e725e20ed95432cb5556c025",
	"f256ad484da21bdc49705f0e0e729f0879130eb0e5d0c5b3813afe0e70c7cf37",
	"8faae7b76bee1e3f19b18c5dcd4acf8ba6d141acd41ac662fb9b4558fbba7e84",
	"9c45a3a727a0b8a9a16849aff19f4f388a2bf802363886f031e3b3ff301ff993",
	"2f3b5b71bb0514eb8c668f4396a79df764d7fa1019869933bdac365c6e237d49",
	"6ce3d83fbb87f18a4964355a9227a0b8ecf7e87969947e292a2fd6c8c95f617a",
	"b089d4e61cfbcc35e4a0b521ea99ac0e4e157c4576eb130e3586e2657bc8c28e",
	"18354ebc0999df97d24b58de32e3b327ed50062a6378bfa80bed1d873a4e9d7a",
	"040a3af7616efd2334ec1987f597b73cb027697dd791df8640e72d7b85e74935",
	"6e68430a29a9b46a663c532644d91d556fe7f85790e933e822d3607f22fbf984",
	"3f408a6d6e88422b68a98adfc56d822961ea6042ead01ffc5ab287ebf865ff37",
	"b69709ca90d3793073af5a60c41a1711e7d0e2191d974de1b626498d6177618a",
	"1edf5353a92c6ef9745d6e4c218c6a0576dc83ca5903bdec0fad000a06eb56be",
	"1caf1bbc4b2deabda0e9b82ea9c74e410a24f16211960daa3a384db6160bb2b9",
	"feb20e9f3c5382e4dcdc3d056cd9debbc12037879e15ad28580533f2e7092edf",
	"831ec8e776ce0a2fa1951c921bfd3a1408aaf41f5562059e2860c201f88d9056",
	"f8a338568176edb6ab153476cd457e45c90db61953f10bd547c035fd98078133",
	"7fc9dd3cd307769fa131788209210944893a4fcbb4dada64af659d85ad461676",
	"8ab7157770cb715e55f35d2c1f6afff7fee7d9b204243986a400230cb22a1601",
	"c0551ed435f7408c8e7643448a674abf8c7e72e1b8240b6793d62ff063461ca6",
	"155ae691a23482120f220ed33184be38ad8d97614eaaff234be111f978b21ebc",
	"803153da2cbf6b425575c80230c29d219556dd1e6fb06d36731f12424c78c366",
	"cbc363aff50814ebcd1d3e729f42870735b73afcc10ffa710f21692fb3849364",
	"ef2c8f335f8222e5d0c56b6f6e99f539705968ef41efcd0c1ee03f535202693b",
	"b48e9cc4d57d21c98992aade286a01f5ed10eb866e6ca08a7a9a8ace9a207c43",
	"6fae9867c261434c33383ee6ed5f738cfc43663c97792c14841657d678d7d301",
	"c4dd458b60601bfc09d0e4d33337f7d89d3e505f643d5caf0184e34ba2417db8",
	"74c48363673f6fee93efd1daeb90c27e307f7b48d8ab9df571febe209d780db9",
}

const deliveryTestSource = "11111111-2222-4333-8444-555555555555"
const deliveryTestOccurrence = "22222222-2222-4333-8444-555555555555"

func deliveryStoreEvent(seq int64, kind string, at time.Time) OutboundDeliveryEvent {
	e := OutboundDeliveryEvent{Sequence: seq, OccurrenceID: deliveryTestOccurrence, NativeAt: at, Kind: kind, Classification: "native-lifecycle"}
	switch kind {
	case "native-born":
		e.Category = "native-birth-observed"
	case "queued":
		e.Category = "native-queue-accepted"
		e.RecipientCount = 1
	case "removed":
		e.Category = "native-queue-removed"
	case "uncertain":
		e.Category = "native-queue-reused"
	default:
		e.Recipient = "one@example.invalid"
		e.Classification = "native-result"
		dsn := "2.0.0"
		code := 250
		e.Category = "upstream-accepted"
		if kind == "temporary-failure" {
			dsn, code, e.Category = "4.7.0", 451, "temporary-rejection"
		}
		if kind == "permanent-failure" {
			dsn, code, e.Category = "5.1.1", 550, "permanent-rejection"
		}
		e.SMTPCode, e.EnhancedStatus = &code, &dsn
	}
	return e
}
func deliveryStoreBatch(c OutboundDeliveryClaim, source string, started time.Time, events []OutboundDeliveryEvent) OutboundDeliveryBatch {
	_, seq, _ := parseDeliveryStoreCursor(c.Cursor)
	coverage, reason := "continuous", ""
	if c.SourceID != source {
		seq, coverage, reason = 0, "gap", "native-source-changed"
	}
	if len(events) > 0 {
		seq = events[len(events)-1].Sequence
	}
	return OutboundDeliveryBatch{Schema: "anas.mail-native-delivery/v1", SourceID: source, SourceStarted: started, CursorBefore: c.Cursor, CursorAfter: "delivery1:" + source + ":" + fmtDeliverySequence(seq), CheckedAt: time.Now().UTC(), Coverage: coverage, Reason: reason, Events: events}
}
func fmtDeliverySequence(v int64) string { return fmt.Sprintf("%d", v) }

func TestOutboundDeliveryReducerRequiresActualAcceptance(t *testing.T) {
	now := time.Now().UTC()
	base := OutboundDeliveryRecipient{Address: "one@example.invalid", State: "unknown", Reason: "native-acceptance-unobserved", Classification: "unknown"}
	for _, name := range []string{"authorization-only", "accepted", "temporary", "permanent", "duplicate", "expanded", "foreign-recipient", "gap", "removed-unknown", "late-retry", "conflict", "duplicate-event", "out-of-order", "forged-header"} {
		t.Run(name, func(t *testing.T) {
			old := base
			event := deliveryStoreEvent(2, "upstream-accepted", now)
			want := "unknown"
			count := 1
			if name != "authorization-only" {
				old = reduceDeliveryRecipient(old, deliveryStoreEvent(1, "queued", now.Add(-time.Second)), 1)
			}
			switch name {
			case "accepted":
				want = "upstream-accepted"
			case "temporary":
				event = deliveryStoreEvent(2, "temporary-failure", now)
				want = "retrying"
			case "permanent":
				event = deliveryStoreEvent(2, "permanent-failure", now)
				want = "permanent-failure"
			case "duplicate":
				count = 2
			case "expanded":
				event.OriginalRecipient = old.Address
				event.Recipient = "expanded@example.invalid"
			case "foreign-recipient":
				event.Recipient = "foreign@example.invalid"
				want = "queued"
			case "gap":
				old = reduceDeliveryRecipient(old, deliveryStoreEvent(2, "uncertain", now), 1)
				event.Sequence = 3
			case "removed-unknown":
				event = deliveryStoreEvent(2, "removed", now)
			case "late-retry":
				old = reduceDeliveryRecipient(old, event, 1)
				event = deliveryStoreEvent(3, "temporary-failure", now.Add(time.Second))
				want = "upstream-accepted"
			case "conflict":
				old = reduceDeliveryRecipient(old, event, 1)
				event = deliveryStoreEvent(3, "permanent-failure", now.Add(time.Second))
			case "duplicate-event":
				event.Sequence = 1
				want = "queued"
			case "out-of-order":
				at := now
				old.NativeAt = &at
				event.NativeAt = now.Add(-time.Second)
				want = "queued"
			case "forged-header":
				event.Kind = "message-id-delivered"
				want = "queued"
			}
			got := reduceDeliveryRecipient(old, event, count)
			if got.State != want {
				t.Fatal("unproven outcome promoted", name, got.State, want)
			}
		})
	}
}

func TestOutboundDeliveryBatchAndMigrationContract(t *testing.T) {
	if len(migrations) < 35 || migrations[34] != outboundDeliverySchema {
		t.Fatal("migration35 not appended")
	}
	for n, want := range deliveryLegacyMigrationChecksums {
		if migrationChecksum(migrations[n]) != want {
			t.Fatal("old SQL changed", n+1)
		}
	}
	now := time.Now().UTC()
	c := OutboundDeliveryClaim{Token: deliveryTestOccurrence, Version: 1, StartedAt: now}
	b := deliveryStoreBatch(c, deliveryTestSource, now.Add(-time.Minute), []OutboundDeliveryEvent{deliveryStoreEvent(1, "native-born", now), deliveryStoreEvent(2, "queued", now), deliveryStoreEvent(3, "upstream-accepted", now)})
	if !validDeliveryBatch(c, b, now) {
		t.Fatal("valid batch rejected")
	}
	for _, name := range []string{"wrong-schema", "cursor-before", "source-change-hidden", "sequence-gap", "duplicate-sequence", "wrong-cursor", "private-category", "bad-code", "bad-dsn", "unknown-class", "future-event", "before-source", "nil-events", "too-many", "missing-source", "native-recipient", "invalid-recipient"} {
		t.Run(name, func(t *testing.T) {
			raw, _ := json.Marshal(b)
			var bad OutboundDeliveryBatch
			_ = json.Unmarshal(raw, &bad)
			switch name {
			case "wrong-schema":
				bad.Schema = "other"
			case "cursor-before":
				bad.CursorBefore = "different"
			case "source-change-hidden":
				bad.Coverage, bad.Reason = "continuous", ""
			case "sequence-gap":
				bad.Events[1].Sequence = 4
			case "duplicate-sequence":
				bad.Events[1].Sequence = 1
			case "wrong-cursor":
				bad.CursorAfter = "delivery1:" + deliveryTestSource + ":4"
			case "private-category":
				bad.Events[2].Category = "raw-secret"
			case "bad-code":
				v := 550
				bad.Events[2].SMTPCode = &v
			case "bad-dsn":
				v := "5.1.1"
				bad.Events[2].EnhancedStatus = &v
			case "unknown-class":
				bad.Events[2].Classification = "raw-reply"
			case "future-event":
				bad.Events[2].NativeAt = now.Add(time.Hour)
			case "before-source":
				bad.Events[0].NativeAt = bad.SourceStarted.Add(-time.Second)
			case "nil-events":
				bad.Events = nil
			case "too-many":
				bad.Events = make([]OutboundDeliveryEvent, 201)
			case "missing-source":
				bad.SourceID = ""
			case "native-recipient":
				bad.Events[1].Recipient = "one@example.invalid"
			case "invalid-recipient":
				bad.Events[2].Recipient = "name <one@example.invalid>"
			}
			if validDeliveryBatch(c, bad, now) {
				t.Fatal("invalid batch accepted", name)
			}
		})
	}
	next := OutboundDeliveryClaim{Token: c.Token, Version: 3, StartedAt: now, Cursor: b.CursorAfter, SourceID: b.SourceID, SourceStartedKey: b.SourceStarted.UTC().Format(time.RFC3339Nano)}
	repeat := deliveryStoreBatch(next, b.SourceID, b.SourceStarted, []OutboundDeliveryEvent{})
	if !validDeliveryBatch(next, repeat, now) {
		t.Fatal("empty exact continuation rejected")
	}
	repeat.SourceStarted = repeat.SourceStarted.Add(time.Nanosecond)
	if validDeliveryBatch(next, repeat, now) {
		t.Fatal("same source changed precise birth")
	}
	page := OutboundDeliveryPage{Schema: "anas.mail-outbound-delivery/v1", Records: []OutboundDeliveryMessage{}, Observation: "unknown"}
	raw, _ := json.Marshal(page)
	for _, key := range []string{"credential_id", "queue_id", "smtp_login", "request_id", "owner_anchor", "session_id", "binding", "occurrence_id"} {
		if strings.Contains(string(raw), key) {
			t.Fatal("private tuple in public projection")
		}
	}
}

func deliveryFreshPostgres(t *testing.T, migrate bool) (Store, context.Context) {
	t.Helper()
	if os.Getenv("MAIL_OUTBOUND_DELIVERY_TEST") != "1" {
		t.Skip("requires explicit isolated delivery PostgreSQL; not an actual pass")
	}
	db, ctx := testDatabase(t)
	var name string
	var exists bool
	if err := db.QueryRowContext(ctx, `SELECT current_database(),EXISTS(SELECT 1 FROM pg_namespace WHERE nspname='mail')`).Scan(&name, &exists); err != nil || name != "anas_mail_model_1025" || exists {
		t.Fatal("fresh dedicated model database required")
	}
	s := Store{DB: db}
	if migrate {
		if err := s.Migrate(ctx); err != nil {
			t.Fatal(err)
		}
	}
	return s, ctx
}
func deliveryPGIdentity(t *testing.T, s Store, ctx context.Context) (ProtocolIdentity, string) {
	t.Helper()
	r := projectionResource(t, "primary")
	cleanupProjectionOwner(t, s.DB, r.OwnerAnchor)
	p, e := s.StageMailbox(ctx, r, "")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.ConfirmMailbox(ctx, r.ID, p.Revision, p.Fingerprint); e != nil {
		t.Fatal(e)
	}
	_, cookie, e := s.AdmitSession(ctx, VerifiedLogin{OwnerAnchor: r.OwnerAnchor, Issuer: "https://delivery.example.test", SID: r.ID, AuthenticatedAt: time.Now().Add(-time.Minute), Expires: time.Now().Add(time.Hour)})
	if e != nil {
		t.Fatal(e)
	}
	g, e := s.MailboxForSession(ctx, cookie, r.ID)
	if e != nil {
		t.Fatal(e)
	}
	credentials, e := s.IssueCredentials(ctx, g)
	if e != nil {
		t.Fatal(e)
	}
	i, e := s.SenderGrant(ctx, credentials.SMTPUsername, g.DefaultAddress, g.DefaultAddress)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		if _, e := s.DB.Exec(`DELETE FROM mail.outbound_delivery_message WHERE owner_anchor=$1`, g.OwnerAnchor); e != nil {
			t.Error("delivery fixture cleanup failed")
		}
	})
	return i, cookie
}
func deliveryPGBinding(i ProtocolIdentity, request, source, occurrence string) OutboundDeliveryBinding {
	at := time.Now().UTC()
	return OutboundDeliveryBinding{Schema: "anas.mail-native-delivery-binding/v1", SourceID: source, OccurrenceID: occurrence, RequestID: request, QueueID: "SAMEQUEUE123", SMTPLogin: i.SMTPLogin, Envelope: i.Grant.DefaultAddress, Recipients: []string{"one@example.invalid"}, NativeBornAt: &at, CheckedAt: at, State: "bound", Reason: "native-birth-bound"}
}
func deliveryAuthorize(t *testing.T, s Store, ctx context.Context, i ProtocolIdentity, b OutboundDeliveryBinding) {
	t.Helper()
	if e := s.AuthorizeSubmission(ctx, i, b.RequestID, b.QueueID, b.Envelope, b.Envelope, 100); e != nil {
		t.Fatal(e)
	}
	if e := s.RecordOutboundAuthorization(ctx, i, b.Envelope, b); e != nil {
		t.Fatal(e)
	}
}

func TestPostgreSQLOutboundDeliveryOwnershipReplayAndRestart(t *testing.T) {
	s, ctx := deliveryFreshPostgres(t, true)
	i, cookie := deliveryPGIdentity(t, s, ctx)
	b := deliveryPGBinding(i, strings.Repeat("a", 32), deliveryTestSource, deliveryTestOccurrence)
	started := b.CheckedAt.Add(-time.Second)
	deliveryAuthorize(t, s, ctx, i, b)
	deliveryAuthorize(t, s, ctx, i, b)
	page, e := s.OutboundDeliveryForMailbox(ctx, i.Grant, "")
	if e != nil || len(page.Records) != 1 || page.Records[0].NativeAcceptedAt != nil || page.Records[0].Recipients[0].State != "unknown" {
		t.Fatal("authorization invented queue acceptance", e)
	}
	c, e := s.ClaimOutboundDelivery(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.ClaimOutboundDelivery(ctx); !errors.Is(e, ErrOutboundDeliveryBusy) {
		t.Fatal("lease not exclusive")
	}
	batch := deliveryStoreBatch(c, b.SourceID, started, []OutboundDeliveryEvent{deliveryStoreEvent(1, "native-born", b.CheckedAt), deliveryStoreEvent(2, "queued", b.CheckedAt)})
	if e = s.CommitOutboundDelivery(ctx, c, batch); e != nil {
		t.Fatal(e)
	}
	if e = s.CommitOutboundDelivery(ctx, c, batch); !errors.Is(e, ErrOutboundDeliveryChanged) {
		t.Fatal("old claim reused")
	}
	if _, e = s.DB.ExecContext(ctx, `UPDATE mail.protocol_credential SET revoked_at=clock_timestamp() WHERE id=$1`, i.CredentialID); e != nil {
		t.Fatal(e)
	}
	c, e = s.ClaimOutboundDelivery(ctx)
	if e != nil {
		t.Fatal(e)
	}
	batch = deliveryStoreBatch(c, b.SourceID, started, []OutboundDeliveryEvent{deliveryStoreEvent(3, "upstream-accepted", time.Now().UTC()), deliveryStoreEvent(4, "removed", time.Now().UTC())})
	if e = s.CommitOutboundDelivery(ctx, c, batch); e != nil {
		t.Fatal("revoked sender erased native fact", e)
	}
	page, e = s.OutboundDeliveryForMailbox(ctx, i.Grant, "")
	if e != nil || page.Records[0].Recipients[0].State != "upstream-accepted" || page.Records[0].NativeAcceptedAt == nil {
		t.Fatal("actual result unavailable", e)
	}
	bad := i.Grant
	bad.OwnerAnchor = deliveryTestOccurrence
	if _, e = s.OutboundDeliveryForMailbox(ctx, bad, ""); !errors.Is(e, ErrCredentialDenied) {
		t.Fatal("foreign owner read mailbox")
	}
	// A restarted native observer cannot resume the old queue identity, while
	// already committed terminal facts retain their historical meaning.
	c, e = s.ClaimOutboundDelivery(ctx)
	if e != nil {
		t.Fatal(e)
	}
	nextSource, _ := mailboxID()
	batch = deliveryStoreBatch(c, nextSource, time.Now().UTC(), []OutboundDeliveryEvent{})
	if e = s.CommitOutboundDelivery(ctx, c, batch); e != nil {
		t.Fatal(e)
	}
	page, e = s.OutboundDeliveryForMailbox(ctx, i.Grant, "")
	if e != nil || page.Records[0].Coverage != "gap" || page.Records[0].Recipients[0].State != "upstream-accepted" {
		t.Fatal("restart rewrote proven result")
	}
	proof, e := s.OutboundDeliveryProofForSubmission(ctx, OutboundDeliveryProofLookup{CredentialID: i.CredentialID, RequestID: b.RequestID, OwnerAnchor: i.Grant.OwnerAnchor, MailboxID: i.Grant.MailboxID, SessionID: i.Grant.SessionID, AuthorizationEpoch: i.Grant.AuthorizationEpoch, Envelope: b.Envelope, VisibleFrom: b.Envelope, Recipient: b.Recipients[0]})
	if e != nil || !proof.Found || proof.Recipient.State != "upstream-accepted" {
		t.Fatal("private exact-credential evidence lost after revocation", e)
	}
	privateJSON, _ := json.Marshal(proof)
	if string(privateJSON) != "{}" {
		t.Fatal("private proof serialized publicly")
	}
	if e = s.RevokeSession(ctx, cookie); e != nil {
		t.Fatal(e)
	}
	if _, e = s.OutboundDeliveryForMailbox(ctx, i.Grant, ""); !errors.Is(e, ErrCredentialDenied) {
		t.Fatal("revoked session retained read")
	}
}

func TestPostgreSQLOutboundDeliveryConcurrentRegistrationAndFacts(t *testing.T) {
	s, ctx := deliveryFreshPostgres(t, true)
	i, _ := deliveryPGIdentity(t, s, ctx)
	started := time.Now().UTC().Add(-time.Second)
	for n := 0; n < 8; n++ {
		occurrence, _ := mailboxID()
		request := fmt.Sprintf("%032x", n+1)
		b := deliveryPGBinding(i, request, deliveryTestSource, occurrence)
		if e := s.AuthorizeSubmission(ctx, i, request, b.QueueID, b.Envelope, b.Envelope, 100); e != nil {
			t.Fatal(e)
		}
		c, e := s.ClaimOutboundDelivery(ctx)
		if e != nil {
			t.Fatal(e)
		}
		events := []OutboundDeliveryEvent{deliveryStoreEvent(int64(n*3+1), "native-born", b.CheckedAt), deliveryStoreEvent(int64(n*3+2), "queued", b.CheckedAt), deliveryStoreEvent(int64(n*3+3), "upstream-accepted", b.CheckedAt)}
		for k := range events {
			events[k].OccurrenceID = occurrence
		}
		batch := deliveryStoreBatch(c, b.SourceID, started, events)
		gate := make(chan struct{})
		results := make(chan error, 2)
		go func() { <-gate; results <- s.RecordOutboundAuthorization(ctx, i, b.Envelope, b) }()
		go func() { <-gate; results <- s.CommitOutboundDelivery(ctx, c, batch) }()
		close(gate)
		for range 2 {
			if e = <-results; e != nil {
				t.Fatal("concurrent registration/collection", e)
			}
		}
	}
	page, e := s.OutboundDeliveryForMailbox(ctx, i.Grant, "")
	if e != nil || len(page.Records) != 8 {
		t.Fatal("lost registered message", e)
	}
	for _, record := range page.Records {
		if record.Recipients[0].State != "upstream-accepted" {
			t.Fatal("committed fact lost across race")
		}
	}
	// A duplicated envelope may yield one native queue recipient, but neither
	// original ordinal is promoted to a unique per-recipient success.
	occurrence, _ := mailboxID()
	dup := deliveryPGBinding(i, strings.Repeat("d", 32), deliveryTestSource, occurrence)
	dup.Recipients = []string{"one@example.invalid", "one@example.invalid"}
	deliveryAuthorize(t, s, ctx, i, dup)
	claim, e := s.ClaimOutboundDelivery(ctx)
	if e != nil {
		t.Fatal(e)
	}
	events := []OutboundDeliveryEvent{deliveryStoreEvent(25, "native-born", dup.CheckedAt), deliveryStoreEvent(26, "queued", dup.CheckedAt), deliveryStoreEvent(27, "upstream-accepted", dup.CheckedAt)}
	for n := range events {
		events[n].OccurrenceID = occurrence
	}
	if e = s.CommitOutboundDelivery(ctx, claim, deliveryStoreBatch(claim, deliveryTestSource, started, events)); e != nil {
		t.Fatal(e)
	}
	page, e = s.OutboundDeliveryForMailbox(ctx, i.Grant, "")
	if e != nil || len(page.Records) != 9 {
		t.Fatal("duplicate record missing")
	}
	if page.Records[0].NativeAcceptedAt == nil || len(page.Records[0].Recipients) != 2 {
		t.Fatal("message-level acceptance lost")
	}
	for _, r := range page.Records[0].Recipients {
		if r.State != "unknown" || r.Reason != "duplicate-envelope-recipient" {
			t.Fatal("deduplicated native outcome counted twice")
		}
	}
	var count int
	if e = s.DB.QueryRowContext(ctx, `SELECT count(*) FROM mail.smtp_submission WHERE mailbox_id=$1`, i.Grant.MailboxID).Scan(&count); e != nil || count != 9 {
		t.Fatal("observation resubmitted message")
	}
	// Keep the eight real races above, and force both serial orderings as well.
	// A start barrier alone cannot prove that the collector won any race.
	for n, registerFirst := range []bool{true, false} {
		occurrence, err := mailboxID()
		if err != nil {
			t.Fatal(err)
		}
		request := fmt.Sprintf("%032x", n+100)
		binding := deliveryPGBinding(i, request, deliveryTestSource, occurrence)
		if err = s.AuthorizeSubmission(ctx, i, request, binding.QueueID, binding.Envelope, binding.Envelope, 100); err != nil {
			t.Fatal("ordered initial authorization", err)
		}
		if registerFirst {
			if err = s.RecordOutboundAuthorization(ctx, i, binding.Envelope, binding); err != nil {
				t.Fatal("ordered registration first", err)
			}
		}
		orderedClaim, err := s.ClaimOutboundDelivery(ctx)
		if err != nil {
			t.Fatal(err)
		}
		firstSequence := int64(28 + n*3)
		orderedEvents := []OutboundDeliveryEvent{deliveryStoreEvent(firstSequence, "native-born", binding.CheckedAt), deliveryStoreEvent(firstSequence+1, "queued", binding.CheckedAt), deliveryStoreEvent(firstSequence+2, "upstream-accepted", binding.CheckedAt)}
		for k := range orderedEvents {
			orderedEvents[k].OccurrenceID = occurrence
		}
		if err = s.CommitOutboundDelivery(ctx, orderedClaim, deliveryStoreBatch(orderedClaim, deliveryTestSource, started, orderedEvents)); err != nil {
			t.Fatal("ordered native facts", err)
		}
		if !registerFirst {
			var messages, facts int
			if err = s.DB.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM mail.outbound_delivery_message WHERE request_id=$1),(SELECT count(*) FROM mail.outbound_delivery_event WHERE source_id=$2 AND occurrence_id=$3)`, request, deliveryTestSource, occurrence).Scan(&messages, &facts); err != nil || messages != 0 || facts != 3 {
				t.Fatal("collector-first boundary was not actually reached", err)
			}
			if err = s.RecordOutboundAuthorization(ctx, i, binding.Envelope, binding); err != nil {
				t.Fatal("ordered registration after committed facts", err)
			}
		}
		proof, err := s.OutboundDeliveryProofForSubmission(ctx, OutboundDeliveryProofLookup{CredentialID: i.CredentialID, RequestID: request, OwnerAnchor: i.Grant.OwnerAnchor, MailboxID: i.Grant.MailboxID, SessionID: i.Grant.SessionID, AuthorizationEpoch: i.Grant.AuthorizationEpoch, Envelope: binding.Envelope, VisibleFrom: binding.Envelope, Recipient: binding.Recipients[0]})
		if err != nil || !proof.Found || proof.NativeAcceptedAt == nil || proof.Recipient.State != "upstream-accepted" || proof.Recipient.Address != binding.Recipients[0] || proof.OccurrenceID != occurrence {
			t.Fatal("ordered exact-occurrence facts lost", err)
		}
	}
	if e = s.DB.QueryRowContext(ctx, `SELECT count(*) FROM mail.smtp_submission WHERE mailbox_id=$1`, i.Grant.MailboxID).Scan(&count); e != nil || count != 11 {
		t.Fatal("ordered observation changed initial authorization count", e)
	}
}

func deliveryUpgradeSnapshot(t *testing.T, db *sql.DB, ctx context.Context) map[string][]string {
	t.Helper()
	rows, e := db.QueryContext(ctx, `SELECT tablename FROM pg_tables WHERE schemaname='mail' ORDER BY tablename`)
	if e != nil {
		t.Fatal(e)
	}
	names := []string{}
	for rows.Next() {
		var n string
		if e = rows.Scan(&n); e != nil || !regexp.MustCompile(`^[a-z_]+$`).MatchString(n) {
			t.Fatal("unsafe table")
		}
		names = append(names, n)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		t.Fatal(e)
	}
	out := map[string][]string{}
	for _, name := range names {
		where := ""
		if name == "schema_migration" {
			where = " WHERE version<=34"
		}
		rs, e := db.QueryContext(ctx, `SELECT to_jsonb(t)::text FROM mail."`+name+`" t`+where+` ORDER BY to_jsonb(t)::text`)
		if e != nil {
			t.Fatal(e)
		}
		out[name] = []string{}
		for rs.Next() {
			var v string
			if e = rs.Scan(&v); e != nil {
				t.Fatal(e)
			}
			out[name] = append(out[name], v)
		}
		e = rs.Err()
		rs.Close()
		if e != nil {
			t.Fatal(e)
		}
	}
	return out
}
func TestPostgreSQLOutboundDeliveryUpgradeFromV34(t *testing.T) {
	if os.Getenv("MAIL_OUTBOUND_DELIVERY_UPGRADE") != "1" {
		t.Skip("requires explicit fresh v34 upgrade fixture")
	}
	s, ctx := deliveryFreshPostgres(t, false)
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, `CREATE SCHEMA mail;CREATE TABLE mail.schema_migration(version integer PRIMARY KEY,checksum text NOT NULL)`); e != nil {
		t.Fatal(e)
	}
	for n, m := range migrations[:34] {
		if migrationChecksum(m) != deliveryLegacyMigrationChecksums[n] {
			t.Fatal("old SQL changed")
		}
		if _, e = tx.ExecContext(ctx, m); e != nil {
			t.Fatal(e)
		}
		if _, e = tx.ExecContext(ctx, `INSERT INTO mail.schema_migration(version,checksum) VALUES($1,$2)`, n+1, migrationChecksum(m)); e != nil {
			t.Fatal(e)
		}
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO mail.runtime_start(singleton,postgres_started_at) VALUES(true,pg_postmaster_start_time())`); e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(); e != nil {
		t.Fatal(e)
	}
	// Seed a genuine v34 authorization through the normal credential path.
	// The new delivery tables do not exist, and no native binding is invented.
	legacyIdentity, _ := deliveryPGIdentity(t, s, ctx)
	legacyRequest := strings.Repeat("e", 32)
	if e = s.AuthorizeSubmission(ctx, legacyIdentity, legacyRequest, "LEGACYQUEUE123", legacyIdentity.Grant.DefaultAddress, legacyIdentity.Grant.DefaultAddress, 100); e != nil {
		t.Fatal("legacy authorization fixture", e)
	}
	var legacyCount int
	if e = s.DB.QueryRowContext(ctx, `SELECT count(*) FROM mail.smtp_submission WHERE request_id=$1`, legacyRequest).Scan(&legacyCount); e != nil || legacyCount != 1 {
		t.Fatal("old authorization was not actually seeded", e)
	}
	source, _ := mailboxID()
	generation, _ := mailboxID()
	lease, _ := mailboxID()
	if _, e = s.DB.ExecContext(ctx, `INSERT INTO mail.ingress_poll(source_id,generation,cursor,route_revision,lease_token,lease_until,last_error,failure_count,next_poll) VALUES($1,$2,'preserved-v34',7,$3,clock_timestamp()+interval '1 minute','source-authentication',2,clock_timestamp()+interval '10 minutes')`, source, generation, lease); e != nil {
		t.Fatal(e)
	}
	if e = s.RecordIngressStatus(ctx, source, generation, time.Now(), "source-authentication", IngressFailureDetails{}); e != nil {
		t.Fatal(e)
	}
	before := deliveryUpgradeSnapshot(t, s.DB, ctx)
	if len(before["smtp_submission"]) != 1 {
		t.Fatal("old authorization snapshot is empty or ambiguous")
	}
	saveHistoryUpgradeSnapshot(t, "delivery-v34-before", before)
	var oldSequence int64
	if e = s.DB.QueryRowContext(ctx, `SELECT last_value FROM mail.ingress_observation_id_seq`).Scan(&oldSequence); e != nil {
		t.Fatal(e)
	}
	if e = s.Migrate(ctx); e != nil {
		t.Fatal("v34 to v35", e)
	}
	after := deliveryUpgradeSnapshot(t, s.DB, ctx)
	saveHistoryUpgradeSnapshot(t, "delivery-v35-after", after)
	if !upgradeSnapshotsPreserveExistingRows(before, after, migrations[34:]) {
		t.Fatal("old rows/checksums/leases/history changed")
	}
	var sequence int64
	if e = s.DB.QueryRowContext(ctx, `SELECT last_value FROM mail.ingress_observation_id_seq`).Scan(&sequence); e != nil || sequence != oldSequence {
		t.Fatal("history sequence changed")
	}
	var messages, events int
	if e = s.DB.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM mail.outbound_delivery_message),(SELECT count(*) FROM mail.outbound_delivery_event)`).Scan(&messages, &events); e != nil || messages != 0 || events != 0 {
		t.Fatal("old authorization backfilled as delivery")
	}
	if e = s.Migrate(ctx); e != nil {
		t.Fatal(e)
	}
	again := deliveryUpgradeSnapshot(t, s.DB, ctx)
	if !reflect.DeepEqual(after, again) {
		t.Fatal("repeat migration changed facts")
	}
}
