// @vitest-environment vue-host
// REQUIREMENTS: CONSOLEUX-R-053 CONSOLEUX-R-057 CONSOLEUX-R-066
import { beforeEach, describe, expect, it, vi } from "vitest"
import { createRenderer, type Component } from "vue"

import { api } from "./api/client"
import { getWorkspaceConfig, putWorkspaceConfig, validateWorkspaceConfig } from "./api/config"
import { listJobs, planWorkspaceDeployment } from "./api/deployment"
import { getWorkspaceRuntime } from "./api/lifecycle"
import { getWorkspaceModules, updateWorkspaceModules } from "./api/modules"
import { listDeployments } from "./api/workspace"
import WorkspaceDeployment from "./deployment/WorkspaceDeployment.vue"
import { messages } from "./i18n/messages"
import ModuleSelection from "./modules/ModuleSelection.vue"
import FirstRunGuide from "./overview/FirstRunGuide.vue"
import WorkspaceOverview from "./overview/WorkspaceOverview.vue"

vi.mock("./api/config", () => ({ getWorkspaceConfig: vi.fn(), putWorkspaceConfig: vi.fn(), validateWorkspaceConfig: vi.fn() }))
vi.mock("./api/modules", () => ({ getWorkspaceModules: vi.fn(), updateWorkspaceModules: vi.fn() }))
vi.mock("./api/deployment", () => ({
  listJobs: vi.fn(async () => ({ items: [], next_cursor: null })), getJob: vi.fn(), newIdempotencyKey: vi.fn(),
  applyWorkspaceDeployment: vi.fn(), issueDeploymentStepUp: vi.fn(), planWorkspaceDeployment: vi.fn(),
}))
vi.mock("./api/client", () => ({ api: { GET: vi.fn() } }))
vi.mock("./api/lifecycle", () => ({ getWorkspaceRuntime: vi.fn(async () => ({ runtime_status: "running" })) }))
vi.mock("./api/maintenance", () => ({ listBackups: vi.fn(async () => ({ backups: [] })), listSnapshots: vi.fn(async () => ({ snapshots: [] })) }))
vi.mock("./api/workspace", () => ({ listDeployments: vi.fn(async () => ({ items: [] })) }))
vi.mock("./preferences", () => ({ rememberedSelection: () => null, rememberSelection: () => {} }))
// Element Plus needs a browser; plain frames keep the titles and slots.
const frame = vi.hoisted(() => async () => {
  const { defineComponent, h } = await import("vue")
  return defineComponent({ props: { open: Boolean, title: String }, setup: (props, { slots }) => () => h("div", [props.title, slots.default?.()]) })
})
vi.mock("./ui", async () => {
  const stub = await frame()
  return { ElAlert: stub, ElButton: stub, ElCollapse: stub, ElCollapseItem: stub, ElProgress: stub, ElTag: stub }
})
vi.mock("./components/ModalDialog.vue", async () => ({ default: await frame() }))
vi.mock("./components/StepUpDialog.vue", async () => ({ default: { render: () => null } }))
vi.mock("./components/ConfirmDialog.vue", async () => ({ default: { render: () => null } }))

class HostNode {
  children: HostNode[] = []
  props: Record<string, unknown> = {}
  parent: HostNode | null = null
  constructor(readonly tag: string, public text = "") {}
  addEventListener(): void {}
}
function detach(node: HostNode): void {
  node.parent?.children.splice(node.parent.children.indexOf(node), 1)
  node.parent = null
}
const renderer = createRenderer<HostNode, HostNode>({
  createElement: (tag) => new HostNode(tag),
  createText: (text) => new HostNode("text", text),
  createComment: () => new HostNode("comment"),
  setText: (node, text) => { node.text = text },
  setElementText: (node, text) => { node.children = []; node.text = text },
  insert: (node, parent, anchor) => {
    detach(node)
    parent.children.splice(anchor ? parent.children.indexOf(anchor) : parent.children.length, 0, node)
    node.parent = parent
  },
  remove: detach,
  parentNode: (node) => node.parent,
  nextSibling: (node) => node.parent?.children[node.parent.children.indexOf(node) + 1] ?? null,
  patchProp: (node, key, _previous, value) => { node.props[key] = value },
})
function content(node: HostNode): string { return node.text + node.children.map(content).join("") }
function find(node: HostNode, match: (node: HostNode) => boolean): HostNode[] {
  return [...(match(node) ? [node] : []), ...node.children.flatMap((child) => find(child, match))]
}
function hook(root: HostNode, name: string): HostNode {
  const found = find(root, (node) => name in node.props)[0]
  expect(found, name).toBeDefined()
  return found!
}
async function mount(component: Component, props: Record<string, unknown>): Promise<HostNode> {
  const root = new HostNode("root")
  renderer.createApp(component, { workspaceId: "main", csrf: "csrf", locale: "zh-CN", ...props }).mount(root)
  await new Promise((resolve) => setTimeout(resolve, 0))
  return root
}

