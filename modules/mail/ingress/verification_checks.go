package ingress

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"time"

	"github.com/anas-project/ANAS/modules/mail/store"
)

func verificationSourceCheck(name, layer string, in store.SetupVerificationChecksInput) store.SetupVerificationCheckObservation {
	now := time.Now().UTC()
	out := store.SetupVerificationCheckObservation{Name: name, Layer: layer, State: "unknown", Reason: "source-unavailable", StartedAt: now, CheckedAt: now}
	if in.Source != nil {
		out.SourceID = in.Source.ID
		out.Generation = in.Source.Generation
	}
	return out
}
func verificationSourceError(e error, provider bool) (string, string) {
	prefix := "source-"
	if provider {
		prefix = "provider-"
	}
	switch {
	case errors.Is(e, ErrAuthentication):
		return "failed", prefix + "authentication"
	case errors.Is(e, ErrRateLimited):
		return "unknown", prefix + "rate-limited"
	case errors.Is(e, ErrGone):
		if provider {
			return "failed", "provider-route-missing"
		}
		return "failed", "source-missing"
	case errors.Is(e, ErrIdentity):
		return "failed", prefix + "response-invalid"
	case errors.Is(e, ErrRuleConflict):
		return "failed", "provider-route-conflict"
	case errors.Is(e, ErrDestinationPending):
		return "failed", "provider-destination-pending"
	default:
		if provider {
			return "unknown", "provider-route-unavailable"
		}
		return "unknown", "source-unavailable"
	}
}
func verificationSourceExact(c *SourceClient, s SourceSpec, in store.SetupVerificationChecksInput) bool {
	if c == nil || in.Source == nil || s.ID != in.Source.ID || s.Generation != in.Source.Generation || s.Origin != in.Source.Origin || s.Provider != in.Source.Provider || s.Mode != in.Source.Mode || s.CapacityBytes != in.Source.CapacityBytes || s.DeliveredDays != in.Source.DeliveredDays || s.Notifications != in.Source.Notifications || !reflect.DeepEqual(s.Domains, in.Source.Domains) {
		return false
	}
	return c.cfg.ID == s.ID && c.cfg.Generation == s.Generation && c.cfg.Origin == s.Origin && reflect.DeepEqual(c.cfg.Domains, s.Domains)
}
func verificationRouteExact(actual RouteState, in store.SetupVerificationChecksInput) bool {
	q := in.Route
	if in.Source == nil || !q.Known || q.BindingID == "" || actual.SourceID != in.Source.ID || actual.Generation != in.Source.Generation || actual.Generation != q.Generation || actual.Revision != q.Revision || actual.Fingerprint != q.Fingerprint || actual.Sequence < q.Sequence {
		return false
	}
	for _, b := range actual.Bindings {
		if b.ID == q.BindingID {
			return b.ClosedSequence == nil && b.FirstSequence == q.FirstSequence && b.Address == in.Target.Address && b.MailboxID == in.Target.MailboxID && b.OwnerAnchor == in.Owner && b.ClaimVersion == in.Target.ClaimVersion
		}
	}
	return false
}

// ReadVerificationSource uses only the existing authenticated GET clients. It
// does not call Prepare, Synchronize, route replacement, polling, claim or ACK.
// A read may persist an actual 429 retry deadline through the existing client;
// that gate is respected by every later request. No deadline is cleared here.
func ReadVerificationSource(ctx context.Context, spec SourceSpec, c *SourceClient, worker *CloudflareRules, forward *CloudflareForwardRules, in store.SetupVerificationChecksInput) []store.SetupVerificationCheckObservation {
	access := verificationSourceCheck("source-access", "authorization", in)
	status := verificationSourceCheck("source-status", "source", in)
	route := verificationSourceCheck("source-route", "source", in)
	provider := verificationSourceCheck("provider-route", "source", in)
	finish := func() []store.SetupVerificationCheckObservation {
		return []store.SetupVerificationCheckObservation{access, status, route, provider}
	}
	if !verificationSourceExact(c, spec, in) {
		for _, x := range []*store.SetupVerificationCheckObservation{&access, &status, &route, &provider} {
			x.State = "failed"
			x.Reason = "source-config-mismatch"
		}
		return finish()
	}
	if spec.Mode != "active" {
		for _, x := range []*store.SetupVerificationCheckObservation{&access, &status, &route, &provider} {
			x.State = "failed"
			x.Reason = "source-draining"
		}
		return finish()
	}
	actual, e := c.Status(ctx)
	access.CheckedAt = time.Now().UTC()
	status.CheckedAt = access.CheckedAt
	if e != nil {
		access.State, access.Reason = verificationSourceError(e, false)
		status.State, status.Reason = access.State, access.Reason
		return finish()
	}
	access.State, access.Reason = "passed", "source-access-observed"
	status.CapacityBytes = &actual.CapacityBytes
	status.UsedBytes = &actual.UsedBytes
	expectedNotifications := "unconfigured"
	if spec.Notifications {
		expectedNotifications = "configured"
	}
	expectedForward := ""
	if spec.CloudflareForward != nil {
		expectedForward = spec.CloudflareForward.Domain
	}
	if actual.CapacityBytes != spec.CapacityBytes || actual.DeliveredDays != spec.DeliveredDays || actual.Notifications != expectedNotifications || actual.ForwardDomain != expectedForward {
		status.State, status.Reason = "failed", "source-config-mismatch"
	} else if actual.UsedBytes == actual.CapacityBytes || actual.PendingReservations == 64 || actual.PressureScan || actual.Alert != nil {
		status.State, status.Reason = "failed", "source-storage-pressure"
	} else {
		status.State, status.Reason = "passed", "source-status-observed"
	}
	route.StartedAt = time.Now().UTC()
	routes, e := c.ReadRoutes(ctx)
	route.CheckedAt = time.Now().UTC()
	if e != nil {
		route.State, route.Reason = verificationSourceError(e, false)
		return finish()
	}
	route.RouteRevision = &routes.Revision
	if !verificationRouteExact(routes, in) {
		route.State, route.Reason = "failed", "source-route-mismatch"
		if in.Route.BindingID == "" || !in.Route.Known {
			route.Reason = "source-route-missing"
		}
		return finish()
	}
	route.State, route.Reason = "passed", "source-route-observed"
	provider.StartedAt = time.Now().UTC()
	e = readVerificationProvider(ctx, spec, worker, forward, in)
	provider.CheckedAt = time.Now().UTC()
	if errors.Is(e, errVerificationProviderUnrecorded) {
		provider.State, provider.Reason = "unknown", "provider-route-unrecorded"
	} else if errors.Is(e, errVerificationProviderNotSelected) {
		provider.State, provider.Reason = "not-applicable", "provider-route-not-selected"
	} else if e != nil {
		provider.State, provider.Reason = verificationSourceError(e, true)
	} else {
		provider.State, provider.Reason = "passed", "provider-route-observed"
	}
	return finish()
}

