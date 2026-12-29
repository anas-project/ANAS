// REQUIREMENTS: CONSOLEUX-R-015 CONSOLEUX-R-016
import { describe, expect, it } from "vitest"

import type { components } from "../api/schema"
import { APIProblemError } from "../api/problems"
import { createJobTracker, extendsBootstrapSession } from "./jobs"

type JobDetail = components["schemas"]["JobDetail"]

function detail(id: string, status: JobDetail["status"]): JobDetail {
  return {
    id, kind: "deployment.apply", workspace_id: "main", mutating: true, status, progress: 0,
    created_at: "2026-11-10T00:00:00Z", revision: 1,
  } as JobDetail
}

async function settle(): Promise<void> {
  for (let i = 0; i < 5; i += 1) await Promise.resolve()
}

describe("job tracker", () => {
  it("counts running jobs and reports each terminal job once", async () => {
    const states = new Map<string, JobDetail["status"]>([["a", "running"], ["b", "queued"]])
    const listeners = new Map<string, () => void>()
    const finished: string[] = []
    const tracker = createJobTracker({
      getJob: async (id) => detail(id, states.get(id) ?? "succeeded"),
      listJobs: async () => [detail("b", "queued"), detail("old", "failed")],
      follow: (id, onChange) => {
        listeners.set(id, onChange)
        return { close: () => listeners.delete(id) }
      },
      finished: (job) => finished.push(`${job.id}:${job.status}`),
    })

    tracker.track("a")
    await tracker.restore()
    await settle()
    expect([...tracker.running.keys()].sort()).toEqual(["a", "b"])

    states.set("a", "failed")
    listeners.get("a")?.()
    listeners.get("a")?.()
    await settle()
    expect(finished).toEqual(["a:failed"])
    expect([...tracker.running.keys()]).toEqual(["b"])
    expect(listeners.has("a")).toBe(false)

    tracker.stop()
    expect(tracker.running.size).toBe(0)
    expect(listeners.size).toBe(0)
  })

  it("stops following a job it can no longer read", async () => {
    const tracker = createJobTracker({
      getJob: async () => { throw new APIProblemError({ code: "job_not_found" }) },
      listJobs: async () => [],
      follow: () => ({ close() {} }),
      finished: () => { throw new Error("must not report") },
    })
    tracker.track("x")
    await settle()
    expect(tracker.running.size).toBe(0)
  })

  it("keeps following across a network failure", async () => {
    let answer: () => Promise<JobDetail> = async () => { throw new TypeError("network") }
    let changed = () => {}
    const finished: string[] = []
    const tracker = createJobTracker({
      getJob: () => answer(),
      listJobs: async () => [],
      follow: (_id, onChange) => { changed = onChange; return { close() {} } },
      finished: (job) => finished.push(job.id),
    })
    tracker.track("x")
    await settle()
    expect(extendsBootstrapSession(tracker.running)).toBe(false)
    answer = async () => detail("x", "running")
    changed()
    await settle()
    expect(extendsBootstrapSession(tracker.running)).toBe(true)
    answer = async () => detail("x", "failed")
    changed()
    await settle()
    expect(finished).toEqual(["x"])
    expect(extendsBootstrapSession(tracker.running)).toBe(false)
  })

  it("extends the session only for running deployment jobs", () => {
    const running = (job: JobDetail) => extendsBootstrapSession(new Map([[job.id, job]]))
    expect(running(detail("a", "queued"))).toBe(false)
    expect(running({ ...detail("a", "running"), kind: "module.update" })).toBe(true)
    expect(running({ ...detail("a", "running"), kind: "snapshot.create" })).toBe(false)
  })
})
