// REQUIREMENTS: CONSOLEUX-R-035 CONSOLEUX-R-036 CONSOLEUX-R-037 CONSOLEUX-R-038 CONSOLEUX-R-040
// How a settings form draws and converts one ConfigField. Everything here is
// derived from the field the server sends; the server still validates every
// value against the parameter's own type and constraints, so a control only
// has to produce a value the Module already accepts.
import {
  documentValue,
  parseFieldValue,
  removeDocumentValue,
  setDocumentValue,
  type ConfigDocument,
  type ConfigField,
  type SensitiveOperation,
} from "./model"

export type ControlKind =
  | "secret"
  | "generated"
  | "toggle"
  | "segmented"
  | "select"
  | "number"
  | "duration"
  | "size"
  | "list"
  | "pair"
  | "json"
  | "suggest"
  | "text"

export type FieldGroup = ConfigField["group"]
export type FieldUnit = NonNullable<ConfigField["units"]>[number]

// Section order of the settings form, matching the presentation vocabulary.
export const groupOrder: readonly FieldGroup[] = [
  "access", "identity", "storage", "features", "resources", "schedule",
  "logging", "localization", "credentials", "integration", "other",
]

const segmentedLimit = 4

function hasUnits(field: ConfigField): boolean {
  return (field.units?.length ?? 0) > 0
}

export function controlKind(field: ConfigField): ControlKind {
  if (field.sensitive) return "secret"
  if (field.default_source === "generated") return "generated"
  if (field.type === "bool") return "toggle"
  if (field.type === "enum") return field.allowed_values.length <= segmentedLimit ? "segmented" : "select"
  // A string with named choices (a DNS provider) is picked from a list.
  if (field.type === "string" && (field.options?.length ?? 0) > 0) return "select"
  switch (field.format_hint) {
    case "duration":
      if (field.type === "int" && hasUnits(field)) return "duration"
      break
    case "size":
      if (hasUnits(field) && (field.type === "int" || field.type === "string")) return "size"
      break
    case "list":
      if (field.type === "string") return "list"
      break
    case "pair":
      if (field.type === "string") return "pair"
      break
    case "json_object":
      if (field.type === "string") return "json"
      break
    case "iana_timezone":
    case "language_tag":
    case "locale":
      return "suggest"
  }
  return field.type === "int" ? "number" : "text"
}

// ---- Units -----------------------------------------------------------------

const unitFactor: Record<FieldUnit, number> = {
  B: 1,
  K: 1024,
  M: 1024 ** 2,
  G: 1024 ** 3,
  T: 1024 ** 4,
  seconds: 1,
  minutes: 60,
  hours: 3600,
  days: 86400,
}

export interface UnitValue {
  amount: string
  unit: FieldUnit
}

const sizeString = /^([0-9]+)\s*([BKMGT])$/i

// Splits a stored value into an amount and one of the field's units, or null
// when the value has a shape the unit control cannot show (the form then
// falls back to the raw text).
export function splitUnitValue(field: ConfigField, raw: string): UnitValue | null {
  const units = field.units ?? []
  const base = units[0]
  if (base === undefined) return null
  const text = raw.trim()
  if (field.type === "int") {
    if (!/^(?:0|[1-9][0-9]*)$/.test(text)) return null
    const scaled = Number(text) * unitFactor[base]
    if (!Number.isSafeInteger(scaled)) return null
    // Show the largest offered unit that represents the value exactly.
    for (const unit of [...units].reverse()) {
      if (scaled % unitFactor[unit] === 0) return { amount: String(scaled / unitFactor[unit]), unit }
    }
    return { amount: text, unit: base }
  }
  const match = sizeString.exec(text)
  if (match === null) return null
  const unit = (match[2] as string).toUpperCase() as FieldUnit
  if (!units.includes(unit)) return null
  return { amount: match[1] as string, unit }
}

// Converts an amount in one of the field's units back to the stored spelling:
// an int in the first unit, or a string size such as "512M".
export function joinUnitValue(field: ConfigField, value: UnitValue): number | string {
  const base = field.units?.[0]
  if (base === undefined || !/^(?:0|[1-9][0-9]*)$/.test(value.amount.trim())) {
    throw new Error("config_integer_invalid")
  }
  const amount = Number(value.amount.trim())
  if (field.type === "string") return `${amount}${value.unit}`
  const stored = (amount * unitFactor[value.unit]) / unitFactor[base]
  if (!Number.isSafeInteger(stored)) throw new Error("config_integer_invalid")
  return stored
}

