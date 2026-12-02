package ingress

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/anas-project/ANAS/modules/mail/store"
)

type ActivationAuthorize func(context.Context) error

func activationWindow(ctx context.Context, d time.Duration, f func(context.Context) error) error {
	work, done := context.WithTimeout(ctx, d)
	defer done()
	return f(work)
}
func activationDB(ctx context.Context, f func(context.Context) error) error {
	return activationWindow(ctx, 3*time.Second, f)
}

// Waiting for the existing Worker synchronizer is a separate three-second
// activation atom. It does not change ordinary background locking or grant a
// new permission; a canceled request never waits for an unbounded Lock.
func activationLock(ctx context.Context, mu *sync.Mutex) error {
	work, done := context.WithTimeout(ctx, 3*time.Second)
	defer done()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		if err := work.Err(); err != nil {
			return err
		}
		if mu.TryLock() {
			if err := work.Err(); err != nil {
				mu.Unlock()
				return err
			}
			return nil
		}
		select {
		case <-work.Done():
			return work.Err()
		case <-tick.C:
		}
	}
}

func activationResult(c store.SetupVerificationInboundClaim) store.IngressActivationExternalResult {
	return store.IngressActivationExternalResult{SourceID: c.SourceID, Generation: c.Generation, Action: c.Action, Address: c.Target.Address, StartedAt: time.Now().UTC()}
}
func activationRoute(c store.SetupVerificationInboundClaim) Route {
	return Route{Address: c.Target.Address, MailboxID: c.Target.MailboxID, OwnerAnchor: c.Owner, ClaimVersion: c.Target.ClaimVersion}
}

// Exactly one source CAS may be issued. Its original operation and expected
// revision are durable before POST; unknown outcomes only use read-only recovery.
func (c *SourceClient) ApplyActivationRoutes(ctx context.Context, ledger RouteLedger, claim store.SetupVerificationInboundClaim, routes []Route, authorize ActivationAuthorize) (out store.IngressActivationExternalResult, err error) {
	out = activationResult(claim)
	defer func() { out.CheckedAt = time.Now().UTC() }()
	if c == nil || ledger == nil || authorize == nil || claim.SourceID != c.cfg.ID || claim.Generation != c.cfg.Generation || claim.Action != "source-route" && claim.Action != "close-source-route" {
		return out, ErrConfiguration
	}
	var remote RouteState
	err = activationWindow(ctx, 30*time.Second, func(work context.Context) error { var e error; remote, e = c.ReadRoutes(work); return e })
	if err != nil {
		return out, err
	}
	if err = activationDB(ctx, func(work context.Context) error { return ledger.ObserveSourceRoutes(work, routeResult(remote)) }); err != nil {
		return out, err
	}
	if err = authorize(ctx); err != nil {
		return out, err
	}
	var op store.IngressRouteOperation
	err = activationDB(ctx, func(work context.Context) error {
		var e error
		op, e = ledger.StageSourceRoutes(work, c.cfg.ID, c.cfg.Generation, routes, nil)
		if e != nil {
			return e
		}
		if op.State == "issued" {
			return ErrRuleUnknown
		}
		if op.State != "confirmed" {
			return ledger.IssueSourceRoutes(work, op)
		}
		return nil
	})
	if err != nil {
		return out, err
	}
	if op.State != "confirmed" {
		err = activationWindow(ctx, 30*time.Second, func(work context.Context) error {
			var e error
			remote, e = c.ReplaceRoutes(work, op.ExpectedRevision, op.ID, op.Routes)
			return e
		})
		if err != nil {
			_ = activationDB(context.WithoutCancel(ctx), func(work context.Context) error {
				return ledger.SourceRoutesFailed(work, op, "source-write-unconfirmed")
			})
			return out, errors.Join(ErrRuleUnknown, err)
		}
	}
	err = activationWindow(ctx, 30*time.Second, func(work context.Context) error { var e error; remote, e = c.ReadRoutes(work); return e })
	if err != nil {
		return out, err
	}
	if remote.Fingerprint != op.Fingerprint || op.State != "confirmed" && (remote.OperationID != op.ID || remote.Revision != op.ExpectedRevision+1) {
		return out, ErrIdentity
	}
	if err = activationDB(ctx, func(work context.Context) error { return ledger.ObserveSourceRoutes(work, routeResult(remote)) }); err != nil {
		return out, err
	}
	actual := routeResult(remote)
	out.Source = &actual
	out.Preserved = claim.Action == "close-source-route" && !claim.SourceIntroduced
	return out, nil
}

