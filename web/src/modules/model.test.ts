// REQUIREMENTS: CONSOLEUX-R-026 CONSOLEUX-R-051
import { describe, expect, it } from "vitest"

import type { components } from "../api/schema"
import { moduleSummary, moduleTitle, pendingModuleChange, planModuleDiff } from "./model"

type ModuleState = components["schemas"]["ModuleState"]

function module(name: string, state: ModuleState["configuration_state"], installed: string | null, deployed: string | null): ModuleState {
  return {
    name, configuration_state: state, installed_release: installed, desired_release: null, deployed_release: deployed,
    runtime: "running", health: "healthy", containers: 1, dependencies: [], entry_points: [], applications: [],
    title: "", description: "", category: "", requires: [], required_capabilities: [], provides: [], has_icon: false, contracts: [], provides_contracts: [], lifecycle: "release",
  }
}

describe("Module state", () => {
  it("derives the pending change from configured, installed and deployed state", () => {
    expect(pendingModuleChange(module("a", "selected", "1.0-1", null))).toBe("add")
    expect(pendingModuleChange(module("a", "selected", "1.1-1", "1.0-1"))).toBe("update")
    expect(pendingModuleChange(module("a", "selected", "1.0-1", "1.0-1"))).toBeNull()
    expect(pendingModuleChange(module("a", "available", null, "1.0-1"))).toBe("remove")
    expect(pendingModuleChange(module("a", "dependency", "1.0-1", "1.0-1"))).toBeNull()
  })

  it("names a Module by its catalog entry and falls back to the Module name", () => {
    const plain = module("demo", "selected", null, null)
    expect(moduleTitle(plain)).toBe("demo")
    expect(moduleSummary(plain)).toBe("")
    const named = { ...plain, applications: [{ name: "demo", display_name: "Demo", summary: "" }, { name: "demo-admin", display_name: "Admin", summary: "Tools" }] }
    expect(moduleTitle(named)).toBe("Demo")
    expect(moduleSummary(named)).toBe("Tools")
  })

  it("groups a plan by Module with removals first", () => {
    const modules = [
      module("keep", "selected", "1.0-1", "1.0-1"),
      module("upgrade", "selected", "2.0-1", "1.0-1"),
      module("gone", "available", null, "1.0-1"),
      module("fresh", "selected", "1.0-1", null),
      module("idle", "available", null, null),
    ]
    expect(planModuleDiff(["fresh", "keep", "upgrade"], modules)).toEqual([
      { module: "gone", change: "remove", from: "1.0-1", to: null, risky: true },
      { module: "upgrade", change: "update", from: "1.0-1", to: "2.0-1", risky: false },
      { module: "fresh", change: "add", from: null, to: "1.0-1", risky: false },
    ])
  })
})