const text = messages["zh-CN"]
const deployment = (id: string, status: string, failure: string | null = null) => ({
  id, status, failure, created_at: "2026-12-25T00:00:00Z", activated_at: null,
})
const module = (name: string, title: string, extra: Record<string, unknown> = {}) => ({
  name, title, category: "app", requires: [], contracts: [], provides: [], provides_contracts: [], required_capabilities: [], applications: [], ...extra,
})
const catalog = [
  module("samba_dc", "Samba DC", { category: "identity" }),
  module("oauth2_proxy", "OAuth2 Proxy", { category: "identity", provides: ["forward_auth"], requires: ["samba_dc"] }),
  module("lam", "LAM", { requires: ["samba_dc"], required_capabilities: ["forward_auth"] }),
]
const required = {
  path: "lam.password", document_path: ["modules", "lam", "config", "password"], module: "lam", parameter: "password", label: "管理密码",
  type: "string", allowed_values: [], constraints: {}, sensitive: false, input_required: true, has_default: false, editable: true,
}
function serve(selected: string[], fields: unknown[] = []): void {
  vi.mocked(getWorkspaceModules).mockResolvedValue({ data: { modules: catalog, capabilities: [] }, etag: null } as never)
  vi.mocked(getWorkspaceConfig).mockImplementation(async () => ({ etag: null, data: {
    managed: true, fields: structuredClone(fields), available_modules: catalog.map((item) => item.name),
    config: { global: { base_domain: "home.test" }, modules: Object.fromEntries(selected.map((name) => [name, {}])) },
  } }) as never)
}
beforeEach(() => serve(["samba_dc"]))

describe("first-run overview", () => {
  it("claims finished Module settings only after Modules are chosen", async () => {
    expect(content(await mount(FirstRunGuide, { refreshRevision: 0 }))).toContain(text.firstRunSettingsPending)
    serve(["samba_dc", "oauth2_proxy", "lam"])
    expect(content(await mount(FirstRunGuide, { refreshRevision: 0 }))).toContain(text.firstRunSettingsDone)
  })
})

describe("Module selection", () => {
  it("lists every Module it counts and words a single provider correctly", async () => {
    const root = await mount(ModuleSelection, {})
    const card = find(root, (node) => node.props["data-module-card"] === "lam")[0]!
    ;(card.props.onClick as () => void)()
    await new Promise((resolve) => setTimeout(resolve, 0))
    // samba_dc was already in the new workspace's configuration.
    expect(content(hook(root, "data-selection-bar"))).toContain("已选 2 个 Module")
    expect(content(hook(root, "data-selected-names"))).toBe("LAM 和 Samba DC")
    const choose = find(root, (node) => node.tag === "button" && content(node) === text.selectChooseProvider)[0]!
    ;(choose.props.onClick as () => void)()
    await new Promise((resolve) => setTimeout(resolve, 0))
    expect(content(root)).toContain(text.selectProviderHelpOne)
    expect(content(root)).not.toContain(text.selectProviderHelp)
  })

  // REQUIREMENTS: CONSOLEUX-R-053
  it("does not offer a Module whose host is not prepared", async () => {
    const incus = module("incus", "Incus", { category: "compute", host_prerequisite: "incus" })
    const modules = [...catalog, incus, module("runner", "Runner", { requires: ["incus"] })]
    vi.mocked(getWorkspaceModules).mockResolvedValue({ data: { modules, capabilities: [] }, etag: null } as never)
    const root = await mount(ModuleSelection, {})
    for (const name of ["incus", "runner"]) {
      const card = find(root, (node) => node.props["data-module-card"] === name)[0]!
      expect(card.props["aria-disabled"]).toBe(true)
      expect(content(card)).toContain(text.selectHostPrepare)
      ;(card.props.onClick as () => void)()
    }
    await new Promise((resolve) => setTimeout(resolve, 0))
    expect(content(hook(root, "data-selected-names"))).toBe("Samba DC")
  })
})