type activationWorkerLedger interface {
	CloudflareRuleLedger
	ClaimCloudflareRuleForAddress(context.Context, string, string) (store.CloudflareRuleOperation, error)
	RecordIngressActivationRuleResponse(context.Context, store.SetupVerificationInboundClaim, store.CloudflareRuleOperation, store.CloudflareRuleFact) error
	IngressActivationRuleResponse(context.Context, store.SetupVerificationInboundClaim) (string, store.CloudflareRuleFact, error)
}

// This selected operation does not run Synchronize's20-item loop. Both full
// lists retain45s aggregate bounds and ordinary strict ownership parsing.
func (s *CloudflareRuleSync) ApplyActivationRule(ctx context.Context, ledger activationWorkerLedger, claim store.SetupVerificationInboundClaim, routes []Route, authorize ActivationAuthorize) (out store.IngressActivationExternalResult, err error) {
	out = activationResult(claim)
	defer func() { out.CheckedAt = time.Now().UTC() }()
	if s == nil || s.Client == nil || ledger == nil || authorize == nil {
		return out, ErrConfiguration
	}
	if err = activationLock(ctx, &s.mu); err != nil {
		return out, err
	}
	defer s.mu.Unlock()
	c := s.Client
	if claim.SourceID != c.source.cfg.ID || claim.Generation != c.source.cfg.Generation || claim.Action != "public-rule" && claim.Action != "close-public-rule" {
		return out, ErrConfiguration
	}
	wanted := map[string]bool{claim.Target.Address: true}
	remote := map[string]CloudflareRule{}
	var known []store.CloudflareRuleBinding
	e := activationDB(ctx, func(work context.Context) error {
		var e error
		known, e = ledger.CloudflareRuleBindings(work, claim.SourceID, claim.Generation)
		return e
	})
	if e != nil {
		return out, e
	}
	recorded := map[string]store.CloudflareRuleBinding{}
	for _, b := range known {
		recorded[b.Address] = b
	}
	closing := claim.Action == "close-public-rule"
	var existing CloudflareRule
	present := false
	if closing {
		fact, ok := recorded[claim.Target.Address]
		if !ok || fact.Fact.ID == "" {
			return out, ErrRuleUnknown
		}
		readErr := activationWindow(ctx, 30*time.Second, func(work context.Context) error { var e error; existing, e = c.Read(work, fact.Fact.ID); return e })
		if readErr != nil && !errors.Is(readErr, ErrGone) {
			return out, readErr
		}
		present = readErr == nil
		if present && (!c.owns(existing) || ruleFact(existing) != fact.Fact) {
			return out, ErrRuleConflict
		}
	} else {
		err = activationWindow(ctx, 45*time.Second, func(work context.Context) error { var e error; remote, e = s.read(work, wanted); return e })
		if err != nil {
			return out, err
		}
		for address, r := range remote {
			b, ok := recorded[address]
			if !ok || b.Fact.ID == "" || b.Fact != ruleFact(r) {
				return out, ErrRuleConflict
			}
		}
		existing, present = remote[claim.Target.Address]
	}
	if closing && !claim.PublicIntroduced {
		if !present {
			return out, ErrRuleConflict
		}
		if err = authorize(ctx); err != nil {
			return out, err
		}
		var actual CloudflareRule
		err = activationWindow(ctx, 30*time.Second, func(work context.Context) error { var e error; actual, e = c.Read(work, existing.ID); return e })
		if err != nil {
			return out, err
		}
		if !c.owns(actual) || ruleFact(actual) != ruleFact(existing) {
			return out, ErrRuleConflict
		}
		fact := ruleFact(actual)
		out.Rule = &fact
		out.Preserved = true
		return out, nil
	}
	if !closing && present {
		if err = authorize(ctx); err != nil {
			return out, err
		}
		err = activationWindow(ctx, 45*time.Second, func(work context.Context) error { var e error; remote, e = s.read(work, wanted); return e })
		if err != nil {
			return out, err
		}
		actual, ok := remote[claim.Target.Address]
		if !ok || !actual.Enabled || ruleFact(actual) != ruleFact(existing) {
			return out, ErrRuleConflict
		}
		if err = activationDB(ctx, func(work context.Context) error {
			return ledger.ObserveCloudflareRule(work, claim.SourceID, claim.Generation, claim.Target.Address, c.worker, ruleFact(actual))
		}); err != nil {
			return out, err
		}
		fact := ruleFact(actual)
		out.Rule = &fact
		return out, nil
	}
	if err = authorize(ctx); err != nil {
		return out, err
	}
	var operation store.CloudflareRuleOperation
	err = activationDB(ctx, func(work context.Context) error {
		if e := ledger.PrepareCloudflareRules(work, claim.SourceID, claim.Generation, c.worker, routes); e != nil {
			return e
		}
		var e error
		operation, e = ledger.ClaimCloudflareRuleForAddress(work, claim.SourceID, claim.Target.Address)
		if e != nil {
			return e
		}
		if operation.State != "prepared" {
			return ErrRuleUnknown
		}
		return ledger.IssueCloudflareRule(work, operation)
	})
	if err != nil {
		return out, err
	}
	defer func() {
		if err != nil {
			_ = activationDB(context.WithoutCancel(ctx), func(work context.Context) error {
				return ledger.ReleaseCloudflareRule(work, operation, cloudflareErrorCode(err))
			})
		}
	}()
	if closing {
		if operation.Action != "delete" || operation.Expected.ID == "" {
			return out, ErrRuleConflict
		}
		if present {
			if ruleFact(existing) != operation.Expected {
				return out, ErrRuleConflict
			}
			// Delete includes one additional exact ID read before its DELETE. Both
			// existing30s HTTP windows are preserved (60 here,240 action lease).
			if err = activationWindow(ctx, 60*time.Second, func(work context.Context) error { return c.Delete(work, existing) }); err != nil && !errors.Is(err, ErrGone) {
				return out, errors.Join(ErrRuleUnknown, err)
			}
		}
		err = activationWindow(ctx, 30*time.Second, func(work context.Context) error {
			_, e := c.Read(work, operation.Expected.ID)
			if errors.Is(e, ErrGone) {
				return nil
			}
			if e == nil {
				return ErrRuleUnknown
			}
			return e
		})
		if err != nil {
			return out, err
		}
		if err = activationDB(ctx, func(work context.Context) error {
			return ledger.ConfirmCloudflareRule(work, operation, store.CloudflareRuleFact{})
		}); err != nil {
			return out, err
		}
		fact := store.CloudflareRuleFact{}
		out.Rule = &fact
		out.Removed = true
		return out, nil
	}
	if operation.Action != "create" || present {
		return out, ErrRuleConflict
	}
	var created, actual CloudflareRule
	err = activationWindow(ctx, 30*time.Second, func(work context.Context) error {
		var e error
		created, e = c.Create(work, claim.Target.Address)
		return e
	})
	if err != nil {
		return out, errors.Join(ErrRuleUnknown, err)
	}
	if err = activationDB(context.WithoutCancel(ctx), func(work context.Context) error {
		return ledger.RecordIngressActivationRuleResponse(work, claim, operation, ruleFact(created))
	}); err != nil {
		return out, errors.Join(ErrRuleUnknown, err)
	}
	err = activationWindow(ctx, 30*time.Second, func(work context.Context) error { var e error; actual, e = c.Read(work, created.ID); return e })
	if err != nil {
		return out, err
	}
	if !c.owns(actual) || !actual.Enabled || ruleFact(actual) != ruleFact(created) {
		return out, ErrRuleConflict
	}
	if err = activationDB(ctx, func(work context.Context) error {
		return ledger.ConfirmCloudflareRule(work, operation, ruleFact(actual))
	}); err != nil {
		return out, err
	}
	err = activationWindow(ctx, 45*time.Second, func(work context.Context) error { var e error; remote, e = s.read(work, wanted); return e })
	if err != nil {
		return out, err
	}
	last, ok := remote[claim.Target.Address]
	if !ok || !last.Enabled || ruleFact(last) != ruleFact(actual) {
		return out, ErrRuleConflict
	}
	for address, r := range remote {
		if address == claim.Target.Address {
			continue
		}
		b, ok := recorded[address]
		if !ok || b.Fact != ruleFact(r) {
			return out, ErrRuleConflict
		}
	}
	fact := ruleFact(last)
	out.Rule = &fact
	return out, nil
}

