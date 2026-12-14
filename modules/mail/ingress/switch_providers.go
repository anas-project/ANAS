package ingress

import (
	"context"
	"errors"
	"time"

	"github.com/anas-project/ANAS/modules/mail/store"
)

func (s SwitchExecutor) applyDestination(ctx context.Context, claim store.IngressSwitchClaim, authorize SwitchAuthorize) (out store.IngressSwitchExternalResult, err error) {
	out = switchResult(claim)
	c := s.Forward
	if c == nil || c.rules == nil || c.rules.source == nil || claim.Action != "destination" || c.rules.source.cfg.ID != claim.SourceID || c.rules.source.cfg.Generation != claim.Generation {
		return out, ErrConfiguration
	}
	route := claim.Target
	var current store.ForwardDestinationIntent
	err = switchDB(ctx, func(work context.Context) error {
		var e error
		current, e = s.Store.ReadForwardDestination(work, claim.SourceID, claim.Generation, c.account, c.rules.zone, c.domain, route)
		return e
	})
	if err != nil && !errors.Is(err, store.ErrIngressIdle) {
		return out, err
	}
	existing := err == nil && current.State == "created"
	if err == nil && !existing && current.State != "prepared" {
		return out, store.ErrForwardDestinationUnknown
	}
	readStart := time.Now().UTC()
	if existing {
		if err = switchWindow(ctx, 30*time.Second, func(work context.Context) error { return c.VerifyDestination(work, current.DestinationID, route) }); err != nil {
			return out, err
		}
	} else {
		if err = switchWindow(ctx, 45*time.Second, func(work context.Context) error { return c.CheckDestinationAbsent(work, route) }); err != nil {
			return out, err
		}
	}
	readCheckedAt := time.Now().UTC()
	// This callback is never called under a provider/source/database lock.
	if err = authorize(ctx); err != nil {
		return out, err
	}
	if existing {
		receipt := switchResult(claim)
		receipt.OperationID = claim.StepID
		receipt.StartedAt = readStart
		receipt.CheckedAt = readCheckedAt
		receipt.DestinationID = current.DestinationID
		receipt.DestinationVerified = true
		if err = switchDB(ctx, func(work context.Context) error {
			return s.Store.IssueIngressSwitchExistingObservation(work, claim, receipt)
		}); err != nil {
			return out, err
		}
	} else {
		err = switchDB(ctx, func(work context.Context) error {
			var e error
			current, e = s.Store.PrepareForwardDestination(store.IngressSwitchContext(work, claim), claim.SourceID, claim.Generation, c.account, c.rules.zone, c.domain, route)
			if e != nil {
				return e
			}
			if current.State != "prepared" || current.DestinationID != "" {
				return store.ErrForwardDestinationUnknown
			}
			return s.Store.IssueForwardDestination(store.IngressSwitchContext(work, claim), current)
		})
		if err != nil {
			return out, err
		}
	}
	out.OperationID = claim.StepID
	out.StartedAt = time.Now().UTC()
	id := current.DestinationID
	if !existing {
		if err = switchWindow(ctx, 30*time.Second, func(work context.Context) error { var e error; id, e = c.createDestination(work, route); return e }); err != nil {
			return out, errors.Join(store.ErrForwardDestinationUnknown, err)
		}
		if err = switchDB(context.WithoutCancel(ctx), func(work context.Context) error { return s.Store.ConfirmForwardDestination(work, current, id) }); err != nil {
			return out, errors.Join(store.ErrForwardDestinationUnknown, err)
		}
	}
	if err = switchWindow(ctx, 30*time.Second, func(work context.Context) error { return c.VerifyDestination(work, id, route) }); err != nil {
		return out, err
	}
	out.DestinationID = id
	out.DestinationVerified = true
	out.CheckedAt = time.Now().UTC()
	return out, nil
}

