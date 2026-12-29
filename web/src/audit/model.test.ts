import { describe, expect, it } from "vitest"

import { locales, messages } from "../i18n/messages"
import { appendAuditPage, auditActorLabel, auditDateRange, auditDetails, auditEventLabel, auditOutcome, auditOutcomeChoices, auditOutcomeFilter, nextAuditCursor, visibleAuditEvent } from "./model"

const base = { sequence: 1, timestamp: "2026-09-04T10:00:00Z", type: "auth.login" }

describe("audit model", () => {
  it("renders absent optional fields as a placeholder instead of undefined", () => {
    const visible = visibleAuditEvent(base)
    expect(visible.actor).toBe("—")
    expect(visible.workspace).toBe("—")
    expect(visible.outcome).toBe("—")
    expect(visible.details).toEqual([])
    expect(visible.redacted).toBe(0)
    expect(visibleAuditEvent({ ...base, outcome: "" }).outcome).toBe("—")
  })

  it("formats details deterministically so two renders of one record match", () => {
    const details = { outcome: "ok", nested: { a: 1 }, count: 3, flag: true, missing: null }
    expect(auditDetails(details).details).toEqual([
      { key: "count", value: "3" }, { key: "flag", value: "true" }, { key: "nested", value: '{"a":1}' }, { key: "outcome", value: "ok" },
    ])
    expect(auditDetails(undefined)).toEqual({ details: [], redacted: 0 })
  })

  it("leaves out fields without a value and only counts redacted ones", () => {
    expect(auditDetails({
      "<redacted-key>": "<redacted>", "<redacted-key>#2": "<redacted>", note: "<redacted>",
      reason: "", state: null, changes: [], extra: {}, target_id: "  ", enabled: false, limit_bytes: 0,
      origin: "https://anas.example.test", text: "password=<redacted>",
    })).toEqual({
      redacted: 3,
      details: [
        { key: "enabled", value: "false" }, { key: "limit_bytes", value: "0" },
        { key: "origin", value: "https://anas.example.test" }, { key: "text", value: "password=<redacted>" },
      ],
    })
  })

  it("names known events, operators and results in every language and keeps unknown words", () => {
    for (const locale of locales) {
      const text = messages[locale]
      for (const type of ["local_owner.login", "console_state.transition", "bootstrap_token.exchange", "workspace.config.put", "host_action_started", "service.mail.outbound.read", "console.instance.create"]) {
        expect(auditEventLabel(text, { type, action: "" }), `${locale} ${type}`).toBeTruthy()
      }
      for (const actor of ["direct-client", "bootstrap:bootstrap", "enrollment-owner", "lego-certificate-monitor", "local-owner", "system:anasd", "oidc:abc", "service:portal", "uid:0"]) {
        expect(auditActorLabel(text, actor), `${locale} ${actor}`).toBeTruthy()
      }
    }
    const text = messages["zh-CN"]
    expect(auditEventLabel(text, { type: "workspace.deployment", action: "deployment.apply" })).toBe("部署")
    expect(auditEventLabel(text, { type: "workspace.deployment", action: "local_admin.reveal" })).toBe("查看 Module 管理员密码")
    expect(auditEventLabel(text, { type: "workspace.deployment", action: "future.action" })).toBe("工作区操作")
    expect(auditEventLabel(text, { type: "future.event", action: "" })).toBeNull()
    expect(auditActorLabel(text, "someone")).toBeNull()
    expect(auditOutcome(text, "job_succeeded_authorized")).toEqual({ state: "succeeded", label: null, raw: "job_succeeded_authorized" })
    expect(auditOutcome(text, "job_start_authorized").label).toBe("任务已开始")
    expect(auditOutcome(text, "success")).toEqual({ state: "success", label: null, raw: null })
    expect(auditOutcome(text, "future_outcome")).toEqual({ state: "future_outcome", label: null, raw: null })
  })

  it("filters by every recorded word shown as the chosen result", () => {
    expect(auditOutcomeFilter("success")).toEqual(["success", "succeeded", "job_succeeded_authorized", "applied"])
    expect(auditOutcomeFilter("failure")).toEqual(["failure", "failed", "job_failed_authorized", "refused"])
    const text = messages["zh-CN"]
    const shown = (state: string) => (text as Record<string, string>)[`state_${state}`]
    for (const choice of auditOutcomeChoices) {
      const words = auditOutcomeFilter(choice)
      expect(words.length).toBeLessThanOrEqual(16)
      for (const word of words) expect(shown(auditOutcome(text, word).state), word).toBe(shown(choice))
    }
  })

  it("treats an absent or empty cursor as the end of the journal", () => {
    expect(nextAuditCursor(null)).toBeNull()
    expect(nextAuditCursor(undefined)).toBeNull()
    expect(nextAuditCursor("")).toBeNull()
    expect(nextAuditCursor("cursor-2")).toBe("cursor-2")
  })

  it("merges pages newest first and never duplicates a sequence", () => {
    const first = appendAuditPage([], [{ ...base, sequence: 3 }, { ...base, sequence: 2 }])
    const merged = appendAuditPage(first, [{ ...base, sequence: 2 }, { ...base, sequence: 1 }])
    expect(merged.map((item) => item.sequence)).toEqual([3, 2, 1])
  })
})

// REQUIREMENTS: CONSOLEUX-R-029
describe("audit date range", () => {
  it("covers whole local days and ignores empty or malformed input", () => {
    const range = auditDateRange("2026-11-01", "2026-11-02")
    expect(range.since).toBe(new Date(2026, 10, 1).toISOString())
    expect(range.until).toBe(new Date(2026, 10, 3).toISOString())
    expect(auditDateRange("", "")).toEqual({})
    expect(auditDateRange("11/01/2026", "")).toEqual({})
  })
})
