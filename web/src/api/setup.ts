// REQUIREMENTS: SETUP-R-001 SETUP-R-005 SETUP-R-006 SETUP-R-012
// First-time setup from the console. Every host step runs in anas-hostd as a
// durable job; this module only enqueues, confirms and reads those jobs.
import { api } from "./client"
import { getJob } from "./deployment"
import { APIProblemError } from "./problems"
import type { components } from "./schema"

type JobDetail = components["schemas"]["JobDetailResponse"]["job"]
export type SetupStep = "packages" | "workspace"

export interface SetupStatus {
  available: boolean
  reason?: "setup_disabled" | "host_actions_off" | "runtime_identity" | "workspace_registered" | "restart_required"
}

export interface SetupCheck {
  level: "ok" | "note" | "warning" | "error"
  id: string
  summary: string
  fix?: string
  install?: string
}

export interface SetupAccount {
  uid: number
  gid: number
  name: string
  home: string
  docker_access: boolean
}

export interface SetupFilesystem {
  mount: string
  type: string
  btrfs: boolean
  free_bytes: number
  total_bytes: number
}

export interface SetupPathReport {
  path: string
  exists: boolean
  empty: boolean
  entries?: string[]
  more_entries?: number
  owner_uid: number
  workspace?: boolean
  existing: string
  filesystem: string
  btrfs: boolean
  free_bytes: number
  problem?: string
  message?: string
}

export interface SetupCheckResult {
  available: boolean
  reason?: string
  os: string
  apt_supported: boolean
  checks: SetupCheck[]
  missing: string[]
  accounts: SetupAccount[]
  default_owner_uid?: number
  mounts: SetupFilesystem[]
  path?: SetupPathReport
  non_btrfs_losses: string[]
}

export interface SetupPackagesPlan {
  packages: string[]
  files: string[]
  commands: string[][]
  docker_source: string
  chinese_speedup: boolean
}

export interface SetupWorkspacePlan {
  path: string
  workspace_id: string
  owner: SetupAccount
  inspection: SetupPathReport
  create_directory: boolean
  change_owner: boolean
  resume?: boolean
  extra_write_paths: string[]
  console_config: string
  write_paths_drop_in: string
  non_btrfs_losses: string[]
}

export interface SetupWorkspaceRequest {
  path: string
  owner_uid: number
  workspace_id: string
  use_nonempty: boolean
  accept_non_btrfs: boolean
}

function origin(): string {
  return window.location.origin
}

function requireData<T>(data: T | undefined, error: unknown): T {
  if (error || data === undefined) throw new APIProblemError(error)
  return data
}

export function newSetupKey(): string {
  const bytes = new Uint8Array(16)
  crypto.getRandomValues(bytes)
  return `setup-${Array.from(bytes, (value) => value.toString(16).padStart(2, "0")).join("")}`
}

export async function getSetupStatus(): Promise<SetupStatus> {
  const { data, error } = await api.GET("/api/v1/setup")
  return requireData(data, error) as SetupStatus
}

async function enqueue(path: "/api/v1/setup/check" | "/api/v1/setup/packages/plan" | "/api/v1/setup/workspace/plan", body: object, csrf: string): Promise<string> {
  const { data, error } = await api.POST(path, {
    params: { header: { Origin: origin(), "Idempotency-Key": newSetupKey() } },
    headers: { "X-CSRF-Token": csrf },
    body: body as never,
  })
  return requireData(data, error).job.id
}

// checkHost checks the server and, with ownerUID, that account's Docker
// access; with path it also inspects a candidate workspace directory.
export function checkHost(path: string, ownerUID: number | null, csrf: string): Promise<string> {
  return enqueue("/api/v1/setup/check", { ...(path === "" ? {} : { path }), ...(ownerUID === null ? {} : { owner_uid: ownerUID }) }, csrf)
}

