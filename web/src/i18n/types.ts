import type { Locale } from "./locales"

// One page of interface text: every language carries exactly the keys of the
// simplified-Chinese source block.
export type PageText<T> = Record<Locale, Record<keyof T, string>>
