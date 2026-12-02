// REQUIREMENTS: SETUP-R-006 SETUP-R-011
import { describe, expect, it } from "vitest"

import { currentPhase, defaultWorkspaceID, jobValue } from "./setup"

describe("first-time setup helpers", () => {
  it("derives the same workspace ID as the terminal", () => {
    expect(defaultWorkspaceID("/srv/anas")).toBe("anas")
    expect(defaultWorkspaceID("/data/My NAS")).toBe("my-nas")
    expect(defaultWorkspaceID("/srv/_hidden.")).toBe("hidden")
    expect(defaultWorkspaceID("/srv/家")).toBe("workspace")
    expect(defaultWorkspaceID(`/srv/${"a".repeat(80)}`)).toBe("a".repeat(64))
  })

  it("reads the current step from the job output", () => {
    expect(currentPhase("")).toBe("")
    expect(currentPhase("\n== apt-update\n+ apt-get update\n\n== apt-install\n+ apt-get install")).toBe("apt-install")
  })

  it("unwraps a job result value", () => {
    const job = { result: { value: { registered: true } } } as unknown as Parameters<typeof jobValue>[0]
    expect(jobValue<{ registered: boolean }>(job)?.registered).toBe(true)
  })
})
