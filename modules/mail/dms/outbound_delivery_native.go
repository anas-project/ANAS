package dms

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"os"
	"reflect"
	"strconv"
	"strings"
	"time"

	googleuuid "github.com/google/uuid"
)

const deliveryJournalLimit = 4096
const deliveryQueueLimit = 65536

type deliveryNativeQueue struct {
	id, login, request, envelope string
	born                         time.Time
	recipients                   []string
	queued, removed, ambiguous   bool
}

// This journal belongs to one live observer process. It is intentionally not
// restored from a checkpoint. A new process/gap gets a new source ID and cannot
// revive an old queue association. PostgreSQL retains already committed facts.
// No operation in this type sends mail or changes the native queue/log.
type OutboundDeliveryObserver struct {
	gate            chan struct{}
	logPath         string
	source          string
	started         time.Time
	initialized     bool
	fileID, prefix  string
	offset          int64
	skipFragment    bool
	backlog         bool
	trackingLimited bool
	sequence        int64
	journal         []OutboundDeliveryEvent
	queues          map[string]*deliveryNativeQueue
	seen            map[string]bool
	requests        map[string]OutboundDeliveryBinding
}

func NewOutboundDeliveryObserver() (*OutboundDeliveryObserver, error) {
	return newOutboundDeliveryObserver("/var/log/mail/mail.log")
}

func newOutboundDeliveryObserver(path string) (*OutboundDeliveryObserver, error) {
	o := &OutboundDeliveryObserver{logPath: path, gate: make(chan struct{}, 1)}
	o.gate <- struct{}{}
	if err := o.newEpoch(); err != nil {
		return nil, err
	}
	return o, nil
}

func (o *OutboundDeliveryObserver) newEpoch() error {
	id, err := googleuuid.NewRandom()
	if err != nil {
		return ErrUnavailable
	}
	o.source, o.started = id.String(), time.Now().UTC()
	o.initialized, o.backlog, o.skipFragment, o.trackingLimited = false, false, false, false
	o.fileID, o.prefix, o.offset, o.sequence = "", "", 0, 0
	o.journal = []OutboundDeliveryEvent{}
	o.queues, o.seen, o.requests = map[string]*deliveryNativeQueue{}, map[string]bool{}, map[string]OutboundDeliveryBinding{}
	return nil
}

func (o *OutboundDeliveryObserver) acquire(ctx context.Context) bool {
	if o == nil {
		return false
	}
	select {
	case <-ctx.Done():
		return false
	case <-o.gate:
		return true
	}
}

func (o *OutboundDeliveryObserver) Initialize(ctx context.Context) error {
	work, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if !o.acquire(work) {
		return ErrUnavailable
	}
	defer func() { o.gate <- struct{}{} }()
	return o.sync(work)
}

func (o *OutboundDeliveryObserver) remember(queue string) {
	if queue == "" || queue == "NOQUEUE" {
		return
	}
	if len(o.seen) >= deliveryQueueLimit && !o.seen[queue] {
		o.trackingLimited = true
		return
	}
	o.seen[queue] = true
}

// Historical bytes seed only a collision set. They do not create a native
// occurrence, ownership or positive result. Unknown before-start work stays so.
func (o *OutboundDeliveryObserver) initializeFile(ctx context.Context, file *os.File, identity string, size int64) error {
	if size < 0 || size > outboundObservationPrefixLimit {
		return ErrUnavailable
	}
	prefixes, err := outboundObservationPrefixes(ctx, file, size)
	if err != nil {
		return ErrUnavailable
	}
	scanner := bufio.NewScanner(io.NewSectionReader(file, 0, size))
	scanner.Buffer(make([]byte, 4096), outboundObservationLineLimit+1)
	for scanner.Scan() {
		if ctx.Err() != nil {
			return ErrUnavailable
		}
		h := nativeLogHeader.FindSubmatch(scanner.Bytes())
		if h != nil && strings.HasPrefix(string(h[3]), "postfix/") {
			if q := nativeDeliveryQueuePrefix.FindSubmatch(h[4]); q != nil {
				o.remember(string(q[1]))
			}
		}
	}
	if scanner.Err() != nil {
		return ErrUnavailable
	}
	if size > 0 {
		var last [1]byte
		if _, err = file.ReadAt(last[:], size-1); err != nil {
			return ErrUnavailable
		}
		o.skipFragment = last[0] != '\n'
	}
	after, err := outboundObservationPrefixes(ctx, file, size)
	if err != nil || after[size] != prefixes[size] || verifyOutboundObservationLog(file, o.logPath, identity, size) != nil {
		return ErrUnavailable
	}
	o.fileID, o.offset, o.prefix, o.initialized = identity, size, prefixes[size], true
	return nil
}

