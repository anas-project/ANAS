// REQUIREMENTS: CONSOLEUX-R-015 CONSOLEUX-R-016
// Follows the jobs this console started or found running, so the top bar can
// show how many are still running and each one ends with a notice. Failures
// use the sticky error notice; everything else fades.
//
// The tracker reads /jobs once when a session starts and then only follows
// individual jobs. A periodic list poll would itself be an authenticated
// request and keep sliding the session's idle window.
import { reactive } from "vue"

import { APIProblemError } from "../api/problems"
import type { components } from "../api/schema"
import { terminalJobStatus } from "../deployment/model"

type JobDetail = components["schemas"]["JobDetail"]
type JobSummary = components["schemas"]["JobSummary"]

export interface JobTrackerDeps {
  getJob(id: string): Promise<JobDetail>
  listJobs(): Promise<readonly JobSummary[]>
  follow(id: string, onChange: () => void): { close(): void }
  finished(job: JobDetail): void
}

export interface JobTracker {
  /** Jobs that have not ended; null until the first read answers. */
  readonly running: ReadonlyMap<string, JobDetail | null>
  track(id: string): void
  restore(): Promise<void>
  stop(): void
}

export function createJobTracker(deps: JobTrackerDeps): JobTracker {
  const running = reactive(new Map<string, JobDetail | null>())
  const streams = new Map<string, { close(): void }>()
  let generation = 0

  function release(id: string): void {
    streams.get(id)?.close()
    streams.delete(id)
    running.delete(id)
  }

  async function refresh(id: string, owner: number): Promise<void> {
    let job: JobDetail
    try {
      job = await deps.getJob(id)
    } catch (error) {
      // The job may be gone or the session ended; stop following silently. A
      // network failure says nothing about the job: the event stream reconnects
      // and asks again.
      if (owner === generation && error instanceof APIProblemError) release(id)
      return
    }
    if (owner !== generation || !running.has(id)) return
    if (terminalJobStatus(job.status)) {
      release(id)
      deps.finished(job)
      return
    }
    running.set(id, job)
  }

  function track(id: string): void {
    if (id === "" || running.has(id)) return
    const owner = generation
    running.set(id, null)
    streams.set(id, deps.follow(id, () => void refresh(id, owner)))
    void refresh(id, owner)
  }

  async function restore(): Promise<void> {
    const owner = generation
    let items: readonly JobSummary[]
    try {
      items = await deps.listJobs()
    } catch {
      return
    }
    if (owner !== generation) return
    for (const item of items) if (!terminalJobStatus(item.status)) track(item.id)
  }

  function stop(): void {
    generation += 1
    for (const id of [...streams.keys()]) release(id)
    running.clear()
  }

  return { running, track, restore, stop }
}

// Mirrors the daemon: it extends a bootstrap session while one of these jobs,
// the only ones such a session may start in a workspace, is running.
export function extendsBootstrapSession(running: ReadonlyMap<string, JobDetail | null>): boolean {
  return [...running.values()].some((job) =>
    job?.status === "running" && (job.kind === "deployment.apply" || job.kind === "module.update"))
}
