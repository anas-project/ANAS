// REQUIREMENTS: CONSOLEUX-R-053 CONSOLEUX-R-059
// First-run Module selection: picking a Module also picks what it requires,
// and a Module stays selected while a selected Module still needs it.
import type { components } from "../api/schema"

export type ModuleState = components["schemas"]["ModuleState"]

export function moduleIndex(modules: readonly ModuleState[]): Map<string, ModuleState> {
  return new Map(modules.map((module) => [module.name, module]))
}

// The Module that meets a contract (relational_database ...) for a consumer:
// a selected provider of an allowed interface, else the default interface's
// provider. Optional contracts (switched on by a parameter) need none.
export function contractProvider(
  contract: ModuleState["contracts"][number],
  selected: ReadonlySet<string>,
  index: ReadonlyMap<string, ModuleState>,
): string | null {
  if (contract.optional) return null
  const providers = [...index.values()].filter((module) =>
    module.provides_contracts.some((item) => item.name === contract.name && contract.interfaces.includes(item.interface)))
  const chosen = providers.find((module) => selected.has(module.name))
  if (chosen) return chosen.name
  const fallback = providers.find((module) => module.provides_contracts.some((item) => item.name === contract.name && item.interface === contract.default))
  return fallback?.name ?? null
}

// The Module and everything it needs, transitively, in discovery order:
// declared requires plus one provider per contract.
export function requirementClosure(name: string, index: ReadonlyMap<string, ModuleState>, selected: ReadonlySet<string> = new Set()): string[] {
  const out: string[] = []
  const pending = [name]
  while (pending.length > 0) {
    const next = pending.shift() as string
    if (out.includes(next)) continue
    out.push(next)
    const module = index.get(next)
    for (const required of module?.requires ?? []) pending.push(required)
    for (const contract of module?.contracts ?? []) {
      const provider = contractProvider(contract, selected, index)
      if (provider) pending.push(provider)
    }
  }
  return out
}

export function selectModule(selected: ReadonlySet<string>, name: string, index: ReadonlyMap<string, ModuleState>): Set<string> {
  const next = new Set(selected)
  for (const item of requirementClosure(name, index, selected)) next.add(item)
  return next
}

// Modules this one would add, itself included, whose host preparation is
// missing (Incus). They cannot be deployed yet, so they cannot be selected.
export function unpreparedModules(name: string, index: ReadonlyMap<string, ModuleState>, selected: ReadonlySet<string> = new Set()): string[] {
  return requirementClosure(name, index, selected).filter((item) => index.get(item)?.host_prerequisite)
}

// Selected Modules, other than the Module itself, that need it.
export function neededBy(name: string, selected: ReadonlySet<string>, index: ReadonlyMap<string, ModuleState>): string[] {
  return [...selected]
    .filter((other) => other !== name && requirementClosure(other, index, selected).includes(name))
    .sort((left, right) => left.localeCompare(right))
}

export function deselectModule(selected: ReadonlySet<string>, name: string, index: ReadonlyMap<string, ModuleState>): Set<string> {
  if (neededBy(name, selected, index).length > 0) return new Set(selected)
  const next = new Set(selected)
  next.delete(name)
  return next
}

// A saved selection can outlive a catalog change. Verify the actual selection,
// including mandatory contract providers, without validating any parameters.
export function missingDependencies(selected: ReadonlySet<string>, index: ReadonlyMap<string, ModuleState>): string[] {
  const missing = new Set<string>()
  for (const name of selected) {
    const module = index.get(name)
    if (!module) missing.add(name)
    for (const dependency of module?.requires ?? []) {
      if (!selected.has(dependency) || !index.has(dependency)) missing.add(dependency)
    }
    for (const contract of module?.contracts ?? []) {
      if (contract.optional) continue
      const provider = contractProvider(contract, selected, index)
      if (!provider || !selected.has(provider)) missing.add(provider ?? contract.name)
    }
  }
  return [...missing].sort()
}

export interface MissingCapability {
  capability: string
  neededBy: string[]
  providers: string[]
}

