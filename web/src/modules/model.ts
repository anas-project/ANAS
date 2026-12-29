// REQUIREMENTS: CONSOLEUX-R-014 CONSOLEUX-R-026 CONSOLEUX-R-051
import type { components } from "../api/schema"
import { moduleCardTitle } from "./selection"

type ModuleState = components["schemas"]["ModuleState"]

export type ModuleChange = "add" | "update" | "remove"

// What applying the current configuration would do to one Module, judged from
// the configured, installed and deployed state the Module list reports.
export function pendingModuleChange(module: ModuleState): ModuleChange | null {
  const deployed = module.deployed_release
  if (module.configuration_state === "selected") {
    if (deployed === null) return "add"
    if (module.installed_release !== null && module.installed_release !== deployed) return "update"
    return null
  }
  if (module.configuration_state === "available" && deployed !== null) return "remove"
  return null
}

// Every page names a Module the way the selection page does.
export const moduleTitle = moduleCardTitle

export function moduleSummary(module: ModuleState): string {
  return module.description || (module.applications.find((app) => app.summary !== "")?.summary ?? "")
}

// Dependencies, targets and instances arrive as Module keys; the Module list
// carries the name to show. An unknown key is shown as it is.
export function moduleTitleOf(name: string, modules: readonly ModuleState[]): string {
  const module = modules.find((item) => item.name === name)
  return module === undefined ? name : moduleTitle(module)
}

type EntryPoint = ModuleState["entry_points"][number]

// Emergency sign-in pages bypass single sign-on, so they are never the address
// a list row opens.
const recoverySurface = "local_recovery"

// The address "Open" leads to: the page declared as "web", else the first one
// that is not an emergency sign-in (Traefik only declares "dashboard").
export function primaryEntryPoint(module: ModuleState): EntryPoint | null {
  return module.entry_points.find((entry) => entry.id === "web")
    ?? module.entry_points.find((entry) => entry.id !== recoverySurface)
    ?? null
}

export function entryPointLabel(id: string, text: { entryPointWeb: string; entryPointLocalRecovery: string; entryPointDashboard: string; entryPointManager: string }): string {
  if (id === "web") return text.entryPointWeb
  if (id === recoverySurface) return text.entryPointLocalRecovery
  if (id === "dashboard") return text.entryPointDashboard
  if (id === "manager") return text.entryPointManager
  return id
}

export function entryPointHost(uri: string): string {
  try {
    return new URL(uri).host
  } catch {
    return uri
  }
}

export interface ModuleDiffRow {
  module: string
  change: ModuleChange
  from: string | null
  to: string | null
  risky: boolean
}

// A deployment plan names the Modules it will run; comparing that set with
// what is deployed now gives the per-Module difference. Removals stop a
// service and are listed first as the risky part (CONSOLEUX-R-026).
export function planModuleDiff(planned: readonly string[], modules: readonly ModuleState[]): ModuleDiffRow[] {
  const byName = new Map(modules.map((module) => [module.name, module]))
  const plannedSet = new Set(planned)
  const rows: ModuleDiffRow[] = []
  for (const name of planned) {
    const module = byName.get(name)
    const deployed = module?.deployed_release ?? null
    const target = module?.installed_release ?? module?.desired_release ?? null
    if (deployed === null) rows.push({ module: name, change: "add", from: null, to: target, risky: false })
    else if (target !== null && target !== deployed) rows.push({ module: name, change: "update", from: deployed, to: target, risky: false })
  }
  for (const module of modules) {
    if (module.deployed_release !== null && !plannedSet.has(module.name)) {
      rows.push({ module: module.name, change: "remove", from: module.deployed_release, to: null, risky: true })
    }
  }
  const order: Record<ModuleChange, number> = { remove: 0, update: 1, add: 2 }
  return rows.sort((a, b) => Number(b.risky) - Number(a.risky) || order[a.change] - order[b.change] || a.module.localeCompare(b.module))
}
