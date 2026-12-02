package main

import (
	"context"
	"errors"
	"reflect"
	"sort"
	"sync"
	"time"

	"github.com/anas-project/ANAS/modules/mail/dms"
	"github.com/anas-project/ANAS/modules/mail/ingress"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
	"github.com/anas-project/ANAS/modules/mail/store"
)

// Every native/source response belongs to this request and the same exact
// projection. No reconciliation, provider write, poll, claim or ACK is invoked.
func (t *addressTransferHandler) observeReceiving(ctx context.Context, m store.AddressTransferMaterial, withdrawn bool) (store.Projection, []store.VerifiedWithdrawalSource, *sourceproof.NativeReceivingEvidence, error) {
	var zero store.Projection
	if t.login == nil || t.login.nativeInbound == nil || t.login.nativeInbound.Validate() != nil {
		return zero, nil, nil, store.ErrTransferReceivingCoverage
	}
	runtime, ok := t.login.sources.(*ingressRuntime)
	if !ok || !transferReceivingRuntimeMatches(t.login.nativeInbound, runtime, t.login.dms) {
		return zero, nil, nil, errAddressTransfer
	}
	work, done := context.WithTimeout(ctx, 35*time.Second)
	defer done()
	p, e := t.data.MailboxProjection(work, m.View.Review.FromMailbox)
	if e != nil || !p.Applied || m.Proof == nil && p.Resource.Version != m.Fact.Mailbox.Version || p.Resource.DefaultAddress != m.View.Review.RemainingDefault || p.Mailbox.OwnerAnchor != m.View.Review.FromOwner {
		return zero, nil, nil, errAddressTransfer
	}
	defaultVersion := ""
	for _, a := range p.Resource.Addresses {
		if a.Address == m.View.Review.RemainingDefault && a.State == "active" && a.OperationState == "complete" {
			defaultVersion = a.Version
		}
	}
	if defaultVersion == "" {
		return zero, nil, nil, errAddressTransfer
	}
	remaining := ingress.Route{Address: m.View.Review.RemainingDefault, MailboxID: p.Mailbox.ID, OwnerAnchor: p.Mailbox.OwnerAnchor, ClaimVersion: defaultVersion}
	old := ingress.Route{Address: m.View.Review.Address, MailboxID: p.Mailbox.ID, OwnerAnchor: p.Mailbox.OwnerAnchor, ClaimVersion: m.Fact.ClaimVersion}
	out := make([]store.VerifiedWithdrawalSource, len(runtime.entries))
	failures := make([]error, len(out)+2)
	var native *sourceproof.NativeReceivingEvidence
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		read, cancel := context.WithTimeout(work, 20*time.Second)
		defer cancel()
		receipt, err := t.login.dms.Read(read, p.Mailbox.ID)
		if err != nil || !receipt.Applied || receipt.MailboxID != p.Mailbox.ID || receipt.Revision != p.Revision || receipt.Fingerprint != p.Fingerprint {
			failures[len(out)] = errAddressTransfer
		}
	}()
	wg.Add(1)
	go func() {
		defer wg.Done()
		read, cancel := context.WithTimeout(work, 20*time.Second)
		defer cancel()
		claim := m.Fact.ClaimVersion
		if m.Proof != nil {
			claim = m.Proof.FromClaimVersion
		}
		query := dms.NativeAdmissionQuery{Schema: "anas.native-admission-query/v1", OperationID: m.View.ID,
			MailboxID: p.Mailbox.ID, OwnerAnchor: p.Mailbox.OwnerAnchor, Address: m.View.Review.Address, ClaimVersion: claim,
			RemainingDefault: m.View.Review.RemainingDefault, Revision: p.Revision, Fingerprint: p.Fingerprint, Epoch: p.Epoch, Withdrawn: withdrawn}
		observation, err := t.login.dms.ReadNativeAdmission(read, query)
		if err != nil || !transferNativeObservation(t.login.nativeInbound, query, observation, time.Now().UTC()) {
			failures[len(out)+1] = store.ErrTransferReceivingCoverage
			return
		}
		native = observation.Evidence
	}()
	index := 0
	for _, entry := range runtime.entries {
		i, entry := index, entry
		index++
		wg.Add(1)
		go func() {
			defer wg.Done()
			read, cancel := context.WithTimeout(work, 30*time.Second)
			defer cancel()
			var known *store.ForwardRuleIntent
			if cfg := entry.spec.CloudflareForward; cfg != nil {
				rows, e := t.data.ForwardRules(read, entry.spec.ID, entry.spec.Generation, cfg.AccountID, cfg.ZoneID, cfg.Domain)
				if e != nil {
					failures[i] = e
					return
				}
				for _, row := range rows {
					if row.Destination.Route == remaining && row.State == "created" {
						if known != nil {
							failures[i] = errAddressTransfer
							return
						}
						copy := row
						known = &copy
					}
				}
			}
			var worker *ingress.CloudflareRules
			if entry.public != nil {
				worker = entry.public.Client
			}
			out[i], failures[i] = ingress.ReadTransferSource(read, entry.spec, entry.client, worker, entry.forwardReader, old, remaining, withdrawn, known)
		}()
	}
	wg.Wait()
	if e = errors.Join(failures...); e != nil {
		return zero, nil, nil, e
	}
	if work.Err() != nil {
		return zero, nil, nil, work.Err()
	}
	after, e := t.data.MailboxProjection(work, p.Mailbox.ID)
	if e != nil || !after.Applied || after.Revision != p.Revision || after.Fingerprint != p.Fingerprint || after.Epoch != p.Epoch {
		return zero, nil, nil, errAddressTransfer
	}
	sort.Slice(out, func(i, j int) bool { return out[i].State.SourceID < out[j].State.SourceID })
	return p, out, native, nil
}

