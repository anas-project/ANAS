// REQUIREMENTS: CONSOLEUX-R-001 CONSOLEUX-R-043 CONSOLE-R-126
// Interface preferences are the only values this console keeps in browser
// storage. Never persist configuration or credentials. Every access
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

// Only module names and the configuration version may survive a tab close.
const selectionKey = (workspace: string) => "anas.bootstrap.modules." + workspace

export function rememberSelection(workspace: string, etag: string | null, names: Set<string> | null) {
  write(selectionKey(workspace), names === null ? null : JSON.stringify({ etag, names: [...names] }))
}

export function rememberedSelection(workspace: string, etag?: string | null): string[] | null {
  const raw = read(selectionKey(workspace))
  if (!raw) return null
  try {
    const saved = JSON.parse(raw)
    if ((etag === undefined || saved.etag === etag) && Array.isArray(saved.names) &&
        saved.names.every((name: unknown) => typeof name === "string")) return saved.names
  } catch {
    // Discard invalid data alongside outdated selections.
  }
  write(selectionKey(workspace), null)
  return null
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
