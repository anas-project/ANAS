import { bootstrapDraft, clearBootstrapDraft, inheritInitialDomain, stageBootstrapConfig, setupFields, applySetupValues } from "./bootstrapDraft"
import { describe, expect, it } from "vitest"

import {
  constraintIssue,
  credentialFields,
  inheritedFields,
  primaryField,
  optionLabel,
  controlKind,
  defaultDisplay,
  effectMark,
  fieldReadOnly,
  fieldSections,
  joinJSONObject,
  joinList,
  joinPair,
  joinUnitValue,
  missingRequired,
  pendingChanges,
  replayChanges,
  settledOperations,
  splitJSONObject,
  splitList,
  splitPair,
  splitUnitValue,
} from "./controls"
import type { ConfigField } from "./model"

function field(overrides: Partial<ConfigField> = {}): ConfigField {
  return {
    path: "demo.value",
    document_path: ["modules", "demo", "config", "value"],
    module: "demo",
    parameter: "value",
    type: "string",
    allowed_values: [],
    has_default: false,
    default_source: "static",
    input_required: false,
    must_resolve: false,
    constraints: {},
    sensitive: false,
    editable: true,
    group: "other",
    advanced: false,
    effect: "container_recreate",
    ...overrides,
  }
}

describe("settings controls", () => {
  // REQUIREMENTS: CONSOLEUX-R-036
  it("chooses a control from the field's type and display shape", () => {
    expect(controlKind(field({ sensitive: true }))).toBe("secret")
    expect(controlKind(field({ default_source: "generated" }))).toBe("generated")
    expect(controlKind(field({ type: "bool" }))).toBe("toggle")
    expect(controlKind(field({ type: "enum", allowed_values: ["a", "b", "c", "d"] }))).toBe("segmented")
    expect(controlKind(field({ type: "enum", allowed_values: ["a", "b", "c", "d", "e"] }))).toBe("select")
    expect(controlKind(field({ type: "int" }))).toBe("number")
    expect(controlKind(field({ type: "int", format_hint: "duration", units: ["seconds", "minutes"] }))).toBe("duration")
    expect(controlKind(field({ type: "int", format_hint: "duration" }))).toBe("number")
    expect(controlKind(field({ format_hint: "size", units: ["M", "G"] }))).toBe("size")
    expect(controlKind(field({ format_hint: "list" }))).toBe("list")
    expect(controlKind(field({ format_hint: "pair" }))).toBe("pair")
    expect(controlKind(field({ format_hint: "json_object" }))).toBe("json")
    expect(controlKind(field({ format_hint: "iana_timezone" }))).toBe("suggest")
    expect(controlKind(field({ format_hint: "url" }))).toBe("text")
    expect(controlKind(field())).toBe("text")
  })

  // REQUIREMENTS: CONSOLEUX-R-035
  it("converts unit amounts back to the spelling the Module stores", () => {
    const seconds = field({ type: "int", format_hint: "duration", units: ["seconds", "minutes", "hours"] })
    expect(splitUnitValue(seconds, "300")).toEqual({ amount: "5", unit: "minutes" })
    expect(splitUnitValue(seconds, "7200")).toEqual({ amount: "2", unit: "hours" })
    expect(splitUnitValue(seconds, "90")).toEqual({ amount: "90", unit: "seconds" })
    expect(joinUnitValue(seconds, { amount: "5", unit: "minutes" })).toBe(300)

    const bytes = field({ type: "int", format_hint: "size", units: ["B", "M", "G"] })
    expect(splitUnitValue(bytes, "20971520")).toEqual({ amount: "20", unit: "M" })
    expect(joinUnitValue(bytes, { amount: "1", unit: "G" })).toBe(1073741824)

    const kilobytes = field({ type: "int", format_hint: "size", units: ["K", "M"] })
    expect(joinUnitValue(kilobytes, { amount: "2", unit: "M" })).toBe(2048)

    const memory = field({ format_hint: "size", units: ["M", "G"] })
    expect(splitUnitValue(memory, "1G")).toEqual({ amount: "1", unit: "G" })
    expect(splitUnitValue(memory, "512m")).toEqual({ amount: "512", unit: "M" })
    expect(splitUnitValue(memory, "-1")).toBeNull()
    expect(splitUnitValue(memory, "1T")).toBeNull()
    expect(joinUnitValue(memory, { amount: "2", unit: "G" })).toBe("2G")
    expect(() => joinUnitValue(memory, { amount: "1.5", unit: "G" })).toThrow("config_integer_invalid")
  })

  it("reads and writes lists, pairs and flat JSON objects", () => {
    expect(splitList("a, b,,c")).toEqual(["a", "b", "c"])
    expect(splitList("192.0.2.1 198.51.100.1;")).toEqual(["192.0.2.1", "198.51.100.1"])
    expect(splitList("")).toEqual([])
    expect(joinList([" a ", "", "b"])).toBe("a,b")

    expect(splitPair("60, 365")).toEqual(["60", "365"])
    expect(splitPair("auto")).toBeNull()
    expect(joinPair("30", "90")).toBe("30,90")

    expect(splitJSONObject('{"a":"x","b":"y"}')).toEqual([{ key: "a", value: "x" }, { key: "b", value: "y" }])
    expect(splitJSONObject('{"a":{"nested":true}}')).toBeNull()
    expect(splitJSONObject("not json")).toBeNull()
    expect(joinJSONObject([{ key: "a", value: "x" }, { key: " ", value: "ignored" }])).toBe('{"a":"x"}')
    expect(() => joinJSONObject([{ key: "a", value: "x" }, { key: "a", value: "y" }])).toThrow("config_json_key_duplicate")
  })

  // REQUIREMENTS: CONSOLEUX-R-037 CONSOLEUX-R-038
  it("describes default sources, effects and read-only fields", () => {
    expect(defaultDisplay(field({ default_source: "inherited" }))).toBe("inherited")
    expect(defaultDisplay(field({ default_source: "host" }))).toBe("resolved")
    expect(defaultDisplay(field({ default_source: "none", input_required: true }))).toBe("required")
    expect(effectMark({ effect: "hot_reload" })).toBeNull()
    expect(effectMark({ effect: "data_migrate" })).toBe("migrate")
    expect(fieldReadOnly(field({ effect: "immutable", editable: false }))).toBe(true)
    expect(fieldReadOnly(field({ effect: "immutable", editable: true }))).toBe(false)
    expect(primaryField(field({ path: "global.virtual_domain", has_default: true }))).toBe(true)
    expect(fieldReadOnly(field({ editable: false }))).toBe(true)
    expect(fieldReadOnly(field())).toBe(false)

    const required = [
      field({ path: "demo.a", document_path: ["modules", "demo", "config", "a"], input_required: true }),
      field({ path: "demo.secret", sensitive: true, sensitive_state: "unset", input_required: true }),
    ]
    expect(missingRequired({}, required, {}).map((item) => item.path)).toEqual(["demo.a", "demo.secret"])
    expect(missingRequired({ modules: { demo: { config: { a: "x" } } } }, required, { "demo.secret": "set" })).toEqual([])
  })

  // REQUIREMENTS: CONSOLEUX-R-040
  it("leads with required, immutable and DNS fields, folds the rest and searches name, help and key", () => {
    const fields = [
      field({ path: "demo.zeta", parameter: "zeta", label: "Zeta", group: "other", input_required: true }),
      field({ path: "demo.port", parameter: "port", label: "Port", group: "access", help: "Listening port", input_required: true }),
      field({ path: "demo.domain", parameter: "domain", label: "Domain", group: "access", effect: "immutable", has_default: true }),
      field({ path: "demo.tuning", parameter: "tuning", label: "Tuning", group: "access" }),
      field({ path: "demo.size", parameter: "size", label: "Size", group: "access", input_required: true, has_default: true }),
    ]
    const sections = fieldSections(fields, "")
    expect(sections.map((section) => section.group)).toEqual(["access", "other"])
    expect(sections[0]?.fields.map((item) => item.parameter)).toEqual(["domain", "port"])
    expect(sections[0]?.advanced.map((item) => item.parameter)).toEqual(["size", "tuning"])
    expect(fieldSections(fields, "listening").flatMap((section) => section.fields).map((item) => item.parameter)).toEqual(["port"])
    expect(fieldSections(fields, "demo.zeta")[0]?.fields[0]?.parameter).toBe("zeta")
  })

  // REQUIREMENTS: CONSOLEUX-R-041
  it("lists pending changes and replays them on a newer configuration", () => {
    const port = field({ path: "demo.port", parameter: "port", type: "int", document_path: ["modules", "demo", "config", "port"] })
    const name = field({ path: "demo.name", parameter: "name", document_path: ["modules", "demo", "config", "name"] })
    const secret = field({ path: "demo.token", sensitive: true, sensitive_state: "set" })
    const saved = { modules: { demo: { config: { port: 80, name: "a" } } } }
    const draft = { modules: { demo: { config: { port: 8080, name: "a" } } } }
    const changes = pendingChanges(saved, draft, [port, name, secret], { "demo.token": "unset" })
    expect(changes.map((change) => [change.field.path, change.after.text, change.secret])).toEqual([
      ["demo.port", "8080", undefined],
      ["demo.token", "", "unset"],
    ])

    const latest = { modules: { demo: { config: { port: 81, name: "b" } } } }
    expect(replayChanges(latest, changes).map((item) => item.path)).toEqual(["demo.port"])
    expect(latest).toEqual({ modules: { demo: { config: { port: 8080, name: "b" } } } })
  })
})

