package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/anas-project/ANAS/modules/mail/access"
	"github.com/anas-project/ANAS/modules/mail/dms"
	"github.com/anas-project/ANAS/modules/mail/identity"
	"github.com/anas-project/ANAS/modules/mail/store"
)

type deliveryBoundary struct {
	At            time.Time          `json:"at"`
	Folders       []dms.AccessFolder `json:"folders"`
	ExistingGUIDs []string           `json:"existing_guids"`
}
type deliveryOperation struct {
	version int64
	cancel  context.CancelFunc
}

type mailDelivery struct {
	h          *loginHandler
	store      store.Store
	limits     access.Limits
	http       *http.Client
	mu         sync.Mutex
	operations map[string]map[uint64]deliveryOperation
	next       uint64
}

func newMailDelivery(h *loginHandler, data store.Store, trust *tls.Config, limits *access.Limits) (*mailDelivery, error) {
	l := access.DefaultLimits()
	if limits != nil {
		l = *limits
	}
	if l.Validate() != nil {
		return nil, errors.New("mail access limits invalid")
	}
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Proxy = nil
	t.TLSClientConfig = trust.Clone()
	t.ResponseHeaderTimeout = 15 * time.Second
	return &mailDelivery{h: h, store: data, limits: l, http: &http.Client{Transport: t, Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, operations: map[string]map[uint64]deliveryOperation{}}, nil
}

// A stable folder UID vector brackets the GUID inventory. Any append, copy,
// move, new folder or UID-validity reset changes that vector and retries the
// inventory. Flag changes/deletions cannot introduce an unseen old delivery.
// Thus new-only consent does not depend on forgeable/backdated INTERNALDATE.
func (d *mailDelivery) boundary(ctx context.Context, owner, box, history string) (json.RawMessage, error) {
	in := dms.AccessRequest{MailboxID: box, OwnerAnchor: owner}
	catalogue := func() ([]dms.AccessFolder, error) {
		folders, err := d.h.dms.AccessFolders(ctx, in)
		slices.SortFunc(folders, func(a, b dms.AccessFolder) int { return strings.Compare(a.GUID, b.GUID) })
		return folders, err
	}
	for range 3 {
		folders, err := catalogue()
		if err != nil {
			return nil, err
		}
		boundary := deliveryBoundary{Folders: folders}
		if history == "none" {
			existing := map[string]bool{}
			for _, folder := range folders {
				for first := uint64(1); first < folder.UIDNext; {
					last := first + 199
					if last >= folder.UIDNext {
						last = folder.UIDNext - 1
					}
					in.FolderGUID, in.FirstUID, in.LastUID = folder.GUID, first, last
					messages, err := d.h.dms.AccessMessages(ctx, in)
					if err != nil {
						return nil, err
					}
					for _, m := range messages {
						existing[m.GUID] = true
					}
					first = last + 1
				}
			}
			known, err := d.store.DeliveryKnownGUIDs(ctx, box)
			if err != nil {
				return nil, err
			}
			for _, guid := range known {
				existing[guid] = true
			}
			after, err := catalogue()
			if err != nil {
				return nil, err
			}
			if !slices.Equal(folders, after) {
				continue
			}
			boundary.ExistingGUIDs = make([]string, 0, len(existing))
			for guid := range existing {
				boundary.ExistingGUIDs = append(boundary.ExistingGUIDs, guid)
			}
			slices.Sort(boundary.ExistingGUIDs)
		}
		boundary.At = time.Now().UTC()
		return json.Marshal(boundary)
	}
	return nil, dms.ErrUnavailable
}
func (d *mailDelivery) fresh(ctx context.Context, app, sub string) (store.DeliveryScope, error) {
	s, err := d.store.DeliveryScope(ctx, app, sub)
	if err != nil {
		return s, err
	}
	_, err = d.h.directory.Person(ctx, s.Subscription.OwnerAnchor)
	if errors.Is(err, identity.ErrAdmission) {
		if e := d.h.store.DenyPerson(ctx, s.Subscription.OwnerAnchor); e != nil {
			return s, e
		}
	}
	if err != nil {
		return s, err
	}
	r, err := d.h.protocol.directory.Mailbox(ctx, s.Subscription.OwnerAnchor, s.Subscription.MailboxID)
	if err != nil {
		return s, err
	}
	if r.ID != s.Subscription.MailboxID || r.OwnerAnchor != s.Subscription.OwnerAnchor || r.State != "active" {
		if r.ID == s.Subscription.MailboxID && (r.State == "disabled" || r.State == "retained" || r.OwnerAnchor != s.Subscription.OwnerAnchor) {
			_ = d.store.RevokeWebhookSubscription(ctx, s.Subscription.OwnerAnchor, s.Subscription.ID, s.Subscription.Version)
		}
		return s, store.ErrMailAPIDenied
	}
	fingerprint, _, err := store.ProjectionFingerprint(r)
	if err != nil {
		return s, err
	}
	p, err := d.h.protocol.store.MailboxProjection(ctx, s.Subscription.MailboxID)
	if err != nil {
		return s, err
	}
	if !p.Applied || p.Epoch != s.Epoch || p.Fingerprint != fingerprint {
		return s, store.ErrDeliveryUnavailable
	}
	return s, nil
}
func (d *mailDelivery) operation(parent context.Context, s store.DeliveryScope) (context.Context, func()) {
	ctx, cancel := context.WithCancel(parent)
	d.mu.Lock()
	d.next++
	id := d.next
	if d.operations[s.Subscription.ID] == nil {
		d.operations[s.Subscription.ID] = map[uint64]deliveryOperation{}
	}
	d.operations[s.Subscription.ID][id] = deliveryOperation{version: s.Subscription.Version, cancel: cancel}
	d.mu.Unlock()
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				check, err := d.fresh(ctx, s.Application.ID, s.Subscription.ID)
				if err != nil || check.Subscription.Version != s.Subscription.Version {
					cancel()
					return
				}
			}
		}
	}()
	return ctx, func() {
		cancel()
		<-done
		d.mu.Lock()
		delete(d.operations[s.Subscription.ID], id)
		if len(d.operations[s.Subscription.ID]) == 0 {
			delete(d.operations, s.Subscription.ID)
		}
		d.mu.Unlock()
	}
}
func (d *mailDelivery) cancelSubscription(ctx context.Context, id string) bool {
	return d.cancelVersions(ctx, id, 0)
}
func (d *mailDelivery) cancelVersions(ctx context.Context, id string, version int64) bool {
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()
	for {
		d.mu.Lock()
		ops := d.operations[id]
		count := 0
		for _, operation := range ops {
			if version == 0 || operation.version < version {
				operation.cancel()
				count++
			}
		}
		d.mu.Unlock()
		if count == 0 {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-ticker.C:
		}
	}
}
func deliveryAllowed(s store.DeliveryScope, e store.DeliveryEvent) bool {
	if s.Subscription.Configuration.History == "none" {
		var boundary deliveryBoundary
		if json.Unmarshal(s.Boundary, &boundary) != nil || boundary.At.IsZero() || !deliveryWithinBoundary(boundary, e.Message) {
			return false
		}
	}
	a, known := store.DeliveryMatches(s.Subscription.Configuration, e.Message)
	b, oldKnown := store.DeliveryMatches(e.Consent, e.Message)
	return a && known && b && oldKnown
}

