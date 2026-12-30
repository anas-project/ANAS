// @vitest-environment vue-host
// REQUIREMENTS: CONSOLE-R-115 CONSOLE-R-117 CONSOLEUX-R-018 CONSOLEUX-R-019
import { beforeEach, describe, expect, it, vi } from "vitest"
import { createRenderer } from "vue"

import { applyWorkspaceDeployment, getJob, issueDeploymentStepUp, planWorkspaceDeployment } from "../api/deployment"
import { executeWorkspaceRollback, previewWorkspaceRollback } from "../api/lifecycle"
import { listDeployments } from "../api/workspace"
import { APIProblemError, problemMessage } from "../api/problems"
import { messages } from "../i18n/messages"
import WorkspaceDeployment from "./WorkspaceDeployment.vue"

vi.mock("../api/config", () => ({ getWorkspaceConfig: vi.fn(), putWorkspaceConfig: vi.fn(), validateWorkspaceConfig: vi.fn() }))
vi.mock("../api/modules", () => ({ getWorkspaceModules: vi.fn(async () => ({ data: { modules: [] }, etag: null })), updateWorkspaceModules: vi.fn() }))
vi.mock("../api/deployment", () => ({
  applyWorkspaceDeployment: vi.fn(), getJob: vi.fn(), issueDeploymentStepUp: vi.fn(),
  newIdempotencyKey: () => "web-key", planWorkspaceDeployment: vi.fn(),
}))
vi.mock("../api/workspace", () => ({ listDeployments: vi.fn(async () => ({ items: [] })) }))
vi.mock("../api/lifecycle", () => ({ executeWorkspaceRollback: vi.fn(), previewWorkspaceRollback: vi.fn() }))
vi.mock("../ui", () => ({ ElAlert: { render: () => null }, ElTag: { render: () => null } }))
// The dialogs become plain elements whose props and listeners tests can reach.
const dialog = vi.hoisted(() => (tag: string) => async () => {
  const { h } = await import("vue")
  return { default: { inheritAttrs: false, render(this: { $attrs: Record<string, unknown>; $slots: { default?: () => never[] } }) { return h(tag, this.$attrs, this.$slots.default?.()) } } }
})
vi.mock("../components/StepUpDialog.vue", dialog("step-up"))
vi.mock("../components/ConfirmDialog.vue", dialog("confirm"))

