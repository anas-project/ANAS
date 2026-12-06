package control

import "time"

// Work is produced by the Module's authenticated application adapter. Known
// must be false when the observation failed or left any work unobserved. Hold
// names why the instance has to keep running ("background_work", for
// example); it is empty when nothing requires the process.
type Work struct {
	Known bool
	Hold  string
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
	if !a.Work.Known || a.InflightResponses < 0 {
		return keep("work_unknown")
	}
	if a.InflightResponses > 0 {
		return keep("response_inflight")
	}
	if a.Work.Hold != "" {
		return keep(a.Work.Hold)
	}
	if now.Sub(reference) < timeout {
		return keep("recent_request")
	}
	return IdleDecision{Stop: true, Reason: "idle"}
}