describe("bootstrap review", () => {
  const props = { consoleState: "bootstrap", authenticationSource: "local", configRevision: 0 }
  const confirm = (root: HostNode) => find(root, (node) => node.tag === "button" && content(node).trim() === text.confirmPlan)[0]!

  it("links each missing item and explains the disabled button", async () => {
    serve(["samba_dc", "lam"], [required])
    const root = await mount(WorkspaceDeployment, props)
    const status = hook(root, "data-review-status")
    expect(content(status)).toContain("还差 2 项必填")
    expect(find(status, (node) => node.tag === "a").map((node) => [content(node), node.props.href])).toEqual([
      ["还差一个访问认证（Forward Auth）提供者", "#/w/main/modules"],
      ["LAM · 管理密码", "#/w/main/config/lam"],
    ])
    expect(confirm(root).props.disabled).toBe(true)
    expect(content(hook(root, "data-blocked-reason"))).toContain("还差 2 项必填")
  })

  it("blocks a selected Module whose host is not prepared", async () => {
    const modules = [...catalog, module("incus", "Incus", { host_prerequisite: "incus" })]
    vi.mocked(getWorkspaceModules).mockResolvedValue({ data: { modules, capabilities: [] }, etag: null } as never)
    vi.mocked(getWorkspaceConfig).mockResolvedValue({ etag: null, data: {
      managed: true, fields: [], available_modules: modules.map((item) => item.name),
      config: { global: { base_domain: "home.test" }, modules: { samba_dc: {}, incus: {} } },
    } } as never)
    const root = await mount(WorkspaceDeployment, props)
    const links = find(hook(root, "data-review-status"), (node) => node.tag === "a")
    expect(links.map((node) => [content(node), node.props.href])).toEqual([[`Incus · ${text.selectHostPrepare}`, "#/w/main/modules"]])
    expect(confirm(root).props.disabled).toBe(true)
  })

  it("summarizes a complete configuration by name", async () => {
    serve(["samba_dc", "oauth2_proxy", "lam"])
    const root = await mount(WorkspaceDeployment, props)
    expect(content(hook(root, "data-review-status"))).toBe(text.reviewReady)
    const facts = find(root, (node) => node.tag === "dl")[0]!
    expect(facts.children.map(content).filter(Boolean).slice(0, 3)).toEqual([
      "global.base_domainhome.test · 公网域名（ACME）", "应用LAM", "依赖的组件OAuth2 Proxy 和 Samba DC",
    ])
    expect(confirm(root).props.disabled).toBe(false)
    expect(find(root, (node) => "data-blocked-reason" in node.props)).toEqual([])
  })
})

describe("restart after the first configuration is saved", () => {
  const props = { consoleState: "bootstrap", authenticationSource: "local", configRevision: 0 }

  async function confirmSaved(state: string | null, wait: number) {
    const config = { global: { base_domain: "home.test" }, modules: { samba_dc: {} } }
    vi.mocked(getWorkspaceConfig).mockImplementation(async () => ({ etag: `"cfgv-${"1".repeat(64)}"`, data: {
      managed: true, fields: [], available_modules: ["samba_dc"], config, gopeed_setup: "pending",
    } }) as never)
    vi.mocked(validateWorkspaceConfig).mockResolvedValue({ base_validator: `cfgv-${"1".repeat(64)}`, config, changes: [] } as never)
    vi.mocked(putWorkspaceConfig).mockResolvedValue({ etag: `"cfgv-${"2".repeat(64)}"`, data: { gopeed_setup: "restarting", config, fields: [] } } as never)
    vi.mocked(api.GET).mockImplementation((async () => {
      if (state === null) throw new TypeError("Failed to fetch")
      return { data: { console_state: state } }
    }) as never)
    vi.mocked(updateWorkspaceModules).mockClear()
    const leftBootstrap = vi.fn()
    const root = await mount(WorkspaceDeployment, { ...props, onLeftBootstrap: leftBootstrap })
    const button = find(root, (node) => node.tag === "button" && content(node).trim() === text.confirmPlan)[0]!
    vi.useFakeTimers()
    try {
      ;(button.props.onClick as () => void)()
      await vi.advanceTimersByTimeAsync(wait)
    } finally {
      vi.useRealTimers()
    }
    expect(updateWorkspaceModules).not.toHaveBeenCalled()
    expect(planWorkspaceDeployment).not.toHaveBeenCalled()
    // No spinner is left in either case.
    expect(content(root)).not.toContain(text.planning)
    return { root, leftBootstrap }
  }

  it("hands over when the console comes back in enrollment", async () => {
    const { root, leftBootstrap } = await confirmSaved("enrollment", 2000)
    expect(leftBootstrap).toHaveBeenCalledOnce()
    expect(find(root, (node) => "data-restart-reload" in node.props)).toEqual([])
  })

  it("offers a reload when the console does not come back", async () => {
    const { root, leftBootstrap } = await confirmSaved(null, 100_000)
    expect(leftBootstrap).not.toHaveBeenCalled()
    expect(content(root)).toContain("控制台重启后未在预期时间内恢复")
    expect(content(hook(root, "data-restart-reload")).trim()).toBe(text.reload)
  })
})

