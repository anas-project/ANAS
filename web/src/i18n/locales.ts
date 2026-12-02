// REQUIREMENTS: CONSOLEUX-R-042 CONSOLEUX-R-043
// Same codes, order and native labels as the user portal (modules/user_portal
// i18n.js), and the same matching as internal/appcatalog supportedLanguage, so
// one browser lands on the same language in both interfaces.

export const locales = ["zh-CN", "zh-TW", "en", "ja", "ko", "fr", "de", "es"] as const

export type Locale = (typeof locales)[number]

export const localeLabels: Record<Locale, string> = {
  "zh-CN": "简体中文",
  "zh-TW": "繁體中文",
  en: "English",
  ja: "日本語",
  ko: "한국어",
  fr: "Français",
  de: "Deutsch",
  es: "Español",
}

export function isLocale(value: unknown): value is Locale {
  return typeof value === "string" && (locales as readonly string[]).includes(value)
}

// Maps any BCP 47 tag to a supported interface language. Traditional Chinese
// scripts and the TW/HK/MO regions go to zh-TW, other Chinese to zh-CN, and
// every unsupported or malformed tag to English.
export function supportedLocale(tag: string): Locale {
  let parsed: Intl.Locale
  try {
    parsed = new Intl.Locale(tag.trim())
  } catch {
    return "en"
  }
  if (parsed.language === "zh") {
    const region = parsed.region ?? ""
    const script = parsed.script ?? parsed.maximize().script ?? ""
    return script === "Hant" || region === "TW" || region === "HK" || region === "MO" ? "zh-TW" : "zh-CN"
  }
  return isLocale(parsed.language) ? parsed.language : "en"
}

// A stored choice wins; otherwise the browser's first preference decides, as the
// portal does with the highest-quality Accept-Language entry. An unsupported
// first preference falls back to English rather than to a lower preference.
export function initialLocale(languages: readonly string[], stored: string | null = null): Locale {
  if (isLocale(stored)) return stored
  const first = languages.find((language) => language.trim() !== "" && language.trim() !== "*")
  return first === undefined ? "en" : supportedLocale(first)
}