func deliveryWithinBoundary(b deliveryBoundary, m store.DeliveryMessage) bool {
	if b.ExistingGUIDs == nil {
		return false
	}
	_, old := slices.BinarySearch(b.ExistingGUIDs, m.Facts.GUID)
	return !old
}
func deliveryInterfaces(s store.DeliveryScope, e store.DeliveryEvent) []string {
	out := []string{}
	for _, v := range s.Subscription.Configuration.Interfaces {
		if slices.Contains(e.Consent.Interfaces, v) {
			out = append(out, v)
		}
	}
	return out
}
func (d *mailDelivery) open(ctx context.Context, s store.DeliveryScope, e store.DeliveryEvent) (io.ReadCloser, error) {
	r, _, digest, _, err := d.store.OpenDeliverySnapshot(ctx, s.Application.ID, e.Message.ID)
	if err == nil {
		if e.Message.Facts.SourceSHA256 != "" && e.Message.Facts.SourceSHA256 != digest {
			r.Close()
			return nil, dms.ErrConflict
		}
		return r, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return d.h.dms.OpenAccessMessage(ctx, dms.AccessRequest{MailboxID: s.Subscription.MailboxID, OwnerAnchor: s.Subscription.OwnerAnchor, GUID: e.Message.Facts.GUID, ExpectedSHA256: e.Message.Facts.SourceSHA256})
}
func (d *mailDelivery) snapshot(ctx context.Context, s store.DeliveryScope, e store.DeliveryEvent) error {
	r, _, digest, _, err := d.store.OpenDeliverySnapshot(ctx, s.Application.ID, e.Message.ID)
	if err == nil {
		if e.Message.Facts.SourceSHA256 != "" && e.Message.Facts.SourceSHA256 != digest {
			r.Close()
			return dms.ErrConflict
		}
		return r.Close()
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	r, err = d.h.dms.OpenAccessMessage(ctx, dms.AccessRequest{MailboxID: s.Subscription.MailboxID, OwnerAnchor: s.Subscription.OwnerAnchor, GUID: e.Message.Facts.GUID, ExpectedSHA256: e.Message.Facts.SourceSHA256})
	if err != nil {
		return err
	}
	defer r.Close()
	return d.store.StoreDeliverySnapshot(ctx, s.Application.ID, e.Message.ID, r, d.limits)
}
func (d *mailDelivery) envelope(ctx context.Context, s store.DeliveryScope, e store.DeliveryEvent, body bool) (access.Event, error) {
	interfaces := deliveryInterfaces(s, e)

	base := d.h.origin.String()
	path := access.EventPath(s.Subscription.ID, e.ID)
	out := access.Event{Version: access.Version, ProviderID: s.Subscription.ProviderID, ApplicationID: s.Application.ID, SubscriptionID: s.Subscription.ID, AuthorizationVersion: s.Subscription.Version, IdentityDomain: s.Subscription.IdentityDomain, OwnerAnchor: s.Subscription.OwnerAnchor, MailboxID: s.Subscription.MailboxID, MessageID: e.Message.ID, EventID: e.ID, Sequence: e.Sequence, Mode: "notification", ContentStatus: "pending_fetch"}
	if len(interfaces) > 0 {
		out.ContentURL = base + path
	}
	if slices.Contains(interfaces, "message_content") {
		out.BodyURL = base + path + "/body"
	}
	if slices.Contains(interfaces, "raw_mime") {
		out.RawURL = base + path + "/raw"
		out.SourceURL = base + "/mail-access/original?subscription=" + s.Subscription.ID + "&event=" + e.ID
	}
	state, expires, err := d.store.DeliverySnapshotState(ctx, s.Application.ID, e.Message.ID)
	if err != nil {
		return out, err
	}
	out.ContentStatus = state
	out.ExpiresAt = expires
	if e.LastError == "capacity_exceeded" && state != "available" {
		out.ContentStatus = "capacity_exceeded"
	}
	if body && s.Subscription.Configuration.DeliveryMode == "body" && e.Consent.DeliveryMode == "body" {
		r, err := d.open(ctx, s, e)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				out.ContentStatus = "source_unavailable"
			}
			return out, err
		}
		defer r.Close()
		view, err := access.InspectMIME(r, d.limits.BodyPushBytes)
		if err != nil {
			return out, err
		}
		if view.BodyComplete {
			out.Mode = "body"
			out.Body = view.Body
			out.ContentStatus = "available"
			out.Attachments = view.Attachments
			for i := range out.Attachments {
				if slices.Contains(interfaces, "attachments") {
					out.Attachments[i].URL = base + path + "/attachments/" + out.Attachments[i].ID
				}
			}
		} else {
			out.ContentStatus = "pending_fetch"
			if out.BodyURL == "" && out.RawURL == "" {
				return out, errors.New("required body exceeds push limit without an authorized retrieval interface")
			}
		}
	}
	return out, nil
}
func (d *mailDelivery) serve(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" || len(r.Header.Values("Cookie")) != 0 || len(r.Header.Values("Origin")) != 0 || len(r.Header.Values("Authorization")) != 1 {
		loginError(w, 401, "application-authentication-required")
		return
	}
	app, secret, ok := r.BasicAuth()
	if !ok {
		loginError(w, 401, "application-authentication-required")
		return
	}
	a, err := d.store.AuthenticateWebhookApplication(r.Context(), app, secret)
	if err != nil {
		mailAPIError(w, err)
		return
	}
	if r.URL.Path == "/api/mail/v1/application/signing-keys" {
		if r.URL.RawQuery != "" || r.URL.ForceQuery {
			loginError(w, 400, "invalid-request")
			return
		}
		_, keys, err := d.store.DeliverySigningKeys(r.Context(), app)
		if err != nil {
			mailAPIError(w, err)
			return
		}
		reply(w, 200, map[string]any{"provider_id": a.ProviderID, "application_id": app, "keys": keys})
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/mail/v1/subscriptions/"), "/")
	if len(parts) < 2 || !access.UUID.MatchString(parts[0]) {
		loginError(w, 404, "not-found")
		return
	}
	s, err := d.fresh(r.Context(), app, parts[0])
	if err != nil {
		mailAPIError(w, err)
		return
	}
	if a.Declaration.IdentityDomain != s.Subscription.IdentityDomain {
		loginError(w, 403, "mail-api-denied")
		return
	}
	ctx, finish := d.operation(r.Context(), s)
	defer finish()
	r = r.WithContext(ctx)
	if len(parts) == 2 && parts[1] == "messages" {
		if !slices.Contains(s.Subscription.Configuration.Interfaces, "pagination") {
			loginError(w, 403, "mail-api-denied")
			return
		}
		q, err := parseDeliveryQuery(r.URL.RawQuery)
		if err != nil {
			loginError(w, 400, "invalid-request")
			return
		}
		limit := d.limits.PageSize
		if q["limit"] != "" {
			limit, err = strconv.Atoi(q["limit"])
			if err != nil || limit < 1 || limit > d.limits.MaxPageSize {
				loginError(w, 400, "invalid-page-size")
				return
			}
		}
		page, err := d.store.DeliveryPage(ctx, s, q["cursor"], limit)
		if errors.Is(err, store.ErrCursorExpired) {
			loginError(w, 409, "cursor-expired")
			return
		}
		if err != nil {
			mailAPIError(w, err)
			return
		}
		items := []access.Event{}
		for _, e := range page.Items {
			if !deliveryAllowed(s, e) {
				continue
			}
			item, err := d.envelope(ctx, s, e, false)
			if err != nil {
				mailAPIError(w, err)
				return
			}
			items = append(items, item)
		}
		reply(w, 200, map[string]any{"provider_id": a.ProviderID, "application_id": app, "identity_domain": s.Subscription.IdentityDomain, "owner_anchor": s.Subscription.OwnerAnchor, "subscription_id": s.Subscription.ID, "authorization_version": s.Subscription.Version, "items": items, "next_cursor": page.Next, "resume_cursor": page.Resume, "through_sequence": page.Through, "complete": page.Next == "", "backfill_status": s.ScanStatus, "backfill_error": s.ScanError})
		return
	}
	if len(parts) < 3 || parts[1] != "events" || !access.UUID.MatchString(parts[2]) || r.URL.RawQuery != "" || r.URL.ForceQuery {
		loginError(w, 404, "not-found")
		return
	}
	e, err := d.store.DeliveryEvent(ctx, s.Subscription.ID, parts[2], false)
	if err != nil || !deliveryAllowed(s, e) {
		loginError(w, 403, "mail-api-denied")
		return
	}
	interfaces := deliveryInterfaces(s, e)
	if len(parts) == 4 && parts[3] == "status" {
		out, err := d.envelope(ctx, s, e, false)
		if err != nil {
			loginError(w, 503, "content-unavailable")
			return
		}
		reply(w, 200, out)
		return
	}
	if len(parts) == 4 && parts[3] == "source" {
		if !slices.Contains(interfaces, "raw_mime") {
			loginError(w, 403, "mail-api-denied")
			return
		}
		source, err := d.h.protocol.directory.Mailbox(ctx, s.Subscription.OwnerAnchor, s.Subscription.MailboxID)
		if err != nil {
			mailAPIError(w, err)
			return
		}
		reply(w, 200, map[string]any{"provider_id": s.Subscription.ProviderID, "message_id": e.Message.ID, "mailbox_id": s.Subscription.MailboxID, "mailbox_address": source.DefaultAddress, "delivery_addresses": e.Message.Facts.Addresses, "delivery_addresses_known": e.Message.Facts.AddressFactsKnown})
		return
	}
	if len(parts) == 3 {
		out, err := d.envelope(ctx, s, e, slices.Contains(interfaces, "message_content"))
		if err != nil {
			loginError(w, 503, "content-unavailable")
			return
		}
		reply(w, 200, out)
		return
	}
	kind := parts[3]
	if (kind == "raw" && !slices.Contains(interfaces, "raw_mime")) || (kind == "body" && !slices.Contains(interfaces, "message_content")) || (kind == "attachments" && !slices.Contains(interfaces, "attachments")) {
		loginError(w, 403, "mail-api-denied")
		return
	}
	if kind != "raw" && kind != "body" && kind != "attachments" || kind == "attachments" && len(parts) != 5 || kind != "attachments" && len(parts) != 4 {
		loginError(w, 404, "not-found")
		return
	}
	raw, err := d.open(ctx, s, e)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			loginError(w, 410, "content-expired-source-unavailable")
		} else {
			loginError(w, 503, "content-unavailable")
		}
		return
	}
	defer raw.Close()
	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
	stopWatch := make(chan struct{})
	watchDone := make(chan struct{})
	go func() {
		defer close(watchDone)
		select {
		case <-ctx.Done():
			_ = http.NewResponseController(w).SetWriteDeadline(time.Now())
		case <-stopWatch:
		}
	}()
	defer func() { close(stopWatch); <-watchDone }()
	var copyErr error
	switch kind {
	case "raw":
		w.Header().Set("Content-Type", "message/rfc822")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": e.Message.ID + ".eml"}))
		_, copyErr = io.Copy(w, raw)
	case "body":
		w.Header().Set("Content-Type", "application/json")
		raw.Close()
		copyErr = access.WriteMIMEBody(func() (io.ReadCloser, error) {
			if _, err := d.fresh(ctx, app, s.Subscription.ID); err != nil {
				return nil, err
			}
			return d.open(ctx, s, e)
		}, w)
	case "attachments":
		view, err := access.InspectMIME(raw, 0)
		if err != nil {
			loginError(w, 503, "content-unavailable")
			return
		}
		raw.Close()
		var attachment *access.Attachment
		for i := range view.Attachments {
			if view.Attachments[i].ID == parts[4] {
				attachment = &view.Attachments[i]
				break
			}
		}
		if attachment == nil {
			loginError(w, 404, "attachment-not-found")
			return
		}
		raw, err = d.open(ctx, s, e)
		if err != nil {
			loginError(w, 503, "content-unavailable")
			return
		}
		defer raw.Close()
		w.Header().Set("Content-Type", attachment.MediaType)
		w.Header().Set("Content-Length", strconv.FormatInt(attachment.Size, 10))
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": attachment.Name}))
		copyErr = access.WriteMIMEPart(raw, attachment.ID, w)
	}
	if copyErr != nil || ctx.Err() != nil {
		panic(http.ErrAbortHandler)
	}
}

