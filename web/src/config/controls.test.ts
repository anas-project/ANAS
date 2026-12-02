import { describe, expect, it } from "vitest"

import {
  credentialFields,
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
    expect(fieldReadOnly(field({ effect: "immutable" }))).toBe(true)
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
})

