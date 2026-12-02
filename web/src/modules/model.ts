// REQUIREMENTS: CONSOLEUX-R-014 CONSOLEUX-R-026 CONSOLEUX-R-051
import type { components } from "../api/schema"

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

export function moduleTitle(module: ModuleState): string {
  return module.applications[0]?.display_name || module.name
}

export function moduleSummary(module: ModuleState): string {
  return module.applications.find((app) => app.summary !== "")?.summary ?? ""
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
