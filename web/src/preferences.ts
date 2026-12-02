// REQUIREMENTS: CONSOLEUX-R-001 CONSOLEUX-R-043 CONSOLE-R-126
// Interface preferences are the only values this console keeps in browser
// storage. Both are closed vocabularies, never credentials, and every access
// tolerates storage that is absent or throws (private windows, blocked site data).
import { isLocale, type Locale } from "./i18n/locales"

export const themes = ["system", "light", "dark"] as const
export type Theme = (typeof themes)[number]

const themeKey = "anas.console.theme"
const localeKey = "anas.console.language"

type PreferenceStore = Pick<Storage, "getItem" | "setItem" | "removeItem">

function store(): PreferenceStore | null {
  try {
    return globalThis.localStorage ?? null
  } catch {
    return null
  }
}

function read(key: string): string | null {
  try {
    return store()?.getItem(key) ?? null
  } catch {
    return null
  }
}

function write(key: string, value: string | null): void {
  try {
    if (value === null) store()?.removeItem(key)
    else store()?.setItem(key, value)
  } catch {
    // The choice still applies to this page; it is just not remembered.
  }
}

export function isTheme(value: unknown): value is Theme {
  return typeof value === "string" && (themes as readonly string[]).includes(value)
}

export function storedTheme(): Theme {
  const value = read(themeKey)
  return isTheme(value) ? value : "system"
}

export function storedLocale(): Locale | null {
  const value = read(localeKey)
  return isLocale(value) ? value : null
}

export function saveTheme(theme: Theme): void {
  write(themeKey, theme === "system" ? null : theme)
}

export function saveLocale(locale: Locale): void {
  write(localeKey, locale)
}

// "system" removes the attribute so the stylesheet follows prefers-color-scheme.
export function applyTheme(root: { setAttribute(name: string, value: string): void; removeAttribute(name: string): void }, theme: Theme): void {
  if (theme === "system") root.removeAttribute("data-theme")
  else root.setAttribute("data-theme", theme)
}