class HostNode {
  children: HostNode[] = []
  props: Record<string, unknown> = {}
  parent: HostNode | null = null
  constructor(readonly tag: string, public text = "") {}
}
function detach(node: HostNode): void {
  node.parent?.children.splice(node.parent.children.indexOf(node), 1)
  node.parent = null
}
const renderer = createRenderer<HostNode, HostNode>({
  createElement: (tag) => new HostNode(tag),
  createText: (value) => new HostNode("text", value),
  createComment: () => new HostNode("comment"),
  setText: (node, value) => { node.text = value },
  setElementText: (node, value) => { node.children = []; node.text = value },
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
function find(node: HostNode, tag: string): HostNode[] {
  return [...(node.tag === tag ? [node] : []), ...node.children.flatMap((child) => find(child, tag))]
}
const settle = () => new Promise((resolve) => setTimeout(resolve, 0))
async function call(node: HostNode, listener: string, ...args: unknown[]): Promise<void> {
  ;(node.props[listener] as (...values: unknown[]) => void)(...args)
  await settle()
}

const text = messages["zh-CN"]
const proof = `sup_${"A".repeat(43)}`
const planned = () => ({
  workspace_id: "main", job: { id: "plan-a" },
  plan: { config_validator: "cfgv-a", digest: "d".repeat(64), modules: ["demo"], module_plans: {}, capability_bindings: {}, dns_platforms: {},
    dns_credential_compatibility: [], module_lifecycles: [], iam: { consumers: [] }, dynamic_dns: { self_managed: [] } },
  confirmation: { token: "cnf_a", expires_at: new Date(Date.now() + 15 * 60_000).toISOString(), action: "deployment.apply", plan_job_id: "plan-a",
    config_validator: "cfgv-a", plan_digest: "d".repeat(64) },
})

async function open(authenticationSource: "local" | "oidc_proxy" = "local") {
  const root = new HostNode("root")
  renderer.createApp(WorkspaceDeployment, {
    workspaceId: "main", csrf: "csrf", locale: "zh-CN", consoleState: "full", authenticationSource, configRevision: 0,
  }).mount(root)
  await settle()
  const button = (label: string) => find(root, "button").find((node) => content(node).trim() === label)
  await call(button(text.generatePlan)!, "onClick")
  return {
    root, planShown: () => button(text.applyPlan) !== undefined,
    stepUp: () => find(root, "step-up").at(-1)!,
    async confirm() {
      await call(button(text.applyPlan)!, "onClick")
      await call(find(root, "confirm").at(-1)!, "onConfirm")
    },
  }
}

beforeEach(() => {
  vi.resetAllMocks()
  vi.mocked(planWorkspaceDeployment).mockImplementation(async () => planned() as never)
  vi.mocked(issueDeploymentStepUp).mockResolvedValue({ proof } as never)
  vi.mocked(applyWorkspaceDeployment).mockResolvedValue({ job: { id: "apply-a" } } as never)
  vi.mocked(getJob).mockResolvedValue({ job: { id: "apply-a", kind: "deployment.apply", status: "succeeded", progress: 100 } } as never)
})

describe("deployment re-authentication", () => {
  it("asks for the password only after apply is confirmed", async () => {
    const page = await open()
    expect(page.planShown()).toBe(true)
    expect(page.stepUp().props.open).toBe(false)
    expect(issueDeploymentStepUp).not.toHaveBeenCalled()

    await page.confirm()
    expect(page.stepUp().props.open).toBe(true)
    expect(page.stepUp().props).toMatchObject({
      action: text.applyStepUpAction.replace("{v}", "dddddddddddd…").replace("{n}", "1"), "confirm-label": text.applyPlan,
    })
    expect(applyWorkspaceDeployment).not.toHaveBeenCalled()

    await call(page.stepUp(), "onSubmit", "owner-password")
    expect(issueDeploymentStepUp).toHaveBeenCalledWith("main", "owner-password", "csrf")
    expect(vi.mocked(applyWorkspaceDeployment).mock.calls[0]?.[1]).toMatchObject({ plan_job_id: "plan-a", expected_plan_digest: "d".repeat(64) })
    expect(page.stepUp().props.open).toBe(false)
  })

  it("keeps the plan after a wrong or canceled password", async () => {
    const page = await open()
    await page.confirm()
    vi.mocked(issueDeploymentStepUp).mockRejectedValueOnce(new APIProblemError({ code: "invalid_credentials" }))
    await call(page.stepUp(), "onSubmit", "wrong")
    expect(page.stepUp().props).toMatchObject({ open: true, busy: false, error: problemMessage("zh-CN", "invalid_credentials") })
    await call(page.stepUp(), "onCancel")
    expect(page.stepUp().props.open).toBe(false)
    expect(page.planShown()).toBe(true)
    expect(applyWorkspaceDeployment).not.toHaveBeenCalled()

    await page.confirm()
    await call(page.stepUp(), "onSubmit", "owner-password")
    expect(applyWorkspaceDeployment).toHaveBeenCalledOnce()
    expect(planWorkspaceDeployment).toHaveBeenCalledOnce()
  })

  it("does not apply when canceled while the password is checked", async () => {
    const page = await open()
    await page.confirm()
    let answer = (_: unknown): void => {}
    vi.mocked(issueDeploymentStepUp).mockImplementationOnce(() => new Promise((resolve) => { answer = resolve }) as never)
    await call(page.stepUp(), "onSubmit", "owner-password")
    await call(page.stepUp(), "onCancel")
    answer({ proof })
    await settle()
    expect(applyWorkspaceDeployment).not.toHaveBeenCalled()
    expect(page.planShown()).toBe(true)
  })

  it("asks for a new plan when the reviewed one no longer matches", async () => {
    const page = await open()
    await page.confirm()
    vi.mocked(applyWorkspaceDeployment).mockRejectedValueOnce(new APIProblemError({ code: "step_up_invalid" }))
    await call(page.stepUp(), "onSubmit", "owner-password")
    expect(page.planShown()).toBe(false)
    expect(content(page.root)).toContain(problemMessage("zh-CN", "plan_changed"))
  })

  it("says an expired confirmation expired, before asking for the password", async () => {
    const expired = planned()
    expired.confirmation.expires_at = new Date(Date.now() - 1000).toISOString()
    vi.mocked(planWorkspaceDeployment).mockResolvedValueOnce(expired as never)
    const page = await open()
    await page.confirm()
    expect(page.stepUp().props.open).toBe(false)
    expect(issueDeploymentStepUp).not.toHaveBeenCalled()
    expect(applyWorkspaceDeployment).not.toHaveBeenCalled()
    expect(page.planShown()).toBe(false)
    expect(content(page.root)).toContain(problemMessage("zh-CN", "plan_expired"))
  })

  it("says the confirmation expired when it runs out during the request", async () => {
    const page = await open()
    await page.confirm()
    vi.mocked(applyWorkspaceDeployment).mockRejectedValueOnce(new APIProblemError({ code: "plan_expired" }))
    await call(page.stepUp(), "onSubmit", "owner-password")
    expect(page.planShown()).toBe(false)
    expect(content(page.root)).toContain(problemMessage("zh-CN", "plan_expired"))
  })

  it("applies without a password dialog through the identity service", async () => {
    const page = await open("oidc_proxy")
    vi.mocked(issueDeploymentStepUp).mockRejectedValueOnce(new APIProblemError({ code: "recent_auth_required" }))
    await page.confirm()
    expect(page.planShown()).toBe(true)
    expect(content(page.root)).toContain(problemMessage("zh-CN", "recent_auth_required"))
    await page.confirm()
    expect(page.stepUp().props.open).toBe(false)
    expect(issueDeploymentStepUp).toHaveBeenLastCalledWith("main", undefined, "csrf")
    expect(applyWorkspaceDeployment).toHaveBeenCalledOnce()
  })
})

describe("deployment history", () => {
  it("offers a rollback only for deployments that were in effect", async () => {
    vi.mocked(listDeployments).mockResolvedValue({ items: [
      { id: "dep-active", status: "active" }, { id: "dep-ready", status: "ready" }, { id: "dep-failed", status: "failed", failure: { code: "start_failed" } },
      { id: "dep-previous", status: "previous" },
    ].map((item) => ({ ...item, created_at: "2026-12-26T00:00:00Z" })) } as never)
    const page = await open()
    const rows = find(page.root, "tr").filter((row) => content(row).includes(text.rollbackPreviewAction))
    expect(rows.map((row) => content(find(row, "code")[0]!))).toEqual(["dep-previous"])
  })
})

describe("rollback re-authentication", () => {
  const impact = () => ({
    active_deployment: "dep-current", target_deployment: "dep-previous", guarded_changes: ["global.base_domain (immutable)"],
    data_touched: false, digest: "e".repeat(64),
  })

  async function openRollback(authenticationSource: "local" | "oidc_proxy" = "local") {
    vi.mocked(listDeployments).mockResolvedValue({ items: [{ id: "dep-previous", status: "previous", created_at: "2026-12-26T00:00:00Z" }] } as never)
    vi.mocked(previewWorkspaceRollback).mockImplementation(async () => ({ workspace_id: "main", preview: impact() }) as never)
    vi.mocked(executeWorkspaceRollback).mockResolvedValue({ job: { id: "rollback-a" } } as never)
    vi.mocked(getJob).mockResolvedValue({ job: { id: "rollback-a", kind: "deployment.rollback", status: "succeeded", progress: 100 } } as never)
    const root = new HostNode("root")
    const jobs: string[] = []
    renderer.createApp(WorkspaceDeployment, {
      workspaceId: "main", csrf: "csrf", locale: "zh-CN", consoleState: "full", authenticationSource, configRevision: 0,
      onJobCreated: (id: string) => jobs.push(id),
    }).mount(root)
    await settle()
    const preview = async () => {
      await call(find(root, "button").find((node) => content(node).trim() === text.rollbackPreviewAction)!, "onClick")
    }
    // The history renders before the page's own apply dialogs.
    const dialog = () => find(root, "confirm")[0]!
    expect(dialog().props.open).toBe(false)
    expect(previewWorkspaceRollback).not.toHaveBeenCalled()
    await preview()
    return {
      root, jobs, dialog, preview,
      stepUp: () => find(root, "step-up")[0]!,
      confirm: () => call(dialog(), "onConfirm"),
    }
  }

  it("previews without a password and asks for it only after the rollback is confirmed", async () => {
    const page = await openRollback()
    expect(previewWorkspaceRollback).toHaveBeenCalledWith("main", "dep-previous", "csrf")
    expect(page.dialog().props).toMatchObject({
      open: true, disabled: false, "typed-name": "main", impact: ["global.base_domain (immutable)"],
      "confirm-label": text.jobKind_deployment_rollback,
    })
    expect(content(page.dialog())).toContain("dep-previous")
    expect(content(page.dialog())).toContain("dep-current")
    expect(page.stepUp().props.open).toBe(false)
    await page.confirm()
    expect(page.stepUp().props).toMatchObject({
      open: true, "confirm-label": text.jobKind_deployment_rollback,
      action: text.rollbackStepUpAction.replace("{v}", "dep-previous").replace("{active}", "dep-current"),
    })
    expect(issueDeploymentStepUp).not.toHaveBeenCalled()

    await call(page.stepUp(), "onSubmit", "owner-password")
    expect(issueDeploymentStepUp).toHaveBeenCalledWith("main", "owner-password", "csrf", "dep-previous", "deployment.rollback")
    expect(executeWorkspaceRollback).toHaveBeenCalledWith("main", impact(), proof, "csrf", "web-key")
    expect(page.jobs).toEqual(["rollback-a"])
    expect(page.dialog().props.open).toBe(false)
    expect(page.stepUp().props.open).toBe(false)
  })

  it("opens the preview dialog at once and drops a preview closed while loading", async () => {
    const page = await openRollback()
    await call(page.dialog(), "onCancel")
    expect(page.dialog().props.open).toBe(false)

    let answer = (_: unknown): void => {}
    vi.mocked(previewWorkspaceRollback).mockImplementationOnce(() => new Promise((resolve) => { answer = resolve }) as never)
    await page.preview()
    expect(page.dialog().props).toMatchObject({ open: true, disabled: true })
    expect(content(page.dialog())).toContain(text.working)
    await call(page.dialog(), "onCancel")
    answer({ workspace_id: "main", preview: impact() })
    await settle()
    expect(page.dialog().props).toMatchObject({ open: false, disabled: true })

    vi.mocked(previewWorkspaceRollback).mockRejectedValueOnce(new APIProblemError({ code: "request_failed" }))
    await page.preview()
    expect(page.dialog().props).toMatchObject({ open: true, disabled: true })
    expect(content(page.dialog())).toContain(problemMessage("zh-CN", "request_failed"))
    expect(executeWorkspaceRollback).not.toHaveBeenCalled()
  })

  it("keeps the preview after a wrong or canceled password", async () => {
    const page = await openRollback()
    await page.confirm()
    vi.mocked(issueDeploymentStepUp).mockRejectedValueOnce(new APIProblemError({ code: "invalid_credentials" }))
    await call(page.stepUp(), "onSubmit", "wrong")
    expect(page.stepUp().props).toMatchObject({ open: true, busy: false, error: problemMessage("zh-CN", "invalid_credentials") })

    let answer = (_: unknown): void => {}
    vi.mocked(issueDeploymentStepUp).mockImplementationOnce(() => new Promise((resolve) => { answer = resolve }) as never)
    await call(page.stepUp(), "onSubmit", "owner-password")
    await call(page.stepUp(), "onCancel")
    answer({ proof })
    await settle()
    expect(executeWorkspaceRollback).not.toHaveBeenCalled()
    expect(page.dialog().props).toMatchObject({ open: true, disabled: false, busy: false })

    await page.confirm()
    await call(page.stepUp(), "onSubmit", "owner-password")
    expect(executeWorkspaceRollback).toHaveBeenCalledOnce()
    expect(previewWorkspaceRollback).toHaveBeenCalledOnce()
  })

  it("requires a new preview when the reviewed impact changed", async () => {
    const page = await openRollback()
    await page.confirm()
    vi.mocked(executeWorkspaceRollback).mockRejectedValueOnce(new APIProblemError({ code: "step_up_invalid" }))
    await call(page.stepUp(), "onSubmit", "owner-password")
    // The typed name goes with the outdated preview.
    expect(page.dialog().props).toMatchObject({ open: true, disabled: true, "typed-name": undefined })
    expect(content(page.dialog())).toContain(problemMessage("zh-CN", "rollback_preview_changed"))
    await call(find(page.dialog(), "button")[0]!, "onClick")
    expect(previewWorkspaceRollback).toHaveBeenCalledTimes(2)
    expect(page.dialog().props).toMatchObject({ disabled: false, "typed-name": "main" })
  })

  it("rolls back without a password dialog through the identity service", async () => {
    const page = await openRollback("oidc_proxy")
    vi.mocked(issueDeploymentStepUp).mockRejectedValueOnce(new APIProblemError({ code: "recent_auth_required" }))
    await page.confirm()
    expect(content(page.root)).toContain(problemMessage("zh-CN", "recent_auth_required"))
    expect(executeWorkspaceRollback).not.toHaveBeenCalled()
    await page.confirm()
    expect(page.stepUp().props.open).toBe(false)
    expect(issueDeploymentStepUp).toHaveBeenLastCalledWith("main", undefined, "csrf", "dep-previous", "deployment.rollback")
    expect(executeWorkspaceRollback).toHaveBeenCalledOnce()
  })
})
