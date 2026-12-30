// @vitest-environment vue-host
// REQUIREMENTS: CONSOLE-R-034 CONSOLEUX-R-017 CONSOLEUX-R-027 CONSOLEUX-R-051
import { beforeEach, describe, expect, it, vi } from "vitest"
import { createRenderer, type Component } from "vue"

import { getWorkspaceRuntime } from "../api/lifecycle"
import { configureWorkspaceModule, getModuleCatalog, getWorkspaceModules, updateWorkspaceModules } from "../api/modules"
import { messages } from "../i18n/messages"
import WorkspaceLifecycle from "../lifecycle/WorkspaceLifecycle.vue"
import ModuleDetail from "./ModuleDetail.vue"
import WorkspaceModules from "./WorkspaceModules.vue"

const skip = vi.hoisted(() => async () => { throw new Error("not available") })
vi.mock("../api/modules", () => ({
  getWorkspaceModules: vi.fn(), getModuleCatalog: vi.fn(), updateWorkspaceModules: vi.fn(),
  configureWorkspaceModule: vi.fn(), administerUserInstances: vi.fn(),
}))
vi.mock("../api/lifecycle", () => ({ getWorkspaceRuntime: vi.fn(), previewModuleLifecycle: vi.fn(), executeModuleLifecycle: vi.fn() }))
vi.mock("../api/deployment", () => ({ newIdempotencyKey: vi.fn() }))
vi.mock("../api/config", () => ({ getWorkspaceConfig: skip }))
vi.mock("../api/maintenance", () => ({ listLocalAdmins: skip }))
vi.mock("../api/network", () => ({ getWorkspaceLeaseNetworks: skip }))
vi.mock("../api/workspace", () => ({ listModuleCommands: skip }))
// Tab contents and dialogs are not under test; Element Plus needs a browser.
const empty = vi.hoisted(() => async () => ({ default: { render: () => null } }))
// The confirmation becomes a plain element whose props and listeners tests reach.
vi.mock("../components/ConfirmDialog.vue", async () => {
  const { h } = await import("vue")
  return { default: { inheritAttrs: false, render(this: { $attrs: Record<string, unknown> }) { return h("confirm", this.$attrs) } } }
})
vi.mock("../config/SettingsForm.vue", empty)
vi.mock("../maintenance/WorkspaceMaintenance.vue", empty)
vi.mock("../network/WorkspaceNetwork.vue", empty)
vi.mock("./ModuleCommands.vue", empty)

