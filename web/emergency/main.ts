// REQUIREMENTS: CONSOLE-R-113 CONSOLEUX-R-001 CONSOLEUX-R-042
import "../src/theme.css"
import "./styles.css"

import { initialLocale, localeLabels, locales, type Locale } from "../src/i18n/locales"
import { applyTheme, isTheme, saveLocale, saveTheme, storedLocale, storedTheme, themes, type Theme } from "../src/preferences"
import { emergencyText } from "./messages"

let locale: Locale = initialLocale(navigator.languages, storedLocale())
let theme: Theme = storedTheme()
let lastResult: "ok" | "unavailable" | `http:${number}` | null = null

function element<T extends HTMLElement>(id: string): T | null {
  return document.getElementById(id) as T | null
}

function render(): void {
  const text = emergencyText[locale]
  document.documentElement.lang = locale
  document.title = `ANAS · ${text.title}`
  for (const key of ["title", "intro", "check", "back", "language", "theme"] as const) {
    const target = element(`text-${key}`)
    if (target) target.textContent = text[key]
  }
  const themeSelect = element<HTMLSelectElement>("theme-select")
  if (themeSelect) {
    const labels: Record<Theme, string> = { system: text.themeSystem, light: text.themeLight, dark: text.themeDark }
    themeSelect.replaceChildren(...themes.map((value) => new Option(labels[value], value, false, value === theme)))
  }
  const result = element<HTMLOutputElement>("health-result")
  if (result) {
    result.textContent = lastResult === null ? "—" : lastResult === "ok" ? text.ok : lastResult === "unavailable" ? text.unavailable : `${text.unavailable} (HTTP ${lastResult.slice(5)})`
    result.dataset.state = lastResult === null ? "" : lastResult === "ok" ? "ok" : "error"
  }
}

const languageSelect = element<HTMLSelectElement>("language-select")
languageSelect?.replaceChildren(...locales.map((code) => {
  const option = new Option(localeLabels[code], code, false, code === locale)
  option.lang = code
  return option
}))
languageSelect?.addEventListener("change", () => {
  locale = languageSelect.value as Locale
  saveLocale(locale)
  render()
})

element<HTMLSelectElement>("theme-select")?.addEventListener("change", (event) => {
  const value = (event.target as HTMLSelectElement).value
  if (!isTheme(value)) return
  theme = value
  saveTheme(theme)
  applyTheme(document.documentElement, theme)
})

element<HTMLButtonElement>("health-check")?.addEventListener("click", async () => {
  const result = element<HTMLOutputElement>("health-result")
  if (result) result.textContent = emergencyText[locale].checking
  try {
    const response = await fetch("/healthz", { credentials: "omit", cache: "no-store" })
    const body = (await response.json()) as { status?: unknown }
    lastResult = response.ok && body.status === "ok" ? "ok" : `http:${response.status}`
  } catch {
    lastResult = "unavailable"
  }
  render()
})

applyTheme(document.documentElement, theme)
render()
