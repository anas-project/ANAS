// REQUIREMENTS: CONSOLEUX-R-002 CONSOLEUX-R-003 CONSOLEUX-R-005
import { describe, expect, it } from "vitest"

import emergencyHTML from "../emergency/index.html?raw"
import mainHTML from "../index.html?raw"
import packageJSON from "../package.json"
import themeCSS from "./theme.css?raw"

const styleSources = import.meta.glob(["./**/*.css", "./**/*.vue", "../emergency/**/*.css"], {
  query: "?raw",
  import: "default",
  eager: true,
}) as Record<string, string>

const scriptSources = import.meta.glob(["./**/*.ts", "./**/*.vue"], { query: "?raw", import: "default", eager: true }) as Record<string, string>

const colorLiteral = /#[0-9a-fA-F]{3,8}\b|\b(?:rgba?|hsla?|oklch|lab|lch)\(/

function block(css: string, selector: string, from = 0): Record<string, string> {
  const start = css.indexOf(selector, from)
  if (start < 0) throw new Error(`missing ${selector}`)
  const open = css.indexOf("{", start)
  const close = css.indexOf("}", open)
  const tokens: Record<string, string> = {}
  for (const match of css.slice(open + 1, close).matchAll(/(--[\w-]+):\s*([^;]+);/g)) tokens[match[1]!] = match[2]!.trim()
  return tokens
}

const light = block(themeCSS, ":root {")
const systemDark = block(themeCSS, ':root:not([data-theme="light"]) {')
const forcedDark = block(themeCSS, ':root[data-theme="dark"] {')

function luminance(hex: string): number {
  const value = hex.replace("#", "")
  const full = value.length === 3 ? [...value].map((c) => c + c).join("") : value
  const channels = [0, 2, 4].map((i) => parseInt(full.slice(i, i + 2), 16) / 255)
  const [r, g, b] = channels.map((c) => (c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4)) as [number, number, number]
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}

function contrast(palette: Record<string, string>, foreground: string, background: string): number {
  const a = luminance(palette[foreground]!)
  const b = luminance(palette[background]!)
  return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05)
}

// [foreground, background, minimum]: 4.5 for text, 3 for borders, focus rings and icons.
const pairs: [string, string, number][] = [
  ["--text", "--bg", 4.5],
  ["--text", "--surface", 4.5],
  ["--text", "--surface-sunken", 4.5],
  ["--text", "--surface-selected", 4.5],
  ["--text-muted", "--surface", 4.5],
  ["--text-muted", "--bg", 4.5],
  ["--text-muted", "--surface-sunken", 4.5],
  ["--accent", "--surface", 4.5],
  ["--on-accent", "--accent", 4.5],
  ["--accent-soft-text", "--accent-soft", 4.5],
  ["--accent-soft-text", "--surface-sunken", 4.5],
  ["--warn-text", "--warn-bg", 4.5],
  ["--warn-text", "--banner-bg", 4.5],
  ["--danger-text", "--danger-bg", 4.5],
  ["--danger-text", "--surface", 4.5],
  ["--on-danger", "--danger-strong", 4.5],
  ["--ok-text", "--ok-bg", 4.5],
  ["--code-text", "--code-bg", 4.5],
  ["--border-strong", "--surface", 3],
  ["--focus-ring", "--surface", 3],
  ["--focus-ring", "--bg", 3],
  ["--ok", "--surface", 3],
  ["--danger", "--surface", 3],
]

describe("colour tokens", () => {
  it("writes colours only in theme.css", () => {
    for (const [path, source] of Object.entries(styleSources)) {
      if (path.endsWith("/theme.css") || path.endsWith(".test.ts")) continue
      const styles = path.endsWith(".vue") ? [...source.matchAll(/<style[^>]*>([\s\S]*?)<\/style>/g)].map((m) => m[1]).join("\n") : source
      expect(styles, path).not.toMatch(colorLiteral)
    }
  })

  it("defines the same tokens for light, system-dark and forced-dark", () => {
    expect(Object.keys(systemDark).sort()).toEqual(Object.keys(light).sort())
    expect(forcedDark).toEqual(systemDark)
  })

  for (const [name, palette] of [["light", light], ["dark", systemDark]] as const) {
    it(`meets WCAG AA contrast in the ${name} palette`, () => {
      for (const [foreground, background, minimum] of pairs) {
        expect(contrast(palette, foreground, background), `${foreground} on ${background}`).toBeGreaterThanOrEqual(minimum)
      }
    })
  }
})

describe("bundle boundaries", () => {
  it("adds no runtime dependency beyond vue, openapi-fetch and Element Plus", () => {
    expect(Object.keys(packageJSON.dependencies).sort()).toEqual(["element-plus", "openapi-fetch", "vue"])
    // Exact versions only: the console bundle is embedded in anasd.
    for (const version of Object.values(packageJSON.dependencies)) expect(version).toMatch(/^\d+\.\d+\.\d+$/)
  })

  it("imports Element Plus only through ui.ts", () => {
    for (const [path, source] of Object.entries(scriptSources)) {
      if (path.endsWith("/ui.ts") || path.endsWith(".test.ts")) continue
      expect(source, path).not.toMatch(/from\s+["']element-plus/)
    }
  })

  // A component without its stylesheet renders as bare HTML (the job filter
  // showed four radio dots), so every exported component has one.
  it("loads the stylesheet of every Element Plus component it exports", () => {
    const ui = scriptSources["./ui.ts"] ?? ""
    const styled = new Set([...ui.matchAll(/components\/([a-z-]+)\/style\/css/g)].map((match) => match[1]))
    const exported = [...ui.matchAll(/export (?:const |\{ )([^}=]+)/g)]
      .flatMap((match) => (match[1] ?? "").split(",").map((name) => name.trim()))
      .filter((name) => name.startsWith("El"))
      .map((name) => name.slice(2).replace(/([a-z])([A-Z])/g, "$1-$2").toLowerCase())
    for (const name of exported) expect(styled, name).toContain(name)
  })

  it("uses no inline styles, inline scripts or external resources", () => {
    for (const [path, source] of Object.entries(styleSources)) {
      if (path.endsWith(".vue")) expect(source, path).not.toMatch(/\sstyle=|:style=/)
      expect(source, path).not.toMatch(/url\(\s*["']?https?:|@import\s+["']?https?:/)
    }
    for (const html of [mainHTML, emergencyHTML]) {
      expect(html).not.toMatch(/<script(?![^>]*\bsrc=)[^>]*>/)
      expect(html).not.toMatch(/\sstyle=/)
      expect(html).not.toMatch(/(?:src|href)="https?:/)
    }
  })
})
