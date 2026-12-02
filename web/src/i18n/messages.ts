// REQUIREMENTS: CONSOLEUX-R-042 CONSOLEUX-R-044
// Interface text is kept per page under ./pages and merged here, so components
// keep reading one dictionary per language.
import { locales, type Locale } from "./locales"
import audit from "./pages/audit"
import common from "./pages/common"
import config from "./pages/config"
import consolePage from "./pages/console"
import deployment from "./pages/deployment"
import jobs from "./pages/jobs"
import lifecycle from "./pages/lifecycle"
import maintenance from "./pages/maintenance"
import modules from "./pages/modules"
import network from "./pages/network"
import settings from "./pages/settings"
import setup from "./pages/setup"
import shell from "./pages/shell"

export const messagePages = { shell, common, console: consolePage, config, settings, deployment, lifecycle, modules, maintenance, jobs, audit, network, setup }

function merge(locale: Locale) {
  return {
    ...shell[locale],
    ...common[locale],
    ...consolePage[locale],
    ...config[locale],
    ...settings[locale],
    ...deployment[locale],
    ...lifecycle[locale],
    ...modules[locale],
    ...maintenance[locale],
    ...jobs[locale],
    ...audit[locale],
    ...network[locale],
    ...setup[locale],
  }
}

export type Messages = ReturnType<typeof merge>
export type MessageKey = keyof Messages

export const messages = Object.fromEntries(locales.map((locale) => [locale, merge(locale)])) as Record<Locale, Messages>

export { initialLocale, localeLabels, locales, type Locale } from "./locales"
