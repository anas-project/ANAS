import { describe, expect, it } from "vitest"

import appSource from "./App.vue?raw"
import jobsSource from "./jobs/WorkspaceJobs.vue?raw"
import maintenanceSource from "./maintenance/WorkspaceMaintenance.vue?raw"
import workspaceSetupHintSource from "./components/WorkspaceSetupHint.vue?raw"
import setupWizardSource from "./components/SetupWizard.vue?raw"

const sourceModules = import.meta.glob(["./**/*.ts", "./**/*.vue", "../emergency/**/*.ts"], {
  query: "?raw",
  import: "default",
  eager: true,
}) as Record<string, string>

describe("browser security and recovery boundaries", () => {
  it("resolves deep-link access only after initial session recovery settles", () => {
    expect(appSource).toContain("const recoveringSession = ref(true)")
    expect(appSource).toContain("guardPageAccess(page, pages, recoveringSession")
    expect(appSource).toMatch(/finally\s*\{[^}]*recoveringSession\.value = false/s)
    expect(appSource).toContain("(page === 'backups' || page === 'host') && phase === 'authenticated' && system && workspace")
  })

  it("has no persistent secret storage, telemetry sink, or raw HTML rendering", () => {
    // preferences.ts is the one browser-storage user and holds only the theme
    // and language choices (preferences.test.ts pins its vocabulary).
    const body = Object.entries(sourceModules)
      .filter(([path]) => !path.endsWith(".test.ts") && !path.endsWith("/preferences.ts"))
      .map(([, source]) => source)
      .join("\n")
    for (const forbidden of [
      "localStorage",
      "sessionStorage",
      "indexedDB",
      "sendBeacon",
      "v-html",
      "innerHTML",
      "outerHTML",
      "insertAdjacentHTML",
    ]) {
      expect(body).not.toContain(forbidden)
    }
  })

  it("creates a workspace only through confirmed first-time setup and exposes recovery/access links", () => {
    expect(appSource).toContain("<SetupWizard")
    expect(setupWizardSource).toContain("<WorkspaceSetupHint")
    expect(setupWizardSource).toContain("confirmAndApply(")
    expect(workspaceSetupHintSource).toContain("<code>anas init</code>")
    expect(workspaceSetupHintSource).toContain("sudo anas console register")
    expect(appSource).toContain('download="anas-internal-ca.crt"')
    expect(appSource).toContain('href="/emergency"')
    expect(appSource).not.toMatch(/POST\([^\n]*workspaces/)
  })

  it("never publishes a local-account fallback from the trusted proxy origin", () => {
		expect(appSource).toContain('data.listener === "trusted_proxy"')
		expect(appSource).toContain('? "proxy-auth"')
		expect(appSource).toContain('v-if="system?.listener !== \'trusted_proxy\'" href="/emergency"')
		expect(appSource).toContain('const directListener = computed(() => system.value?.listener !== "trusted_proxy")')
		expect(appSource).toContain('const authenticationSource = computed(() => (directListener.value ? "local" : "oidc_proxy"))')
		expect(appSource).toContain('v-if="phase === \'authenticated\' && directListener"')
		expect(appSource).toContain("data-direct-recovery-origins")
		expect(appSource).toContain("{{ origin }}")
		expect(appSource).not.toMatch(/(?:href|:href)=[^\n]*direct_recovery_urls/)
	})

  it("renders job event and warning values only through Vue text interpolation", () => {
    expect(jobsSource).toContain("{{ event.text }}")
    expect(jobsSource).toContain("{{ warning }}")
    expect(jobsSource).not.toContain("v-html")
  })

  it("renders terminal commands only from the server descriptor", () => {
    expect(maintenanceSource).toContain("previewTerminalAction")
    expect(maintenanceSource).toContain("{{ descriptor.display }}")
    expect(maintenanceSource).toContain("descriptor.argv")
    expect(maintenanceSource).not.toMatch(/(?:display|argv)\s*[:=]\s*[^\n]*(?:join|`anas|\"anas|'anas)/)
  })
})