// An empty source set is permitted only for the actual protected direct
// runtime. Neither an empty caller slice nor a missing ingress runtime proves
// the receiving mode or the identity of its authenticated native client.
func transferReceivingRuntimeMatches(c *dms.NativeInboundConfig, runtime *ingressRuntime, native *dms.Client) bool {
	if c == nil || c.Validate() != nil || runtime == nil || native == nil || len(runtime.entries) > 8 {
		return false
	}
	if c.ReceivingMode == "direct" {
		policy, err := nativeDirectPolicy(c)
		return err == nil && len(runtime.entries) == 0 && runtime.directPolicy != nil &&
			*runtime.directPolicy == policy && runtime.directNative == native
	}
	return len(runtime.entries) >= 1 && runtime.directPolicy == nil && runtime.directNative == nil
}

func transferNativeObservation(c *dms.NativeInboundConfig, q dms.NativeAdmissionQuery, o dms.NativeAdmissionObservation, now time.Time) bool {
	if c == nil || c.Validate() != nil || o.Evidence == nil || !o.TransferEligible ||
		o.SurfaceCoverage != "complete-current-postfix-generation" || o.QueueContract != "actual-fixed-recipients-retained-unknown" {
		return false
	}
	e := o.Evidence
	scope := sourceproof.NativeReceivingScope{OperationID: q.OperationID, MailboxID: q.MailboxID, OwnerAnchor: q.OwnerAnchor,
		Address: q.Address, ClaimVersion: q.ClaimVersion, RemainingDefault: q.RemainingDefault, Revision: q.Revision, Fingerprint: q.Fingerprint, Epoch: q.Epoch, Withdrawn: q.Withdrawn}
	return o.Query == q && e.Scope == scope && e.FreshAt(now) && e.Generation == c.Generation && o.Generation == e.Generation &&
		e.ConfigurationSHA256 == sourceproof.NativeConfigurationDigest(c) && o.ConfigurationSHA256 == e.ConfigurationSHA256 &&
		reflect.DeepEqual(e.Domains, c.Domains) && reflect.DeepEqual(e.Services, c.SMTPDServices) &&
		o.Sequence == e.Sequence && o.CheckedAt.Equal(e.CheckedAt) && reflect.DeepEqual(o.OriginalBindings, e.OriginalBindings) && o.RemainingDefault == e.RemainingDefault
}