describe("named choices and DNS credentials", () => {
  // REQUIREMENTS: CONSOLEUX-R-054
  it("names stored values for people", () => {
    const provider = field({ options: [{ value: "cloudflare", label: "Cloudflare" }] })
    expect(controlKind(provider)).toBe("select")
    expect(optionLabel(provider, "cloudflare", "en", "Automatic")).toBe("Cloudflare")
    expect(optionLabel(field(), "auto", "en", "Automatic")).toBe("Automatic")
    expect(optionLabel(field(), "postgres", "en", "Automatic")).toBe("PostgreSQL")
    expect(optionLabel(field({ format_hint: "language_tag" }), "ja", "en", "Automatic")).toBe("Japanese (ja)")
  })

  // REQUIREMENTS: CONSOLEUX-R-056
  it("shows the chosen provider's credentials as secret fields after the provider", () => {
    const provider = field({
      path: "lego.dns_provider",
      document_path: ["modules", "lego", "config", "dns_provider"],
      module: "lego",
      parameter: "dns_provider",
      options: [
        { value: "cloudflare", label: "Cloudflare", credentials: [{ key: "CLOUDFLARE_DNS_API_TOKEN", path: "secrets.CLOUDFLARE_DNS_API_TOKEN", optional: false, state: "unset" }] },
        { value: "alidns", label: "Alibaba Cloud DNS", credentials: [
          { key: "ALICLOUD_ACCESS_KEY", path: "secrets.ALICLOUD_ACCESS_KEY", optional: false, state: "set" },
          { key: "ALICLOUD_SECRET_KEY", path: "secrets.ALICLOUD_SECRET_KEY", optional: false, state: "unset" },
        ] },
      ],
    })
    const help = (name: string, key: string) => `${name}:${key}`
    const cloudflare = credentialFields([provider], { modules: { lego: { config: { dns_provider: "cloudflare" } } } }, help)
    expect(cloudflare.map((item) => item.path)).toEqual(["lego.dns_provider", "secrets.CLOUDFLARE_DNS_API_TOKEN"])
    expect(cloudflare[1]).toMatchObject({ sensitive: true, sensitive_state: "unset", input_required: true, module: "lego", help: "Cloudflare:CLOUDFLARE_DNS_API_TOKEN" })
    const ali = credentialFields([provider], { modules: { lego: { config: { dns_provider: "alidns" } } } }, help)
    expect(ali.slice(1).map((item) => [item.label, item.sensitive_state])).toEqual([["ALICLOUD_ACCESS_KEY", "set"], ["ALICLOUD_SECRET_KEY", "unset"]])
    expect(credentialFields([provider], {}, help)).toHaveLength(1)
  })
})