func (d *mailDelivery) loop(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		d.cycle(ctx)
		select {
		case <-ctx.Done():
			d.http.CloseIdleConnections()
			return
		case <-ticker.C:
		}
	}
}
func (d *mailDelivery) cycle(ctx context.Context) {
	if err := d.store.ExpireDeliveryRetries(ctx, d.limits.RetryStopSeconds); err != nil {
		return
	}
	cleanups, err := d.store.DeliveryCleanups(ctx)
	if err != nil {
		return
	}
	for _, job := range cleanups {
		attempt, cancel := context.WithTimeout(ctx, time.Duration(d.limits.RevocationSeconds)*time.Second)
		version := job.Version
		if job.Revoked {
			version = 0
		}
		complete := d.cancelVersions(attempt, job.ID, version)
		if complete && d.store.CleanupDeliverySnapshots(attempt) == nil {
			_ = d.store.CompleteDeliveryCleanup(attempt, job.ID, job.Version)
		}
		cancel()
	}

	if err := d.store.CleanupDeliverySnapshots(ctx); err != nil {
		return
	}
	scopes, err := d.store.DeliveryScopes(ctx)
	if err != nil {
		return
	}
	for _, candidate := range scopes {
		if ctx.Err() != nil {
			return
		}
		s, err := d.fresh(ctx, candidate.Application.ID, candidate.Subscription.ID)
		if err != nil {
			continue
		}
		attempt, cancel := context.WithTimeout(ctx, 2*time.Minute)
		d.scan(attempt, s)
		cancel()
		s, err = d.fresh(ctx, s.Application.ID, s.Subscription.ID)
		if err != nil {
			continue
		}
		for i := 0; i < 10; i++ {
			e, err := d.store.ClaimDelivery(ctx, s.Subscription.ID)
			if errors.Is(err, sql.ErrNoRows) {
				break
			}
			if err != nil {
				break
			}
			d.send(ctx, s, e)
		}
	}
}
func (d *mailDelivery) scan(ctx context.Context, s store.DeliveryScope) {
	var boundary deliveryBoundary
	if len(s.Boundary) == 0 || json.Unmarshal(s.Boundary, &boundary) != nil || boundary.At.IsZero() || (s.Subscription.Configuration.History == "none" && boundary.ExistingGUIDs == nil) {
		_ = d.store.SetDeliveryScanStatus(ctx, s.Subscription.ID, s.Subscription.Version, "needs_boundary", "")
		return
	}
	in := dms.AccessRequest{MailboxID: s.Subscription.MailboxID, OwnerAnchor: s.Subscription.OwnerAnchor}
	folders, err := d.h.dms.AccessFolders(ctx, in)
	if err != nil {
		_ = d.store.SetDeliveryScanStatus(ctx, s.Subscription.ID, s.Subscription.Version, "gap", "source_unavailable")
		return
	}
	gap := ""
	for _, folder := range folders {
		first, err := d.store.DeliveryScanPosition(ctx, s.Subscription.ID, folder.GUID, folder.UIDValidity)
		if err != nil {
			gap = "source_unavailable"
			break
		}
		if first >= folder.UIDNext {
			continue
		}
		// At most one bounded page per folder/cycle. The committed cursor is
		// advanced only after every observed message/event has committed.
		last := first + 199
		if last >= folder.UIDNext {
			last = folder.UIDNext - 1
		}
		in.FolderGUID = folder.GUID
		in.FirstUID = first
		in.LastUID = last
		messages, err := d.h.dms.AccessMessages(ctx, in)
		if err != nil {
			gap = "source_unavailable"
			break
		}
		for _, native := range messages {
			facts := store.MessageFacts{GUID: native.GUID, Addresses: native.Addresses, AddressFactsKnown: native.AddressFactsKnown, SourceSHA256: native.SHA256, FolderGUID: folder.GUID, UID: native.UID, UIDValidity: folder.UIDValidity}
			m, err := d.store.ObserveDeliveryMessage(ctx, s.Subscription.MailboxID, native.Received, facts)
			if err != nil {
				gap = "source_unavailable"
				break
			}
			if s.Subscription.Configuration.History == "none" {
				if !deliveryWithinBoundary(boundary, m) {
					continue
				}
			}
			match, known := store.DeliveryMatches(s.Subscription.Configuration, m)
			if err = d.store.DeliveryScanGap(ctx, s.Subscription.ID, m.ID, known); err != nil {
				gap = "source_unavailable"
				break
			}
			if !known {
				gap = "address_facts_unavailable"
				continue
			}
			if !match {
				continue
			}
			if _, err = d.store.EnsureDeliveryEvent(ctx, s, m); err != nil {
				gap = "source_unavailable"
				break
			}
		}
		if gap == "source_unavailable" {
			break
		}
		if err = d.store.AdvanceDeliveryScan(ctx, s.Subscription.ID, s.Subscription.MailboxID, folder.GUID, folder.UIDValidity, last, folder.UIDNext); err != nil {
			gap = "source_unavailable"
			break
		}
		if last+1 < folder.UIDNext {
			_ = d.store.SetDeliveryScanStatus(ctx, s.Subscription.ID, s.Subscription.Version, "scanning", gap)
			return
		}
	}
	status := "complete"
	if pending, err := d.store.DeliveryHasScanGap(ctx, s.Subscription.ID); err != nil {
		gap = "source_unavailable"
	} else if pending {
		gap = "address_facts_unavailable"
	}
	if gap != "" {
		status = "gap"
	}
	_ = d.store.SetDeliveryScanStatus(ctx, s.Subscription.ID, s.Subscription.Version, status, gap)
}
func (d *mailDelivery) send(parent context.Context, s store.DeliveryScope, e store.DeliveryEvent) {
	ctx, finish := d.operation(parent, s)
	defer finish()
	success := false
	code := "transport_failed"
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(parent), 5*time.Second)
		defer cancel()
		_ = d.store.FinishDelivery(cleanup, e, success, code, d.limits)
	}()
	current, err := d.fresh(ctx, s.Application.ID, s.Subscription.ID)
	if err != nil || current.Subscription.Version != s.Subscription.Version || !deliveryAllowed(current, e) {
		code = "authorization_changed"
		return
	}
	s = current
	capacity := false
	if s.Subscription.Configuration.DeliveryMode == "body" || len(deliveryInterfaces(s, e)) > 0 {
		if err = d.snapshot(ctx, s, e); err != nil && !errors.Is(err, store.ErrSnapshotCapacity) {
			code = "content_unavailable"
			return
		}
		capacity = errors.Is(err, store.ErrSnapshotCapacity)
	}
	envelope, err := d.envelope(ctx, s, e, true)
	if err != nil {
		code = "content_unavailable"
		return
	}
	if capacity {
		envelope.ContentStatus = "capacity_exceeded"
	}
	raw, err := json.Marshal(envelope)
	if err != nil {
		code = "content_unavailable"
		return
	}
	if int64(len(raw)) > d.limits.BodyPushBytes {
		if envelope.BodyURL == "" && envelope.RawURL == "" {
			code = "content_unavailable"
			return
		}
		envelope.Mode = "notification"
		envelope.Body = nil
		envelope.Attachments = nil
		if capacity {
			envelope.ContentStatus = "capacity_exceeded"
		} else {
			envelope.ContentStatus = "pending_fetch"
		}
		raw, err = json.Marshal(envelope)
		if err != nil || int64(len(raw)) > d.limits.BodyPushBytes {
			code = "content_unavailable"
			return
		}
	}
	private, _, err := d.store.DeliverySigningKeys(ctx, s.Application.ID)
	if err != nil {
		return
	}
	defer clear(private)
	attemptID, err := newDeliveryAttempt()
	if err != nil {
		return
	}
	target := s.Application.Declaration.WebhookURI
	r, err := http.NewRequestWithContext(ctx, "POST", target, bytes.NewReader(raw))
	if err != nil {
		return
	}
	r.Header.Set("Content-Type", "application/json")
	if access.Sign(r.Header, target, attemptID, time.Now(), ed25519.PrivateKey(private), raw) != nil {
		return
	}
	if _, err = d.fresh(ctx, s.Application.ID, s.Subscription.ID); err != nil {
		code = "authorization_changed"
		return
	}
	response, err := d.http.Do(r)
	if err != nil {
		return
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
	if response.StatusCode >= 200 && response.StatusCode < 300 {
		success = true
		if capacity {
			code = "capacity_exceeded"
		} else {
			code = ""
		}
	} else {
		code = "receiver_failed"
	}
}
func newDeliveryAttempt() (string, error) {
	var raw [16]byte
	if _, err := io.ReadFull(rand.Reader, raw[:]); err != nil {
		return "", err
	}
	raw[6] = (raw[6] & 15) | 64
	raw[8] = (raw[8] & 63) | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", raw[:4], raw[4:6], raw[6:8], raw[8:10], raw[10:]), nil
}

