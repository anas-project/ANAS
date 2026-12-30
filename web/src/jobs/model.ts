// REQUIREMENTS: CONSOLE-R-125 CONSOLE-R-156
import type { components } from "../api/schema"

import { terminalJobStatus } from "../deployment/model"
import type { Messages } from "../i18n/messages"

type JobSummary = components["schemas"]["JobSummary"]
type JobDetail = components["schemas"]["JobDetail"]
type JobEvent = components["schemas"]["JobEvent"]

export interface VisibleJobEvent {
  id: number
  kind: string
  timestamp: string
  text: string
}

// Names a server word (a job kind, an event kind or a progress phase) in the
// interface language; a word this console does not know is shown as sent.
function wordLabel(text: Messages, prefixes: readonly string[], word: string): string {
  const key = word.replace(/[^a-z0-9]/g, "_")
  for (const prefix of prefixes) {
    const label = (text as Record<string, string>)[prefix + key]
    if (label !== undefined) return label
  }
  return word
}

export function jobKindLabel(text: Messages, kind: string): string {
  return wordLabel(text, ["jobKind_"], kind)
}

// First-time setup runs before there is a workspace, under a reserved name.
export function jobWorkspaceLabel(text: Messages, workspace: string): string {
  return workspace === "host:setup" ? text.jobWorkspaceSetup : workspace
}

// A progress step ends with the item it works on; when that is a Module whose
// display name is known, the name leads and the ID follows.
export function jobEventText(text: Messages, event: VisibleJobEvent, titles?: ReadonlyMap<string, string>): string {
  const prefixes = ["jobPhase_", "setupPhase_"]
  if (event.kind === "progress") {
    return event.text.replace(/^\S+/, (phase) => wordLabel(text, prefixes, phase)).replace(/ · (\S+)$/, (whole, name: string) => {
      const title = titles?.get(name)
      return title && title !== name ? ` · ${title} (${name})` : whole
    })
  }
  return event.text === event.kind ? wordLabel(text, prefixes, event.kind) : event.text
}

// The server's percentage restarts with every phase of a job (a finished
// "render" reads 99% before Modules start), so a running job shows its current
// step instead and the percentage only once it has ended.
export function jobProgressText(
  text: Messages, job: Pick<JobSummary, "status" | "progress">, events: readonly VisibleJobEvent[] = [], titles?: ReadonlyMap<string, string>,
): string {
  if (terminalJobStatus(job.status)) return `${job.progress}%`
  const step = [...events].reverse().find((event) => event.kind === "progress")
  return step === undefined ? "" : jobEventText(text, step, titles)
}

export function restoredJobID(items: readonly JobSummary[]): string | null {
  return items.find((item) => !terminalJobStatus(item.status))?.id ?? items[0]?.id ?? null
}

export function replaceJobSummary(items: readonly JobSummary[], detail: JobDetail): JobSummary[] {
  const summary: JobSummary = {
    id: detail.id,
    kind: detail.kind,
    workspace_id: detail.workspace_id,
    mutating: detail.mutating,
    status: detail.status,
    progress: detail.progress,
    created_at: detail.created_at,
    revision: detail.revision,
    ...(detail.started_at === undefined ? {} : { started_at: detail.started_at }),
    ...(detail.finished_at === undefined ? {} : { finished_at: detail.finished_at }),
  }
  const index = items.findIndex((item) => item.id === detail.id)
  if (index < 0) return [summary, ...items]
  const next = [...items]
  next[index] = summary
  return next
}

export function visibleJobEvent(event: JobEvent): VisibleJobEvent {
  let text = event.kind
  const data = event.data
  if (data && typeof data === "object") {
    if (typeof data.message === "string") {
      text = data.message
    } else if (event.kind === "progress" && typeof data.phase === "string") {
      const current = typeof data.current === "number" ? data.current : null
      const total = typeof data.total === "number" ? data.total : null
      text = current !== null && total !== null ? `${data.phase} ${current}/${total}` : data.phase
      // The item (the Module being fetched) makes the list read as a log.
      if (typeof data.item === "string" && data.item !== "") text = `${text} · ${data.item}`
    } else if (event.kind === "failed" && typeof data.error === "object" && data.error !== null) {
      const error = data.error as { code?: unknown; detail?: { reason?: unknown } }
      const reason = typeof error.detail?.reason === "string" ? error.detail.reason : ""
      text = [typeof error.code === "string" ? error.code : "failed", reason].filter((part) => part !== "").join(" · ")
    }
  }
  return { id: event.id, kind: event.kind, timestamp: event.timestamp, text }
}

export function appendVisibleJobEvent(
  items: readonly VisibleJobEvent[],
  event: JobEvent,
  limit = 100,
): VisibleJobEvent[] {
  if (items.some((item) => item.id === event.id)) return [...items]
  return [...items, visibleJobEvent(event)].sort((left, right) => left.id - right.id).slice(-limit)
}
