// REQUIREMENTS: CONSOLE-R-125 CONSOLE-R-129 CONSOLEUX-R-006 CONSOLEUX-R-008 CONSOLEUX-R-009 CONSOLEUX-R-010
// The daemon serves the SPA from a fixed set of registered routes
// (CONSOLE-R-053); no catch-all exists, so a history-mode deep link would 404
// on refresh. Hash addresses give each page its own URL, working back/forward
// and a refresh-safe address without adding a route to the server or a router
// dependency to the bundle. The workspace is part of the address so a refresh
// or a shared link keeps the same context.
import { watch, type Ref } from "vue"

export const consolePages = [
  "overview",
  "config",
  "modules",
  "deployment",
  "network",
  "backups",
  "host",
  "jobs",
  "audit",
  "access",
] as const

export type ConsolePage = (typeof consolePages)[number]

// Module detail tabs: #/w/<ws>/modules/<module>/<tab>. Tabs a Module has no
// use for are hidden by the page (CONSOLEUX-R-027).
export const moduleTabs = ["overview", "settings", "commands", "admins", "leases"] as const
export type ModuleTab = (typeof moduleTabs)[number]

// Tab names of the earlier single Module page; such addresses open the list.
const legacyModuleTabs = new Set(["manage", "settings", "lifecycle", "admins"])
const moduleName = /^[a-z][a-z0-9_]*$/

export type NavGroup = "none" | "workspace" | "operations" | "security"

export const pageGroups: Record<ConsolePage, NavGroup> = {
  overview: "none",
  config: "workspace",
  modules: "workspace",
  deployment: "workspace",
  network: "workspace",
  backups: "operations",
  host: "operations",
  jobs: "operations",
  audit: "security",
  access: "security",
}

export interface ConsoleRoute {
  page: ConsolePage
  workspace: string | null
  // For the Modules page: the Module shown in detail.
  tab: string | null
  // For a Module detail: which of moduleTabs is open.
  sub?: ModuleTab | null
}

const segment = /^[A-Za-z0-9][A-Za-z0-9._-]*$/

function isPage(value: string): value is ConsolePage {
  return (consolePages as readonly string[]).includes(value)
}

// Accepts `#/w/<workspace>/<page>[/<tab>]` and the older `#/<page>`. Anything
// else, including an unknown page, is reported as null so the caller can land
// on the overview with a notice instead of rendering an empty page.
export function parseRoute(hash: string): ConsoleRoute | null {
  const parts = hash.replace(/^#\/?/, "").split("/").filter((part) => part !== "")
  if (parts.length === 0) return null
  if (parts[0] === "w") {
    const [, workspace, page = "overview", tab = null, sub = null] = parts
    if (workspace === undefined || !segment.test(workspace) || !isPage(page)) return null
    if (page === "modules") {
      if (parts.length > 5) return null
      if (tab === null || (legacyModuleTabs.has(tab) && sub === null)) return { page, workspace, tab: null, sub: null }
      if (!moduleName.test(tab)) return null
      if (sub !== null && !(moduleTabs as readonly string[]).includes(sub)) return null
      return { page, workspace, tab, sub: (sub as ModuleTab | null) ?? null }
    }
    if (parts.length > 4) return null
    if (tab !== null && !segment.test(tab)) return null
    return { page, workspace, tab }
  }
  // Older addresses (#/audit, #/maintenance) still open a page.
  const [only] = parts
  if (parts.length !== 1 || only === undefined) return null
  if (isPage(only)) return { page: only, workspace: null, tab: null }
  if (only === "maintenance") return { page: "backups", workspace: null, tab: null }
  if (only === "lifecycle") return { page: "modules", workspace: null, tab: null }
  return null
}

export function routeHref(route: {
  page: ConsolePage
  workspace: string | null
  tab?: string | null
  sub?: string | null
}): string {
  if (route.workspace === null || route.workspace === "") return `#/${route.page}`
  const tab = route.tab ? `/${route.tab}` : ""
  const sub = route.tab && route.sub && route.sub !== "overview" ? `/${route.sub}` : ""
  return `#/w/${route.workspace}/${route.page}${tab}${sub}`
}

export type SessionKind = "none" | "bootstrap" | "full"

// Pages whose routes only exist for the current session are hidden rather than
// offered as links that would fail. Without a session the console shows only
// the entry card, so no page is listed.
export function visiblePages(options: {
  session: SessionKind
  hasWorkspace: boolean
  canRecoverJobs: boolean
  hostActions: boolean
}): ConsolePage[] {
  if (options.session === "none") return []
  const visible: ConsolePage[] = ["overview"]
  if (options.hasWorkspace) {
    // First run reads in order: choose Modules, configure them, deploy. The
    // bootstrap Module page is the selection page (CONSOLEUX-R-053).
    if (options.session === "bootstrap") visible.push("modules", "config")
    else visible.push("config", "modules")
    visible.push("deployment")
    if (options.session === "full") {
      // The host page is always listed; without the capability it explains
      // why instead of offering controls (CONSOLEUX-R-028).
      visible.push("network", "backups", "host")
    }
  }
  if (options.canRecoverJobs) visible.push("jobs")
  if (options.session === "full") visible.push("audit")
  visible.push("access")
  return visible
}

export function resolveWorkspace(requested: string | null, available: readonly string[]): string | null {
  if (requested !== null && available.includes(requested)) return requested
  return available[0] ?? null
}

// The caller owns session recovery and provides the resolved access surface.
// This watcher is scoped to the component's existing Vue effect scope.
export function guardPageAccess(
  page: Ref<ConsolePage>,
  available: Readonly<Ref<readonly ConsolePage[]>>,
  recoveringSession: Readonly<Ref<boolean>>,
  onDenied: (page: ConsolePage) => void = () => {},
) {
  return watch([page, available, recoveringSession], ([selected, choices, pending]) => {
    // Discovery can reveal workspaces before the HttpOnly session has been
    // restored. That intermediate anonymous surface is not a resolved denial.
    // Rendering and requests retain their own authenticated access guards.
    if (pending || choices.length === 0 || choices.includes(selected)) return
    onDenied(selected)
    page.value = "overview"
  }, { immediate: true })
}
