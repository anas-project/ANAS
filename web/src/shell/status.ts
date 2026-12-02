// REQUIREMENTS: CONSOLEUX-R-004
// Every state the console shows maps to a tone (colour) and a mark (shape), and
// is always printed as text as well, so no state depends on colour alone.
export type Tone = "ok" | "warn" | "danger" | "info" | "muted"

const tones: Record<string, Tone> = {
  // Module runtime and health
  running: "ok",
  healthy: "ok",
  degraded: "warn",
  starting: "info",
  unhealthy: "danger",
  stopped: "muted",
  not_deployed: "muted",
  not_applicable: "muted",
  none: "muted",
  unknown: "muted",
  // Jobs
  queued: "info",
  succeeded: "ok",
  failed: "danger",
  interrupted: "danger",
  canceled: "muted",
  // Deployments
  active: "ok",
  ready: "info",
  previous: "muted",
  // Audit outcomes
  success: "ok",
  authorized: "info",
  attempt: "info",
  failure: "danger",
  denied: "danger",
  indeterminate: "warn",
}

export function stateTone(state: string): Tone {
  return tones[state] ?? "muted"
}

export const toneMarks: Record<Tone, string> = {
  ok: "●",
  warn: "▲",
  danger: "✕",
  info: "◆",
  muted: "○",
}

// Labels live in the console dictionary as `state_<value>`; an unknown value
// from a newer server is shown as sent rather than hidden.
export function stateKey(state: string): `state_${string}` {
  return `state_${state}`
}
