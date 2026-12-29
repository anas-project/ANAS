// REQUIREMENTS: CONSOLEUX-R-026 CONSOLEUX-R-051
import { describe, expect, it } from "vitest"

import type { components } from "../api/schema"
import { entryPointHost, entryPointLabel, moduleSummary, moduleTitle, moduleTitleOf, pendingModuleChange, planModuleDiff, primaryEntryPoint } from "./model"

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
    // The Module's own localized name wins over the title of its admin page.
    const titled = { ...named, title: "示例模块", description: "模块简介" }
    expect(moduleTitle(titled)).toBe("示例模块")
    expect(moduleSummary(titled)).toBe("模块简介")
  })

  it("opens the web page, then any other address, but never the emergency sign-in", () => {
    const entry = (id: string) => ({ id, uri: `https://${id}.example.test/`, authentication: "iam" })
    const withEntries = (...ids: string[]) => ({ ...module("demo", "selected", null, null), entry_points: ids.map(entry) })
    expect(primaryEntryPoint(withEntries("local_recovery", "admin", "web"))?.id).toBe("web")
    expect(primaryEntryPoint(withEntries("local_recovery", "dashboard"))?.id).toBe("dashboard")
    expect(primaryEntryPoint(withEntries("local_recovery"))).toBeNull()
    expect(primaryEntryPoint(withEntries())).toBeNull()
    expect(entryPointHost("https://demo.example.test:8443/admin")).toBe("demo.example.test:8443")
    expect(entryPointHost("not a url")).toBe("not a url")
  })

  it("labels the known addresses and shows an unknown id as it is", () => {
    const text = { entryPointWeb: "Web", entryPointLocalRecovery: "Recovery", entryPointDashboard: "Dashboard", entryPointManager: "Manager" }
    expect(["web", "local_recovery", "dashboard", "manager", "other"].map((id) => entryPointLabel(id, text)))
      .toEqual(["Web", "Recovery", "Dashboard", "Manager", "other"])
  })

  it("shows an unknown Module key as it is", () => {
    expect(moduleTitleOf("demo", [{ ...module("demo", "selected", null, null), title: "Demo" }])).toBe("Demo")
    expect(moduleTitleOf("gone", [])).toBe("gone")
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
