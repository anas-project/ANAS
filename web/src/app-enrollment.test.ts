// @vitest-environment vue-host
// REQUIREMENTS: CONSOLEUX-R-066
import { beforeEach, expect, it, vi } from "vitest"
import { createRenderer } from "vue"

import { issueEnrollmentHandoff, refreshAuthSession, submitEnrollmentHandoff } from "./api/auth"
import { getJob, listJobs } from "./api/deployment"
import { APIProblemError } from "./api/problems"
import { reportSession } from "./api/session"
import { messages } from "./i18n/messages"
import { notices, notify } from "./shell/notify"

const target = "https://anas.home.test:18080"
const state = vi.hoisted(() => ({ console: "enrollment", issuer: "internal", origins: [] as string[], csrf: null as string | null }))
const location = vi.hoisted(() => {
  const value = { protocol: "https:", origin: "", hostname: "", hash: "", pathname: "/", reload: () => {} }
  const listen = { addEventListener: () => {}, removeEventListener: () => {} }
  Object.assign(globalThis, {
    window: { location: value, matchMedia: () => ({ matches: false, ...listen }), ...listen },
    document: { createElement: () => ({ setAttribute() {}, appendChild() {} }), createTextNode: () => ({}), head: { appendChild() {} }, documentElement: { dataset: {}, setAttribute() {}, removeAttribute() {} }, getElementById: () => null, querySelector: () => null, cookie: "" },
    history: { replaceState: () => {} },
  })
  Object.defineProperty(globalThis, "navigator", { configurable: true, value: { languages: ["zh-CN"], onLine: true } })
  return value
})

vi.mock("./api/client", () => ({ api: { GET: vi.fn(async (path: string) => ({ data: path === "/api/v1/system"
  ? { console_state: state.console, listener: "direct", workspace_ids: ["main"], capabilities: {}, certificate_issuer: state.issuer, backup_target_ids: [], direct_recovery_urls: state.origins }
  : { items: [] } })) } }))
vi.mock("./api/auth", () => ({
  enrollmentCSRFCookieName: "csrf", readCookie: () => state.csrf, minimumOwnerPasswordCharacters: 8, refreshAuthSession: vi.fn(),
  issueEnrollmentHandoff: vi.fn(async () => ({ handoff: "once" })), submitEnrollmentHandoff: vi.fn(),
  validateEnrollmentHandoff: () => new URL("https://anas.home.test:18080/api/v1/auth/enrollment/exchange"),
  createInitialOwner: vi.fn(), exchangeBootstrapToken: vi.fn(), issuePreAuthCSRF: vi.fn(), loginLocalOwner: vi.fn(), logoutLocalOwner: vi.fn(),
}))
vi.mock("./api/deployment", () => ({ getJob: vi.fn(), listJobs: vi.fn(async () => ({ items: [] })) }))
vi.mock("./preferences", () => ({
  rememberedSelection: () => null, applyTheme: () => {}, saveLocale: () => {}, saveTheme: () => {},
  storedLocale: () => "zh-CN", storedTheme: () => "system", themes: ["system"],
}))
const passthrough = vi.hoisted(() => async () => {
  const { defineComponent, h } = await import("vue")
  return defineComponent({ inheritAttrs: false, setup: (_, { attrs, slots }) => () => h("el", attrs, [String(attrs.title ?? ""), slots.default?.()]) })
})
vi.mock("./ui", async () => {
  const stub = await passthrough()
  const names = ["Alert", "Badge", "Button", "Card", "Collapse", "CollapseItem", "ConfigProvider", "Descriptions", "DescriptionsItem",
    "Input", "Menu", "MenuItem", "MenuItemGroup", "Option", "Select", "Tag", "Progress", "Result"]
  return { ...Object.fromEntries(names.map((name) => [`El${name}`, stub])), elementLocales: {} }
})
vi.mock("./deployment/WorkspaceDeployment.vue", async () => {
  const { defineComponent, h } = await import("vue")
  return { default: defineComponent({ emits: ["leftBootstrap"], setup: (_, { emit }) => () => h("deployment", { onLeave: () => emit("leftBootstrap") }) }) }
})
vi.mock("./components/SetupWizard.vue", async () => ({ default: await passthrough() }))
vi.mock("./components/ModalDialog.vue", () => ({ default: { render: () => null } }))
vi.mock("./components/ConfirmDialog.vue", () => ({ default: { render: () => null } }))
vi.mock("./components/NoticeRegion.vue", () => ({ default: { render: () => null } }))

interface Node { tag: string; text: string; props: Record<string, unknown>; children: Node[]; parent: Node | null; focus(): void }
const make = (tag: string, text = ""): Node => ({ tag, text, props: {}, children: [], parent: null, focus() {} })
const detach = (node: Node) => {
  node.parent?.children.splice(node.parent.children.indexOf(node), 1)
  node.parent = null
}
const renderer = createRenderer<Node, Node>({
  createElement: (tag) => make(tag), createText: (text) => make("text", text), createComment: () => make("comment"),
  setText: (node, text) => { node.text = text }, setElementText: (node, text) => { node.children = []; node.text = text },
  insert: (node, parent, anchor) => {
    detach(node)
    parent.children.splice(anchor ? parent.children.indexOf(anchor) : parent.children.length, 0, node)
    node.parent = parent
  },
  remove: detach, parentNode: (node) => node.parent,
  nextSibling: (node) => node.parent?.children[node.parent.children.indexOf(node) + 1] ?? null,
  patchProp: (node, key, _previous, value) => { node.props[key] = value },
})
const content = (node: Node): string => node.text + node.children.map(content).join("")
const find = (node: Node, match: (node: Node) => boolean): Node[] => [...(match(node) ? [node] : []), ...node.children.flatMap((child) => find(child, match))]
const settle = () => new Promise((resolve) => setTimeout(resolve, 20))

