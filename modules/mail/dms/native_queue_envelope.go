package dms

import (
	"context"
	"path"
	"slices"
	"strconv"
	"strings"
)

// Queue and worker grammar are reviewed against upstream v3.10.13, commit
// fe8011b2225e66ccb8cafe66c686cbf809396b21. Runtime reads its own installed
// version; a different build is never inferred from the Docker image tag.
const nativePostfixGrammarVersion = "3.10.13"

type nativeQueueTools struct{ PostfixVersion, PostcatSHA256, PostqueueSHA256 string }

func nativeQueueToolchain(ctx context.Context) (nativeQueueTools, error) {
	var out nativeQueueTools
	version, err := nativeReadPostfixVersion(ctx)
	out.PostfixVersion = version
	if err != nil || out.PostfixVersion != nativePostfixGrammarVersion {
		return out, ErrNativeAdmission
	}
	out.PostcatSHA256, err = nativeExecutableHash("/usr/sbin/postcat")
	if err != nil {
		return out, err
	}
	out.PostqueueSHA256, err = nativeExecutableHash("/usr/sbin/postqueue")
	if err != nil {
		return out, err
	}
	return out, nil
}

type nativeQueueEnvelope struct {
	SHA256           string
	Records          int64
	RecipientRecords int64
	Pending          []string
}

