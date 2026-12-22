package main

import (
	"context"
	shared "github.com/anas-project/ANAS/internal/userinstance/control"

	"github.com/anas-project/ANAS/modules/gopeed/control"
	native "github.com/anas-project/ANAS/modules/gopeed/engine/client"
)

var runPendingStops = shared.RunPendingStops

func runIdleStops(ctx context.Context, lifecycle *control.Lifecycle, lookup func(string) *native.Client) {
	shared.RunIdleStops(ctx, lifecycle, func(ctx context.Context, anchor string) {
		if observer := lookup(anchor); observer != nil {
			_, _ = lifecycle.StopIfIdle(ctx, anchor, control.Observer(observer.Observe))
		}
	})
}