// Capabilities such as iam that a selected Module consumes but no selected
// Module provides. These are a deployment-level choice, so the page names
// candidates instead of picking one.
export function missingCapabilities(selected: ReadonlySet<string>, index: ReadonlyMap<string, ModuleState>): MissingCapability[] {
  const provided = new Set<string>()
  for (const name of selected) for (const capability of index.get(name)?.provides ?? []) provided.add(capability)
  const missing = new Map<string, MissingCapability>()
  for (const name of [...selected].sort()) {
    for (const capability of index.get(name)?.required_capabilities ?? []) {
      if (provided.has(capability)) continue
      const entry = missing.get(capability) ?? {
        capability,
        neededBy: [],
        providers: [...index.values()].filter((module) => module.provides.includes(capability)).map((module) => module.name).sort(),
      }
      if (!entry.neededBy.includes(name)) entry.neededBy.push(name)
      missing.set(capability, entry)
    }
  }
  return [...missing.values()].sort((left, right) => left.capability.localeCompare(right.capability))
}

export function selectionChanges(before: ReadonlySet<string>, after: ReadonlySet<string>): { added: string[]; removed: string[] } {
  return {
    added: [...after].filter((name) => !before.has(name)).sort(),
    removed: [...before].filter((name) => !after.has(name)).sort(),
  }
}

// The card names the Module itself: its localized title and summary from
// presentation.yml (CONSOLEUX-R-060), then the application entry, then the key.
export function moduleCardTitle(module: ModuleState): string {
  return module.title || module.applications[0]?.display_name || module.name
}

export function moduleCardSummary(module: ModuleState): string {
  return module.description || module.applications[0]?.summary || ""
}

export function moduleMatches(module: ModuleState, query: string): boolean {
  const needle = query.trim().toLowerCase()
  if (needle === "") return true
  return [module.name, moduleCardTitle(module), moduleCardSummary(module)].some((value) => value.toLowerCase().includes(needle))
}

// ---- Groups ------------------------------------------------------------------
//
// What a person picks is a leaf: a Module nothing else depends on (Samba file
// server, LAM, Nextcloud ...). Infrastructure is what others depend on: a
// Module another Module requires, or the provider of a capability such as
// iam that some Module consumes (Traefik, Samba DC, PostgreSQL, LemonLDAP::NG).
// An add-on is an application that requires another application (Collabora
// for Nextcloud); it is offered on its parent's card, and does not make its
// parent infrastructure. 2026-11-13 user decision (CONSOLEUX-R-059).

export type ModuleGroup =
  | { kind: "selectable"; category: string }
  | { kind: "addon"; parent: string }
  | { kind: "infrastructure"; category: string }

// Capabilities some Module in the catalog consumes, such as iam.
export function consumedCapabilities(modules: readonly ModuleState[]): Set<string> {
  return new Set(modules.flatMap((module) => module.required_capabilities))
}

export function moduleGroups(modules: readonly ModuleState[]): Map<string, ModuleGroup> {
  const index = moduleIndex(modules)
  const parentOf = (module: ModuleState): string | null => {
    if (module.category !== "app") return null
    return module.requires.find((name) => index.get(name)?.category === "app") ?? null
  }
  const consumed = consumedCapabilities(modules)
  const required = new Set<string>()
  for (const module of modules) {
    if (parentOf(module) !== null) continue
    for (const name of module.requires) required.add(name)
  }
  // A contract some Module consumes (relational_database) makes every one of
  // its providers infrastructure, chosen or not: PostgreSQL and MariaDB alike.
  const consumedContracts = new Set(modules.flatMap((module) => module.contracts.map((contract) => contract.name)))
  const groups = new Map<string, ModuleGroup>()
  for (const module of modules) {
    const parent = parentOf(module)
    const category = module.category || "other"
    if (parent !== null) groups.set(module.name, { kind: "addon", parent })
    else if (
      required.has(module.name) ||
      module.provides.some((capability) => consumed.has(capability)) ||
      module.provides_contracts.some((provider) => consumedContracts.has(provider.name))
    ) groups.set(module.name, { kind: "infrastructure", category })
    else groups.set(module.name, { kind: "selectable", category })
  }
  return groups
}

// Display order of the selectable categories; unknown ones follow.
export const categoryOrder = ["app", "storage", "network", "identity", "communication", "database", "compute", "certificate", "other"]

export type CapabilityRule = components["schemas"]["ModuleListResponse"]["capabilities"][number]

// Capabilities a deployment has exactly one provider of (everyone signs in
// through one IAM) come from the runner's rules in the Module list, so the
// console follows the server instead of a copy (CONSOLEUX-R-065).
export function exclusiveCapabilityNames(rules: readonly CapabilityRule[]): string[] {
  return rules.filter((rule) => rule.exclusive).map((rule) => rule.name)
}

