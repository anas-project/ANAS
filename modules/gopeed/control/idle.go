package control

import "time"

// Work is produced by an authenticated engine adapter. Known must be false
// when listing tasks/config/extension state fails or leaves unobserved work.
// A completed BT task can still set SeedingRequired even with zero upload.
type Work struct {
	Known                                                    bool
	Queued, Downloading, Resolving, Checking, PostProcessing int64
	OtherWork, SeedingRequired                               bool
}

type Activity struct {
	LastAuthenticatedRequest time.Time
	ObservationStartedAt     time.Time
	InflightResponses        int64
	Work                     Work
}

type IdleDecision struct {
	Stop   bool
	Reason string
}

// EvaluateIdle is conservative: missing observations and invalid clocks or
// counters keep the instance running. Logout and page closure are not inputs.
func EvaluateIdle(now time.Time, timeout time.Duration, a Activity) IdleDecision {
	keep := func(reason string) IdleDecision { return IdleDecision{Reason: reason} }
	reference := a.LastAuthenticatedRequest
	if a.ObservationStartedAt.After(reference) {
		reference = a.ObservationStartedAt
	}
	if timeout <= 0 || now.IsZero() || reference.IsZero() || reference.After(now) {
		return keep("activity_unknown")
	}
	if !a.Work.Known || a.InflightResponses < 0 || a.Work.Queued < 0 || a.Work.Downloading < 0 || a.Work.Resolving < 0 || a.Work.Checking < 0 || a.Work.PostProcessing < 0 {
		return keep("work_unknown")
	}
	if a.InflightResponses > 0 {
		return keep("response_inflight")
	}
	if a.Work.Queued > 0 || a.Work.Downloading > 0 || a.Work.Resolving > 0 || a.Work.Checking > 0 || a.Work.PostProcessing > 0 || a.Work.OtherWork {
		return keep("background_work")
	}
	if a.Work.SeedingRequired {
		return keep("seeding_required")
	}
	if now.Sub(reference) < timeout {
		return keep("recent_request")
	}
	return IdleDecision{Stop: true, Reason: "idle"}
}
