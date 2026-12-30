// @vitest-environment vue-host
// REQUIREMENTS: CONSOLEUX-R-004 CONSOLEUX-R-016 CONSOLEUX-R-017 CONSOLEUX-R-018 CONSOLEUX-R-019 CONSOLEUX-R-021
import { afterEach, describe, expect, it, vi } from "vitest"
import { createSSRApp } from "vue"
import { renderToString } from "vue/server-renderer"

import { dismissNotice, dismissErrorNotices, notices, notify } from "../shell/notify"
import { stateTone, toneMarks } from "../shell/status"
import ConfirmDialog from "./ConfirmDialog.vue"
import EmptyState from "./EmptyState.vue"
import NoticeRegion from "./NoticeRegion.vue"
import StatusBadge from "./StatusBadge.vue"
import StepUpDialog from "./StepUpDialog.vue"

afterEach(() => {
  vi.useRealTimers()
  for (const notice of [...notices]) dismissNotice(notice.id)
})

describe("status badges", () => {
  it("print a mark and a word for every state, never colour alone", async () => {
    const html = await renderToString(createSSRApp(StatusBadge, { state: "unhealthy", text: { state_unhealthy: "Unhealthy" } }))
    expect(html).toContain("tone-danger")
    expect(html).toContain(toneMarks.danger)
    expect(html).toContain("Unhealthy")
    // A state a newer server sends is shown as sent, not hidden.
    expect(await renderToString(createSSRApp(StatusBadge, { state: "paused", text: {} }))).toContain("paused")
    expect(new Set(Object.values(toneMarks)).size).toBe(Object.keys(toneMarks).length)
    expect(stateTone("running")).toBe("ok")
    const renderJob = (state: string) => renderToString(createSSRApp(StatusBadge, { job: true, state, text: {} }))
    expect(await renderJob("running")).toContain("job-running")
    expect(await renderJob("succeeded")).toContain("tone-ok")
    expect(stateTone("failed")).toBe("danger")
  })
})

// Element Plus renders a dialog's content only after it opens in a browser;
// the confirmation content is checked through a plain stand-in frame.
vi.mock("./ModalDialog.vue", async () => {
  const { defineComponent, h } = await import("vue")
  return {
    default: defineComponent({
      props: { open: Boolean, title: String },
      setup: (props, { slots }) => () => (props.open ? h("div", { role: "dialog" }, [h("h2", props.title), slots.default?.(), slots.actions?.()]) : null),
    }),
  }
})

async function renderDialog(component: Parameters<typeof createSSRApp>[0], props: Record<string, unknown>): Promise<string> {
  return renderToString(createSSRApp(component, props))
}

describe("confirmation levels", () => {
  const base = { open: true, title: "Stop · demo", confirmLabel: "Stop", cancelLabel: "Cancel", impactLabel: "Affected" }

  it("lists what an impact-level action affects", async () => {
    const html = await renderDialog(ConfirmDialog, { ...base, impact: ["demo", "demo-worker"] })
    expect(html).toContain("Affected")
    expect(html).toContain("<code>demo</code>")
    expect(html).toContain("<code>demo-worker</code>")
    expect(html).not.toMatch(/<button[^>]*disabled[^>]*>\s*Stop/)
  })

  it("keeps a danger-level action disabled until the target name is typed", async () => {
    const html = await renderDialog(ConfirmDialog, { ...base, impact: ["demo"], typedName: "main", typedNameLabel: "Type", danger: true })
    expect(html).toContain("<code>main</code>")
    expect(html).toMatch(/<button[^>]*el-button--danger[^>]*disabled/)
  })

  it("keeps an action disabled while its impact is still being read", async () => {
    const html = await renderDialog(ConfirmDialog, { ...base, disabled: true, danger: true })
    expect(html).toMatch(/<button[^>]*el-button--danger[^>]*disabled/)
  })
})

describe("password dialog", () => {
  it("states the action and target above the password", async () => {
    const html = await renderDialog(StepUpDialog, {
      open: true, title: "Roll back", action: "Rolls back to dep-1", help: "Help", passwordLabel: "Password", confirmLabel: "Roll back", cancelLabel: "Cancel",
    })
    expect(html).toContain("Rolls back to dep-1")
    expect(html.indexOf("Rolls back to dep-1")).toBeLessThan(html.indexOf('type="password"'))
  })
})

describe("notices and empty states", () => {
  it("keeps failures until dismissed, out of the corner, and fades the rest", async () => {
    vi.useFakeTimers()
    notify("success", "done")
    notify("error", "failed")
    const render = (docked: boolean) => renderToString(createSSRApp(NoticeRegion, { dismissLabel: "Dismiss", docked }))
    expect(await render(false)).toContain("failed")
    expect(await render(true)).not.toContain("failed")
    vi.advanceTimersByTime(60_000)
    expect(notices.map((notice) => notice.kind)).toEqual(["error"])
    expect(await render(false)).not.toContain("failed")
    expect(await render(true)).toContain("failed")
    notify("info", "kept")
    dismissErrorNotices()
    expect(notices.map((notice) => notice.kind)).toEqual(["info"])
  })

  it("says what to do next", async () => {
    const html = await renderToString(createSSRApp(EmptyState, { title: "No snapshots yet.", help: "Create one at the top right." }))
    expect(html).toContain("No snapshots yet.")
    expect(html).toContain("Create one at the top right.")
  })
})