func (o *OutboundDeliveryObserver) sync(ctx context.Context) error {
	file, identity, size, err := openOutboundObservationLog(o.logPath)
	if err != nil {
		return ErrUnavailable
	}
	defer file.Close()
	if !o.initialized {
		return o.initializeFile(ctx, file, identity, size)
	}
	if identity != o.fileID || size < o.offset {
		if o.newEpoch() != nil {
			return ErrUnavailable
		}
		return o.initializeFile(ctx, file, identity, size)
	}
	before, err := outboundObservationPrefixes(ctx, file, o.offset)
	if err != nil || before[o.offset] != o.prefix {
		_ = o.newEpoch()
		return ErrUnavailable
	}
	length := min(size-o.offset, outboundObservationByteLimit)
	raw := make([]byte, length)
	if length > 0 {
		n, e := file.ReadAt(raw, o.offset)
		if e != nil || int64(n) != length {
			_ = o.newEpoch()
			return ErrUnavailable
		}
	}
	end := bytes.LastIndexByte(raw, '\n') + 1
	if end == 0 && length > outboundObservationLineLimit {
		_ = o.newEpoch()
		return ErrUnavailable
	}
	raw = raw[:end]
	next := o.offset + int64(end)
	expected, err := outboundObservationExpectedPrefix(ctx, file, o.offset, o.prefix, raw)
	after, afterErr := outboundObservationPrefixes(ctx, file, o.offset, next)
	if err != nil || afterErr != nil || after[o.offset] != o.prefix || after[next] != expected || verifyOutboundObservationLog(file, o.logPath, identity, size) != nil {
		_ = o.newEpoch()
		return ErrUnavailable
	}
	if o.skipFragment && len(raw) > 0 {
		raw = raw[bytes.IndexByte(raw, '\n')+1:]
		o.skipFragment = false
	}
	for _, line := range bytes.Split(bytes.TrimSuffix(raw, []byte{'\n'}), []byte{'\n'}) {
		record, gap := parseNativeDeliveryLine(line)
		if gap {
			_ = o.newEpoch()
			return ErrUnavailable
		}
		if err = o.consume(record); err != nil {
			return err
		}
	}
	o.offset, o.prefix, o.backlog = next, expected, size > next
	return nil
}

func (o *OutboundDeliveryObserver) append(event OutboundDeliveryEvent) {
	o.sequence++
	event.Sequence = o.sequence
	o.journal = append(o.journal, event)
	if len(o.journal) > deliveryJournalLimit {
		o.journal = append([]OutboundDeliveryEvent{}, o.journal[len(o.journal)-deliveryJournalLimit:]...)
	}
}

