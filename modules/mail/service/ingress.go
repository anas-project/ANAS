package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/anas-project/ANAS/modules/mail/dms"
	"github.com/anas-project/ANAS/modules/mail/ingress"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
	"github.com/anas-project/ANAS/modules/mail/store"
)

const ingressDirectory = "/var/lib/anas-mail-ingress"

// Direct VPS publication requires an explicit, independently verified MX
// cutover. Preparing its routes alone is not evidence that mail reaches it.
var errDirectCutoverPending = errors.New("direct-vps-mx-cutover-unconfirmed")

// A maintenance selection is waiting for a separate explicit switch step.
// It permits only the existing local DMS projection confirmation path.
var errIngressSwitchPending = errors.New("explicit-switch-pending")

type ingressEntry struct {
	client   *ingress.SourceClient
	consumer *ingress.Consumer
	wake     chan struct{}
	spec     ingress.SourceSpec
	routes   *ingress.RouteSync
	public   *ingress.CloudflareRuleSync
	forward  interface {
		Synchronize(context.Context, []ingress.Route) error
	}
	forwardReader  *ingress.CloudflareForwardRules
	publicObserver *ingress.PublicIngressObserver
}

type ingressRuntime struct {
	entries         map[string]ingressEntry
	notification    http.Handler
	cancel          context.CancelFunc
	workers         sync.WaitGroup
	store           store.Store
	syncMu          sync.Mutex
	publicationMu   sync.Mutex
	publicationHost ingressPublicationHost
	directPolicy    *sourceproof.DirectPolicy
	directNative    *dms.Client
	cutoverReady    bool
}

// forwardPublicPending is returned only after every source's local route has
// been read back and all other public checks succeeded. It separates a locally
// usable mailbox from unverified public delivery; it is never public readiness.
type activationSourcePending struct{ cause error }

func (activationSourcePending) Error() string   { return "mail-source-activation-pending" }
func (e activationSourcePending) Unwrap() error { return e.cause }

// This permits only a real local DMS/directory projection confirmation. It says
// nothing about a source binding, public rule, enabled state or delivery.
func onlyActivationSourcePending(e error) bool {
	if pending, ok := e.(activationSourcePending); ok {
		return pending.cause == nil || onlyForwardPending(pending.cause)
	}
	if one, ok := e.(interface{ Unwrap() error }); ok {
		return onlyActivationSourcePending(one.Unwrap())
	}
	return false
}

type forwardPublicPending struct{ cause error }

func (e forwardPublicPending) Error() string { return "mail-forward-public-pending" }
func (e forwardPublicPending) Unwrap() error { return e.cause }

func onlyForwardPending(err error) bool {
	if err == ingress.ErrDestinationPending || err == ingress.ErrForwardBatchPending || err == errIngressSwitchPending {
		return true
	}
	if err == nil {
		return false
	}
	if multiple, ok := err.(interface{ Unwrap() []error }); ok {
		children := multiple.Unwrap()
		if len(children) == 0 {
			return false
		}
		for _, child := range children {
			if !onlyForwardPending(child) {
				return false
			}
		}
		return true
	}
	if single, ok := err.(interface{ Unwrap() error }); ok {
		return onlyForwardPending(single.Unwrap())
	}
	return false
}

