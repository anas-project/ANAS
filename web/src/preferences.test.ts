// REQUIREMENTS: CONSOLEUX-R-001 CONSOLEUX-R-043
import { afterEach, describe, expect, it, vi } from "vitest"

import { rememberSelection, rememberedSelection, applyTheme, saveLocale, saveTheme, storedLocale, storedTheme } from "./preferences"

function memoryStorage(): Storage {
  const values = new Map<string, string>()
  return {
    get length() { return values.size },
    clear: () => values.clear(),
    key: (index) => [...values.keys()][index] ?? null,
    getItem: (key) => values.get(key) ?? null,
    setItem: (key, value) => { values.set(key, value) },
    removeItem: (key) => { values.delete(key) },
  }
}

afterEach(() => vi.unstubAllGlobals())

describe("interface preferences", () => {
  it("isolates module choices by workspace and discards stale versions", () => {
    vi.stubGlobal("localStorage", memoryStorage())
    rememberSelection("one", "v1", new Set(["gopeed"]))
    expect(JSON.parse(localStorage.getItem("anas.bootstrap.modules.one")!)).toEqual({ etag: "v1", names: ["gopeed"] })
    expect(rememberedSelection("two", "v1")).toBeNull()
    expect(rememberedSelection("one", "v1")).toEqual(["gopeed"])
    expect(rememberedSelection("one", "v2")).toBeNull()
    expect(localStorage.length).toBe(0)
  })

  it("follows the system until a theme is chosen, and forgets the choice when system is chosen again", () => {
    vi.stubGlobal("localStorage", memoryStorage())
    expect(storedTheme()).toBe("system")
    saveTheme("dark")
    expect(storedTheme()).toBe("dark")
    saveTheme("system")
    expect(localStorage.length).toBe(0)
  })

  it("ignores values outside the closed vocabularies", () => {
    vi.stubGlobal("localStorage", memoryStorage())
    localStorage.setItem("anas.console.theme", "neon")
    localStorage.setItem("anas.console.language", "tlh")
    expect(storedTheme()).toBe("system")
    expect(storedLocale()).toBeNull()
    saveLocale("ko")
    expect(storedLocale()).toBe("ko")
  })

  it("renders with defaults when storage is unavailable or throws", () => {
    vi.stubGlobal("localStorage", {
      getItem: () => { throw new Error("blocked") },
      setItem: () => { throw new Error("blocked") },
      removeItem: () => { throw new Error("blocked") },
    })
    expect(storedTheme()).toBe("system")
    expect(storedLocale()).toBeNull()
    expect(() => saveTheme("light")).not.toThrow()
  })

  it("sets data-theme only for a forced choice", () => {
    const attributes = new Map<string, string>()
    const root = { setAttribute: (name: string, value: string) => attributes.set(name, value), removeAttribute: (name: string) => attributes.delete(name) }
    applyTheme(root, "dark")
    expect(attributes.get("data-theme")).toBe("dark")
    applyTheme(root, "system")
    expect(attributes.has("data-theme")).toBe(false)
  })
})