// planPackages plans installing what is missing and adding ownerUID to the
// docker group when it is not a member.
export function planPackages(dockerSource: string, speedup: boolean, ownerUID: number | null, csrf: string): Promise<string> {
  return enqueue("/api/v1/setup/packages/plan", { docker_source: dockerSource, chinese_speedup: speedup, ...(ownerUID === null ? {} : { owner_uid: ownerUID }) }, csrf)
}

export function planWorkspace(request: SetupWorkspaceRequest, csrf: string): Promise<string> {
  return enqueue("/api/v1/setup/workspace/plan", request, csrf)
}

// Confirming a plan and running it are two calls, as for every host action:
// the token binds the run to exactly the plan the Owner looked at.
export async function confirmAndApply(step: SetupStep, planJobID: string, csrf: string): Promise<string> {
  const confirmed = await api.POST("/api/v1/setup/{step}/confirm", {
    params: { path: { step }, header: { Origin: origin() } },
    headers: { "X-CSRF-Token": csrf },
    body: { plan_job_id: planJobID },
  })
  const token = requireData(confirmed.data, confirmed.error).token
  const { data, error } = await api.POST("/api/v1/setup/{step}/apply", {
    params: { path: { step }, header: { Origin: origin(), "Idempotency-Key": newSetupKey() } },
    headers: { "X-CSRF-Token": csrf },
    body: { plan_job_id: planJobID, confirmation_token: token },
  })
  return requireData(data, error).job.id
}

export async function getSetupLog(jobID: string): Promise<string> {
  const { data, error } = await api.GET("/api/v1/setup/jobs/{id}/log", { params: { path: { id: jobID } } })
  return requireData(data, error).log
}

export async function restartConsole(csrf: string): Promise<void> {
  const { error } = await api.POST("/api/v1/setup/restart", {
    params: { header: { Origin: origin() } },
    headers: { "X-CSRF-Token": csrf },
    body: {},
  })
  if (error) throw new APIProblemError(error)
}

const terminal = new Set(["succeeded", "failed", "canceled", "interrupted"])

// waitForJob polls a setup job until it ends. onTick runs on every poll so
// the caller can show the job's output while it runs.
export async function waitForJob(jobID: string, onTick?: (job: JobDetail) => void | Promise<void>, intervalMS = 1500): Promise<JobDetail> {
  for (;;) {
    const job = (await getJob(jobID)).job
    if (onTick) await onTick(job)
    if (terminal.has(job.status)) return job
    await new Promise((resolve) => setTimeout(resolve, intervalMS))
  }
}

// jobValue returns a finished setup job's result value.
export function jobValue<T>(job: JobDetail): T | undefined {
  const result = job.result as Record<string, unknown> | undefined
  if (result === undefined || result === null) return undefined
  return ("value" in result ? result.value : result) as T
}

// The workspace path offered before the operator edits it: a separate btrfs
// disk when there is one.
export function suggestedWorkspacePath(mounts: readonly SetupFilesystem[]): string {
  const btrfs = mounts.find((mount) => mount.btrfs && mount.mount !== "/")
  return btrfs === undefined ? "/srv/anas" : `${btrfs.mount}/anas`
}

// defaultWorkspaceID mirrors hostsetup.DefaultWorkspaceID:
// "/srv/anas" -> "anas", "/data/My NAS" -> "my-nas".
export function defaultWorkspaceID(path: string): string {
  const base = path.replace(/\/+$/, "").split("/").pop()?.toLowerCase() ?? ""
  let id = ""
  for (const char of base) {
    if (/[a-z0-9]/.test(char)) id += char
    else if (id !== "" && /[-_.]/.test(char)) id += char
    else if (id !== "") id += "-"
  }
  id = id.replace(/^[-_.]+|[-_.]+$/g, "")
  if (id.length > 64) id = id.slice(0, 64).replace(/[-_.]+$/g, "")
  return id === "" ? "workspace" : id
}

// currentPhase is the last step marker hostd wrote to the job's log.
export function currentPhase(log: string): string {
  const matches = [...log.matchAll(/^== ([a-z-]+)$/gm)]
  return matches.at(-1)?.[1] ?? ""
}