func prepareIngress(cfg loginConfig, data store.Store, native *dms.Client) (*ingressRuntime, error) {
	if ingress.ValidateCapacity(cfg.Sources, cfg.IngressCapacityBytes) != nil {
		return nil, errors.New("mail source total capacity invalid")
	}
	if cfg.NativeInbound != nil && cfg.NativeInbound.ReceivingMode == "direct" && len(cfg.Sources) != 0 {
		return nil, errors.New("mail direct declaration conflicts with cloud sources")
	}
	if len(cfg.Sources) == 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if e := data.ReserveIngressSources(ctx, cfg.IngressCapacityBytes, nil); e != nil {
			return nil, errors.New("mail source reservation unconfirmed")
		}
		if cfg.NativeInbound != nil && cfg.NativeInbound.ReceivingMode == "direct" {
			policy, err := nativeDirectPolicy(cfg.NativeInbound)
			if err != nil || native == nil {
				return nil, errSetupDirect
			}
			return &ingressRuntime{entries: map[string]ingressEntry{}, store: data, directPolicy: &policy, directNative: native}, nil
		}
		return nil, nil
	}
	if native == nil || ingress.ValidateSources(cfg.Sources, nil) != nil {
		return nil, errors.New("mail source binding invalid")
	}
	ca, e := os.ReadFile(cfg.CAFile)
	if e != nil || len(ca) > 4<<20 {
		return nil, errors.New("mail source trust unavailable")
	}
	if e = prepareIngressStorage(); e != nil {
		return nil, e
	}
	runtime := &ingressRuntime{entries: map[string]ingressEntry{}, store: data}
	keys := map[string]ingress.NotificationSource{}
	for _, source := range cfg.Sources {
		clientConfig := source.ClientConfig(ca)
		clientConfig.RetryStore = data
		client, e := ingress.NewSourceClient(clientConfig)
		if e != nil {
			runtime.close()
			return nil, errors.New("mail source binding invalid")
		}
		entry := ingressEntry{client: client, wake: make(chan struct{}, 1), consumer: &ingress.Consumer{Ledger: data, Source: client, Native: native, Directory: filepath.Join(ingressDirectory, source.ID), SourceID: source.ID, Generation: source.Generation}}
		entry.spec = source.SourceSpec
		entry.routes = &ingress.RouteSync{Ledger: data, Source: client, ID: source.ID, Generation: source.Generation}
		if source.Cloudflare != nil {
			rules, e := ingress.NewCloudflareRules(client, source.Cloudflare.ZoneID, source.Cloudflare.Worker, source.Credentials.Routing)
			if e != nil {
				client.Close()
				runtime.close()
				return nil, errors.New("mail public routing binding invalid")
			}
			entry.public = &ingress.CloudflareRuleSync{Ledger: data, Client: rules}
		}
		if source.CloudflareForward != nil {
			rules, e := ingress.NewCloudflareForwardRules(client, source.CloudflareForward.AccountID, source.CloudflareForward.ZoneID, source.CloudflareForward.Domain, source.Credentials.Destination, source.Credentials.Routing)
			if e != nil {
				client.Close()
				runtime.close()
				return nil, errors.New("mail forwarding binding invalid")
			}
			entry.forward = &ingress.ForwardSync{Ledger: data, Client: rules}
			entry.forwardReader = rules
		}
		observer, e := ingress.NewPublicIngressObserver(source, cfg.URL)
		if e != nil {
			client.Close()
			runtime.close()
			return nil, errors.New("mail public observation binding invalid")
		}
		entry.publicObserver = observer
		runtime.entries[source.ID] = entry
		if source.Notifications {
			keys[source.ID] = ingress.NotificationSource{Generation: source.Generation, Secret: source.Credentials.Notification}
		}
	}
	reservations := make([]store.IngressReservation, 0, len(cfg.Sources))
	for _, source := range cfg.Sources {
		reservations = append(reservations, source.SourceSpec.Reservation())
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	err := data.ReserveIngressSources(ctx, cfg.IngressCapacityBytes, reservations)
	cancel()
	if err != nil {
		runtime.close()
		return nil, errors.New("mail source reservation unconfirmed")
	}
	// Record only the exact public structure of the already deployed runtime.
	// This does not install a source, change ConfigService, or authorize a cutover.
	cutoverSources, err := ingressSwitchSourceSpecs(runtime)
	if err != nil {
		runtime.close()
		return nil, errors.New("mail source cutover structure unavailable")
	}
	cutoverCtx, cutoverCancel := context.WithTimeout(context.Background(), 3*time.Second)
	err = data.ConfigureIngressCutoverSources(cutoverCtx, cutoverSources)
	cutoverCancel()
	if err != nil {
		runtime.close()
		return nil, errors.New("mail source cutover structure unconfirmed")
	}
	if len(keys) > 0 {
		runtime.notification = ingress.NotificationHandler{Store: data, Sources: keys, Origin: cfg.URL, Wake: func(source string) {
			if entry, ok := runtime.entries[source]; ok {
				select {
				case entry.wake <- struct{}{}:
				default:
				}
			}
		}}
	}
	return runtime, nil
}