func (o *OutboundDeliveryObserver) consume(r nativeDeliveryRecord) error {
	if r.queue == "" {
		return nil
	}
	old := o.queues[r.queue]
	if r.kind == "birth" || r.kind == "unowned-birth" {
		if o.seen[r.queue] || o.trackingLimited || r.kind == "unowned-birth" || r.at.Before(o.started) {
			if old != nil {
				old.ambiguous = true
				o.append(OutboundDeliveryEvent{OccurrenceID: old.id, NativeAt: r.at, Kind: "uncertain", Category: "native-queue-reused", Classification: "native-lifecycle"})
			}
			o.remember(r.queue)
			return nil
		}
		o.remember(r.queue)
		id, err := googleuuid.NewRandom()
		if err != nil {
			return ErrUnavailable
		}
		o.queues[r.queue] = &deliveryNativeQueue{id: id.String(), login: r.login, born: r.at}
		o.append(OutboundDeliveryEvent{OccurrenceID: id.String(), NativeAt: r.at, Kind: "native-born", Category: "native-birth-observed", Classification: "native-lifecycle"})
		return nil
	}
	o.remember(r.queue)
	if old == nil || old.ambiguous {
		return nil
	}
	if r.at.Before(old.born) || old.removed {
		old.ambiguous = true
		o.append(OutboundDeliveryEvent{OccurrenceID: old.id, NativeAt: r.at, Kind: "uncertain", Category: "native-lifecycle-conflict", Classification: "native-lifecycle"})
		return nil
	}
	event := r.event
	event.OccurrenceID, event.NativeAt = old.id, r.at
	if r.kind == "queued" {
		unique := map[string]bool{}
		for _, recipient := range old.recipients {
			unique[recipient] = true
		}
		if old.request != "" && (r.envelope != old.envelope || !old.queued && r.event.RecipientCount != len(unique) || old.queued && r.event.RecipientCount > len(unique)) {
			old.ambiguous = true
			event.Kind, event.Category, event.Classification = "uncertain", "native-recipient-count-mismatch", "native-lifecycle"
		} else {
			event.Kind, event.Category, event.Classification = "queued", "native-queue-accepted", "native-lifecycle"
		}
		old.queued = true
	} else if r.kind == "removed" {
		old.removed = true
		event.Kind, event.Category, event.Classification = "removed", "native-queue-removed", "native-lifecycle"
	} else if r.kind == "bounce-created" {
		event.Kind, event.Category, event.Classification = "bounce-created", "native-bounce-created", "native-lifecycle"
	} else if r.kind != "result" {
		return nil
	} else if !old.queued {
		old.ambiguous = true
		event.Kind, event.Category, event.Classification = "uncertain", "native-lifecycle-conflict", "native-lifecycle"
	}
	if event.Kind == "uncertain" {
		event.Recipient, event.OriginalRecipient, event.RecipientCount = "", "", 0
		event.SMTPCode, event.EnhancedStatus = nil, nil
	}
	o.append(event)
	return nil
}

func cloneDeliveryBinding(b OutboundDeliveryBinding) OutboundDeliveryBinding {
	b.Recipients = append([]string{}, b.Recipients...)
	if b.NativeBornAt != nil {
		at := *b.NativeBornAt
		b.NativeBornAt = &at
	}
	return b
}

func (o *OutboundDeliveryObserver) Bind(ctx context.Context, in OutboundDeliveryBindRequest) (OutboundDeliveryBinding, error) {
	if !ValidOutboundDeliveryBindRequest(in) {
		return OutboundDeliveryBinding{}, ErrConflict
	}
	work, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if !o.acquire(work) {
		return OutboundDeliveryBinding{}, ErrUnavailable
	}
	defer func() { o.gate <- struct{}{} }()
	if err := o.sync(work); err != nil {
		return OutboundDeliveryBinding{}, ErrUnavailable
	}
	if previous, ok := o.requests[in.RequestID]; ok {
		if !ValidOutboundDeliveryBinding(previous, in) {
			return OutboundDeliveryBinding{}, ErrConflict
		}
		q := o.queues[in.QueueID]
		if previous.State == "bound" && (q == nil || q.id != previous.OccurrenceID || q.ambiguous) {
			return OutboundDeliveryBinding{}, ErrConflict
		}
		return cloneDeliveryBinding(previous), nil
	}
	out := OutboundDeliveryBinding{Schema: OutboundDeliveryBindingSchema, SourceID: o.source, RequestID: in.RequestID, QueueID: in.QueueID, SMTPLogin: in.SMTPLogin, Envelope: in.Envelope, Recipients: append([]string{}, in.Recipients...), CheckedAt: time.Now().UTC(), State: "unknown", Reason: "native-birth-unobserved"}
	q := o.queues[in.QueueID]
	switch {
	case o.trackingLimited || len(o.requests) >= deliveryQueueLimit:
		out.Reason = "native-tracking-limit"
	case o.backlog:
		out.Reason = "native-log-backlog"
	case q == nil:
		if o.seen[in.QueueID] {
			out.Reason = "native-queue-reused"
		}
	case q.ambiguous:
		out.Reason = "native-queue-reused"
	case q.login != in.SMTPLogin:
		out.Reason = "native-auth-mismatch"
	case q.request != "" && (q.request != in.RequestID || q.envelope != in.Envelope || !reflect.DeepEqual(q.recipients, in.Recipients)):
		q.ambiguous = true
		o.append(OutboundDeliveryEvent{OccurrenceID: q.id, NativeAt: out.CheckedAt, Kind: "uncertain", Category: "native-binding-conflict", Classification: "native-lifecycle"})
		out.Reason = "native-binding-conflict"
	case q.queued || q.removed:
		out.Reason = "native-already-queued"
	case q.born.After(out.CheckedAt):
		out.Reason = "native-birth-unobserved"
	default:
		q.request, q.envelope, q.recipients = in.RequestID, in.Envelope, append([]string{}, in.Recipients...)
		at := q.born
		out.State, out.Reason, out.OccurrenceID, out.NativeBornAt = "bound", "native-birth-bound", q.id, &at
	}
	if len(o.requests) < deliveryQueueLimit {
		o.requests[in.RequestID] = cloneDeliveryBinding(out)
	}
	return out, nil
}

