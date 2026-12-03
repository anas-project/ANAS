package dms

import (
	"bufio"
	"context"
	"io"
	"sync"
)

// nativeReleaseLogs are read oldest first. DMS rotates mail.log with
// copytruncate and delaycompress, so the last rotation stays readable in .1.
var nativeReleaseLogs = []string{"/var/log/mail/mail.log.1", "/var/log/mail/mail.log"}

// nativeLogCursor remembers how far each log file (by device and inode) was
// read. It lives only in this process: a restart rereads both files.
type nativeLogCursor struct {
	mu      sync.Mutex
	offsets map[string]int64
}

// removedNativeQueues returns the queue IDs that qmgr logged as removed since
// the previous call. A removed queue file can no longer be delivered, so its
// admission has a final outcome. Lines that cannot be read keep their
// admissions retained; a missed line never releases anything.
func (c *nativeLogCursor) removedNativeQueues(ctx context.Context, paths []string) map[string]bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	removed := map[string]bool{}
	next := map[string]int64{}
	for _, path := range paths {
		if ctx.Err() != nil {
			break
		}
		identity, offset, ok := scanRemovedNativeQueues(path, c.offsets, removed)
		if ok {
			next[identity] = offset
		}
	}
	c.offsets = next
	return removed
}

func scanRemovedNativeQueues(path string, offsets map[string]int64, removed map[string]bool) (string, int64, bool) {
	// Same no-symlink, ownership, mode and single-link rules as the outbound log reader.
	file, identity, size, err := openOutboundObservationLog(path)
	if err != nil {
		return "", 0, false
	}
	defer file.Close()
	offset := offsets[identity]
	if offset > size {
		offset = 0 // copytruncate kept the inode and emptied the file
	}
	if _, err = file.Seek(offset, io.SeekStart); err != nil {
		return "", 0, false
	}
	reader := bufio.NewReaderSize(file, 64<<10)
	for len(removed) < 1<<20 {
		line, err := reader.ReadBytes('\n')
		if err != nil {
			break // an unterminated last line is read again next time
		}
		offset += int64(len(line))
		if queue, ok := parseRemovedNativeQueue(line[:len(line)-1]); ok {
			removed[queue] = true
		}
	}
	return identity, offset, true
}

// Only the fixed qmgr record counts. Message content and client data never
// appear as a whole qmgr "<queue>: removed" message.
func parseRemovedNativeQueue(line []byte) (string, bool) {
	header := nativeLogHeader.FindSubmatch(line)
	if header == nil || string(header[3]) != "postfix/qmgr" {
		return "", false
	}
	m := nativeDeliveryRemoved.FindStringSubmatch(string(header[4]))
	if m == nil {
		return "", false
	}
	return m[1], true
}

// ReleaseFinishedNativeAdmissions drops retained admissions whose queue file
// Postfix removed (delivered, bounced or deleted). The log is read before the
// state, because a removal is always logged after its admission was saved.
func (a *Adapter) ReleaseFinishedNativeAdmissions(ctx context.Context) error {
	if a.NativeInbound == nil {
		return nil
	}
	removed := a.nativeLog.removedNativeQueues(ctx, nativeReleaseLogs)
	if len(removed) == 0 {
		return nil
	}
	return a.releaseNativeAdmissions(removed)
}

func (a *Adapter) releaseNativeAdmissions(removed map[string]bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	state, err := a.load()
	if err != nil || state.NativeAdmission == nil {
		return ErrNativeAdmission
	}
	n := state.NativeAdmission
	kept := make([]nativeAdmission, 0, len(n.Admissions))
	for _, record := range n.Admissions {
		if !removed[record.QueueID] {
			kept = append(kept, record)
		}
	}
	if len(kept) == len(n.Admissions) {
		return nil
	}
	n.Admissions = kept
	if !nativeStateValid(state) {
		return ErrNativeAdmission
	}
	return a.save(state)
}