describe("overview cards", () => {
  const system = { certificate_issuer: "none", backup_target_ids: [], workspace_ids: ["main"], console_state: "bootstrap" }
  const job = { id: "a", kind: "deployment.apply", workspace_id: "main", status: "succeeded", created_at: "2026-12-25T00:00:00Z" }
  const render = (full: boolean) => mount(WorkspaceOverview, { system, full, insecureTransport: false, refreshRevision: 0 })
  const cards = (root: HostNode, name: string) => find(root, (node) => name in node.props)

  it("shows only what a bootstrap session can read", async () => {
    vi.mocked(listJobs).mockResolvedValue({ items: [job], next_cursor: null } as never)
    const root = await render(false)
    expect(listDeployments).not.toHaveBeenCalled()
    expect(getWorkspaceRuntime).not.toHaveBeenCalled()
    expect(cards(root, "data-deployment-card")).toEqual([])
    expect(cards(root, "data-certificate-card")).toEqual([])
    expect(content(root)).not.toContain(text.overviewNoDeployment)
    expect(content(root)).not.toContain(text.overviewCertificateNone)
    expect(content(hook(root, "data-job-count"))).toBe("1")
  })

  it("keeps the certificate hint before the first deployment and every card when signed in", async () => {
    vi.mocked(listJobs).mockResolvedValue({ items: [], next_cursor: null } as never)
    expect(content(await render(false))).toContain(text.overviewCertificateNone)
    vi.mocked(listJobs).mockResolvedValue({ items: [job], next_cursor: null } as never)
    const full = await render(true)
    expect(cards(full, "data-deployment-card")).toHaveLength(1)
    expect(cards(full, "data-certificate-card")).toHaveLength(1)
    expect(content(hook(full, "data-job-count"))).toBe("0")
  })

  it("shows the deployment in effect instead of a newer unapplied one", async () => {
    vi.mocked(listDeployments).mockResolvedValueOnce({ items: [deployment("d3", "ready"), deployment("d2", "active"), deployment("d1", "previous")] } as never)
    const active = content(hook(await render(true), "data-deployment-card"))
    expect(active).toContain("d2")
    expect(active).toContain(text.state_active)
    expect(active).not.toContain("d3")
    vi.mocked(listDeployments).mockResolvedValueOnce({ items: [deployment("d3", "ready"), deployment("d1", "failed", "failed")] } as never)
    expect(content(hook(await render(true), "data-deployment-card"))).toContain("d3")
  })
})

describe("deployment history", () => {
  it("names replaced deployments and offers rollback only for them", async () => {
    vi.mocked(listDeployments).mockResolvedValueOnce({ items: [
      deployment("d5", "ready"), deployment("d4", "failed", "failed"), deployment("d3", "active"),
      deployment("d2", "previous", "failed"), deployment("d1", "previous"),
    ] } as never)
    const root = await mount(WorkspaceDeployment, { consoleState: "full", authenticationSource: "local", configRevision: 0 })
    const rows = find(root, (node) => node.tag === "tr" && node.children.some((cell) => cell.tag === "td")).map(content)
    const state = [text.state_ready, text.state_failed, text.state_active, text.state_previous, text.state_previous]
    expect(rows).toHaveLength(5)
    rows.forEach((row, index) => expect(row).toContain(state[index]))
    expect(rows.map((row) => row.includes(text.rollbackPreviewAction))).toEqual([false, false, false, true, true])
  })
})