// ---- Lists, pairs and JSON objects ------------------------------------------

// Lists are stored comma separated. A value written with spaces or semicolons
// (accepted by some Modules) is read as well and saved back with commas.
export function splitList(raw: string): string[] {
  const separator = raw.includes(",") ? /,/ : /[\s;]+/
  return raw.split(separator).map((item) => item.trim()).filter((item) => item !== "")
}

export function joinList(items: readonly string[]): string {
  return items.map((item) => item.trim()).filter((item) => item !== "").join(",")
}

export function splitPair(raw: string): [string, string] | null {
  const match = /^\s*([0-9]+)\s*,\s*([0-9]+)\s*$/.exec(raw)
  return match === null ? null : [match[1] as string, match[2] as string]
}

export function joinPair(first: string, second: string): string {
  if (!/^[0-9]+$/.test(first.trim()) || !/^[0-9]+$/.test(second.trim())) throw new Error("config_integer_invalid")
  return `${Number(first.trim())},${Number(second.trim())}`
}

export type JSONEntries = Array<{ key: string; value: string }>

// A JSON object whose values are all strings is edited as key-value rows;
// anything else stays in the raw editor.
export function splitJSONObject(raw: string): JSONEntries | null {
  if (raw.trim() === "") return []
  let parsed: unknown
  try {
    parsed = JSON.parse(raw)
  } catch {
    return null
  }
  if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed)) return null
  const entries: JSONEntries = []
  for (const [key, value] of Object.entries(parsed)) {
    if (typeof value !== "string") return null
    entries.push({ key, value })
  }
  return entries
}

export function joinJSONObject(entries: JSONEntries): string {
  const object: Record<string, string> = {}
  for (const { key, value } of entries) {
    const name = key.trim()
    if (name === "") continue
    if (Object.prototype.hasOwnProperty.call(object, name)) throw new Error("config_json_key_duplicate")
    object[name] = value
  }
  return Object.keys(object).length === 0 ? "" : JSON.stringify(object)
}

export function validJSONObject(raw: string): boolean {
  if (raw.trim() === "") return true
  try {
    const parsed: unknown = JSON.parse(raw)
    return typeof parsed === "object" && parsed !== null && !Array.isArray(parsed)
  } catch {
    return false
  }
}

// ---- Values, defaults and effects -------------------------------------------

export function storedText(value: unknown): string {
  if (value === undefined || value === null) return ""
  return typeof value === "string" ? value : String(value)
}

export function fieldValue(document: ConfigDocument, field: ConfigField): { present: boolean; text: string } {
  const current = documentValue(document, field.document_path)
  return { present: current.present, text: current.present ? storedText(current.value) : "" }
}

export type DefaultDisplay = "static" | "inherited" | "resolved" | "generated" | "required" | "none"

export function defaultDisplay(field: ConfigField): DefaultDisplay {
  switch (field.default_source) {
    case "static":
      return "static"
    case "inherited":
      return "inherited"
    case "host":
    case "runtime":
      return "resolved"
    case "generated":
      return "generated"
    default:
      return field.input_required ? "required" : "none"
  }
}

export type EffectMark = "sync" | "restart" | "rebuild" | "migrate" | "rotate" | "locked"

export function effectMark(field: { effect: string }): EffectMark | null {
  switch (field.effect) {
    case "reconcile":
      return "sync"
    case "container_recreate":
      return "restart"
    case "image_rebuild":
      return "rebuild"
    case "data_migrate":
      return "migrate"
    case "credential_rotate":
      return "rotate"
    case "immutable":
      return "locked"
    default:
      return null
  }
}

export function fieldReadOnly(field: ConfigField): boolean {
  return !field.editable || field.effect === "credential_rotate" || field.effect === "immutable"
}

