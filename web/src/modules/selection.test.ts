// REQUIREMENTS: CONSOLEUX-R-053
import { describe, expect, it } from "vitest"

import {
  splitIAMProviders,
  moduleGroups,
  consumedCapabilities,
  deselectModule,
  documentPathValue,
  ruleValue,
  exclusiveCapabilityNames,
  exclusiveProvider,
  setDocumentPathValue,
  selectExclusive,
  missingCapabilities,
  missingDependencies,
  moduleCardSummary,
  moduleCardTitle,
  moduleIndex,
  neededBy,
  selectModule,
  selectionChanges,
  type ModuleState,
} from "./selection"

function module(name: string, extra: Partial<ModuleState> = {}): ModuleState {
  return {
    name, configuration_state: "available", installed_release: null, desired_release: null, deployed_release: null,
    runtime: "not_deployed", health: "unknown", containers: 0, dependencies: [], entry_points: [], applications: [],
    title: `${name} title`, description: `${name} description`, category: "", requires: [], required_capabilities: [], provides: [], has_icon: false, contracts: [], provides_contracts: [], lifecycle: "release",
    ...extra,
  }
}

const index = moduleIndex([
  module("traefik"),
  module("lego"),
  module("ddns_go", { requires: ["traefik"] }),
  module("forgejo", { requires: ["traefik", "postgres"], required_capabilities: ["iam"] }),
  module("postgres"),
  module("samba_dc", { provides: ["directory"] }),
  module("iam_fixture", { provides: ["iam"] }),
  module("llng", { provides: ["iam"] }),
])

describe("Module selection", () => {
  it("checks missing dependencies even for a previously saved selection", () => {
    expect(missingDependencies(new Set(["forgejo"]), index)).toEqual(["postgres", "traefik"])
    expect(missingDependencies(new Set(["unknown"]), index)).toEqual(["unknown"])
    expect(missingDependencies(selectModule(new Set(), "forgejo", index), index)).toEqual([])
  })

  it("selects a Module together with everything it requires", () => {
    expect([...selectModule(new Set(), "forgejo", index)].sort()).toEqual(["forgejo", "postgres", "traefik"])
  })

  it("keeps a Module another selected Module still needs", () => {
    const selected = selectModule(new Set(), "ddns_go", index)
    expect(neededBy("traefik", selected, index)).toEqual(["ddns_go"])
    expect(deselectModule(selected, "traefik", index)).toEqual(selected)
    const without = deselectModule(selected, "ddns_go", index)
    expect([...deselectModule(without, "traefik", index)]).toEqual([])
  })

  it("names the providers of a capability no selected Module provides", () => {
    const selected = selectModule(new Set(), "forgejo", index)
    expect(missingCapabilities(selected, index)).toEqual([{ capability: "iam", neededBy: ["forgejo"], providers: ["iam_fixture", "llng"] }])
    expect(missingCapabilities(new Set([...selected, "llng"]), index)).toEqual([])
  })

  it("lists what saving adds and removes", () => {
    expect(selectionChanges(new Set(["a", "b"]), new Set(["b", "c"]))).toEqual({ added: ["c"], removed: ["a"] })
  })

  it("prefers the Module's own title and summary, then the application entry", () => {
    const named = module("x", { title: "X 模块", description: "做 X", applications: [{ name: "x", display_name: "X App", summary: "Does X" }] })
    expect(moduleCardTitle(named)).toBe("X 模块")
    expect(moduleCardSummary(named)).toBe("做 X")
    const bare = module("y", { title: "", description: "", applications: [{ name: "y", display_name: "Y App", summary: "Does Y" }] })
    expect(moduleCardTitle(bare)).toBe("Y App")
    expect(moduleCardSummary(bare)).toBe("Does Y")
  })
})

describe("add-ons and capabilities", () => {
  // REQUIREMENTS: CONSOLEUX-R-059
  it("groups leaves as selectable, depended-on Modules and providers as infrastructure, and add-ons under their parent", () => {
    const groups = moduleGroups([
      module("nextcloud", { category: "app", requires: ["traefik", "postgres"], required_capabilities: ["iam"] }),
      module("collabora", { category: "app", requires: ["nextcloud"] }),
      module("traefik", { category: "network", requires: ["lego"] }),
      module("lego", { category: "certificate" }),
      module("postgres", { category: "database" }),
      module("mariadb", { category: "database" }),
      module("samba_fs", { category: "storage" }),
      module("lam", { category: "identity" }),
      module("llng", { category: "identity", provides: ["iam"] }),
    ])
    expect(groups.get("collabora")).toEqual({ kind: "addon", parent: "nextcloud" })
    expect(groups.get("nextcloud")).toEqual({ kind: "selectable", category: "app" })
    for (const name of ["traefik", "lego", "postgres", "llng"]) expect(groups.get(name)).toMatchObject({ kind: "infrastructure" })
    expect(groups.get("samba_fs")).toEqual({ kind: "selectable", category: "storage" })
    expect(groups.get("lam")).toEqual({ kind: "selectable", category: "identity" })
    expect(groups.get("mariadb")).toEqual({ kind: "selectable", category: "database" })
  })

  it("tags only capabilities some Module consumes", () => {
    expect([...consumedCapabilities([...index.values()])]).toEqual(["iam"])
  })
})