func parseDeliveryQuery(raw string) (map[string]string, error) {
	q, err := url.ParseQuery(raw)
	if err != nil {
		return nil, access.ErrInvalid
	}
	out := map[string]string{}
	for k, v := range q {
		if (k != "cursor" && k != "limit") || len(v) != 1 || v[0] == "" || len(v[0]) > 8192 {
			return nil, access.ErrInvalid
		}
		out[k] = v[0]
	}
	return out, nil
}

// The current webmail integration cannot safely translate a delivery GUID into
// one exact human location. Check the live subscription before reporting this
// limitation; never send a user to a guessed UID or the mailbox homepage.
func (d *mailDelivery) original(w http.ResponseWriter, r *http.Request) {
	person, ok := d.h.currentPerson(w, r)
	if !ok {
		return
	}
	values, err := url.ParseQuery(r.URL.RawQuery)
	q := map[string]string{"subscription": values.Get("subscription"), "event": values.Get("event")}
	if len(values) != 2 || len(values["subscription"]) != 1 || len(values["event"]) != 1 {
		loginError(w, 400, "invalid-source-reference")
		return
	}
	if err != nil || len(q) != 2 || !access.UUID.MatchString(q["subscription"]) || !access.UUID.MatchString(q["event"]) {
		loginError(w, 400, "invalid-source-reference")
		return
	}
	var app string
	if d.store.DB.QueryRowContext(r.Context(), `SELECT application_id FROM mail.webhook_subscription WHERE id=$1 AND owner_anchor=$2`, q["subscription"], person.Anchor).Scan(&app) != nil {
		loginError(w, 403, "mail-api-denied")
		return
	}
	scope, err := d.fresh(r.Context(), app, q["subscription"])
	if err != nil {
		mailAPIError(w, err)
		return
	}
	event, err := d.store.DeliveryEvent(r.Context(), scope.Subscription.ID, q["event"], false)
	if err != nil || !deliveryAllowed(scope, event) || !slices.Contains(deliveryInterfaces(scope, event), "raw_mime") {
		loginError(w, 403, "mail-api-denied")
		return
	}
	loginError(w, http.StatusNotImplemented, "source-navigation-unsupported")
}