// A required field counts as missing until it has a value in the draft or,
// for a secret, until one is stored or about to be set.
export function missingRequired(
  document: ConfigDocument,
  fields: readonly ConfigField[],
  operations: Readonly<Record<string, SensitiveOperation>>,
): ConfigField[] {
  return fields.filter((field) => {
    if (!field.input_required) return false
    if (field.sensitive) {
      const operation = operations[field.path] ?? "unchanged"
      return operation === "unset" || (operation === "unchanged" && field.sensitive_state !== "set")
    }
    const current = fieldValue(document, field)
    return !current.present || current.text.trim() === ""
  })
}

// ---- Sections and search -----------------------------------------------------

export interface FieldSection {
  group: FieldGroup
  fields: ConfigField[]
  advanced: ConfigField[]
}

function normalized(value: string): string {
  return value.normalize("NFKC").toLocaleLowerCase()
}

export function matchesQuery(field: ConfigField, query: string): boolean {
  const needle = normalized(query.trim())
  if (needle === "") return true
  return [field.label ?? "", field.help ?? "", field.parameter, field.path]
    .some((text) => normalized(text).includes(needle))
}

// The form leads with what a person must decide: a required value with no
// default, a value that cannot change after the first deployment, and a DNS
// provider with its credentials. Everything else has a usable default and is
// folded (2026-11-13 user decision; CONSOLEUX-R-040).
export function primaryField(field: ConfigField): boolean {
  if (field.input_required && !field.has_default) return true
  if (field.effect === "immutable") return true
  if (field.path.startsWith("secrets.")) return true
  // A Module's DNS provider that inherits the domain DNS provider is set in
  // the global settings; only the global field leads (CONSOLEUX-R-061).
  if (field.default_source === "inherited") return false
  return field.options?.some((option) => (option.credentials?.length ?? 0) > 0) ?? false
}

export function fieldSections(fields: readonly ConfigField[], query: string): FieldSection[] {
  const sections = new Map<FieldGroup, FieldSection>()
  for (const field of fields) {
    if (!matchesQuery(field, query)) continue
    const group = groupOrder.includes(field.group) ? field.group : "other"
    const section = sections.get(group) ?? { group, fields: [], advanced: [] }
    ;(primaryField(field) ? section.fields : section.advanced).push(field)
    sections.set(group, section)
  }
  // A DNS credential sorts right after the provider field that asks for it.
  const sortKey = (field: ConfigField) => {
    const provider = credentialProvider.get(field)
    return provider ? `${provider.label ?? provider.parameter}\u0000${field.label ?? field.parameter}` : field.label ?? field.parameter
  }
  const byLabel = (left: ConfigField, right: ConfigField) => sortKey(left).localeCompare(sortKey(right))
  return groupOrder
    .map((group) => sections.get(group))
    .filter((section): section is FieldSection => section !== undefined)
    .map((section) => ({ ...section, fields: section.fields.sort(byLabel), advanced: section.advanced.sort(byLabel) }))
}

// ---- Pending changes ------------------------------------------------------------

export interface PendingChange {
  field: ConfigField
  before: { present: boolean; text: string }
  after: { present: boolean; text: string }
  secret?: SensitiveOperation
}

// Lists the fields whose draft differs from the saved configuration, in form
// order, so the save bar can count them before the server validates.
export function pendingChanges(
  saved: ConfigDocument,
  draft: ConfigDocument,
  fields: readonly ConfigField[],
  operations: Readonly<Record<string, SensitiveOperation>>,
): PendingChange[] {
  const changes: PendingChange[] = []
  // A shared DNS credential appears under every engine using the provider;
  // it is one change.
  const seen = new Set<string>()
  for (const field of fields) {
    if (seen.has(field.path)) continue
    seen.add(field.path)
    if (field.sensitive) {
      const operation = operations[field.path] ?? "unchanged"
      if (operation !== "unchanged") {
        const state = { present: field.sensitive_state === "set", text: "" }
        changes.push({ field, before: state, after: { present: operation === "set", text: "" }, secret: operation })
      }
      continue
    }
    const before = fieldValue(saved, field)
    const after = fieldValue(draft, field)
    if (before.present !== after.present || before.text !== after.text) changes.push({ field, before, after })
  }
  return changes
}