// -ev follows live pointer records while exposing canceled recipients and both
// envelope segments. The final END marker is mandatory; EOF is not completion.
// SIZE counts all emitted recipient records, including subsequent cancellations
// (cleanup_out_recipient increments, cleanup_del_rcpt changes type only, and
// cleanup_final writes that unchanged count). No queue content is exported.
func nativeCompleteQueueEnvelope(raw []byte, record nativeAdmission, entry nativeQueueEntry) (nativeQueueEnvelope, error) {
	var out nativeQueueEnvelope
	if record.Queue == nil || len(raw) == 0 || len(raw) > 2<<20 || raw[len(raw)-1] != '\n' || strings.ContainsAny(string(raw), "\x00\r") {
		return out, ErrNativeAdmission
	}
	lines := strings.Split(string(raw[:len(raw)-1]), "\n")
	if len(lines) < 5 || len(lines) > 8192 {
		return out, ErrNativeAdmission
	}
	first := lines[0]
	if !strings.HasPrefix(first, "*** ENVELOPE RECORDS ") || !strings.HasSuffix(first, " ***") {
		return out, ErrNativeAdmission
	}
	queuePath := strings.TrimSuffix(strings.TrimPrefix(first, "*** ENVELOPE RECORDS "), " ***")
	parts := strings.Split(queuePath, "/")
	if len(parts) < 2 || len(parts) > 6 || path.Clean(queuePath) != queuePath || parts[0] != entry.QueueName || parts[len(parts)-1] != record.QueueID {
		return out, ErrNativeAdmission
	}
	for _, part := range parts[1 : len(parts)-1] {
		if len(part) != 1 || !strings.ContainsAny(part, "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz") {
			return out, ErrNativeAdmission
		}
	}
	managed := map[string]nativeRecipientPin{}
	fixed := map[string]bool{}
	external := map[string]bool{}
	for _, pin := range record.Recipients {
		if pin.Managed {
			managed[pin.Address] = pin
			fixed[nativeTarget(pin)] = true
		} else {
			external[pin.Address] = true
		}
	}
	stage := 0
	senderSeen, sizeSeen, arrivalSeen := false, false, false
	expectedCount := int64(-1)
	original := ""
	haveOriginal := false
	cancelled := map[string]bool{}
	targets := map[string]bool{}
	pending := map[string]bool{}
	for _, line := range lines[1:] {
		if line == "*** MESSAGE CONTENTS "+queuePath+" ***" {
			if stage != 0 || haveOriginal {
				return out, ErrNativeAdmission
			}
			stage = 1
			continue
		}
		if line == "*** HEADER EXTRACTED "+queuePath+" ***" {
			if stage != 1 {
				return out, ErrNativeAdmission
			}
			stage = 2
			continue
		}
		if line == "*** MESSAGE FILE END "+queuePath+" ***" {
			if stage != 2 || haveOriginal {
				return out, ErrNativeAdmission
			}
			stage = 3
			continue
		}
		if stage == 1 || stage == 3 {
			return out, ErrNativeAdmission
		}
		name, value, ok := strings.Cut(line, ": ")
		if !ok {
			return out, ErrNativeAdmission
		}
		out.Records++
		switch name {
		case "message_size":
			if stage != 0 || sizeSeen {
				return out, ErrNativeAdmission
			}
			sizeSeen = true
			fields := strings.Fields(value)
			if len(fields) != 6 {
				return out, ErrNativeAdmission
			}
			numbers := make([]int64, 6)
			for i, field := range fields {
				n, err := strconv.ParseInt(field, 10, 64)
				if err != nil || n < 0 || n > 128<<20 {
					return out, ErrNativeAdmission
				}
				numbers[i] = n
			}
			if numbers[0] < 1 || numbers[1] < 1 || numbers[2] < 1 || numbers[2] > 300 || numbers[4] < 1 || numbers[4] > proofMessageMax {
				return out, ErrNativeAdmission
			}
			expectedCount = numbers[2]
		case "sender":
			if stage != 0 || senderSeen || value != record.Queue.Input.Sender {
				return out, ErrNativeAdmission
			}
			senderSeen = true
		case "message_arrival_time":
			if stage != 0 || arrivalSeen || value == "" {
				return out, ErrNativeAdmission
			}
			arrivalSeen = true
		case "original_recipient":
			if haveOriginal || len(value) > 320 {
				return out, ErrNativeAdmission
			}
			original, haveOriginal = value, true
		case "recipient", "done_recipient", "canceled_recipient":
			if !haveOriginal || value == "" || len(value) > 320 {
				return out, ErrNativeAdmission
			}
			out.RecipientRecords++
			if name == "canceled_recipient" {
				pin, known := managed[strings.ToLower(original)]
				if !known || value != nativeTarget(pin) {
					return out, ErrNativeAdmission
				}
				cancelled[pin.Address] = true
			} else {
				if targets[value] || !fixed[value] && !external[value] {
					return out, ErrNativeAdmission
				}
				if fixed[value] {
					if original != "" && original != value {
						return out, ErrNativeAdmission
					}
				} else if original != value {
					return out, ErrNativeAdmission
				}
				targets[value] = true
				if name == "recipient" {
					pending[value] = true
				}
			}
			original, haveOriginal = "", false
		case "pointer_record":
			n, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
			if err != nil || n < 0 || n > 128<<20 {
				return out, ErrNativeAdmission
			}
		case "named_attribute":
			key, _, ok := strings.Cut(value, "=")
			if !ok || key == "" || strings.ContainsAny(key, " :\t") {
				return out, ErrNativeAdmission
			}
		case "create_time", "queue_file_create_time", "warning_message_time", "sender_fullname", "dsn_return_flags", "dsn_envelope_id", "dsn_original_recipient", "dsn_notify_flags", "return_receipt", "errors_to", "priority", "verp_delimiters":
			if len(value) > 4096 {
				return out, ErrNativeAdmission
			}
		default:
			// Unknown, killed, filter, redirect, padding, text and unsupported record
			// types cannot silently disappear from a complete envelope claim.
			return out, ErrNativeAdmission
		}
	}
	if stage != 3 || !sizeSeen || !senderSeen || !arrivalSeen || out.RecipientRecords != expectedCount || len(cancelled) != len(managed) || len(targets) != len(nativeQueuedRecipients(record)) {
		return out, ErrNativeAdmission
	}
	for _, target := range nativeQueuedRecipients(record) {
		if !targets[target] {
			return out, ErrNativeAdmission
		}
	}
	out.Pending = make([]string, 0, len(pending))
	for target := range pending {
		out.Pending = append(out.Pending, target)
	}
	slices.Sort(out.Pending)
	listed := make([]string, 0, len(entry.Recipients))
	for _, target := range entry.Recipients {
		listed = append(listed, target.Address)
	}
	slices.Sort(listed)
	if !slices.Equal(listed, out.Pending) {
		return out, ErrNativeAdmission
	}
	out.SHA256 = proofDigest(raw)
	return out, nil
}