class HostNode {
  children: HostNode[] = []
  props: Record<string, unknown> = {}
  parent: HostNode | null = null
  constructor(readonly tag: string, public text = "") {}
  get options(): HostNode[] { return find(this, (node) => node.tag === "option") }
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
const settle = () => new Promise((resolve) => setTimeout(resolve, 0))
async function mount(component: Component, props: Record<string, unknown>): Promise<HostNode> {
  const root = new HostNode("root")
  renderer.createApp(component, { workspaceId: "main", csrf: "csrf", locale: "zh-CN", ...props }).mount(root)
  await settle()
  return root
}

async function click(node: HostNode, listener: string): Promise<void> {
  ;(node.props[listener] as () => void)()
  await settle()
}

const text = messages["zh-CN"]
const module = (name: string, title: string, extra: Record<string, unknown> = {}) => ({
  name, title, description: "", applications: [], configuration_state: "selected", installed_release: "1.0-1", deployed_release: "1.0-1",
  runtime: "running", health: "healthy", containers: 1, container_events: [], dependencies: [], entry_points: [], ...extra,
})
const modules = [
  module("nextcloud", "网盘", {
    dependencies: ["postgres", "unlisted"],
    entry_points: [
      { id: "local_recovery", uri: "https://cloud.example.test/login?direct=1", authentication: "local" },
      { id: "web", uri: "https://cloud.example.test/", authentication: "iam" },
    ],
  }),
  module("postgres", "数据库"),
]
const detail = { module: "nextcloud", tab: null, authenticationSource: "local", backupTargetIds: [], canConfigure: false, refreshRevision: 0 }
const classes = (node: HostNode) => String(node.props.class).split(" ")

beforeEach(() => {
  vi.clearAllMocks()
  vi.mocked(getWorkspaceModules).mockResolvedValue({ etag: "\"1\"", data: { workspace_id: "main", active_deployment: "d1", modules } } as never)
  vi.mocked(getModuleCatalog).mockResolvedValue({ catalog: { source: "test", modules: [{ module: "nextcloud", release: "1.0-1" }] } } as never)
  vi.mocked(getWorkspaceRuntime).mockResolvedValue({ module_runtime: [{ module: "postgres" }, { module: "unlisted" }] } as never)
})

describe("Module list", () => {
  it("opens a Module's web page in a new tab, only where it has one", async () => {
    const root = await mount(WorkspaceModules, { refreshRevision: 0 })
    const links = find(root, (node) => "data-module-open" in node.props)
    expect(links.map((node) => node.props.href)).toEqual(["https://cloud.example.test/"])
    expect(links[0]!.props).toMatchObject({ target: "_blank", rel: "noopener noreferrer" })
  })

  it("draws every row action as the same button and marks stopping as dangerous", async () => {
    const root = await mount(WorkspaceModules, { refreshRevision: 0 })
    const row = find(root, (node) => node.props["data-module"] === "nextcloud")[0]!
    const actions = find(row, (node) => node.tag === "button" || "data-module-open" in node.props)
    expect(actions.map((node) => content(node).trim())).toEqual([text.moduleOpen, text.lifecycleRestart, text.lifecycleStop, text.moduleDisable])
    for (const action of actions) expect(classes(action)).toEqual(expect.arrayContaining(["secondary-button", "button-small"]))
    expect(actions.map((node) => classes(node).includes("button-danger"))).toEqual([false, false, true, true])
  })

  it("updates the selected Modules only after the confirmation that lists them", async () => {
    vi.mocked(getModuleCatalog).mockResolvedValue({ catalog: { source: "test", modules: [{ module: "nextcloud", release: "1.1-1" }] } } as never)
    vi.mocked(updateWorkspaceModules).mockResolvedValue({ job: { id: "update-a" } } as never)
    const jobs: string[] = []
    const root = await mount(WorkspaceModules, { refreshRevision: 0, onJobCreated: (id: string) => jobs.push(id) })
    const dialog = () => find(root, (node) => node.tag === "confirm" && node.props.title === text.moduleUpdate)[0]!
    await click(find(root, (node) => "data-modules-update" in node.props)[0]!, "onClick")
    expect(updateWorkspaceModules).not.toHaveBeenCalled()
    expect(dialog().props).toMatchObject({
      open: true, help: text.moduleUpdateHelp, impact: [`网盘 (nextcloud) · ${text.modulesCatalogNewer} 1.1-1`, "数据库 (postgres)"],
    })
    await click(dialog(), "onConfirm")
    expect(vi.mocked(updateWorkspaceModules).mock.calls.map((call) => call[1])).toEqual([{ mode: "update" }])
    expect(jobs).toEqual(["update-a"])
    expect(dialog().props.open).toBe(false)
  })

  it("enables or disables a Module from its row after the same confirmation as its page", async () => {
    vi.mocked(getWorkspaceModules).mockResolvedValue({ etag: "\"1\"", data: { workspace_id: "main", active_deployment: "d1", modules: [
      modules[0], module("gopeed", "下载", { configuration_state: "available" }), module("postgres", "数据库", { configuration_state: "dependency" }),
    ] } } as never)
    vi.mocked(configureWorkspaceModule).mockResolvedValue({ job: { id: "toggle-a" } } as never)
    const list = await mount(WorkspaceModules, { refreshRevision: 0 })
    const page = await mount(ModuleDetail, detail)
    const row = (name: string) => find(list, (node) => node.props["data-module"] === name)[0]!
    const button = (node: HostNode) => find(node, (child) => "data-module-toggle" in child.props)[0]!
    const dialog = (node: HostNode, label: string) => find(node, (child) => child.tag === "confirm" && child.props["confirm-label"] === label)[0]!
    expect(["nextcloud", "gopeed", "postgres"].map((name) => [content(button(row(name))), button(row(name)).props.disabled])).toEqual([
      [text.moduleDisable, false], [text.moduleEnable, false], [text.moduleEnable, true],
    ])
    for (const [root, name, label, action] of [
      [row("nextcloud"), "nextcloud", text.moduleDisable, "disable"], [row("gopeed"), "gopeed", text.moduleEnable, "enable"], [page, "nextcloud", text.moduleDisable, "disable"],
    ] as const) {
      vi.mocked(configureWorkspaceModule).mockClear()
      await click(button(root), "onClick")
      expect(configureWorkspaceModule).not.toHaveBeenCalled()
      expect(dialog(root, label).props).toMatchObject({ open: true, impact: [name] })
      await click(dialog(root, label), "onConfirm")
      expect(vi.mocked(configureWorkspaceModule).mock.calls[0]?.slice(0, 4)).toEqual(["main", name, action, "\"1\""])
    }
  })
})

describe("Module detail", () => {
  it("names each address, shows its host and links dependencies by name", async () => {
    const root = await mount(ModuleDetail, detail)
    const nav = find(root, (node) => node.props.class === "module-entry-points")[0]!
    const links = find(nav, (node) => node.tag === "a")
    expect(links.map((node) => node.props.href)).toEqual(["https://cloud.example.test/login?direct=1", "https://cloud.example.test/"])
    expect(content(links[0]!)).toContain(text.entryPointLocalRecovery)
    expect(content(links[1]!)).toContain(text.entryPointWeb)
    for (const link of links) {
      expect(content(link)).toContain("cloud.example.test")
      expect(link.props).toMatchObject({ target: "_blank", rel: "noopener noreferrer" })
    }
    const dependencies = find(root, (node) => "data-module-dependencies" in node.props)[0]!
    expect(find(dependencies, (node) => node.tag === "a").map((node) => [content(node), node.props.href])).toEqual([
      ["数据库", "#/w/main/modules/postgres"],
      ["unlisted", "#/w/main/modules/unlisted"],
    ])
  })

  it("keeps the loading state until the late values are known", async () => {
    let answer!: (value: unknown) => void
    vi.mocked(getModuleCatalog).mockReturnValue(new Promise((resolve) => { answer = resolve }) as never)
    const root = await mount(ModuleDetail, detail)
    expect(content(root)).not.toContain(text.moduleCatalog)
    answer({ catalog: { source: "test", modules: [{ module: "nextcloud", release: "9.9-9" }] } })
    await settle()
    expect(content(root)).toContain("9.9-9")
  })
})

describe("several Modules at once", () => {
  it("labels targets by name with the key beside it and does not repeat the title", async () => {
    const root = await mount(WorkspaceLifecycle, { modules })
    const labels = find(root, (node) => node.props.class === "checkbox-line").map((node) => content(node).trim())
    expect(labels).toEqual(["数据库 postgres", "unlisted"])
    expect(find(root, (node) => node.tag === "h2")).toEqual([])
    expect(content(root)).toContain(text.lifecycleHelp)
  })
})