// Writes one field's text into a document with the field's own type, or
// removes it so the default applies.
export function writeFieldText(document: ConfigDocument, field: ConfigField, value: { present: boolean; text: string }): void {
  if (!value.present) {
    removeDocumentValue(document, field.document_path)
    return
  }
  setDocumentValue(document, field.document_path, parseFieldValue(field, value.text))
}

// After a version conflict the latest configuration is loaded and the local
// edits are replayed on it. A field the other writer also changed is reported
// so the user can compare before saving again.
export function replayChanges(latest: ConfigDocument, changes: readonly PendingChange[]): ConfigField[] {
  const conflicts: ConfigField[] = []
  for (const change of changes) {
    if (change.secret !== undefined) continue
    const server = fieldValue(latest, change.field)
    if (server.present !== change.before.present || server.text !== change.before.text) conflicts.push(change.field)
    writeFieldText(latest, change.field, change.after)
  }
  return conflicts
}

// ---- Choice names ----------------------------------------------------------

// Product and protocol names keep their usual spelling in every language.
const productNames: Record<string, string> = {
  postgres: "PostgreSQL", mariadb: "MariaDB", oidc: "OIDC", saml: "SAML", http: "HTTP", https: "HTTPS",
  amd64: "amd64", arm64: "arm64",
}

function displayName(locale: string, type: "language" | "region", code: string): string {
  try {
    return new Intl.DisplayNames([locale], { type }).of(code) ?? ""
  } catch {
    return ""
  }
}

// The UTC offset of a time zone right now, for example "GMT+8".
export function timeZoneOffset(zone: string): string {
  try {
    const part = new Intl.DateTimeFormat("en-US", { timeZone: zone, timeZoneName: "shortOffset" })
      .formatToParts(new Date())
      .find((item) => item.type === "timeZoneName")
    return part?.value ?? ""
  } catch {
    return ""
  }
}

// optionLabel names a stored value for people: the server's option label,
// the browser's name for a language or locale, a time zone with its offset,
// or a product name; anything else stays as stored. autoText names "auto".
export function optionLabel(field: ConfigField, value: string, locale: string, autoText: string): string {
  const named = field.options?.find((option) => option.value === value)
  if (named) return named.label
  if (value === "auto") return autoText
  switch (field.format_hint) {
    case "language_tag":
    case "locale": {
      const name = displayName(locale, "language", value)
      return name && name !== value ? `${name} (${value})` : value
    }
    case "iana_timezone": {
      const offset = timeZoneOffset(value)
      return offset ? `${value.replaceAll("_", " ")} (${offset})` : value
    }
  }
  return productNames[value] ?? value
}

// ---- DNS provider credentials ----------------------------------------------

// credentialFields turns the credentials of each DNS provider currently chosen
// in the draft into secret fields, placed right after the provider field, so
// they flow through the same secret input, review and save as any sensitive
// parameter. Changing the provider shows that provider's credentials instead.
const credentialProvider = new WeakMap<ConfigField, ConfigField>()

export function credentialFields(
  fields: readonly ConfigField[],
  draft: Parameters<typeof fieldValue>[0],
  help: (provider: string, key: string) => string,
): ConfigField[] {
  const out: ConfigField[] = []
  for (const field of fields) {
    out.push(field)
    if (!field.options?.some((option) => (option.credentials?.length ?? 0) > 0)) continue
    const chosen = fieldValue(draft, field)
    // An inherited provider's credentials are entered with the domain DNS
    // provider in the global settings, not again on each Module.
    if (!chosen.present && field.default_source === "inherited") continue
    const value = chosen.present ? chosen.text : field.default ?? ""
    const option = field.options.find((item) => item.value === value)
    for (const credential of option?.credentials ?? []) {
      const secret: ConfigField = {
        path: credential.path,
        document_path: credential.path.split("."),
        module: field.module,
        parameter: credential.key.toLowerCase(),
        type: "string",
        allowed_values: [],
        has_default: false,
        default_source: "none",
        input_required: !credential.optional,
        must_resolve: false,
        constraints: {},
        sensitive: true,
        sensitive_state: credential.state,
        editable: field.editable,
        effect: field.effect,
        label: credential.key,
        help: help(option?.label ?? value, credential.key),
        group: field.group,
        advanced: field.advanced,
      }
      credentialProvider.set(secret, field)
      out.push(secret)
    }
  }
  return out
}