describe("domain DNS provider", () => {
  // REQUIREMENTS: CONSOLEUX-R-061
  it("folds a Module provider that inherits the domain DNS provider and asks for its credentials only once", () => {
    const credentials = [{ key: "CLOUDFLARE_DNS_API_TOKEN", path: "secrets.CLOUDFLARE_DNS_API_TOKEN", optional: false, state: "unset" as const }]
    const inherited = field({
      path: "lego.dns_provider", document_path: ["modules", "lego", "config", "dns_provider"], module: "lego", parameter: "dns_provider",
      default: "cloudflare", default_source: "inherited", options: [{ value: "cloudflare", label: "Cloudflare", credentials }],
    })
    expect(primaryField(inherited)).toBe(false)
    expect(credentialFields([inherited], {}, () => "")).toHaveLength(1)
    const overridden = { modules: { lego: { config: { dns_provider: "cloudflare" } } } }
    expect(credentialFields([inherited], overridden, () => "").map((item) => item.path)).toEqual(["lego.dns_provider", "secrets.CLOUDFLARE_DNS_API_TOKEN"])
  })

  it("resolves what a field inherits from the draft before the saved value", () => {
    const options = [{ value: "cloudflare", label: "Cloudflare", credentials: [{ key: "TOKEN", path: "secrets.TOKEN", optional: false, state: "unset" as const }] }]
    const domain = field({ path: "dynamic_dns.dns_provider", document_path: ["dynamic_dns", "dns_provider"], module: "global", default_source: "none" })
    const lego = field({
      path: "lego.dns_provider", document_path: ["modules", "lego", "config", "dns_provider"], module: "lego", parameter: "dns_provider",
      default_source: "none", inherits_from: "dynamic_dns.dns_provider", options,
    })
    const resolve = (draft: Record<string, unknown>, target = lego) => inheritedFields([domain, target], draft)[1] as ConfigField
    const chosen = { dynamic_dns: { dns_provider: "cloudflare" } }
    expect(resolve(chosen)).toMatchObject({ default: "cloudflare", default_source: "inherited" })
    expect(primaryField(resolve(chosen))).toBe(false)
    expect(credentialFields([resolve(chosen)], chosen, () => "")).toHaveLength(1)
    // Clearing the global provider also drops the value the server had resolved.
    expect(resolve({}, { ...lego, default: "cloudflare", default_source: "inherited" }).default).toBe("")
    // The engine does not inherit a provider it does not support.
    expect(resolve({ dynamic_dns: { dns_provider: "other" } }).default).toBe("")
    // With nothing to inherit the provider stays in view, and so does a saved override.
    expect(primaryField(resolve({}))).toBe(true)
    const own = { ...chosen, modules: { lego: { config: { dns_provider: "cloudflare" } } } }
    expect(fieldSections([resolve(own)], "", chosen)[0]?.advanced).toHaveLength(1)
    expect(fieldSections([resolve(own)], "", own)[0]?.fields).toHaveLength(1)
  })

  it("requires the parameters the provider in effect needs", () => {
    const options = [
      { value: "cloudflare", label: "Cloudflare", required_parameters: ["zone_identifier"] },
      { value: "alidns", label: "Alibaba Cloud DNS" },
    ]
    const fields = [
      field({ path: "dynamic_dns.dns_provider", document_path: ["dynamic_dns", "dns_provider"], module: "global", default_source: "none" }),
      field({
        path: "ddns_updater.dns_provider", document_path: ["modules", "ddns_updater", "config", "dns_provider"], module: "ddns_updater",
        parameter: "dns_provider", default_source: "none", inherits_from: "dynamic_dns.dns_provider", options,
      }),
      field({
        path: "ddns_updater.zone_identifier", document_path: ["modules", "ddns_updater", "config", "zone_identifier"], module: "ddns_updater",
        parameter: "zone_identifier", default_source: "none", advanced: true,
      }),
    ]
    const missing = (draft: Record<string, unknown>) => missingRequired(draft, credentialFields(fields, draft, () => ""), {}).map((item) => item.path)
    const global = { dynamic_dns: { dns_provider: "cloudflare" } }
    const module = (config: Record<string, unknown>) => ({ ...global, modules: { ddns_updater: { config } } })
    expect(missing({})).toEqual([])
    expect(missing(global)).toEqual(["ddns_updater.zone_identifier"])
    expect(missing(module({ zone_identifier: "zone" }))).toEqual([])
    // The Module's own provider wins over the inherited one.
    expect(missing(module({ dns_provider: "alidns" }))).toEqual([])
    // It leads the form instead of being folded away.
    expect(primaryField(credentialFields(fields, global, () => "")[2] as ConfigField)).toBe(true)
  })

  it("inherits host defaults, except a locale that follows the chosen language", () => {
    const global = (name: string, value: string) => field({ path: `global.${name}`, document_path: ["global", name], module: "global", default: value, default_source: "host" })
    const child = (name: string, source: string) => field({ path: `demo.${name}`, default_source: "inherited", inherits_from: `global.${source}` })
    const fields = [global("default_language", "en"), global("default_locale", "en-US"), child("language", "default_language"), child("locale", "default_locale")]
    const values = (draft: Record<string, unknown>) => inheritedFields(fields, draft).slice(2).map((item) => item.default)
    expect(values({})).toEqual(["en", "en-US"])
    expect(values({ global: { default_language: "zh-CN" } })).toEqual(["zh-CN", ""])
    expect(values({ global: { default_language: "zh-CN", default_locale: "zh-CN" } })).toEqual(["zh-CN", "zh-CN"])
  })
})


