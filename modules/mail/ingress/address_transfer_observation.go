package ingress

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/anas-project/ANAS/modules/mail/store"
)

// ReadTransferSource performs exact current reads only. It does not stage,
// synchronize, adopt, modify or acknowledge a route. Direct-only publication
// has no accepted public-rule proof here and remains explicitly unsupported.
func ReadTransferSource(ctx context.Context, spec SourceSpec, c *SourceClient, worker *CloudflareRules, forward *CloudflareForwardRules, old, remaining Route, withdrawn bool, known *store.ForwardRuleIntent) (store.VerifiedWithdrawalSource, error) {
	var out store.VerifiedWithdrawalSource
	if c == nil || c.cfg.ID != spec.ID || c.cfg.Generation != spec.Generation || c.cfg.Origin != spec.Origin || spec.Cloudflare == nil && spec.CloudflareForward == nil {
		return out, ErrConfiguration
	}
	routes, e := c.ReadRoutes(ctx)
	if e != nil {
		return out, e
	}
	out.State = routeResult(routes)
	out.IdentityFingerprint = spec.Reservation().IdentityFingerprint
	defaultOpen := false
	for _, b := range routes.Bindings {
		if b.Address == old.Address && b.ClosedSequence == nil && withdrawn {
			return out, ErrRuleConflict
		}
		if b.ClosedSequence == nil && b.Route == remaining {
			defaultOpen = true
		}
	}
	if spec.Cloudflare != nil {
		if worker == nil || worker.source != c || worker.zone != spec.Cloudflare.ZoneID || worker.worker != spec.Cloudflare.Worker {
			return out, ErrConfiguration
		}
		rows, e := worker.List(ctx)
		if e != nil {
			return out, e
		}
		var chosen *CloudflareRule
		for _, row := range rows {
			if !row.Enabled {
				continue
			}
			if len(row.Matchers) != 1 || row.Matchers[0].Type != "literal" || row.Matchers[0].Field != "to" {
				return out, ErrRuleConflict
			}
			address := row.Matchers[0].Value
			if strings.EqualFold(address, old.Address) && withdrawn {
				return out, ErrRuleConflict
			}
			if strings.EqualFold(address, remaining.Address) {
				if chosen != nil || address != remaining.Address || !worker.owns(row) || !defaultOpen {
					return out, ErrRuleConflict
				}
				copy := row
				chosen = &copy
			}
		}
		if chosen != nil {
			actual, e := worker.Read(ctx, chosen.ID)
			if e != nil || !actual.Enabled || !worker.owns(actual) || actual.Matchers[0].Value != remaining.Address || ruleFact(actual) != ruleFact(*chosen) {
				return out, ErrRuleConflict
			}
			out.RemainingDefaultRule = ruleFact(actual)
		} else if defaultOpen {
			return out, ErrRuleConflict
		}
	} else {
		if forward == nil || forward.rules == nil || forward.rules.source != c || forward.account != spec.CloudflareForward.AccountID || forward.rules.zone != spec.CloudflareForward.ZoneID || forward.domain != spec.CloudflareForward.Domain {
			return out, ErrConfiguration
		}
		rows, e := forward.transferRules(ctx)
		if e != nil {
			return out, e
		}
		var chosen *CloudflareRule
		for _, row := range rows {
			if !row.Enabled {
				continue
			}
			if len(row.Matchers) != 1 || row.Matchers[0].Type != "literal" || row.Matchers[0].Field != "to" {
				return out, ErrRuleConflict
			}
			address := row.Matchers[0].Value
			if strings.EqualFold(address, old.Address) && withdrawn {
				return out, ErrRuleConflict
			}
			if strings.EqualFold(address, remaining.Address) {
				if chosen != nil || address != remaining.Address || !forward.owns(row, remaining) || !defaultOpen {
					return out, ErrRuleConflict
				}
				copy := row
				chosen = &copy
			}
		}
		if chosen != nil {
			if known == nil || known.State != "created" || known.Destination.Route != remaining || known.Destination.Source != spec.ID || known.Destination.Generation != spec.Generation || known.Fact != ruleFact(*chosen) {
				return out, ErrRuleConflict
			}
			if e = forward.VerifyDestination(ctx, known.Destination.DestinationID, remaining); e != nil {
				return out, e
			}
			actual, e := forward.Read(ctx, chosen.ID, remaining)
			if e != nil || ruleFact(actual) != known.Fact || !actual.Enabled {
				return out, ErrRuleConflict
			}
			out.RemainingDefaultRule = ruleFact(actual)
		} else if defaultOpen {
			return out, ErrRuleConflict
		}
	}
	out.PublicRuleAbsent = withdrawn
	return out, nil
}

// Inspect's ordinary result is limited to requested routes. A withdrawal must
// additionally reject every enabled wildcard/unknown matcher, so this purpose
// reads the complete bounded provider list with the same strict page parser.
func (c *CloudflareForwardRules) transferRules(ctx context.Context) ([]CloudflareRule, error) {
	rows := []CloudflareRule{}
	seen := map[string]bool{}
	total := -1
	for page := 1; page <= 100; page++ {
		response, e := c.request(ctx, "GET", "?per_page=50&page="+strconv.Itoa(page), nil)
		if e != nil {
			return nil, e
		}
		n, pages, count, ok := forwardPage(response.Info, page, total)
		if !ok {
			return nil, ErrIdentity
		}
		total = n
		var items []json.RawMessage
		if json.Unmarshal(response.Result, &items) != nil || items == nil || count != len(items) || len(items) > 50 {
			return nil, ErrIdentity
		}
		for _, raw := range items {
			row, ok := parseForwardRule(raw)
			if !ok || seen[row.ID] {
				return nil, ErrIdentity
			}
			seen[row.ID] = true
			rows = append(rows, row)
		}
		if page >= pages {
			if len(rows) != total {
				return nil, ErrIdentity
			}
			return rows, nil
		}
	}
	return nil, ErrIdentity
}