type activationForwardLedger interface {
	ForwardRuleLedger
	ForwardRuleRemovalLedger
	ReadForwardDestination(context.Context, string, string, string, string, string, Route) (store.ForwardDestinationIntent, error)
	ForwardRules(context.Context, string, string, string, string, string) ([]store.ForwardRuleIntent, error)
}

func (c *CloudflareForwardRules) ApplyActivationDestination(ctx context.Context, ledger activationForwardLedger, claim store.SetupVerificationInboundClaim, authorize ActivationAuthorize) (out store.IngressActivationExternalResult, err error) {
	out = activationResult(claim)
	defer func() { out.CheckedAt = time.Now().UTC() }()
	if c == nil || ledger == nil || authorize == nil || claim.Action != "destination" || claim.SourceID != c.rules.source.cfg.ID || claim.Generation != c.rules.source.cfg.Generation {
		return out, ErrConfiguration
	}
	route := activationRoute(claim)
	var current store.ForwardDestinationIntent
	e := activationDB(ctx, func(work context.Context) error {
		var e error
		current, e = ledger.ReadForwardDestination(work, claim.SourceID, claim.Generation, c.account, c.rules.zone, c.domain, route)
		return e
	})
	if e != nil && !errors.Is(e, store.ErrIngressIdle) {
		return out, e
	}
	if e == nil && current.State == "issued" {
		return out, store.ErrForwardDestinationUnknown
	}
	if e != nil || current.State == "prepared" {
		if err = activationWindow(ctx, 45*time.Second, func(work context.Context) error { return c.CheckDestinationAbsent(work, route) }); err != nil {
			return out, err
		}
	}
	if err = authorize(ctx); err != nil {
		return out, err
	}
	err = activationDB(ctx, func(work context.Context) error {
		var e error
		current, e = ledger.PrepareForwardDestination(work, claim.SourceID, claim.Generation, c.account, c.rules.zone, c.domain, route)
		if e != nil {
			return e
		}
		if current.State == "created" {
			return nil
		}
		if current.State != "prepared" {
			return store.ErrForwardDestinationUnknown
		}
		return ledger.IssueForwardDestination(work, current)
	})
	if err != nil {
		return out, err
	}
	id := current.DestinationID
	if current.State != "created" {
		err = activationWindow(ctx, 30*time.Second, func(work context.Context) error { var e error; id, e = c.createDestination(work, route); return e })
		if err != nil {
			return out, errors.Join(store.ErrForwardDestinationUnknown, err)
		}
		if err = activationDB(context.WithoutCancel(ctx), func(work context.Context) error { return ledger.ConfirmForwardDestination(work, current, id) }); err != nil {
			return out, errors.Join(store.ErrForwardDestinationUnknown, err)
		}
	}
	if err = activationWindow(ctx, 30*time.Second, func(work context.Context) error { return c.VerifyDestination(work, id, route) }); err != nil {
		return out, err
	}
	out.DestinationID, out.DestinationVerified = id, true
	return out, nil
}

