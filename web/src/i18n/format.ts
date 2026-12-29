// REQUIREMENTS: CONSOLEUX-R-045
// Dates, numbers, sizes and relative times follow the interface language
// through Intl instead of hand-built strings.
import type { Locale } from "./locales"

export function formatDateTime(locale: Locale, value: string | number | Date): string {
  const date = value instanceof Date ? value : new Date(value)
  if (Number.isNaN(date.getTime())) return String(value)
  return new Intl.DateTimeFormat(locale, { dateStyle: "medium", timeStyle: "medium" }).format(date)
}

export function formatNumber(locale: Locale, value: number): string {
  return new Intl.NumberFormat(locale).format(value)
}

// Joins names the way the language does. Chinese puts no space around its
// conjunction, which runs into names written in Latin letters.
export function formatList(locale: Locale, items: readonly string[]): string {
  const parts = new Intl.ListFormat(locale, { style: "short", type: "conjunction" }).formatToParts(items)
  return parts.map((part, index) => {
    if (part.type !== "literal" || !/^\p{Script=Han}+$/u.test(part.value)) return part.value
    const before = /[\p{Script=Latin}\p{N}]$/u.test(parts[index - 1]?.value ?? "") ? " " : ""
    const after = /^[\p{Script=Latin}\p{N}]/u.test(parts[index + 1]?.value ?? "") ? " " : ""
    return `${before}${part.value}${after}`
  }).join("")
}

const byteUnits = ["byte", "kilobyte", "megabyte", "gigabyte", "terabyte", "petabyte"] as const

// Binary steps with decimal unit names, matching how operating systems show sizes.
export function formatBytes(locale: Locale, bytes: number): string {
  let value = Math.max(0, bytes)
  let unit = 0
  while (value >= 1024 && unit < byteUnits.length - 1) {
    value /= 1024
    unit += 1
  }
  return new Intl.NumberFormat(locale, {
    style: "unit",
    unit: byteUnits[unit],
    unitDisplay: "short",
    maximumFractionDigits: unit === 0 ? 0 : 1,
  }).format(value)
}

const relativeSteps: [Intl.RelativeTimeFormatUnit, number][] = [
  ["second", 60],
  ["minute", 60],
  ["hour", 24],
  ["day", 30],
  ["month", 12],
  ["year", Number.POSITIVE_INFINITY],
]

export function formatRelative(locale: Locale, value: string | number | Date, now = Date.now()): string {
  const date = value instanceof Date ? value : new Date(value)
  if (Number.isNaN(date.getTime())) return String(value)
  let delta = (date.getTime() - now) / 1000
  const format = new Intl.RelativeTimeFormat(locale, { numeric: "auto" })
  for (const [unit, size] of relativeSteps) {
    if (Math.abs(delta) < size) return format.format(Math.round(delta), unit)
    delta /= size
  }
  return format.format(Math.round(delta), "year")
}

const durationUnits = { seconds: "second", minutes: "minute", hours: "hour", days: "day" } as const

// Names a settings unit: sizes keep their binary letter, durations use the
// language's own unit word.
export function unitLabel(locale: Locale, unit: string): string {
  if (unit === "B") return "B"
  if (unit.length === 1) return `${unit}iB`
  const name = durationUnits[unit as keyof typeof durationUnits]
  if (name === undefined) return unit
  const parts = new Intl.NumberFormat(locale, { style: "unit", unit: name, unitDisplay: "long" }).formatToParts(2)
  return parts.filter((part) => part.type === "unit").map((part) => part.value).join("").trim() || unit
}