func (r *ingressRuntime) Synchronize(ctx context.Context, ready map[string]string) error {
	if r == nil {
		return nil
	}
	r.syncMu.Lock()
	defer r.syncMu.Unlock()
	// This compatibility field is no longer evidence of an inferred cutover.
	// Only explicit durable request/step results describe switch completion.
	r.cutoverReady = false
	ordered := make([]ingressEntry, 0, len(r.entries))
	for _, entry := range r.entries {
		ordered = append(ordered, entry)
	}
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].spec.ID < ordered[j].spec.ID })
	var stagedPending bool
	var failures []error
	admitted := make([]ingressEntry, 0, len(ordered))
	for _, entry := range ordered {
		allowed, e := r.store.IngressNormalPublicationAllowed(ctx, entry.spec.ID, entry.spec.Generation)
		if e != nil {
			return e
		}
		if allowed {
			admitted = append(admitted, entry)
			continue
		}
		policy, e := r.store.IngressPublicationPolicy(ctx, entry.spec.ID, entry.spec.Generation)
		if e != nil {
			return e
		}
		// A Core apply or restart ends an activated source's publication probe
		// for good. Such a source keeps receiving its confirmed claims (intake
		// rechecks each claim) but neither publishes nor withdraws routes until
		// it is verified again; it pauses only itself, never every mailbox.
		// A draining source is never verified again, so its pause is not a
		// pending dependency; an active one stays pending re-verification.
		if policy == "activated" && entry.spec.Mode == "draining" {
			continue
		}
		if policy == "staged" || policy == "activated" {
			stagedPending = true
		} else {
			failures = append(failures, store.ErrIngressActivationRequired)
		}
	}
	// A staged replacement does not suppress maintenance or genuine safety
	// withdrawal of an independently admitted old source. E owns staged canary
	// changes and already-accepted messages continue in their original consumer.
	ordered = admitted
	desired := map[string]store.IngressNormalRoutes{}
	for _, entry := range ordered {
		if entry.client == nil || entry.routes == nil {
			return errors.New("mail source routing binding missing")
		}
		source, e := ingressSwitchSourceSpec(entry.spec)
		if e != nil {
			return e
		}
		actual, e := entry.client.ReadRoutes(ctx)
		if e != nil {
			return e
		}
		open := []store.IngressRoute{}
		for _, binding := range actual.Bindings {
			if binding.ClosedSequence == nil {
				open = append(open, binding.Route)
			}
		}
		selection, e := r.store.IngressNormalRouteSelection(ctx, source, ready, open)
		if e != nil {
			return e
		}
		desired[entry.spec.ID] = selection
	}
	// No replacement readiness probe, Prepare, preflight, destination creation,
	// or cutover claim can be inferred from source modes/configuration here.
	for _, entry := range ordered {
		if entry.spec.Provider == "cloud-relay" {
			if e := entry.client.CheckRelayMode(ctx, entry.spec); e != nil {
				return e
			}
		}
		if e := entry.routes.Synchronize(ctx, desired[entry.spec.ID].Local, ready); e != nil {
			return e
		}
	}
	var pending []error
	for _, entry := range ordered {
		selection := desired[entry.spec.ID]
		// A held public set must not conceal a malformed provider binding.
		if entry.forward != nil && entry.spec.CloudflareForward == nil {
			failures = append(failures, errors.New("mail forwarding binding missing"))
			continue
		}
		if selection.LocalPending {
			pending = append(pending, errIngressSwitchPending)
		}
		if selection.PublicHeld && (entry.public != nil || entry.forward != nil) {
			// Generic provider synchronization consumes a whole desired set.
			// A smaller subset would mean deletion, not mere observation.
			pending = append(pending, errIngressSwitchPending)
			continue
		}
		if entry.forward != nil {
			if e := entry.forward.Synchronize(ctx, selection.Public); e != nil {
				if onlyForwardPending(e) {
					pending = append(pending, e)
				} else {
					failures = append(failures, e)
				}
			}
			continue
		}
		if entry.public == nil {
			if entry.spec.Provider == "cloud-relay" && entry.spec.Cloudflare == nil && entry.spec.CloudflareForward == nil {
				// Direct receiving has no Cloudflare rule. This is not proof of
				// public MX reachability, receipt, or a completed source switch.
				if e := r.store.CloudflareRuleFailure(ctx, entry.spec.ID, entry.spec.Generation, ""); e != nil {
					failures = append(failures, e)
				}
				continue
			}
			record, done := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
			_ = r.store.CloudflareRuleFailure(record, entry.spec.ID, entry.spec.Generation, "cloudflare-not-configured")
			done()
			failures = append(failures, errors.New("mail public routing binding missing"))
			continue
		}
		if e := entry.public.Synchronize(ctx, selection.Public); e != nil {
			failures = append(failures, e)
		}
	}
	if ctx.Err() != nil {
		failures = append(failures, ctx.Err())
	}
	if len(failures) > 0 {
		return errors.Join(append(failures, pending...)...)
	}
	if len(pending) > 0 {
		if stagedPending {
			return activationSourcePending{cause: errors.Join(pending...)}
		}
		return forwardPublicPending{cause: errors.Join(pending...)}
	}
	if stagedPending {
		return activationSourcePending{}
	}
	return nil
}

func sharedIngressDomain(a, b ingress.SourceSpec) bool {
	for _, domain := range a.Domains {
		for _, other := range b.Domains {
			if domain == other {
				return true
			}
		}
	}
	return false
}
func (r *ingressRuntime) start(parent context.Context) {
	if r == nil {
		return
	}
	ctx, cancel := context.WithCancel(parent)
	r.cancel = cancel
	for _, entry := range r.entries {
		r.workers.Add(1)
		go func(entry ingressEntry) { defer r.workers.Done(); _ = entry.consumer.Run(ctx, entry.wake) }(entry)
	}
}
func (r *ingressRuntime) close() {
	if r == nil {
		return
	}
	if r.cancel != nil {
		r.cancel()
	}
	done := make(chan struct{})
	go func() { r.workers.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
	}
	for _, entry := range r.entries {
		entry.client.Close()
		if entry.publicObserver != nil {
			entry.publicObserver.Close()
		}
	}
}
func withIngressNotifications(base http.Handler, runtime *ingressRuntime) http.Handler {
	if runtime == nil || runtime.notification == nil {
		return base
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/ingress/notify" {
			runtime.notification.ServeHTTP(w, r)
			return
		}
		base.ServeHTTP(w, r)
	})
}
