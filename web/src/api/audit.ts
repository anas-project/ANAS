// REQUIREMENTS: CONSOLE-R-152 CONSOLE-R-180
import { api } from "./client"
import { APIProblemError } from "./problems"
import type { components } from "./schema"

type AuditEventList = components["schemas"]["AuditEventListResponse"]

export type AuditEvent = components["schemas"]["AuditEvent"]

// The journal is append-only and is not modifiable through the API, so the
// console only ever reads it, newest first, one page at a time.
export interface AuditFilter {
  type?: string
  actor?: string
  outcome?: string[]
  since?: string
  until?: string
}

// Filters apply on the server before pagination (CONSOLEUX-R-029); a cursor is
// only valid with the filters that produced it.
export async function listAuditEvents(limit: number, cursor?: string, filter: AuditFilter = {}): Promise<AuditEventList> {
  const query: AuditFilter & { limit: number; cursor?: string } = { limit }
  if (cursor !== undefined) query.cursor = cursor
  for (const key of ["type", "actor", "since", "until"] as const) {
    const value = filter[key]?.trim()
    if (value) query[key] = value
  }
  if (filter.outcome?.length) query.outcome = filter.outcome
  const { data, error } = await api.GET("/api/v1/audit-events", { params: { query } })
  if (error || data === undefined) throw new APIProblemError(error)
  return data
}
