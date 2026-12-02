// REQUIREMENTS: CONSOLEUX-R-044
import { describe, expect, it } from "vitest"

import { locales } from "../i18n/locales"
import { APIProblemError, jobFailureMessage, problemCode, problemMessage, problemMessages } from "./problems"

describe("API problem messages", () => {
  it("keeps the same non-empty code set in every interface language", () => {
    const codes = Object.keys(problemMessages["zh-CN"]).sort()
    for (const locale of locales) {
      expect(Object.keys(problemMessages[locale]).sort()).toEqual(codes)
      for (const code of codes) expect(problemMessages[locale][code as keyof (typeof problemMessages)["zh-CN"]]).not.toBe("")
    }
  })

  it("maps known server codes without exposing the server detail", () => {
    const problem = {
      code: "invalid_credentials",
      detail: "sensitive backend detail",
    }
    expect(problemCode(problem)).toBe("invalid_credentials")
    expect(problemMessage("zh-CN", problemCode(problem))).not.toContain(problem.detail)
  })

  it("renders an unknown stable code verbatim", () => {
    expect(problemMessage("en", "future_server_code")).toBe("future_server_code")
  })

  it("normalizes transport failures to a safe client code", () => {
    expect(problemCode(new TypeError("fetch failed"))).toBe("request_failed")
    expect(new APIProblemError(undefined).code).toBe("request_failed")
  })
})

describe("job failure messages", () => {
  it("names the failed Module and step after the problem text", () => {
    expect(jobFailureMessage("zh-CN", { code: "start_failed", message: "deployment apply failed", detail: { module: "samba_dc", step: "up" } }))
      .toBe("部署时有 Module 未能启动，已回滚到部署前的状态。 失败的 Module：samba_dc（up 步骤）")
    expect(jobFailureMessage("en", { code: "start_failed", message: "x", detail: { module: "samba_dc" } }))
      .toBe("A Module failed to start during the deployment; the deployment was rolled back. Failed Module: samba_dc")
    expect(jobFailureMessage("en", { code: "apply_failed", message: "x" })).toBe(problemMessage("en", "apply_failed"))
  })
})