// Choosing a provider of an exclusive capability replaces the one already
// selected. Returns the new selection and the Modules it dropped.
export function selectExclusive(
  selected: ReadonlySet<string>,
  name: string,
  index: ReadonlyMap<string, ModuleState>,
  exclusive: readonly string[],
): { selected: Set<string>; replaced: string[] } {
  const next = selectModule(selected, name, index)
  const replaced: string[] = []
  const added = requirementClosure(name, index, selected)
  for (const capability of exclusive) {
    const keep = added.find((item) => index.get(item)?.provides.includes(capability))
    if (!keep) continue
    for (const other of [...next]) {
      if (other !== keep && index.get(other)?.provides.includes(capability)) {
        next.delete(other)
        replaced.push(other)
      }
    }
  }
  return { selected: next, replaced: replaced.sort() }
}

// The one selected provider of a capability, or null when none or several.
export function exclusiveProvider(selected: ReadonlySet<string>, capability: string, index: ReadonlyMap<string, ModuleState>): string | null {
  const providers = [...selected].filter((name) => index.get(name)?.provides.includes(capability)).sort()
  return providers.length === 1 ? (providers[0] as string) : null
}

// identity.iam may name one IAM per protocol (oidc_provider, saml_provider)
// instead of one identity.iam.provider for all of them. Returns the IAM serving
// each protocol when it is split that way, or null when one provider is used.
export function splitIAMProviders(document: Record<string, unknown>): { oidc: string | null; saml: string | null; providers: string[] } | null {
  const read = (key: string): string | null => {
    const value = documentPathValue(document, ["identity", "iam", key])
    return typeof value === "string" && value.trim() !== "" ? value.trim().toLowerCase() : null
  }
  const oidcOnly = read("oidc_provider")
  const samlOnly = read("saml_provider")
  if (oidcOnly === null && samlOnly === null) return null
  const shared = read("provider")
  const oidc = oidcOnly ?? shared
  const saml = samlOnly ?? shared
  const providers = [...new Set([oidc, saml].filter((name): name is string => name !== null))].sort()
  return { oidc, saml, providers }
}

// Reads or writes a nested config value such as identity.iam.provider.
export function documentPathValue(document: Record<string, unknown>, path: readonly string[]): unknown {
  let current: unknown = document
  for (const key of path) {
    if (typeof current !== "object" || current === null) return undefined
    current = (current as Record<string, unknown>)[key]
  }
  return current
}

export function setDocumentPathValue(document: Record<string, unknown>, path: readonly string[], value: string | null): void {
  if (path.length === 0) return
  const parents: Record<string, unknown>[] = [document]
  for (const key of path.slice(0, -1)) {
    const parent = parents[parents.length - 1] as Record<string, unknown>
    if (typeof parent[key] !== "object" || parent[key] === null) {
      if (value === null) return
      parent[key] = {}
    }
    parents.push(parent[key] as Record<string, unknown>)
  }
  const last = path[path.length - 1] as string
  const leaf = parents[parents.length - 1] as Record<string, unknown>
  if (value === null) delete leaf[last]
  else leaf[last] = value
  // Drop now-empty parents so an unset provider leaves no {} behind.
  for (let depth = parents.length - 1; depth > 0; depth--) {
    const node = parents[depth] as Record<string, unknown>
    if (Object.keys(node).length > 0) break
    delete (parents[depth - 1] as Record<string, unknown>)[path[depth - 1] as string]
  }
}

// The value a rule's config path should hold for a selection: the one
// provider of an exclusive capability, or for a deployment-level capability
// (dynamic DNS) its auto value while one of its providers is selected and
// nothing more specific is set; null clears it.
export function ruleValue(
  rule: CapabilityRule,
  selected: ReadonlySet<string>,
  index: ReadonlyMap<string, ModuleState>,
  saved: string | null,
): string | null {
  if (rule.exclusive) return exclusiveProvider(selected, rule.name, index)
  if (rule.providers.length === 0) return saved
  const chosen = rule.providers.filter((name) => selected.has(name))
  if (chosen.length === 0) return null
  // A saved provider that is still selected (or "auto") is kept.
  if (saved !== null && (saved === rule.auto_value || chosen.includes(saved))) return saved
  return rule.auto_value ?? chosen[0] ?? null
}