func (s SwitchExecutor) applyWorker(ctx context.Context, claim store.IngressSwitchClaim, authorize SwitchAuthorize) (out store.IngressSwitchExternalResult, err error) {
	out = switchResult(claim)
	if s.Worker == nil || s.Worker.Client == nil || s.Worker.Client.source == nil || claim.Action != "target-public" && claim.Action != "close-old-public" {
		return out, ErrConfiguration
	}
	c := s.Worker.Client
	if c.source.cfg.ID != claim.SourceID || c.source.cfg.Generation != claim.Generation {
		return out, ErrConfiguration
	}
	var routes []Route
	var known []store.CloudflareRuleBinding
	if err = switchDB(ctx, func(work context.Context) error {
		var e error
		routes, e = s.Store.IngressSwitchRoutes(work, claim)
		return e
	}); err != nil {
		return out, err
	}
	if err = switchDB(ctx, func(work context.Context) error {
		var e error
		known, e = s.Store.CloudflareRuleBindings(work, claim.SourceID, claim.Generation)
		return e
	}); err != nil {
		return out, err
	}
	recorded := map[string]store.CloudflareRuleBinding{}
	for _, v := range known {
		if _, ok := recorded[v.Address]; ok {
			return out, ErrRuleConflict
		}
		recorded[v.Address] = v
	}
	wanted := map[string]bool{claim.Target.Address: true}
	closing := claim.Action == "close-old-public"
	remote := map[string]CloudflareRule{}
	var existing CloudflareRule
	var old, handed store.CloudflareRuleFact
	present := false
	readStart := time.Now().UTC()
	if closing {
		fact, ok := recorded[claim.Target.Address]
		if !ok || fact.Fact.ID == "" {
			return out, ErrRuleUnknown
		}
		readErr := switchWindow(ctx, 30*time.Second, func(work context.Context) error { var e error; existing, e = c.Read(work, fact.Fact.ID); return e })
		if readErr != nil && !errors.Is(readErr, ErrGone) {
			return out, readErr
		}
		present = readErr == nil
		if present && (!c.owns(existing) || ruleFact(existing) != fact.Fact) {
			if handed, err = s.handedOver(ctx, claim, existing); err != nil {
				return out, err
			}
			present = false
		}
	} else {
		if err = switchDB(ctx, func(work context.Context) error {
			var e error
			old, e = s.Store.IngressSwitchOldPublicRule(work, claim)
			return e
		}); err != nil {
			return out, err
		}
		if err = switchWindow(ctx, 45*time.Second, func(work context.Context) error {
			var e error
			remote, e = s.Worker.readBeside(work, wanted, old)
			return e
		}); err != nil {
			return out, err
		}
		for address, r := range remote {
			b, ok := recorded[address]
			if !ok || b.Fact.ID == "" || b.Fact != ruleFact(r) {
				return out, ErrRuleConflict
			}
		}
		existing, present = remote[claim.Target.Address]
		if present && !existing.Enabled {
			return out, ErrRuleConflict
		}
		if !present && old.ID != "" {
			if old, err = s.oldRuleStill(ctx, old, func(work context.Context, id string) (CloudflareRule, error) { return c.Read(work, id) }); err != nil {
				return out, err
			}
		}
	}
	readCheckedAt := time.Now().UTC()
	if err = authorize(ctx); err != nil {
		return out, err
	}
	if !closing && present {
		first := ruleFact(existing)
		receipt := switchResult(claim)
		receipt.OperationID = claim.StepID
		receipt.StartedAt = readStart
		receipt.CheckedAt = readCheckedAt
		receipt.Rule = &first
		if err = switchDB(ctx, func(work context.Context) error {
			return s.Store.IssueIngressSwitchExistingObservation(work, claim, receipt)
		}); err != nil {
			return out, err
		}
		out.OperationID = claim.StepID
		out.StartedAt = time.Now().UTC()
		if err = switchWindow(ctx, 45*time.Second, func(work context.Context) error {
			var e error
			remote, e = s.Worker.readBeside(work, wanted, old)
			return e
		}); err != nil {
			return out, err
		}
		out.CheckedAt = time.Now().UTC()
		last, ok := remote[claim.Target.Address]
		if !ok || !last.Enabled || ruleFact(last) != first {
			return out, ErrRuleConflict
		}
		if err = switchDB(ctx, func(work context.Context) error {
			return s.Store.ObserveCloudflareRule(work, claim.SourceID, claim.Generation, claim.Target.Address, c.worker, ruleFact(last))
		}); err != nil {
			return out, err
		}
		fact := ruleFact(last)
		out.Rule = &fact
		return out, nil
	}
	var operation store.CloudflareRuleOperation
	err = switchDB(ctx, func(work context.Context) error {
		if e := s.Store.PrepareCloudflareRules(store.IngressSwitchContext(work, claim), claim.SourceID, claim.Generation, c.worker, routes); e != nil {
			return e
		}
		var e error
		operation, e = s.Store.ClaimCloudflareRuleForAddress(work, claim.SourceID, claim.Target.Address)
		if e != nil {
			return e
		}
		if operation.State != "prepared" || operation.CutoverStepID != claim.StepID || operation.ActivationStepID != "" || operation.SourceID != claim.SourceID || operation.Generation != claim.Generation || operation.Address != claim.Target.Address {
			return ErrRuleUnknown
		}
		if closing && (operation.Action != "delete" || operation.Expected.ID == "") || !closing && (operation.Action != "create" || operation.Expected.ID != "") {
			return ErrRuleConflict
		}
		return s.Store.IssueCloudflareRule(store.IngressSwitchContext(work, claim), operation)
	})
	if err != nil {
		return out, err
	}
	out.OperationID = operation.ID
	out.StartedAt = time.Now().UTC()
	defer func() {
		if err != nil {
			_ = switchDB(context.WithoutCancel(ctx), func(work context.Context) error {
				return s.Store.ReleaseCloudflareRule(work, operation, cloudflareErrorCode(err))
			})
		}
	}()
	if closing {
		if present {
			if ruleFact(existing) != operation.Expected {
				return out, ErrRuleConflict
			}
			if err = switchWindow(ctx, 60*time.Second, func(work context.Context) error { return c.Delete(work, existing) }); err != nil && !errors.Is(err, ErrGone) {
				return out, errors.Join(ErrRuleUnknown, err)
			}
		}
		err = switchWindow(ctx, 30*time.Second, func(work context.Context) error {
			r, e := c.Read(work, operation.Expected.ID)
			if errors.Is(e, ErrGone) || e == nil && handed.ID != "" && ruleFact(r) == handed {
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
		out.CheckedAt = time.Now().UTC()
		if err = switchDB(ctx, func(work context.Context) error {
			return s.Store.ConfirmCloudflareRule(work, operation, store.CloudflareRuleFact{})
		}); err != nil {
			return out, err
		}
		fact := store.CloudflareRuleFact{}
		out.Rule = &fact
		out.Removed = true
		return out, nil
	}
	var created, actual CloudflareRule
	if err = switchWindow(ctx, 30*time.Second, func(work context.Context) error {
		var e error
		if old.ID != "" {
			created, e = c.Replace(work, old.ID, claim.Target.Address)
		} else {
			created, e = c.Create(work, claim.Target.Address)
		}
		return e
	}); err != nil {
		return out, errors.Join(ErrRuleUnknown, err)
	}
	if err = switchDB(context.WithoutCancel(ctx), func(work context.Context) error {
		return s.Store.RecordIngressSwitchRuleResponse(work, claim, operation, ruleFact(created))
	}); err != nil {
		return out, errors.Join(ErrRuleUnknown, err)
	}
	if err = switchWindow(ctx, 30*time.Second, func(work context.Context) error { var e error; actual, e = c.Read(work, created.ID); return e }); err != nil {
		return out, err
	}
	if !c.owns(actual) || !actual.Enabled || ruleFact(actual) != ruleFact(created) {
		return out, ErrRuleConflict
	}
	if err = switchDB(ctx, func(work context.Context) error {
		return s.Store.ConfirmCloudflareRule(work, operation, ruleFact(actual))
	}); err != nil {
		return out, err
	}
	if err = switchWindow(ctx, 45*time.Second, func(work context.Context) error {
		var e error
		remote, e = s.Worker.readBeside(work, wanted, old)
		return e
	}); err != nil {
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
	out.CheckedAt = time.Now().UTC()
	return out, nil
}

func (s SwitchExecutor) applyForward(ctx context.Context, claim store.IngressSwitchClaim, authorize SwitchAuthorize) (out store.IngressSwitchExternalResult, err error) {
	out = switchResult(claim)
	c := s.Forward
	if c == nil || c.rules == nil || c.rules.source == nil || claim.Action != "target-public" && claim.Action != "close-old-public" || c.rules.source.cfg.ID != claim.SourceID || c.rules.source.cfg.Generation != claim.Generation {
		return out, ErrConfiguration
	}
	route := claim.Target
	closing := claim.Action == "close-old-public"
	var destination store.ForwardDestinationIntent
	if err = switchDB(ctx, func(work context.Context) error {
		var e error
		destination, e = s.Store.ReadForwardDestination(work, claim.SourceID, claim.Generation, c.account, c.rules.zone, c.domain, route)
		return e
	}); err != nil {
		return out, err
	}
	if destination.State != "created" || destination.DestinationID == "" {
		return out, ErrDestinationPending
	}
	if !closing {
		if err = switchWindow(ctx, 30*time.Second, func(work context.Context) error { return c.VerifyDestination(work, destination.DestinationID, route) }); err != nil {
			return out, err
		}
	}
	var known []store.ForwardRuleIntent
	if err = switchDB(ctx, func(work context.Context) error {
		var e error
		known, e = s.Store.ForwardRules(work, claim.SourceID, claim.Generation, c.account, c.rules.zone, c.domain)
		return e
	}); err != nil {
		return out, err
	}
	var current store.ForwardRuleIntent
	found := false
	for _, v := range known {
		if v.Destination.BindingID == destination.BindingID {
			if found {
				return out, ErrRuleConflict
			}
			current = v
			found = true
		}
	}
	if closing {
		if !found || current.Fact.ID == "" || current.State != "created" && current.State != "removed" {
			return out, ErrRuleUnknown
		}
		var actual CloudflareRule
		var handed store.CloudflareRuleFact
		readStart := time.Now().UTC()
		readErr := switchWindow(ctx, 30*time.Second, func(work context.Context) error {
			var e error
			actual, e = c.readAny(work, current.Fact.ID)
			return e
		})
		if readErr != nil && !errors.Is(readErr, ErrGone) {
			return out, readErr
		}
		if readErr == nil && ruleFact(actual) != current.Fact {
			if handed, err = s.handedOver(ctx, claim, actual); err != nil {
				return out, err
			}
			readErr = ErrGone // the old rule no longer exists; its ID now holds the target's
		}
		if current.State == "removed" && !errors.Is(readErr, ErrGone) {
			return out, ErrRuleConflict
		}
		readCheckedAt := time.Now().UTC()
		if err = authorize(ctx); err != nil {
			return out, err
		}
		if current.State == "removed" {
			absent := store.CloudflareRuleFact{}
			receipt := switchResult(claim)
			receipt.OperationID = claim.StepID
			receipt.StartedAt = readStart
			receipt.CheckedAt = readCheckedAt
			receipt.Rule = &absent
			receipt.Removed = true
			if err = switchDB(ctx, func(work context.Context) error {
				return s.Store.IssueIngressSwitchExistingObservation(work, claim, receipt)
			}); err != nil {
				return out, err
			}
		} else {
			if err = switchDB(ctx, func(work context.Context) error {
				return s.Store.IssueForwardRuleDelete(store.IngressSwitchContext(work, claim), current)
			}); err != nil {
				return out, err
			}
		}
		out.OperationID = claim.StepID
		out.StartedAt = time.Now().UTC()
		if current.State != "removed" && readErr == nil {
			if err = switchWindow(ctx, 60*time.Second, func(work context.Context) error { return c.Delete(work, actual, route) }); err != nil && !errors.Is(err, ErrGone) {
				return out, errors.Join(ErrRuleUnknown, err)
			}
		}
		err = switchWindow(ctx, 30*time.Second, func(work context.Context) error {
			r, e := c.readAny(work, current.Fact.ID)
			if errors.Is(e, ErrGone) || e == nil && handed.ID != "" && ruleFact(r) == handed {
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
		out.CheckedAt = time.Now().UTC()
		if current.State != "removed" {
			if err = switchDB(ctx, func(work context.Context) error { return s.Store.ConfirmForwardRuleDelete(work, current) }); err != nil {
				return out, err
			}
		}
		absent := store.CloudflareRuleFact{}
		out.Rule = &absent
		out.Removed = true
		return out, nil
	}
	var remote map[string]CloudflareRule
	var old store.CloudflareRuleFact
	if err = switchDB(ctx, func(work context.Context) error {
		var e error
		old, e = s.Store.IngressSwitchOldPublicRule(work, claim)
		return e
	}); err != nil {
		return out, err
	}
	readStart := time.Now().UTC()
	if err = switchWindow(ctx, 45*time.Second, func(work context.Context) error {
		var e error
		remote, e = c.InspectBeside(work, []Route{route}, old)
		return e
	}); err != nil {
		return out, err
	}
	readCheckedAt := time.Now().UTC()
	actual, present := remote[route.Address]
	existing := found && current.State == "created"
	if existing {
		if !present || !actual.Enabled || ruleFact(actual) != current.Fact {
			return out, ErrRuleConflict
		}
	} else if present || found && current.State != "prepared" {
		return out, ErrRuleUnknown
	} else if old.ID != "" {
		if old, err = s.oldRuleStill(ctx, old, c.readAny); err != nil {
			return out, err
		}
	}
	if err = authorize(ctx); err != nil {
		return out, err
	}
	if existing {
		first := current.Fact
		receipt := switchResult(claim)
		receipt.OperationID = claim.StepID
		receipt.StartedAt = readStart
		receipt.CheckedAt = readCheckedAt
		receipt.Rule = &first
		if err = switchDB(ctx, func(work context.Context) error {
			return s.Store.IssueIngressSwitchExistingObservation(work, claim, receipt)
		}); err != nil {
			return out, err
		}
		out.OperationID = claim.StepID
		out.StartedAt = time.Now().UTC()
		if err = switchWindow(ctx, 45*time.Second, func(work context.Context) error {
			var e error
			remote, e = c.InspectBeside(work, []Route{route}, old)
			return e
		}); err != nil {
			return out, err
		}
		last, ok := remote[route.Address]
		if !ok || !last.Enabled || ruleFact(last) != first {
			return out, ErrRuleConflict
		}
		fact := ruleFact(last)
		out.Rule = &fact
		out.CheckedAt = time.Now().UTC()
		return out, nil
	}
	err = switchDB(ctx, func(work context.Context) error {
		var e error
		current, e = s.Store.PrepareForwardRule(store.IngressSwitchContext(work, claim), destination)
		if e != nil {
			return e
		}
		if current.State != "prepared" {
			return ErrRuleUnknown
		}
		return s.Store.IssueForwardRuleCreate(store.IngressSwitchContext(work, claim), current)
	})
	if err != nil {
		return out, err
	}
	out.OperationID = claim.StepID
	out.StartedAt = time.Now().UTC()
	var created CloudflareRule
	if err = switchWindow(ctx, 30*time.Second, func(work context.Context) error {
		var e error
		if old.ID != "" {
			created, e = c.replaceRule(work, old.ID, route)
		} else {
			created, e = c.createRule(work, route)
		}
		return e
	}); err != nil {
		return out, errors.Join(ErrRuleUnknown, err)
	}
	if err = switchDB(context.WithoutCancel(ctx), func(work context.Context) error {
		return s.Store.RecordForwardRuleResponse(work, current, ruleFact(created))
	}); err != nil {
		return out, errors.Join(ErrRuleUnknown, err)
	}
	if err = switchWindow(ctx, 30*time.Second, func(work context.Context) error { var e error; actual, e = c.Read(work, created.ID, route); return e }); err != nil {
		return out, err
	}
	if !actual.Enabled || ruleFact(actual) != ruleFact(created) {
		return out, ErrRuleConflict
	}
	if err = switchDB(ctx, func(work context.Context) error {
		return s.Store.ConfirmForwardRuleCreate(work, current, ruleFact(actual))
	}); err != nil {
		return out, err
	}
	if err = switchWindow(ctx, 45*time.Second, func(work context.Context) error {
		var e error
		remote, e = c.InspectBeside(work, []Route{route}, old)
		return e
	}); err != nil {
		return out, err
	}
	last, ok := remote[route.Address]
	if !ok || !last.Enabled || ruleFact(last) != ruleFact(actual) {
		return out, ErrRuleConflict
	}
	fact := ruleFact(last)
	out.Rule = &fact
	out.CheckedAt = time.Now().UTC()
	return out, nil
}

// oldRuleStill reads the old source's recorded rule by ID before target-public
// hands it over. It returns the fact to replace, or an empty fact when the rule
// is already gone (then the target creates its own rule). A changed rule is a
// conflict: only the exact recorded old rule may be rewritten.
func (s SwitchExecutor) oldRuleStill(ctx context.Context, old store.CloudflareRuleFact, read func(context.Context, string) (CloudflareRule, error)) (store.CloudflareRuleFact, error) {
	var r CloudflareRule
	err := switchWindow(ctx, 30*time.Second, func(work context.Context) error { var e error; r, e = read(work, old.ID); return e })
	if errors.Is(err, ErrGone) {
		return store.CloudflareRuleFact{}, nil
	}
	if err != nil {
		return old, err
	}
	if !r.Enabled || ruleFact(r) != old {
		return old, ErrRuleConflict
	}
	return old, nil
}

// handedOver accepts a close-old-public rule whose ID now holds exactly the
// target source's confirmed rule: target-public rewrote it in place. Anything
// else at that ID is a conflict.
func (s SwitchExecutor) handedOver(ctx context.Context, claim store.IngressSwitchClaim, actual CloudflareRule) (store.CloudflareRuleFact, error) {
	if claim.Action != "close-old-public" || claim.SourceID != claim.FromSource || claim.TargetSource == claim.FromSource {
		return store.CloudflareRuleFact{}, ErrRuleConflict
	}
	var handed store.CloudflareRuleFact
	if err := switchDB(ctx, func(work context.Context) error {
		var e error
		handed, e = s.Store.IngressSwitchHandedRule(work, claim.TargetSource, claim.TargetGeneration, claim.Target.Address)
		return e
	}); err != nil {
		return handed, err
	}
	if handed.ID == "" || handed.ID != actual.ID || ruleFact(actual) != handed {
		return store.CloudflareRuleFact{}, ErrRuleConflict
	}
	return handed, nil
}
