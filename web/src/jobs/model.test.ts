import { describe, expect, it } from "vitest"

import type { components } from "../api/schema"
import { messages } from "../i18n/messages"
import { appendVisibleJobEvent, jobEventText, jobKindLabel, jobProgressText, jobWorkspaceLabel, replaceJobSummary, restoredJobID, visibleJobEvent } from "./model"

type JobSummary = components["schemas"]["JobSummary"]

function summary(id: string, status: JobSummary["status"], revision = 1): JobSummary {
  return {
    id,
    kind: "deployment.apply",
    workspace_id: "main",
    mutating: true,
    status,
    progress: status === "succeeded" ? 100 : 20,
    created_at: "2026-09-01T00:00:00Z",
    revision,
  }
}

describe("durable job drawer model", () => {
  it("restores the newest non-terminal job from the server page", () => {
    expect(restoredJobID([summary("done", "succeeded"), summary("active", "running")])).toBe("active")
    expect(restoredJobID([summary("done", "succeeded")])).toBe("done")
    expect(restoredJobID([])).toBeNull()
  })

  it("updates the server summary from a freshly polled detail", () => {
    const items = [summary("active", "running")]
    const next = replaceJobSummary(items, {
      ...summary("active", "succeeded", 2),
      progress: 100,
      warnings: [],
      needs_compensation_check: false,
    })
    expect(next[0]).toMatchObject({ id: "active", status: "succeeded", progress: 100, revision: 2 })
    expect(items[0]?.status).toBe("running")
  })

  it("keeps replayed events ordered, deduplicated, bounded, and text-only", () => {
    const hostile = {
      api_version: "anas.dev/api/v1" as const,
      id: 2,
      job_id: "active",
      timestamp: "2026-09-01T00:00:02Z",
      kind: "log",
      data: { level: "info", message: '<img src=x onerror="alert(1)">' },
    }
    expect(visibleJobEvent(hostile).text).toBe('<img src=x onerror="alert(1)">')
    const first = { ...hostile, id: 1, data: { message: "first" } }
    const events = appendVisibleJobEvent(appendVisibleJobEvent([visibleJobEvent(hostile)], first), hostile)
    expect(events.map((event) => event.id)).toEqual([1, 2])
    expect(appendVisibleJobEvent(events, { ...hostile, id: 3 }, 2).map((event) => event.id)).toEqual([2, 3])
  })
})

describe("job events as a log", () => {
  // REQUIREMENTS: CONSOLEUX-R-067
  it("names the Module a progress step works on and the reason of a failure", () => {
    expect(visibleJobEvent({ api_version: "anas.dev/api/v1", id: 1, job_id: "j", timestamp: "t", kind: "progress", data: { phase: "module-update", current: 2, total: 18, unit: "modules", item: "nextcloud" } } as never).text)
      .toBe("module-update 2/18 · nextcloud")
    expect(visibleJobEvent({ api_version: "anas.dev/api/v1", id: 2, job_id: "j", timestamp: "t", kind: "failed", data: { error: { code: "module_update_failed", message: "x", detail: { reason: "read-only file system" } } } } as never).text)
      .toBe("module_update_failed · read-only file system")
  })
})

describe("job progress", () => {
  // The server's percentage covers one phase and starts over with the next.
  it("shows the current step while running and the percentage once ended", () => {
    const text = messages["zh-CN"]
    const steps = ["render 8/8", "activate-modules 1/8 · lego"].map((value, id) => ({ id, kind: "progress", timestamp: "t", text: value }))
    expect(jobProgressText(text, { status: "running", progress: 99 }, steps.slice(0, 1))).toBe("生成部署文件 8/8")
    expect(jobProgressText(text, { status: "running", progress: 12 }, steps)).toBe("启动模块 1/8 · lego")
    expect(jobProgressText(text, { status: "running", progress: 99 })).toBe("")
    expect(jobProgressText(text, { status: "succeeded", progress: 100 }, steps)).toBe("100%")
  })
})

describe("job words", () => {
  // REQUIREMENTS: CONSOLEUX-R-067
  it("names kinds, events and phases, and shows unknown words as sent", () => {
    const text = messages["zh-CN"]
    const event = (kind: string, value: string) => jobEventText(text, { id: 1, kind, timestamp: "t", text: value })
    expect(jobKindLabel(text, "deployment.apply")).toBe("部署")
    expect(jobKindLabel(text, "module_command.invoke")).toBe("执行 Module 命令")
    expect(jobKindLabel(text, "future.kind")).toBe("future.kind")
    expect(jobWorkspaceLabel(text, "host:setup")).toBe("首次设置")
    expect(jobWorkspaceLabel(text, "main")).toBe("main")
    expect(event("started", "started")).toBe("已开始")
    expect(event("progress", "calculate 0/8")).toBe("计算配置 0/8")
    expect(event("progress", "activate-modules 1/2 · lego")).toBe("启动模块 1/2 · lego")
    expect(event("progress", "apt-update")).toBe("更新软件包索引")
    expect(event("progress", "future 1/2")).toBe("future 1/2")
    // A known Module is named as on the Module pages, with its ID after it.
    const titles = new Map([["samba_dc", "Samba 域控制器与 DNS"]])
    const step = (value: string) => jobEventText(text, { id: 1, kind: "progress", timestamp: "t", text: value }, titles)
    expect(step("activate-modules 2/8 · samba_dc")).toBe("启动模块 2/8 · Samba 域控制器与 DNS (samba_dc)")
    expect(step("activate-modules 3/8 · other")).toBe("启动模块 3/8 · other")
    // Server messages are never rewritten.
    expect(event("log", "started")).toBe("started")
  })
})
