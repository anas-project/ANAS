// REQUIREMENTS: CONSOLE-R-122 CONSOLE-R-131 CONSOLEUX-R-018
import type { components } from "../api/schema"

type JobDetail = components["schemas"]["JobDetail"]
type JobStatus = components["schemas"]["JobStatus"]
type DeploymentState = components["schemas"]["DeploymentState"]

// A replaced deployment can keep a failure note from PostgreSQL maintenance
// started while it was still active; it did not fail itself.
export function deploymentDisplayState(item: DeploymentState): string {
  if (item.status === "previous") return item.status
  return item.failure ? "failed" : item.status || "unknown"
}

// Only a deployment that was in effect before is a rollback target.
export function canPreviewRollback(item: DeploymentState): boolean {
  return item.status === "previous"
}

// Items are newest first; prepared or failed attempts may be newer than the
// deployment in effect.
export function currentDeployment(items: readonly DeploymentState[]): DeploymentState | null {
  return items.find((item) => item.status === "active") ?? items[0] ?? null
}

// Risky changes are confirmed by typing the workspace name, the same rule as
// every other high-risk console action (CONSOLEUX-R-018).
export function confirmsRiskyApply(value: string, workspace: string): boolean {
  return workspace !== "" && value.trim() === workspace
}

export function confirmationExpired(expiresAt: string, serverNow: number): boolean {
  const expiry = Date.parse(expiresAt)
  return Number.isFinite(expiry) && serverNow >= expiry
}

export function terminalJobStatus(status: JobStatus): boolean {
  return status === "succeeded" || status === "failed" || status === "canceled" || status === "interrupted"
}

export function guardedChangeBlockers(job: JobDetail): string[] {
  if (job.error?.code !== "guarded_changes") return []
  const blocked = job.error.detail?.blocked
  if (!Array.isArray(blocked)) return []
  return blocked.filter((item): item is string => typeof item === "string" && item.length > 0)
}

export function sortedEntries(record: Record<string, string>): [string, string][] {
  return Object.entries(record).sort(([left], [right]) => left.localeCompare(right))
}

export function sortedNestedEntries(
  record: Record<string, Record<string, string>>,
): [string, [string, string][]][] {
  return Object.entries(record)
    .sort(([left], [right]) => left.localeCompare(right))
    .map(([name, values]) => [name, sortedEntries(values)])
}

// The Provider's plan entry says whether applying is PostgreSQL maintenance:
// "will be stopped" is certain, any other text only possible.
export function postgresMaintenance(plans: Record<string, Record<string, string>>): "required" | "possible" | null {
  const entries = Object.values(plans).map((plan) => plan.postgres_maintenance).filter(Boolean)
  if (entries.length === 0) return null
  return entries.some((entry) => entry?.includes("will be stopped")) ? "required" : "possible"
}
