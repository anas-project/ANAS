// REQUIREMENTS: CONSOLE-R-128 CONSOLE-R-153 CONSOLE-R-180 CONSOLEUX-R-029
import type { AuditEvent } from "../api/audit"
import type { Messages } from "../i18n/messages"
import { jobKindLabel } from "../jobs/model"

export interface AuditDetail {
  key: string
  value: string
}

export interface VisibleAuditEvent {
  sequence: number
  timestamp: string
  type: string
  actor: string
  workspace: string
  outcome: string
  details: AuditDetail[]
  // How many details the writer replaced with a placeholder.
  redacted: number
  // The operation a generic workspace.deployment record is about.
  action: string
}

// The writer redacts before persisting, so the console never has to decide what
// is safe to show. It only has to render each record as untrusted text.
export function visibleAuditEvent(event: AuditEvent): VisibleAuditEvent {
  return {
    sequence: event.sequence,
    timestamp: event.timestamp,
    type: event.type,
    actor: event.actor ?? "—",
    workspace: event.workspace_id ?? "—",
    outcome: event.outcome || "—",
    action: typeof event.details?.action === "string" ? event.details.action : "",
    ...auditDetails(event.details),
  }
}

// Placeholders written by internal/audit; repeated keys get a "#2" suffix.
const redactedKey = /^<redacted-key>(#\d+)?$/
const redactedValue = "<redacted>"

// Fields without a value are left out, and fields the writer redacted are only
// counted: neither tells the operator anything.
export function auditDetails(details: AuditEvent["details"]): { details: AuditDetail[]; redacted: number } {
  const shown: AuditDetail[] = []
  let redacted = 0
  for (const key of Object.keys(details ?? {}).sort()) {
    const value = details?.[key]
    if (redactedKey.test(key) || value === redactedValue) redacted += 1
    else if (!emptyValue(value)) shown.push({ key, value: formatDetailValue(value) })
  }
  return { details: shown, redacted }
}

function emptyValue(value: unknown): boolean {
  if (value === null || value === undefined) return true
  if (typeof value === "string") return value.trim() === ""
  return typeof value === "object" && Object.keys(value).length === 0
}

function formatDetailValue(value: unknown): string {
  if (typeof value === "string") return value
  if (typeof value === "number" || typeof value === "boolean") return String(value)
  return JSON.stringify(value)
}

// A page without a cursor is the end of the journal. Treating an empty string
// the same way keeps a malformed response from looping forever.
export function nextAuditCursor(cursor: string | null | undefined): string | null {
  return cursor === null || cursor === undefined || cursor === "" ? null : cursor
}

export function appendAuditPage(
  existing: readonly VisibleAuditEvent[],
  page: readonly AuditEvent[],
): VisibleAuditEvent[] {
  const seen = new Set(existing.map((item) => item.sequence))
  const merged = [...existing]
  for (const event of page) {
    if (seen.has(event.sequence)) continue
    seen.add(event.sequence)
    merged.push(visibleAuditEvent(event))
  }
  return merged.sort((left, right) => right.sequence - left.sequence)
}

// Date inputs give local calendar days; the range covers both whole days in
// the browser's time zone and is sent to the server as UTC instants.
export function auditDateRange(from: string, to: string): { since?: string; until?: string } {
  const range: { since?: string; until?: string } = {}
  const day = /^(\d{4})-(\d{2})-(\d{2})$/
  const start = day.exec(from)
  if (start) range.since = new Date(Number(start[1]), Number(start[2]) - 1, Number(start[3])).toISOString()
  const end = day.exec(to)
  if (end) range.until = new Date(Number(end[1]), Number(end[2]) - 1, Number(end[3]) + 1).toISOString()
  return range
}

// ---- Names for known events, operators and results ---------------------------
// A word this console does not know, for example from a newer server, returns
// null and is shown as sent.

function lookup(text: Messages, prefix: string, word: string): string | null {
  return (text as Record<string, string>)[prefix + word.replace(/[^a-z0-9]/g, "_")] ?? null
}

const eventFamilies = ["console.instance.", "service.runtime.instance.", "service.mail."]

export function auditEventLabel(text: Messages, event: Pick<VisibleAuditEvent, "type" | "action">): string | null {
  if (event.type === "workspace.deployment" && event.action !== "") {
    const kind = jobKindLabel(text, event.action)
    const label = kind !== event.action ? kind : lookup(text, "auditEvent_", event.action)
    if (label !== null) return label
  }
  const family = eventFamilies.find((prefix) => event.type.startsWith(prefix))
  return lookup(text, "auditEvent_", event.type) ?? (family ? lookup(text, "auditEventPrefix_", family.slice(0, -1)) : null)
}

export function auditActorLabel(text: Messages, actor: string): string | null {
  const known = lookup(text, "auditActor_", actor)
  if (known !== null || !actor.includes(":")) return known
  return lookup(text, "auditActorPrefix_", actor.slice(0, actor.indexOf(":")))
}

// Results other than the plain ones: `state` selects the badge's colour and
// word, `label` replaces the word where the plain one would say too little.
const outcomeStates: Record<string, { state: string; label?: "auditOutcome_job_created" | "auditOutcome_job_joined" | "auditOutcome_job_started" }> = {
  job_create_authorized: { state: "authorized", label: "auditOutcome_job_created" },
  confirmation_consume_and_job_create_authorized: { state: "authorized", label: "auditOutcome_job_created" },
  job_joined_authorized: { state: "authorized", label: "auditOutcome_job_joined" },
  job_start_authorized: { state: "authorized", label: "auditOutcome_job_started" },
  job_succeeded_authorized: { state: "succeeded" },
  job_failed_authorized: { state: "failed" },
  job_interrupted_authorized: { state: "interrupted" },
  job_canceled_authorized: { state: "canceled" },
  confirmation_issue_authorized: { state: "authorized" },
  module_config_commit_authorized: { state: "authorized" },
  terminal_descriptor_ready_authorized: { state: "authorized" },
  credential_reveal_authorized: { state: "authorized" },
  admitted: { state: "authorized" },
  requested: { state: "attempt" },
  applied: { state: "succeeded" },
  refused: { state: "failed" },
}

// The result filter's choices, each with the states it covers.
const outcomeGroups: Record<string, string[]> = {
  success: ["success", "succeeded"],
  failure: ["failure", "failed"],
  authorized: ["authorized"],
  attempt: ["attempt"],
  denied: ["denied"],
  indeterminate: ["indeterminate"],
}
export const auditOutcomeChoices = Object.keys(outcomeGroups)

// Every recorded word shown as the chosen result; the server matches exactly.
export function auditOutcomeFilter(choice: string): string[] {
  const states = outcomeGroups[choice] ?? [choice]
  return [...states, ...Object.keys(outcomeStates).filter((word) => states.includes(outcomeStates[word]!.state))]
}

export function auditOutcome(text: Messages, outcome: string): { state: string; label: string | null; raw: string | null } {
  const mapped = outcomeStates[outcome]
  if (mapped === undefined) return { state: outcome, label: null, raw: null }
  return { state: mapped.state, label: mapped.label ? text[mapped.label] : null, raw: outcome }
}
