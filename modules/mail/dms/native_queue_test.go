// TEST_CASES: MAILMOD-T-015
package dms

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// Controlled postcat/postqueue bytes exercise the production parser only.
// They are not actual queue evidence or native/public acceptance.
func nativeQueueParserFixture(t *testing.T) (nativeAdmission, nativeQueueTools, []byte, []byte, []byte) {
	t.Helper()
	_, record, tools, inventory, envelope, message := nativeQueueAdapterFixture(t)
	return record, tools, inventory, envelope, message
}
func nativeQueueAdapterFixture(t *testing.T) (*Adapter, nativeAdmission, nativeQueueTools, []byte, []byte, []byte) {
	t.Helper()
	a, in := nativeFixture(t)
	if _, err := a.Apply(t.Context(), in); err != nil {
		t.Fatal(err)
	}
	managed, err := a.nativeRecipient("alice@example.test")
	if err != nil {
		t.Fatal(err)
	}
	external, err := a.nativeRecipient("outside@example.org")
	if err != nil {
		t.Fatal(err)
	}
	peer := nativeQueuePeer{Process: nativeProcessIdentity{PID: 32, Birth: "300", Executable: "/usr/lib/postfix/sbin/smtpd", SHA256: strings.Repeat("a", 64)}, Master: nativeProcessIdentity{PID: 20, Birth: "200", Executable: "/usr/lib/postfix/sbin/master", SHA256: strings.Repeat("b", 64)}, Instance: "pid:[123]:100", Service: "smtp/inet", RuntimeSHA256: strings.Repeat("c", 64)}
	input := nativeQueueInput{Peer: peer, Sender: "sender@example.org", FilteredBodySHA256: proofDigest([]byte("filtered body\r\n"))}
	record, err := a.reserveNative("QUEUENATIVE1", strings.Repeat("d", 64), []nativeRecipientPin{managed, external}, input)
	if err != nil {
		t.Fatal(err)
	}
	tools := nativeQueueTools{PostfixVersion: nativePostfixGrammarVersion, PostcatSHA256: strings.Repeat("e", 64), PostqueueSHA256: strings.Repeat("f", 64)}
	message := []byte("Received: from original SMTP peer\nSubject: rewritten by Rspamd\n" + nativeAdmissionHeader + ": " + record.Queue.Nonce + "\n\nfiltered body\n")
	targets := nativeQueuedRecipients(record)
	recipients := []map[string]string{}
	for _, target := range targets {
		recipients = append(recipients, map[string]string{"address": target})
	}
	entry, _ := json.Marshal(map[string]any{"queue_name": "deferred", "queue_id": record.QueueID, "arrival_time": int64(1), "message_size": int64(len(message)), "sender": input.Sender, "recipients": recipients})
	inventory := append(entry, '\n')
	qpath := "deferred/Q/" + record.QueueID
	fixed := nativeTarget(managed)
	envelope := []byte(fmt.Sprintf("*** ENVELOPE RECORDS %s ***\nmessage_size: 200 100 3 0 180 0\nmessage_arrival_time: Tue Jan  2 00:00:00 2024\nsender: sender@example.org\nnamed_attribute: rewrite_context=remote\noriginal_recipient: alice@example.test\ncanceled_recipient: %s\noriginal_recipient: outside@example.org\nrecipient: outside@example.org\npointer_record: 600\noriginal_recipient: %s\nrecipient: %s\npointer_record: 200\n*** MESSAGE CONTENTS %s ***\n*** HEADER EXTRACTED %s ***\n*** MESSAGE FILE END %s ***\n", qpath, fixed, fixed, fixed, qpath, qpath, qpath))
	return a, record, tools, inventory, envelope, message
}
func TestNativeQueueCompleteEnvelopeAndFilteredBody(t *testing.T) {
	for _, mode := range []string{"complete", "hidden-completed-extra", "missing-cancel", "wrong-original", "truncated", "count-mismatch", "body-mismatch", "missing-queue", "unreviewed-version"} {
		t.Run(mode, func(t *testing.T) {
			record, tools, inventory, envelope, message := nativeQueueParserFixture(t)
			switch mode {
			case "hidden-completed-extra":
				envelope = []byte(strings.Replace(string(envelope), "message_size: 200 100 3 0 180 0", "message_size: 200 100 4 0 180 0", 1))
				envelope = []byte(strings.Replace(string(envelope), "*** MESSAGE CONTENTS", "original_recipient: previous-extra@example.org\ndone_recipient: previous-extra@example.org\n*** MESSAGE CONTENTS", 1))
			case "missing-cancel":
				lines := strings.Split(string(envelope), "\n")
				kept := []string{}
				for _, line := range lines {
					if line == "original_recipient: alice@example.test" || strings.HasPrefix(line, "canceled_recipient:") {
						continue
					}
					kept = append(kept, line)
				}
				envelope = []byte(strings.Replace(strings.Join(kept, "\n"), "message_size: 200 100 3 ", "message_size: 200 100 2 ", 1))
			case "wrong-original":
				envelope = []byte(strings.Replace(string(envelope), "original_recipient: alice@example.test", "original_recipient: other@example.test", 1))
			case "truncated":
				envelope = envelope[:strings.Index(string(envelope), "*** MESSAGE FILE END")]
			case "count-mismatch":
				envelope = []byte(strings.Replace(string(envelope), "message_size: 200 100 3 ", "message_size: 200 100 4 ", 1))
			case "body-mismatch":
				message = []byte(strings.Replace(string(message), "filtered body", "unrecorded body rewrite", 1))
			case "unreviewed-version":
				tools.PostfixVersion = "3.10.1"
			}
			reads := 0
			read := func(_ context.Context, name string, args ...string) ([]byte, error) {
				reads++
				if name == "/usr/sbin/postqueue" && slices.Equal(args, []string{"-j"}) {
					if mode == "missing-queue" {
						return nil, errors.New("original queue unavailable")
					}
					return slices.Clone(inventory), nil
				}
				if name == "/usr/sbin/postcat" && slices.Equal(args, []string{"-ev", "-q", record.QueueID}) {
					return slices.Clone(envelope), nil
				}
				if name == "/usr/sbin/postcat" && slices.Equal(args, []string{"-bh", "-q", record.QueueID}) {
					return slices.Clone(message), nil
				}
				t.Fatal("unexpected queue operation", name, args)
				return nil, ErrNativeAdmission
			}
			witness, err := observeNativeQueue(t.Context(), record, tools, read)
			if mode == "complete" {
				if err != nil || reads != 4 || witness.EnvelopeRecords < 1 || witness.RecipientRecords != 3 || !slices.Equal(witness.Recipients, nativeQueuedRecipients(record)) {
					t.Fatal("complete original queue parser", err)
				}
				record.Queue.Witness = &witness
				if !nativeQueueWitnessValid(record, nativeTestConfig()) {
					t.Fatal("positive witness does not satisfy producer contract")
				}
			} else if err == nil {
				t.Fatal("incomplete queue was promoted", mode)
			}
			if record.Outcome != "reserved-native-outcome-unknown" {
				t.Fatal("queue observation relabeled unknown as delivery")
			}
			if mode == "unreviewed-version" && reads != 0 {
				t.Fatal("unsupported grammar read queue")
			}
		})
	}
}