async function open(origin: string, hash = ""): Promise<Node> {
  const url = new URL(origin)
  Object.assign(location, { protocol: url.protocol, origin, hostname: url.hostname, hash })
  const { default: App } = await import("./App.vue")
  const root = make("root")
  renderer.createApp(App).mount(root)
  await settle()
  return root
}
const session = (kind: string) => ({
  state: kind, csrf_token: "csrf", expires_at: new Date(Date.now() + 3_600_000).toISOString(), idle_expires_at: new Date(Date.now() + 1_800_000).toISOString(),
  ...(kind === "enrollment" ? { enrollment_origin: target } : {}),
})
const text = messages["zh-CN"]
beforeEach(() => {
  vi.clearAllMocks()
  state.console = "enrollment"
  state.issuer = "internal"
  state.origins = []
  state.csrf = null
  vi.mocked(refreshAuthSession).mockImplementation(async () => session(state.console) as never)
})

it("skips the DNS confirmation when already served from the enrollment address", async () => {
  const root = await open(target)
  expect(submitEnrollmentHandoff).toHaveBeenCalledOnce()
  expect(content(root)).not.toContain(text.dnsTitle)
  expect(content(root)).not.toContain(text.dnsContinue)
})

it("still asks for confirmation from any other address", async () => {
  for (const origin of ["http://192.168.1.20:18080", "https://192.168.1.20:18080"]) {
    const root = await open(origin)
    expect(issueEnrollmentHandoff).not.toHaveBeenCalled()
    expect(content(root)).toContain(text.dnsTitle)
    expect(content(root)).toContain(text.dnsContinue)
  }
})

it("moves from the deployment page to the DNS step with the same session", async () => {
  state.console = "bootstrap"
  const root = await open("http://192.168.1.20:18080", "#/w/main/deployment")
  const page = find(root, (node) => node.tag === "deployment")[0]!
  state.console = "enrollment"
  ;(page.props.onLeave as () => void)()
  await settle()
  expect(content(root)).toContain(text.dnsContinue)
  expect(content(root)).toContain(text.dnsUndeployedConfig)
  expect(content(root)).not.toContain(text.enrollmentRecoveryHelp)
})

it("keeps administrator creation disabled until the password has 8 characters", async () => {
  state.csrf = "csrf"
  vi.mocked(refreshAuthSession).mockRejectedValue(new APIProblemError({ code: "unauthenticated" } as never))
  const root = await open(target)
  const input = find(root, (node) => node.props.id === "owner-password")[0]!
  const submit = () => find(root, (node) => node.props["native-type"] === "submit")[0]!.props.disabled
  const type = async (value: string) => { (input.props["onUpdate:modelValue"] as (value: string) => void)(value); await settle() }
  expect(submit()).toBe(true)
  await type("密".repeat(7))
  expect(submit()).toBe(true)
  expect(content(root)).toContain("至少需要 8 个字符")
  await type("密".repeat(8))
  expect(submit()).toBe(false)
  expect(content(root)).not.toContain("至少需要 8 个字符")
})

it("offers the internal CA only while it issues the certificate", async () => {
  const lan = "https://192.168.1.20:18080"
  expect(content(await open(lan))).toContain(text.caDownload)
  state.issuer = "acme"
  expect(content(await open(lan))).not.toContain(text.caDownload)

  state.console = "full"
  state.origins = [lan, "https://172.17.0.1:18080"]
  let page = await open(lan, "#/w/main/access")
  expect(content(page)).toContain(text.emergency)
  expect(content(page)).not.toContain(text.caDownload)
  expect(content(page)).not.toContain(text.caInstallTitle)
  const more = find(page, (node) => node.props["data-direct-recovery-other"] !== undefined)
  expect(more).toHaveLength(1)
  expect(content(more[0]!)).toContain("172.17.0.1")
  expect(content(more[0]!)).not.toContain(lan)

  state.issuer = "internal"
  page = await open(lan, "#/w/main/access")
  expect(content(page)).toContain(text.caDownload)
  expect(content(page)).toContain(text.caInstallTitle)
})

it("shows the extended session while a deployment runs and drops old failures when it ends", async () => {
  state.console = "bootstrap"
  vi.stubGlobal("EventSource", class { addEventListener() {} close() {} })
  const running = { id: "a", kind: "deployment.apply", status: "running" }
  vi.mocked(listJobs).mockResolvedValueOnce({ items: [running] } as never)
  vi.mocked(getJob).mockResolvedValue({ job: running } as never)
  const root = await open("http://192.168.1.20:18080", "#/w/main/deployment")
  await vi.waitFor(() => expect(content(root)).toContain(text.sessionExtended))
  // The fixture's absolute deadline is an hour away, its idle one 30 minutes.
  expect(content(find(root, (node) => node.props["data-session-countdown"] !== undefined)[0]!)).toMatch(/^(1:00:00|59:\d\d)$/)

  notify("error", "old failure")
  reportSession({ kind: "unauthenticated" })
  await settle()
  expect(content(root)).toContain(text.bootstrapTitle)
  expect(notices.filter((notice) => notice.kind === "error")).toEqual([])
  vi.unstubAllGlobals()
})