// REQUIREMENTS: CONSOLEUX-R-053
it("keeps staged credentials across tabs and drops them with the removed Module", () => {
  const fields = [field({ sensitive: true, input_required: true })]
  const config = { modules: { demo: {} } }
  try {
    stageBootstrapConfig("ws", "v1", config, fields, { "demo.value": "set" }, { "demo.value": "secret" })
    stageBootstrapConfig("ws", "v1", config, fields)
    expect(bootstrapDraft()?.values["demo.value"]).toBe("secret")
    expect(bootstrapDraft()?.config).toEqual(config)
    expect(() => stageBootstrapConfig("ws", "v2", {}, fields)).toThrow("config_precondition_failed")
    stageBootstrapConfig("ws", "v1", {}, fields)
    expect(bootstrapDraft()?.values).toEqual({})
    expect(bootstrapDraft()?.operations).toEqual({})
  } finally {
    clearBootstrapDraft()
  }
})

it("checks supplied values but defers missing inputs until review", () => {
  const count = field({ type: "int", input_required: true, constraints: { minimum: 1, maximum: 8 } })
  expect(constraintIssue(count, "")).toBe("")
  expect(constraintIssue(count, "0")).toBe("≥ 1")
  expect(constraintIssue(count, "9")).toBe("≤ 8")
  expect(constraintIssue(count, "2")).toBe("")
  const dns = field({ constraints: { format: "dns_name" } })
  for (const value of ["https://test", "192.0.2.1", "a..test", "-bad.test"]) expect(constraintIssue(dns, value)).not.toBe("")
  expect(constraintIssue(dns, "Home.example.test.")).toBe("")
  expect(constraintIssue(field({ constraints: { pattern: "^/" } }), "relative")).toBe("^/")
})