func deliveryCursor(source string, sequence int64) string {
	return "delivery1:" + source + ":" + strconv.FormatInt(sequence, 10)
}

func parseDeliveryCursor(value string) (string, int64, bool) {
	if value == "" {
		return "", 0, true
	}
	parts := strings.Split(value, ":")
	if len(parts) != 3 || parts[0] != "delivery1" || !outboundObservationUUID(parts[1]) {
		return "", 0, false
	}
	seq, err := strconv.ParseInt(parts[2], 10, 64)
	return parts[1], seq, err == nil && seq >= 0 && seq < 9007199254740991 && strconv.FormatInt(seq, 10) == parts[2]
}

func (o *OutboundDeliveryObserver) Read(ctx context.Context, cursor string) (OutboundDeliveryBatch, error) {
	source, last, ok := parseDeliveryCursor(cursor)
	if !ok {
		return OutboundDeliveryBatch{}, ErrConflict
	}
	work, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if !o.acquire(work) {
		return OutboundDeliveryBatch{}, ErrUnavailable
	}
	defer func() { o.gate <- struct{}{} }()
	if err := o.sync(work); err != nil {
		return OutboundDeliveryBatch{}, err
	}
	out := OutboundDeliveryBatch{Schema: OutboundDeliverySchema, SourceID: o.source, SourceStarted: o.started, CursorBefore: cursor, CheckedAt: time.Now().UTC(), Coverage: "continuous", Events: []OutboundDeliveryEvent{}}
	if source != o.source {
		last, out.Coverage, out.Reason = 0, "gap", "native-source-changed"
	}
	if last > o.sequence {
		return OutboundDeliveryBatch{}, ErrConflict
	}
	if len(o.journal) > 0 && last < o.journal[0].Sequence-1 {
		last, out.Coverage, out.Reason = o.journal[0].Sequence-1, "gap", "native-event-gap"
	}
	for _, event := range o.journal {
		if event.Sequence > last {
			if event.SMTPCode != nil {
				code := *event.SMTPCode
				event.SMTPCode = &code
			}
			if event.EnhancedStatus != nil {
				status := *event.EnhancedStatus
				event.EnhancedStatus = &status
			}
			out.Events = append(out.Events, event)
			if len(out.Events) == OutboundDeliveryMaximumEvents {
				break
			}
		}
	}
	if len(out.Events) > 0 {
		last = out.Events[len(out.Events)-1].Sequence
	}
	out.CursorAfter = deliveryCursor(o.source, last)
	out.HasMore = last < o.sequence || o.backlog
	if o.trackingLimited {
		out.Coverage, out.Reason = "gap", "native-tracking-limit"
	}
	return out, nil
}