var errVerificationProviderUnrecorded = errors.New("mail verification provider ownership unrecorded")
var errVerificationProviderNotSelected = errors.New("mail verification provider not selected")

// Public rules require BOTH exact current provider reads and existing durable
// ownership. A matching name or HTTP200 cannot adopt an unknown provider object.
func readVerificationProvider(ctx context.Context, spec SourceSpec, worker *CloudflareRules, forward *CloudflareForwardRules, in store.SetupVerificationChecksInput) error {
	q := in.Route
	selected := Route{Address: in.Target.Address, MailboxID: in.Target.MailboxID, OwnerAnchor: in.Owner, ClaimVersion: in.Target.ClaimVersion}
	if spec.Cloudflare != nil {
		if worker == nil || worker.source == nil || worker.source.cfg.ID != spec.ID || worker.source.cfg.Generation != spec.Generation || worker.zone != spec.Cloudflare.ZoneID || worker.worker != spec.Cloudflare.Worker {
			return ErrConfiguration
		}
		if q.Worker != spec.Cloudflare.Worker || !cloudflareID.MatchString(q.WorkerRuleID) || len(q.WorkerFingerprint) != 64 {
			return errVerificationProviderUnrecorded
		}
		rows, e := worker.List(ctx)
		if e != nil {
			return e
		}
		match := ""
		for _, r := range rows {
			if !r.Enabled {
				continue
			}
			// Unknown/wildcard matchers could compete for the target. Do not turn a
			// partially understood provider ruleset into a positive routing proof.
			if len(r.Matchers) != 1 || r.Matchers[0].Type != "literal" || r.Matchers[0].Field != "to" {
				return ErrRuleConflict
			}
			if strings.EqualFold(r.Matchers[0].Value, selected.Address) {
				if match != "" || !worker.owns(r) || r.Matchers[0].Value != selected.Address || r.ID != q.WorkerRuleID || ruleFact(r).Fingerprint != q.WorkerFingerprint {
					return ErrRuleConflict
				}
				match = r.ID
			}
		}
		if match == "" {
			return ErrGone
		}
		actual, e := worker.Read(ctx, match)
		if e != nil {
			return e
		}
		if !actual.Enabled || !worker.owns(actual) || actual.Matchers[0].Value != selected.Address || ruleFact(actual).Fingerprint != q.WorkerFingerprint {
			return ErrRuleConflict
		}
		return nil
	}
	if spec.CloudflareForward != nil {
		cfg := spec.CloudflareForward
		if forward == nil || forward.rules == nil || forward.rules.source == nil || forward.rules.source.cfg.ID != spec.ID || forward.rules.source.cfg.Generation != spec.Generation || forward.account != cfg.AccountID || forward.rules.zone != cfg.ZoneID || forward.domain != cfg.Domain {
			return ErrConfiguration
		}
		if q.ForwardAccount != cfg.AccountID || q.ForwardZone != cfg.ZoneID || q.ForwardDomain != cfg.Domain || !cloudflareID.MatchString(q.ForwardDestinationID) || !cloudflareID.MatchString(q.ForwardRuleID) || len(q.ForwardFingerprint) != 64 {
			return errVerificationProviderUnrecorded
		}
		found, e := forward.Inspect(ctx, []Route{selected})
		if e != nil {
			return e
		}
		r, ok := found[selected.Address]
		if !ok {
			return ErrGone
		}
		if !r.Enabled || r.ID != q.ForwardRuleID || ruleFact(r).Fingerprint != q.ForwardFingerprint {
			return ErrRuleConflict
		}
		if e = forward.VerifyDestination(ctx, q.ForwardDestinationID, selected); e != nil {
			return e
		}
		actual, e := forward.Read(ctx, q.ForwardRuleID, selected)
		if e != nil {
			return e
		}
		if !actual.Enabled || ruleFact(actual).Fingerprint != q.ForwardFingerprint {
			return ErrRuleConflict
		}
		return nil
	}
	if spec.Provider == "cloud-relay" {
		return errVerificationProviderNotSelected
	}
	return ErrConfiguration
}