it("inherits only the editable legacy Samba template and keeps the Module selected", () => {
  const ad = field({ path: "samba_dc.domain", document_path: ["modules", "samba_dc", "config", "domain"] })
  const config = { global: { base_domain: "example.test", email: "admin@example.test" }, modules: { samba_dc: { config: { domain: "ad.test" } } } }
  inheritInitialDomain(config, [ad])
  expect(config.modules.samba_dc.config.domain).toBe("ad.test")
  config.modules.samba_dc.config.domain = "example.test"
  inheritInitialDomain(config, [{ ...ad, editable: false }])
  expect(config.modules.samba_dc.config.domain).toBe("example.test")
  inheritInitialDomain(config, [ad])
  expect(config.modules.samba_dc).toEqual({})
})

it("uses Gopeed defaults only when needed by an older manifest and preserves overrides", () => {
  const fields = ["max_users", "max_running_users", "service_api_workspace", "service_api_url", "default_user_policy"].map(parameter =>
    field({ module: "gopeed", parameter, type: parameter.startsWith("max_") ? "int" : "string",
      input_required: true, document_path: ["modules", "gopeed", "config", parameter] }))
  const config = { modules: { gopeed: { config: { max_users: 5 } } } }
  const legacy = setupFields("studio", fields)
  expect(missingRequired(config, legacy, {}).map(f => f.parameter)).toEqual(["service_api_url"])
  expect(legacy.filter(primaryField).map(f => f.parameter)).toEqual(["service_api_url"])
  applySetupValues(config, legacy)
  expect(config.modules.gopeed.config).toEqual({
    max_users: 5, max_running_users: 2, service_api_workspace: "studio",
    default_user_policy: expect.stringContaining('"storage_quota_bytes":107374182400'),
  })
  const current = { modules: { gopeed: {} } }
  applySetupValues(current, setupFields("studio", fields.map(f => ({ ...f, input_required: false, has_default: true }))))
  expect(current.modules.gopeed).toEqual({})
  const absent = { modules: {} }
  applySetupValues(absent, legacy)
  expect(absent.modules).toEqual({})
})

it("does not count an opened but blank secret input as a change", () => {
  const secret = field({ path: "demo.token", sensitive: true, input_required: true })
  const pending = (operation: "set" | "unset", value: string) => {
    const operations = settledOperations({ "demo.token": operation }, { "demo.token": value })
    return [pendingChanges({}, {}, [secret], operations).length, missingRequired({}, [secret], operations).length]
  }
  expect(pending("set", "")).toEqual([0, 1])
  expect(pending("set", "x")).toEqual([1, 0])
  expect(pending("unset", "")).toEqual([1, 1])
})