describe("contracts", () => {
  // REQUIREMENTS: CONSOLEUX-R-059
  const database = { name: "relational_database", interfaces: ["postgres", "mariadb"], default: "postgres", optional: false }
  const catalog = moduleIndex([
    module("nextcloud", { category: "app", contracts: [database] }),
    module("postgres", { category: "database", provides_contracts: [{ name: "relational_database", interface: "postgres" }] }),
    module("mariadb", { category: "database", provides_contracts: [{ name: "relational_database", interface: "mariadb" }] }),
  ])

  it("requires a compatible provider for mandatory contracts only", () => {
    expect(missingDependencies(new Set(["nextcloud"]), catalog)).toEqual(["postgres"])
    expect(missingDependencies(new Set(["nextcloud", "mariadb"]), catalog)).toEqual([])
    const optional = moduleIndex([module("app", { contracts: [{ ...database, optional: true }] })])
    expect(missingDependencies(new Set(["app"]), optional)).toEqual([])
  })

  it("adds the default provider unless a selected Module already provides the contract", () => {
    expect([...selectModule(new Set(), "nextcloud", catalog)].sort()).toEqual(["nextcloud", "postgres"])
    expect([...selectModule(new Set(["mariadb"]), "nextcloud", catalog)].sort()).toEqual(["mariadb", "nextcloud"])
    expect(neededBy("mariadb", new Set(["mariadb", "nextcloud"]), catalog)).toEqual(["nextcloud"])
  })

  it("treats every provider of a consumed contract as infrastructure", () => {
    const groups = moduleGroups([...catalog.values()])
    expect(groups.get("postgres")).toEqual({ kind: "infrastructure", category: "database" })
    expect(groups.get("mariadb")).toEqual({ kind: "infrastructure", category: "database" })
  })
})


describe("exclusive capabilities", () => {
  // REQUIREMENTS: CONSOLEUX-R-064
  const catalog = moduleIndex([
    module("llng", { provides: ["iam"] }),
    module("authentik", { provides: ["iam"] }),
    module("nextcloud", { category: "app", required_capabilities: ["iam"] }),
  ])

  it("replaces the selected IAM provider with the newly chosen one", () => {
    const result = selectExclusive(new Set(["nextcloud", "llng"]), "authentik", catalog, ["iam"])
    expect([...result.selected].sort()).toEqual(["authentik", "nextcloud"])
    expect(result.replaced).toEqual(["llng"])
    expect(exclusiveProvider(result.selected, "iam", catalog)).toBe("authentik")
    expect(exclusiveProvider(new Set(["llng", "authentik"]), "iam", catalog)).toBeNull()
  })
})

describe("server capability rules", () => {
  // REQUIREMENTS: CONSOLEUX-R-065
  it("takes exclusive capabilities and their config path from the rules", () => {
    const rules = [
      { name: "iam", selection: "explicit" as const, exclusive: true, config_path: ["identity", "iam", "provider"], providers: [] },
      { name: "forward_auth", selection: "auto" as const, exclusive: false, config_path: [], providers: [] },
    ]
    expect(exclusiveCapabilityNames(rules)).toEqual(["iam"])
    const document: Record<string, unknown> = { global: {} }
    setDocumentPathValue(document, rules[0]!.config_path, "llng")
    expect(documentPathValue(document, rules[0]!.config_path)).toBe("llng")
    setDocumentPathValue(document, rules[0]!.config_path, null)
    expect(document).toEqual({ global: {} })
  })
})

describe("dynamic DNS rule", () => {
  // REQUIREMENTS: CONSOLEUX-R-065
  const rule = { name: "dynamic_dns", selection: "explicit" as const, exclusive: false, config_path: ["dynamic_dns", "provider"], providers: ["ddns_go", "ddns_updater"], auto_value: "auto" }
  const catalog = moduleIndex([module("ddns_go"), module("ddns_updater")])
  it("names an updater while one is selected and clears it when none is", () => {
    expect(ruleValue(rule, new Set(["ddns_go"]), catalog, null)).toBe("auto")
    expect(ruleValue(rule, new Set(["ddns_go"]), catalog, "ddns_go")).toBe("ddns_go")
    expect(ruleValue(rule, new Set(["ddns_go"]), catalog, "ddns_updater")).toBe("auto")
    expect(ruleValue(rule, new Set(), catalog, "auto")).toBeNull()
  })
})

describe("splitIAMProviders", () => {
  it("is null when one provider serves every protocol", () => {
    expect(splitIAMProviders({ identity: { iam: { provider: "llng" } } })).toBeNull()
  })
  it("names the IAM of each protocol, falling back to provider", () => {
    expect(splitIAMProviders({ identity: { iam: { oidc_provider: " LLNG ", saml_provider: "saml_idp" } } })).toEqual({ oidc: "llng", saml: "saml_idp", providers: ["llng", "saml_idp"] })
    expect(splitIAMProviders({ identity: { iam: { provider: "llng", oidc_provider: "llng" } } })).toEqual({ oidc: "llng", saml: "llng", providers: ["llng"] })
  })
})
