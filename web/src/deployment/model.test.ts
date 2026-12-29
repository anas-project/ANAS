import { describe, expect, it } from "vitest"

import type { components } from "../api/schema"
import {
  confirmsRiskyApply,
  guardedChangeBlockers,
  postgresMaintenance,
  sortedNestedEntries,
  terminalJobStatus,
} from "./model"

type JobDetail = components["schemas"]["JobDetail"]

function job(error?: JobDetail["error"]): JobDetail {
  return {
    id: "job-a",
    kind: "deployment.apply",
    workspace_id: "main",
    mutating: true,
    status: "failed",
    progress: 100,
    created_at: "2026-09-01T00:00:00Z",
    revision: 3,
    warnings: [],
    needs_compensation_check: false,
    ...(error === undefined ? {} : { error }),
  }
}

describe("deployment UI model", () => {
  it("tells certain PostgreSQL maintenance from possible maintenance", () => {
    const required = { postgres_maintenance: "all Modules will be stopped and a recovery point created" }
    const possible = { postgres_maintenance: "all Modules may be stopped and a recovery point created" }
    expect(postgresMaintenance({ postgres: { extension_upgrade: "always listed" } })).toBeNull()
    expect(postgresMaintenance({ traefik: {}, postgres: possible })).toBe("possible")
    expect(postgresMaintenance({ a: possible, b: required })).toBe("required")
  })

  it("requires the exact short risky confirmation word", () => {
    expect(confirmsRiskyApply("main", "main")).toBe(true)
    expect(confirmsRiskyApply(" main ", "main")).toBe(true)
    expect(confirmsRiskyApply("Main", "main")).toBe(false)
    expect(confirmsRiskyApply("APPLY", "main")).toBe(false)
    expect(confirmsRiskyApply("", "")).toBe(false)
  })

  it("projects every guarded-change blocker without rewriting it", () => {
    const blocked = [
      "global.base_domain (immutable; migrate-service-domain)",
      "samba_dc.application_dns_mode (data_migrate; migrate-application-dns-zone)",
    ]
    expect(
      guardedChangeBlockers(
        job({ code: "guarded_changes", message: "safe", detail: { blocked } }),
      ),
    ).toEqual(blocked)
    expect(guardedChangeBlockers(job({ code: "plan_changed", message: "safe" }))).toEqual([])
  })

  it("recognizes terminal states and gives nested plan maps deterministic order", () => {
    expect(terminalJobStatus("running")).toBe(false)
    expect(terminalJobStatus("interrupted")).toBe(true)
    expect(sortedNestedEntries({ zeta: { zone: "z", mode: "auto" }, alpha: { provider: "a" } })).toEqual([
      ["alpha", [["provider", "a"]]],
      ["zeta", [["mode", "auto"], ["zone", "z"]]],
    ])
  })
})
