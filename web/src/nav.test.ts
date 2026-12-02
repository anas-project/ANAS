// REQUIREMENTS: CONSOLEUX-R-006 CONSOLEUX-R-007 CONSOLEUX-R-008 CONSOLEUX-R-009 CONSOLEUX-R-010
import { describe, expect, it } from "vitest"
import { computed, effectScope, nextTick, ref } from "vue"

import {
  consolePages,
  guardPageAccess,
  pageGroups,
  parseRoute,
  resolveWorkspace,
  routeHref,
  visiblePages,
  type ConsolePage,
} from "./nav"

describe("console addresses", () => {
  it("puts the workspace into the address and round-trips every page", () => {
    for (const page of consolePages) {
      expect(parseRoute(routeHref({ page, workspace: "main" }))).toEqual(page === "modules" ? { page, workspace: "main", tab: null, sub: null } : { page, workspace: "main", tab: null })
    }
    expect(parseRoute("#/w/main/modules/lifecycle")).toEqual({ page: "modules", workspace: "main", tab: null, sub: null })
    expect(parseRoute("#/w/main/modules/nextcloud")).toEqual({ page: "modules", workspace: "main", tab: "nextcloud", sub: null })
    expect(parseRoute("#/w/main/modules/nextcloud/settings")).toEqual({ page: "modules", workspace: "main", tab: "nextcloud", sub: "settings" })
    expect(parseRoute("#/w/main/modules/nextcloud/unknown")).toBeNull()
    expect(parseRoute("#/w/main/modules/Bad-Name")).toBeNull()
    expect(parseRoute("#/w/main/audit/a/b")).toBeNull()
    expect(routeHref({ page: "modules", workspace: "main", tab: "nextcloud", sub: "commands" })).toBe("#/w/main/modules/nextcloud/commands")
    expect(routeHref({ page: "modules", workspace: "main", tab: "nextcloud", sub: "overview" })).toBe("#/w/main/modules/nextcloud")
  })

  it("still opens older single-page addresses", () => {
    expect(parseRoute("#/audit")).toEqual({ page: "audit", workspace: null, tab: null })
    expect(parseRoute("#/maintenance")).toEqual({ page: "backups", workspace: null, tab: null })
    expect(parseRoute("#/lifecycle")).toEqual({ page: "modules", workspace: null, tab: null })
  })

  it("rejects unknown pages and malformed segments so the shell can fall back to the overview", () => {
    expect(parseRoute("")).toBeNull()
    expect(parseRoute("#/does-not-exist")).toBeNull()
    expect(parseRoute("#/w/main/nope")).toBeNull()
    expect(parseRoute("#/w/../config")).toBeNull()
    expect(parseRoute("#/w/main/config/a/b")).toBeNull()
  })

  it("keeps a requested workspace only when the daemon knows it", () => {
    expect(resolveWorkspace("b", ["a", "b"])).toBe("b")
    expect(resolveWorkspace("gone", ["a", "b"])).toBe("a")
    expect(resolveWorkspace(null, [])).toBeNull()
  })
})

describe("visible pages", () => {
  it("shows no navigation without a session: the entry card is the whole console", () => {
    expect(visiblePages({ session: "none", hasWorkspace: true, canRecoverJobs: true, hostActions: true })).toEqual([])
  })

  it("limits a bootstrap session to Module selection, configuration, deployment, jobs and access", () => {
    expect(visiblePages({ session: "bootstrap", hasWorkspace: true, canRecoverJobs: true, hostActions: true }))
      .toEqual(["overview", "modules", "config", "deployment", "jobs", "access"])
  })

  it("groups every page of a full session, with the host page only when host actions exist", () => {
    const full = visiblePages({ session: "full", hasWorkspace: true, canRecoverJobs: true, hostActions: true })
    expect(full).toEqual([...consolePages])
    expect(visiblePages({ session: "full", hasWorkspace: true, canRecoverJobs: true, hostActions: false })).toContain("host")
    expect(full.map((page) => pageGroups[page])).toEqual([
      "none", "workspace", "workspace", "workspace", "workspace", "operations", "operations", "operations", "security", "security",
    ])
  })
})

describe("navigation while restoring an existing owner session", () => {
  function fixture() {
    const scope = effectScope()
    const page = ref<ConsolePage>("backups")
    const recovering = ref(true)
    const owner = ref(false)
    const denied: ConsolePage[] = []
    const available = computed(() =>
      visiblePages({ session: owner.value ? "full" : "bootstrap", hasWorkspace: true, canRecoverJobs: true, hostActions: false }))
    scope.run(() => guardPageAccess(page, available, recovering, (target) => denied.push(target)))
    return { scope, page, recovering, owner, denied }
  }

  it("keeps a deep link until the actual session is restored", async () => {
    const f = fixture()
    try {
      await nextTick()
      expect(f.page.value).toBe("backups")
      f.owner.value = true
      f.recovering.value = false
      await nextTick()
      expect(f.page.value).toBe("backups")
      expect(f.denied).toEqual([])
    } finally { f.scope.stop() }
  })

  it("redirects to the overview and reports the denied page once recovery settles without access", async () => {
    const f = fixture()
    try {
      f.recovering.value = false
      await nextTick()
      expect(f.page.value).toBe("overview")
      expect(f.denied).toEqual(["backups"])
    } finally { f.scope.stop() }
  })

  it("redirects after owner access is lost", async () => {
    const f = fixture()
    try {
      f.owner.value = true
      f.recovering.value = false
      await nextTick()
      f.owner.value = false
      await nextTick()
      expect(f.page.value).toBe("overview")
    } finally { f.scope.stop() }
  })
})
