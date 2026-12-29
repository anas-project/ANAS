// REQUIREMENTS: CONSOLEUX-R-057 CONSOLEUX-R-066
import type { ConfigSnapshotResult } from "../api/config"
import { credentialFields, fieldValue, missingRequired, unsetValue } from "../config/controls"
import { documentValue, fieldModuleSelected, selectedModuleNames, type SensitiveOperation } from "../config/model"
import { missingCapabilities, missingDependencies, moduleCardTitle, moduleGroups, moduleIndex, requirementClosure, type ModuleState } from "../modules/selection"

// Show only the four public numeric limits, never arbitrary policy JSON.
function mailSummary(config: ConfigSnapshotResult["data"]["config"], base: string) {
  const read = (key: string) => documentValue(config, ["modules", "samba_dc", "config", key]).value
  const ref = read("mail_initial_snapshot_id")
  if (ref && ref !== "fresh-empty-v1") return null
  const domain = String(read("mail_domain") || read("domain") || base).trim().toLowerCase()
  try {
    const raw = read("mail_management_policy")
    const policy = raw ? JSON.parse(String(raw)) : {
      max_additional: 2, max_aliases: 10, capacity_bytes: 2 * 1024 ** 3, send_per_minute: 30,
    }
    const { max_additional: boxes, max_aliases: aliases, capacity_bytes: bytes, send_per_minute: rate } = policy
    if (![boxes, aliases, bytes, rate].every(Number.isSafeInteger)) return null
    const size = bytes % 1024 ** 3 === 0 ? (bytes / 1024 ** 3) + " GiB" : bytes + " B"
    return { domain, boxes, aliases, size, rate }
  } catch {
    return null
  }
}

// What `anas init` writes into a new config.yml (internal/runner/init.go). A
// value still equal to it is shown as a default, not as the user's choice.
const initValues: Record<string, string> = { "global.timezone": "UTC", "global.chinese_speedup": "true" }

// Values are listed only for fields the server marks as not sensitive;
// credentials never appear here.
export function bootstrapReview({ data }: ConfigSnapshotResult, states: ModuleState[], operations: Record<string, SensitiveOperation> = {}) {
  const { config } = data
  const fields = credentialFields(data.fields.filter(field => fieldModuleSelected(config, field)), config, () => "")
  function globalValue(key: string) {
    const current = documentValue(config, ["global", key])
    return current.present ? String(current.value) : fields.find(field => field.path === "global." + key)?.default ?? ""
  }
  const modules = selectedModuleNames(config).sort()
  const selected = new Set(modules)
  const index = moduleIndex(states)
  const dependencies = new Set(modules.flatMap(name => requirementClosure(name, index, selected).filter(dep => dep !== name)))
  const unavailable = new Set([...missingDependencies(selected, index), ...modules.filter(name => !data.available_modules.includes(name))])
  const missing = missingRequired(config, fields, operations)
  const title = (name: string) => {
    const state = index.get(name)
    return state ? moduleCardTitle(state) : name
  }
  const item = (field: (typeof fields)[number]) => ({
    path: field.path, module: field.module, moduleTitle: title(field.module), label: field.label || field.parameter,
  })
  // Infrastructure is selected along with what needs it, so it is listed with
  // the dependencies instead of the applications a person picked.
  const groups = moduleGroups(states)
  const applications = modules.filter(name => groups.get(name)?.kind !== "infrastructure")
  const components = [...new Set([...modules, ...dependencies])].filter(name => !applications.includes(name)).sort()
  return {
    modules,
    mail: selected.has("mail") && selected.has("samba_dc") ? mailSummary(config, globalValue("base_domain")) : null,
    applications: applications.map(title),
    dependencies: components.map(title),
    providers: missingCapabilities(selected, index).map(item => item.capability),
    domain: globalValue("base_domain"),
    internal: globalValue("virtual_domain") === "true",
    domainLabel: fields.find(field => field.path === "global.base_domain")?.label ?? "global.base_domain",
    configured: fields.filter(field => !field.sensitive && fieldValue(config, field).present)
      .map(field => {
        const value = fieldValue(config, field).text
        return { ...item(field), field, value, isDefault: value !== "" && (value === initValues[field.path] || value === unsetValue(field)) }
      }),
    unavailable: [...unavailable].map(title),
    unprepared: [...new Set([...modules, ...dependencies])].filter(name => index.get(name)?.host_prerequisite).sort().map(title),
    missing: missing.map(item),
  }
}