func (c *CloudflareForwardRules) ApplyActivationForward(ctx context.Context, ledger activationForwardLedger, claim store.SetupVerificationInboundClaim, authorize ActivationAuthorize) (out store.IngressActivationExternalResult, err error) {
	out = activationResult(claim)
	defer func() { out.CheckedAt = time.Now().UTC() }()
	if c == nil || ledger == nil || authorize == nil || claim.SourceID != c.rules.source.cfg.ID || claim.Generation != c.rules.source.cfg.Generation || claim.Action != "public-rule" && claim.Action != "close-public-rule" {
		return out, ErrConfiguration
	}
	route := activationRoute(claim)
	closing := claim.Action == "close-public-rule"
	var destination store.ForwardDestinationIntent
	e := activationDB(ctx, func(work context.Context) error {
		var e error
		destination, e = ledger.ReadForwardDestination(work, claim.SourceID, claim.Generation, c.account, c.rules.zone, c.domain, route)
		return e
	})
	if e != nil {
		return out, e
	}
	if destination.State != "created" || destination.DestinationID == "" {
		return out, ErrDestinationPending
	}
	if !closing {
		if err = activationWindow(ctx, 30*time.Second, func(work context.Context) error { return c.VerifyDestination(work, destination.DestinationID, route) }); err != nil {
			return out, err
		}
	}
	var known []store.ForwardRuleIntent
	e = activationDB(ctx, func(work context.Context) error {
		var e error
		known, e = ledger.ForwardRules(work, claim.SourceID, claim.Generation, c.account, c.rules.zone, c.domain)
		return e
	})
	if e != nil {
		return out, e
	}
	var current store.ForwardRuleIntent
	found := false
	for _, v := range known {
		if v.Destination.BindingID == destination.BindingID {
			current = v
			found = true
		}
	}
	if closing {
		if !found || current.Fact.ID == "" {
			return out, ErrRuleUnknown
		}
		var actual CloudflareRule
		readErr := activationWindow(ctx, 30*time.Second, func(work context.Context) error {
			var e error
			actual, e = c.Read(work, current.Fact.ID, route)
			return e
		})
		if readErr != nil && !errors.Is(readErr, ErrGone) {
			return out, readErr
		}
		if readErr == nil && ruleFact(actual) != current.Fact {
			return out, ErrRuleConflict
		}
		if err = authorize(ctx); err != nil {
			return out, err
		}
		if !claim.PublicIntroduced {
			if readErr != nil {
				return out, ErrRuleConflict
			}
			// The original rule is borrowed, never deleted. Confirm the same
			// exact fact after fresh authority; an intervening external change
			// cannot be reported as a successfully preserved original entry.
			if err = activationWindow(ctx, 30*time.Second, func(work context.Context) error {
				got, e := c.Read(work, current.Fact.ID, route)
				if e != nil {
					return e
				}
				if ruleFact(got) != current.Fact {
					return ErrRuleConflict
				}
				return nil
			}); err != nil {
				return out, err
			}
			fact := current.Fact
			out.Rule = &fact
			out.Preserved = true
			return out, nil
		}
		if current.State != "created" {
			return out, ErrRuleUnknown
		}
		if err = activationDB(ctx, func(work context.Context) error { return ledger.IssueForwardRuleDelete(work, current) }); err != nil {
			return out, err
		}
		if readErr == nil {
			if err = activationWindow(ctx, 60*time.Second, func(work context.Context) error { return c.Delete(work, actual, route) }); err != nil && !errors.Is(err, ErrGone) {
				return out, errors.Join(ErrRuleUnknown, err)
			}
		}
		err = activationWindow(ctx, 30*time.Second, func(work context.Context) error {
			_, e := c.Read(work, current.Fact.ID, route)
			if errors.Is(e, ErrGone) {
				return nil
			}
			if e == nil {
				return ErrRuleUnknown
			}
			return e
		})
		if err != nil {
			return out, err
		}
		if err = activationDB(ctx, func(work context.Context) error { return ledger.ConfirmForwardRuleDelete(work, current) }); err != nil {
			return out, err
		}
		fact := store.CloudflareRuleFact{}
		out.Rule = &fact
		out.Removed = true
		return out, nil
	}
	var remote map[string]CloudflareRule
	err = activationWindow(ctx, 45*time.Second, func(work context.Context) error { var e error; remote, e = c.Inspect(work, []Route{route}); return e })
	if err != nil {
		return out, err
	}
	actual, present := remote[route.Address]
	if found && current.State == "created" {
		if !present || !actual.Enabled || ruleFact(actual) != current.Fact {
			return out, ErrRuleConflict
		}
		if err = authorize(ctx); err != nil {
			return out, err
		}
		err = activationWindow(ctx, 45*time.Second, func(work context.Context) error { var e error; remote, e = c.Inspect(work, []Route{route}); return e })
		if err != nil {
			return out, err
		}
		last, ok := remote[route.Address]
		if !ok || !last.Enabled || ruleFact(last) != current.Fact {
			return out, ErrRuleConflict
		}
		fact := current.Fact
		out.Rule = &fact
		return out, nil
	}
	if present || found && current.State != "prepared" {
		return out, ErrRuleUnknown
	}
	if err = authorize(ctx); err != nil {
		return out, err
	}
	err = activationDB(ctx, func(work context.Context) error {
		var e error
		current, e = ledger.PrepareForwardRule(work, destination)
		if e != nil {
			return e
		}
		if current.State != "prepared" {
			return ErrRuleUnknown
		}
		return ledger.IssueForwardRuleCreate(work, current)
	})
	if err != nil {
		return out, err
	}
	var created CloudflareRule
	err = activationWindow(ctx, 30*time.Second, func(work context.Context) error { var e error; created, e = c.createRule(work, route); return e })
	if err != nil {
		return out, errors.Join(ErrRuleUnknown, err)
	}
	if err = activationDB(context.WithoutCancel(ctx), func(work context.Context) error {
		return ledger.RecordForwardRuleResponse(work, current, ruleFact(created))
	}); err != nil {
		return out, errors.Join(ErrRuleUnknown, err)
	}
	err = activationWindow(ctx, 30*time.Second, func(work context.Context) error { var e error; actual, e = c.Read(work, created.ID, route); return e })
	if err != nil {
		return out, err
	}
	if !actual.Enabled || ruleFact(actual) != ruleFact(created) {
		return out, ErrRuleConflict
	}
	if err = activationDB(ctx, func(work context.Context) error {
		return ledger.ConfirmForwardRuleCreate(work, current, ruleFact(actual))
	}); err != nil {
		return out, err
	}
	err = activationWindow(ctx, 45*time.Second, func(work context.Context) error { var e error; remote, e = c.Inspect(work, []Route{route}); return e })
	if err != nil {
		return out, err
	}
	last, present := remote[route.Address]
	if !present || !last.Enabled || ruleFact(last) != ruleFact(actual) {
		return out, ErrRuleConflict
	}
	fact := ruleFact(last)
	out.Rule = &fact
	return out, nil
}
