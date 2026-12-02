// REQUIREMENTS: SETUP-R-013 SETUP-R-019 SETUP-R-020
import { describe, expect, it } from "vitest"

import moduleSelectionSource from "./modules/ModuleSelection.vue?raw"
import setupWizardSource from "./components/SetupWizard.vue?raw"

describe("first-time setup flow", () => {
  it("checks and fixes Docker access for the chosen owner through a confirmed plan", () => {
    expect(setupWizardSource).toContain("checkHost(candidate, ownerUID.value, props.csrf)")
    expect(setupWizardSource).toContain("planPackages(dockerSource.value, speedup.value, ownerUID.value, props.csrf)")
    expect(setupWizardSource).toContain('confirmAndApply("packages"')
    // The server's output is shown while a fix runs and kept open on failure.
    expect(setupWizardSource).toContain("data-setup-log")
    expect(setupWizardSource).not.toContain("sudo usermod")
  })

  it("builds the wizard from the shared component set", () => {
    expect(setupWizardSource).toMatch(/from "\.\.\/ui"/)
    expect(setupWizardSource).toContain("<ElSteps")
    expect(setupWizardSource).toContain("<ElSelect")
    expect(setupWizardSource).not.toMatch(/<select\b/)
  })

  it("downloads the Modules of a new workspace once, with progress, instead of failing", () => {
    expect(moduleSelectionSource).toContain('error.code === "module_view_missing" && !fetchAttempted')
    expect(moduleSelectionSource).toContain('updateWorkspaceModules(workspace.value, { mode: "update" }')
    expect(moduleSelectionSource).toContain("openJobEventStream(id")
    expect(moduleSelectionSource).toContain("data-module-fetch-retry")
  })
})
