// REQUIREMENTS: CONSOLEUX-R-025 CONSOLEUX-R-042 CONSOLEUX-R-043 CONSOLEUX-R-044 CONSOLEUX-R-045
import { describe, expect, it } from "vitest"

import { emergencyText } from "../../emergency/messages"
import { formatBytes, formatDateTime } from "./format"
import { initialLocale, localeLabels, locales, supportedLocale } from "./locales"
import { messagePages, messages } from "./messages"

describe("console languages", () => {
  it("offers the portal's eight languages in the portal's order and labels", () => {
    expect([...locales]).toEqual(["zh-CN", "zh-TW", "en", "ja", "ko", "fr", "de", "es"])
    expect(Object.values(localeLabels)).toEqual(["简体中文", "繁體中文", "English", "日本語", "한국어", "Français", "Deutsch", "Español"])
  })

  it("matches tags the way the portal does", () => {
    for (const [tag, want] of [
      ["zh-CN", "zh-CN"], ["zh", "zh-CN"], ["zh-SG", "zh-CN"], ["zh-Hant", "zh-TW"], ["zh-HK", "zh-TW"],
      ["zh-MO", "zh-TW"], ["zh-Hans-TW", "zh-TW"], ["fr-CA", "fr"], ["es-MX", "es"], ["de-AT", "de"],
      ["ko-KR", "ko"], ["ja", "ja"], ["en-GB", "en"], ["it", "en"], ["pt-BR", "en"], ["not a tag", "en"],
    ] as const) {
      expect(supportedLocale(tag)).toBe(want)
    }
  })

  it("prefers a stored choice, then the first browser preference without skipping to a lower one", () => {
    expect(initialLocale(["en-US"], "ja")).toBe("ja")
    expect(initialLocale(["pt-BR", "zh-CN"], null)).toBe("en")
    expect(initialLocale(["zh-TW", "en"], "bogus")).toBe("zh-TW")
    expect(initialLocale([], null)).toBe("en")
  })
})

describe("console text", () => {
  it("keeps the same non-empty keys in every language", () => {
    const keys = Object.keys(messages["zh-CN"]).sort()
    for (const locale of locales) {
      expect(Object.keys(messages[locale]).sort()).toEqual(keys)
      for (const [key, value] of Object.entries(messages[locale])) expect(value, `${locale}.${key}`).not.toBe("")
    }
  })

  it("gives the recovery page the same non-empty keys in every language", () => {
    const keys = Object.keys(emergencyText["zh-CN"]).sort()
    for (const locale of locales) {
      expect(Object.keys(emergencyText[locale]).sort()).toEqual(keys)
      for (const value of Object.values(emergencyText[locale])) expect(value).not.toBe("")
    }
  })

  it("never lets one page silently override another page's key", () => {
    const seen = new Map<string, string>()
    for (const [page, text] of Object.entries(messagePages)) {
      for (const key of Object.keys(text["zh-CN"])) {
        expect(seen.get(key), `${key} in ${page}`).toBeUndefined()
        seen.set(key, page)
      }
    }
  })

  it("keeps every required LAN warning fact in every language", () => {
    for (const locale of locales) {
      expect(messages[locale].lanRisk).toContain("ssh -L")
      expect(messages[locale].lanRisk).toContain("anas console tls --self-signed")
    }
    expect(messages["zh-CN"].lanRisk).toContain("主动攻击者")
    expect(messages["zh-CN"].lanRisk).toContain("防火墙")
    expect(messages.en.lanRisk).toContain("active attacker")
    expect(messages.en.lanRisk).toContain("firewall")
  })

  it("shows no milestone codes to operators", () => {
    for (const locale of locales) {
      for (const [key, value] of Object.entries(messages[locale])) expect(value, `${locale}.${key}`).not.toMatch(/\bM\d+[A-Z]?\b/)
    }
  })
})

describe("locale formatting", () => {
  it("formats dates and sizes through Intl for the interface language", () => {
    const instant = "2026-11-02T08:30:00Z"
    expect(formatDateTime("de", instant)).toBe(new Intl.DateTimeFormat("de", { dateStyle: "medium", timeStyle: "medium" }).format(new Date(instant)))
    expect(formatDateTime("en", "not a date")).toBe("not a date")
    expect(formatBytes("en", 512)).toBe("512 byte")
    expect(formatBytes("en", 1536)).toBe("1.5 kB")
    expect(formatBytes("de", 1536)).toContain("1,5")
  })
})
