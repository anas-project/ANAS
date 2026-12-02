package control

import (
	"testing"
	"time"
)

func TestIdleRequiresAllWorkAndResponsesToEnd(t *testing.T) {
	now := time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)
	base := Activity{LastAuthenticatedRequest: now.Add(-10 * time.Minute), Work: Work{Known: true}}
	if d := EvaluateIdle(now, 10*time.Minute, base); !d.Stop || d.Reason != "idle" {
		t.Fatal(d)
	}
	cases := map[string]struct {
		edit   func(*Activity)
		reason string
	}{
		"UI polling":            {func(a *Activity) { a.LastAuthenticatedRequest = now.Add(-time.Second) }, "recent_request"},
		"inflight file":         {func(a *Activity) { a.InflightResponses = 1 }, "response_inflight"},
		"queued":                {func(a *Activity) { a.Work.Queued = 1 }, "background_work"},
		"download":              {func(a *Activity) { a.Work.Downloading = 1 }, "background_work"},
		"magnet":                {func(a *Activity) { a.Work.Resolving = 1 }, "background_work"},
		"hash":                  {func(a *Activity) { a.Work.Checking = 1 }, "background_work"},
		"extract":               {func(a *Activity) { a.Work.PostProcessing = 1 }, "background_work"},
		"extension":             {func(a *Activity) { a.Work.OtherWork = true }, "background_work"},
		"done BT without peers": {func(a *Activity) { a.Work.SeedingRequired = true }, "seeding_required"},
		"failed observation":    {func(a *Activity) { a.Work.Known = false }, "work_unknown"},
		"negative response":     {func(a *Activity) { a.InflightResponses = -1 }, "work_unknown"},
		"negative queue":        {func(a *Activity) { a.Work.Queued = -1 }, "work_unknown"},
		"negative download":     {func(a *Activity) { a.Work.Downloading = -1 }, "work_unknown"},
		"negative resolve":      {func(a *Activity) { a.Work.Resolving = -1 }, "work_unknown"},
		"negative hash":         {func(a *Activity) { a.Work.Checking = -1 }, "work_unknown"},
		"negative postprocess":  {func(a *Activity) { a.Work.PostProcessing = -1 }, "work_unknown"},
		"missing activity":      {func(a *Activity) { a.LastAuthenticatedRequest = time.Time{} }, "activity_unknown"},
		"clock moved back":      {func(a *Activity) { a.LastAuthenticatedRequest = now.Add(time.Second) }, "activity_unknown"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			value := base
			tc.edit(&value)
			d := EvaluateIdle(now, 10*time.Minute, value)
			if d.Stop || d.Reason != tc.reason {
				t.Fatal(d)
			}
		})
	}
	if EvaluateIdle(now, 0, base).Stop || EvaluateIdle(time.Time{}, time.Minute, base).Stop {
		t.Fatal("invalid timer admitted stop")
	}
}
