<script setup lang="ts">
// REQUIREMENTS: CONSOLE-R-070 CONSOLE-R-087 CONSOLE-R-088 CONSOLE-R-100 CONSOLE-R-101 CONSOLE-R-103 CONSOLE-R-104 CONSOLE-R-106 CONSOLE-R-114 CONSOLE-R-122 CONSOLE-R-123 CONSOLE-R-125 CONSOLE-R-126 CONSOLE-R-127 CONSOLE-R-129 CONSOLE-R-130 CONSOLE-R-131 CONSOLE-R-133 CONSOLE-R-150 CONSOLE-R-185 CONSOLE-R-186
// REQUIREMENTS: CONSOLEUX-R-001 CONSOLEUX-R-007 CONSOLEUX-R-008 CONSOLEUX-R-009 CONSOLEUX-R-010 CONSOLEUX-R-011 CONSOLEUX-R-012 CONSOLEUX-R-013 CONSOLEUX-R-015 CONSOLEUX-R-016 CONSOLEUX-R-020 CONSOLEUX-R-022 CONSOLEUX-R-042 CONSOLEUX-R-043
// REQUIREMENTS: CONSOLEUX-R-014 CONSOLEUX-R-023 CONSOLEUX-R-027 CONSOLEUX-R-028
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue"

import {
  createInitialOwner,
  enrollmentCSRFCookieName,
  exchangeBootstrapToken,
  issueEnrollmentHandoff,
  issuePreAuthCSRF,
  loginLocalOwner,
  logoutLocalOwner,
  readCookie,
  refreshAuthSession,
  submitEnrollmentHandoff,
} from "./api/auth"
import { api } from "./api/client"
import { APIProblemError, jobFailureMessage, problemMessage } from "./api/problems"
import type { components } from "./api/schema"
import {
  clockSkewMs,
  formatCountdown,
  observeSession,
  remainingMs,
  sessionLifetime,
  withActivity,
  type SessionInstants,
  type SessionLifetime,
} from "./api/session"
import WorkspaceAudit from "./audit/WorkspaceAudit.vue"
import { initialPhase, type EntryPhase } from "./auth/flow"
import ConfirmDialog from "./components/ConfirmDialog.vue"
import ModalDialog from "./components/ModalDialog.vue"
import NoticeRegion from "./components/NoticeRegion.vue"
import SetupWizard from "./components/SetupWizard.vue"
import {
  ElAlert,
  ElBadge,
  ElButton,
  ElCard,
  ElCollapse,
  ElCollapseItem,
  ElConfigProvider,
  ElDescriptions,
  ElDescriptionsItem,
  ElInput,
  ElMenu,
  ElMenuItem,
  ElMenuItemGroup,
  ElOption,
  ElSelect,
  ElTag,
  elementLocales,
} from "./ui"
import SettingsForm from "./config/SettingsForm.vue"
import { getJob, listJobs } from "./api/deployment"
import { openJobEventStream } from "./api/job-events"
import WorkspaceDeployment from "./deployment/WorkspaceDeployment.vue"
import { formatDateTime } from "./i18n/format"
import { initialLocale, localeLabels, locales, messages, type Locale, type MessageKey } from "./i18n/messages"
import WorkspaceJobs from "./jobs/WorkspaceJobs.vue"
import WorkspaceMaintenance from "./maintenance/WorkspaceMaintenance.vue"
import ModuleDetail from "./modules/ModuleDetail.vue"
import ConfigTabs from "./config/ConfigTabs.vue"
import ModuleSelection from "./modules/ModuleSelection.vue"
import WorkspaceModules from "./modules/WorkspaceModules.vue"
import FirstRunGuide from "./overview/FirstRunGuide.vue"
import WorkspaceOverview from "./overview/WorkspaceOverview.vue"
import WorkspaceNetwork from "./network/WorkspaceNetwork.vue"
import {
  guardPageAccess,
  pageGroups,
  parseRoute,
  resolveWorkspace,
  routeHref,
  visiblePages,
  type ConsolePage,
  type ModuleTab,
  type NavGroup,
} from "./nav"
import { applyTheme, saveLocale, saveTheme, storedLocale, storedTheme, themes, type Theme } from "./preferences"
import { createJobTracker } from "./shell/jobs"
import { notify } from "./shell/notify"
import { forgetUnsavedChanges, hasUnsavedChanges } from "./shell/unsaved"

type SystemResponse = components["schemas"]["SystemResponse"]
type Phase = EntryPhase | "bootstrap-ready" | "authenticated" | "proxy-auth"

const locale = ref<Locale>(initialLocale(navigator.languages, storedLocale()))
const theme = ref<Theme>(storedTheme())
const status = ref<"loading" | "ready" | "unavailable">("loading")
const system = ref<SystemResponse | null>(null)
const phase = ref<Phase>("m0")
const busy = ref(false)
const errorCode = ref<string | null>(null)
const bootstrapToken = ref("")
const password = ref("")
const passwordConfirmation = ref("")
const ownerCreated = ref(false)
const sessionCSRF = ref("")
const sessionExpiry = ref<SessionLifetime | null>(null)
const recoveringSession = ref(true)
// The session ended while pages were open: they stay mounted behind a sign-in
// dialog so unsaved input survives (CONSOLEUX-R-013).
const reauthRequired = ref(false)
const reauthPassword = ref("")
const clockTick = ref(Date.now())
const configRevision = ref(0)
const jobsRevision = ref(0)
const jobsDrawerOpen = ref(false)
const navOpen = ref(false)
const navMedia = window.matchMedia("(max-width: 767px)")
const narrowNav = ref(navMedia.matches)
function syncNavLayout(): void {
  narrowNav.value = navMedia.matches
  if (!narrowNav.value && !initialSetup.value) navOpen.value = false
}
const offline = ref(!navigator.onLine)
const unsavedDialogOpen = ref(false)
const insecureTransport = window.location.protocol !== "https:"
// Warning window before the session ends. Long enough to finish a sentence in
// a form, short enough that a banner is not permanently on screen.
const sessionWarningMs = 5 * 60 * 1000
const text = computed(() => messages[locale.value])
const errorText = computed(() => (errorCode.value === null ? "" : problemMessage(locale.value, errorCode.value)))
const sessionRemaining = computed(() =>
  sessionExpiry.value === null ? null : remainingMs(sessionExpiry.value, clockTick.value),
)
const sessionExpiring = computed(
  () => sessionRemaining.value !== null && sessionRemaining.value <= sessionWarningMs,
)
const sessionCountdown = computed(() => formatCountdown(sessionRemaining.value ?? 0))
const directListener = computed(() => system.value?.listener !== "trusted_proxy")
const authenticationSource = computed(() => (directListener.value ? "local" : "oidc_proxy"))
const canDownloadCA = computed(() => {
  const issuer = system.value?.certificate_issuer
  return (
    (issuer === "internal" || issuer === "acme") &&
    (system.value?.console_state === "enrollment" || phase.value === "authenticated")
  )
})
const workspaceIds = computed(() => system.value?.workspace_ids ?? [])
const initialSetup = computed(() =>
  page.value === "overview" && workspaceIds.value.length === 0 &&
  (phase.value === "bootstrap-ready" || phase.value === "authenticated"),
)
watch(navOpen, async (open) => {
  await nextTick()
  const selector = open ? ".sidebar-close" : ".menu-button"
  document.querySelector<HTMLButtonElement>(selector)?.focus()
})
// While re-signing in, pages stay listed and mounted so their input survives.
const canConfigure = computed(
  () =>
    (sessionCSRF.value !== "" || reauthRequired.value) &&
    (phase.value === "bootstrap-ready" || phase.value === "authenticated") &&
    workspaceIds.value.length > 0,
)
const canRecoverJobs = computed(
  () =>
    status.value === "ready" &&
    system.value !== null &&
    system.value.console_state !== "m0" &&
    system.value.workspace_ids.length > 0,
)
const deploymentConsoleState = computed<"bootstrap" | "full">(() =>
  phase.value === "authenticated" ? "full" : "bootstrap",
)
const hostActions = computed(() => system.value?.capabilities.host_actions?.incus_status === true)
const sessionKind = computed(() =>
  phase.value === "authenticated" ? "full" : phase.value === "bootstrap-ready" && sessionCSRF.value !== "" ? "bootstrap" : "none",
)
const shellVisible = computed(() => status.value === "ready" && sessionKind.value !== "none")
// Workspace owners outside the anas group cannot run terminal anas commands
// through anasd (TERMINAL-R-022); the list route reports them.
const terminalOwnersOutside = ref<string[]>([])
async function loadTerminalOwners() {
  if (!shellVisible.value || workspaceIds.value.length === 0) {
    terminalOwnersOutside.value = []
    return
  }
  try {
    const { data } = await api.GET("/api/v1/workspaces")
    const accounts = (data?.items ?? [])
      .map((item) => item.terminal_owner)
      .filter((owner) => owner && !owner.in_anas_group)
      .map((owner) => owner!.account)
    terminalOwnersOutside.value = [...new Set(accounts)]
  } catch {
    // The banner only adds advice; a failed read leaves it hidden.
  }
}
watch([shellVisible, workspaceIds], () => void loadTerminalOwners())

// ---- Address: #/w/<workspace>/<page>[/<tab>] -------------------------------

const initialRoute = parseRoute(window.location.hash)
const page = ref<ConsolePage>(initialRoute?.page ?? "overview")
const requestedWorkspace = ref<string | null>(initialRoute?.workspace ?? null)
const tab = ref<string | null>(initialRoute?.tab ?? null)
const sub = ref<ModuleTab | null>(initialRoute?.sub ?? null)
let pendingHash: string | null = null
let allowNextNavigation = false
let shownHash = window.location.hash
if (window.location.hash !== "" && initialRoute === null) queueMicrotask(() => notify("info", text.value.pageNotAvailable))

const workspace = computed(() => resolveWorkspace(requestedWorkspace.value, workspaceIds.value))
const pages = computed(() =>
  visiblePages({
    session: sessionKind.value,
    hasWorkspace: canConfigure.value,
    canRecoverJobs: canRecoverJobs.value,
    hostActions: hostActions.value,
  }),
)
const navGroups = computed(() => {
  const order: NavGroup[] = ["none", "workspace", "operations", "security"]
  return order
    .map((group) => ({ group, items: pages.value.filter((item) => pageGroups[item] === group) }))
    .filter((entry) => entry.items.length > 0)
})

function pageLabel(item: ConsolePage): string {
  return text.value[`nav${item.charAt(0).toUpperCase()}${item.slice(1)}` as MessageKey]
}

function groupLabel(group: NavGroup): string {
  if (group === "workspace") return text.value.navGroupWorkspace
  if (group === "operations") return text.value.navGroupOperations
  if (group === "security") return text.value.navGroupSecurity
  return ""
}

function hrefFor(target: ConsolePage, nextTab: string | null = null, nextWorkspace = workspace.value, nextSub: string | null = null): string {
  return routeHref({ page: target, workspace: nextWorkspace, tab: nextTab, sub: nextSub })
}

// Pages that keep their sub-address: a Module detail, the job filter, or a
// first-run configuration tab.
function keepsTab(target: ConsolePage): boolean {
  return target === "modules" || target === "jobs" || target === "config"
}

function applyHash(hash: string) {
  const route = parseRoute(hash)
  if (route === null) {
    if (hash !== "" && hash !== "#" && hash !== "#/") notify("info", text.value.pageNotAvailable)
    page.value = "overview"
    tab.value = null
    sub.value = null
    if (shellVisible.value) {
      hash = hrefFor("overview")
      history.replaceState(null, "", hash)
    }
  } else {
    page.value = route.page
    tab.value = route.tab
    sub.value = route.sub ?? null
    if (route.workspace !== null) requestedWorkspace.value = route.workspace
  }
  shownHash = hash
  navOpen.value = false
}

// Every navigation, including links, back/forward and typed addresses, passes
// here. With unsaved input the address is put back and the operator is asked.
function onHashChange() {
  const next = window.location.hash
  if (next === shownHash) return
  if (hasUnsavedChanges.value && !allowNextNavigation) {
    pendingHash = next
    history.replaceState(null, "", shownHash || window.location.pathname)
    unsavedDialogOpen.value = true
    return
  }
  allowNextNavigation = false
  applyHash(next)
}

function discardAndLeave() {
  unsavedDialogOpen.value = false
  const target = pendingHash
  pendingHash = null
  if (target === null) return
  forgetUnsavedChanges()
  allowNextNavigation = true
  window.location.hash = target
}

function stayOnPage() {
  unsavedDialogOpen.value = false
  pendingHash = null
}

function switchWorkspaceTo(value: string | number | boolean | (string | number | boolean)[] | undefined) {
  if (typeof value !== "string") return
  window.location.hash = hrefFor(page.value, page.value === "jobs" ? tab.value : null, value)
}

function beforeUnload(event: BeforeUnloadEvent) {
  if (hasUnsavedChanges.value) event.preventDefault()
}

// Keep the address canonical (it always names the workspace) without adding a
// history entry, so a refresh or a copied link reopens the same context.
watch([page, workspace, tab, sub, shellVisible], () => {
  if (!shellVisible.value) return
  const canonical = hrefFor(page.value, keepsTab(page.value) ? tab.value : null, workspace.value, page.value === "modules" ? sub.value : null)
  if (window.location.hash !== canonical) {
    history.replaceState(null, "", canonical)
    shownHash = canonical
  }
})

// An address naming a workspace this console does not know lands on the
// overview with a notice instead of silently showing another workspace.
watch([requestedWorkspace, workspaceIds], ([requested, ids]) => {
  if (requested === null || ids.length === 0 || ids.includes(requested)) return
  requestedWorkspace.value = null
  page.value = "overview"
  notify("info", text.value.pageNotAvailable)
})

// Signing out, or losing a session, must not strand the operator on a page
// whose routes they can no longer reach.
guardPageAccess(page, pages, recoveringSession, () => notify("info", text.value.pageNotAvailable))

navMedia.addEventListener("change", syncNavLayout)
window.addEventListener("hashchange", onHashChange)
window.addEventListener("beforeunload", beforeUnload)
const setOnline = () => { offline.value = false }
const setOffline = () => { offline.value = true }
window.addEventListener("online", setOnline)
window.addEventListener("offline", setOffline)
onBeforeUnmount(() => {
  navMedia.removeEventListener("change", syncNavLayout)
  window.removeEventListener("hashchange", onHashChange)
  window.removeEventListener("beforeunload", beforeUnload)
  window.removeEventListener("online", setOnline)
  window.removeEventListener("offline", setOffline)
})

// ---- Preferences -------------------------------------------------------------

watch(locale, (value) => {
  document.documentElement.lang = value
  saveLocale(value)
}, { immediate: true })
watch(theme, (value) => {
  applyTheme(document.documentElement, value)
  saveTheme(value)
}, { immediate: true })

function themeLabel(value: Theme): string {
  return value === "light" ? text.value.themeLight : value === "dark" ? text.value.themeDark : text.value.themeSystem
}

// Saving settings changes only the desired configuration; the next step is a
// plan on the Deployment page.
function onConfigSaved() {
  configRevision.value += 1
  window.location.hash = hrefFor("deployment")
}

// A saved Module selection continues with the parameters of those Modules.
function onModulesSelected() {
  configRevision.value += 1
  window.location.hash = hrefFor("config")
}

// ---- Jobs --------------------------------------------------------------------

// Jobs started here, or found running when the session began, are followed
// until they end; the top bar shows how many are still running.
const jobTracker = createJobTracker({
  getJob: async (id) => (await getJob(id)).job,
  listJobs: async () => (await listJobs(50)).items,
  follow: (id, onChange) => openJobEventStream(id, { onEvent: onChange, onProblem: onChange, onDisconnect: onChange }),
  finished: (job) => {
    // Lists re-read state when a job ends; the deployment page keys on
    // configRevision only, so a finished plan job never discards its plan.
    jobsRevision.value += 1
    if (job.kind === "deployment.apply" && job.status === "succeeded" && phase.value === "bootstrap-ready") {
      void checkEnrollmentReady(6)
    }
    if (job.status === "succeeded") notify("success", text.value.jobSucceededToast, `${job.kind} · ${job.id}`)
    else if (job.status === "canceled") notify("info", text.value.jobCanceledToast, `${job.kind} · ${job.id}`)
    else notify("error", text.value.jobFailedToast, `${job.kind} · ${job.error ? jobFailureMessage(locale.value, job.error) : job.id}`)
  },
})
const runningJobCount = computed(() => jobTracker.running.size)
onBeforeUnmount(() => jobTracker.stop())
watch(sessionKind, (kind, previous) => {
  if (kind === "none") jobTracker.stop()
  else if (previous === "none" || previous === undefined) void jobTracker.restore()
}, { immediate: true })

// The first apply that issues a certificate moves the daemon to enrollment.
// The plaintext page cannot be reloaded from then on (its root only redirects),
// so this loaded page carries the bootstrap session over to HTTPS. Leaving is
// the operator's click: an internal-CA certificate may still be replaced by a
// public one within minutes, and a handoff is bound to the certificate key.
const enrollmentReady = ref(false)
// The service leaves bootstrap a moment after the apply succeeds: it checks
// for the lego certificate and a finished deployment every two seconds. A
// successful apply therefore asks a few times before giving up.
async function checkEnrollmentReady(attempts = 1) {
  for (let attempt = 0; attempt < attempts; attempt++) {
    if (attempt > 0) await new Promise((resolve) => setTimeout(resolve, 2000))
    try {
      const { data } = await api.GET("/api/v1/system")
      if (!data) continue
      system.value = data
      enrollmentReady.value = data.console_state === "enrollment" && phase.value === "bootstrap-ready"
      if (enrollmentReady.value) return
    } catch {
      // The banner appears on the next finished job or refresh.
    }
  }
}

async function continueToHTTPS() {
  if (busy.value) return
  busy.value = true
  errorCode.value = null
  try {
    await checkEnrollmentReady()
    if (!enrollmentReady.value) return
    const handoff = await issueEnrollmentHandoff(sessionCSRF.value)
    submitEnrollmentHandoff(document, handoff)
  } catch (error) {
    showError(error)
  } finally {
    busy.value = false
  }
}

function onJobRecorded(jobID: string) {
  jobsRevision.value += 1
  jobTracker.track(jobID)
}

function onJobCreated(jobID: string) {
  jobsRevision.value += 1
  jobTracker.track(jobID)
  notify("info", text.value.jobCreatedToast, jobID)
  if (page.value !== "jobs") jobsDrawerOpen.value = true
}

// ---- Session -----------------------------------------------------------------

function showError(error: unknown) {
  errorCode.value = error instanceof APIProblemError ? error.code : "request_failed"
}

// The screen an unauthenticated visitor belongs on is decided by the state the
// daemon reported at load, so entry after a load and re-entry after a session
// ends resolve it the same way instead of drifting apart.
function entryPhase(): Phase {
  const data = system.value
  if (data === null) return "m0"
  return data.console_state === "full" && data.listener === "trusted_proxy"
    ? "proxy-auth"
    : initialPhase(data.console_state, readCookie(enrollmentCSRFCookieName) !== null)
}

function adoptSession(session: SessionInstants) {
  clockTick.value = Date.now()
  sessionExpiry.value = sessionLifetime(session, clockSkewMs(), clockTick.value)
}

function resetToEntry() {
  sessionExpiry.value = null
  sessionCSRF.value = ""
  password.value = ""
  passwordConfirmation.value = ""
  bootstrapToken.value = ""
  reauthPassword.value = ""
  reauthRequired.value = false
  busy.value = false
  forgetUnsavedChanges()
  phase.value = entryPhase()
  jobsRevision.value += 1
}

// A session can end without any request failing — the idle window simply runs
// out — and can be rejected mid-page by any route. A full session keeps the
// pages mounted behind a sign-in dialog; a one-use bootstrap session cannot be
// renewed, so it returns to the entry screen a fresh visitor would find.
function endSession() {
  if (sessionExpiry.value === null && sessionCSRF.value === "") return
  sessionExpiry.value = null
  sessionCSRF.value = ""
  password.value = ""
  passwordConfirmation.value = ""
  bootstrapToken.value = ""
  busy.value = false
  if (phase.value === "authenticated") {
    reauthRequired.value = true
    return
  }
  errorCode.value = "unauthenticated"
  phase.value = entryPhase()
  jobsRevision.value += 1
}

// Extending is an explicit click rather than a poll: the session route is
// itself an authenticated request, so refreshing the countdown on a timer
// would keep sliding the idle window and the session would never time out.
async function extendSession() {
  if (busy.value) return
  busy.value = true
  errorCode.value = null
  try {
    const session = await refreshAuthSession()
    sessionCSRF.value = session.csrf_token
    adoptSession(session)
  } catch (error) {
    showError(error)
  } finally {
    busy.value = false
  }
}

async function signOut() {
  if (busy.value) return
  busy.value = true
  try {
    await logoutLocalOwner(sessionCSRF.value)
  } catch (error) {
    // The session is discarded locally either way; the server rejects the
    // stale cookie on the next request.
    showError(error)
  } finally {
    busy.value = false
    resetToEntry()
  }
}

let sessionTicker: ReturnType<typeof setInterval> | null = null

function stopSessionTicker() {
  if (sessionTicker === null) return
  clearInterval(sessionTicker)
  sessionTicker = null
}

watch(sessionExpiry, (lifetime) => {
  if (lifetime === null) {
    stopSessionTicker()
    return
  }
  if (sessionTicker !== null) return
  sessionTicker = setInterval(() => {
    clockTick.value = Date.now()
    if (sessionExpiry.value !== null && remainingMs(sessionExpiry.value, clockTick.value) === 0) endSession()
  }, 1000)
})

const stopObservingSession = observeSession((signal) => {
  if (signal.kind === "activity") {
    if (sessionExpiry.value !== null) sessionExpiry.value = withActivity(sessionExpiry.value, signal.at)
    return
  }
  if (signal.kind === "csrf-stale") {
    void renewCSRF()
    return
  }
  endSession()
})

// Fetches the current CSRF token after another tab or a reload rotated it;
// the failed action shows its message and the next click succeeds.
let renewingCSRF = false
async function renewCSRF() {
  if (renewingCSRF) return
  renewingCSRF = true
  try {
    const session = await refreshAuthSession()
    sessionCSRF.value = session.csrf_token
    adoptSession(session)
  } catch {
    // An expired session is reported by its own 401.
  } finally {
    renewingCSRF = false
  }
}

onBeforeUnmount(() => {
  stopObservingSession()
  stopSessionTicker()
})

async function submitBootstrapToken() {
  if (busy.value || bootstrapToken.value === "") return
  busy.value = true
  errorCode.value = null
  const token = bootstrapToken.value
  bootstrapToken.value = ""
  try {
    const csrf = await issuePreAuthCSRF()
    const session = await exchangeBootstrapToken(token, csrf)
    if (session.state === "enrollment") {
      const handoff = await issueEnrollmentHandoff(session.csrf_token)
      submitEnrollmentHandoff(document, handoff)
      return
    }
    sessionCSRF.value = session.csrf_token
    adoptSession(session)
    phase.value = "bootstrap-ready"
    jobsRevision.value += 1
  } catch (error) {
    showError(error)
  } finally {
    busy.value = false
  }
}

async function submitOwner() {
  if (busy.value || password.value === "") return
  errorCode.value = null
  if (password.value !== passwordConfirmation.value) {
    errorCode.value = "password_mismatch"
    password.value = ""
    passwordConfirmation.value = ""
    return
  }
  const ownerPassword = password.value
  password.value = ""
  passwordConfirmation.value = ""
  const csrf = readCookie(enrollmentCSRFCookieName)
  if (!csrf) {
    errorCode.value = "enrollment_session_missing"
    phase.value = "enrollment-recovery"
    return
  }
  busy.value = true
  try {
    await createInitialOwner(ownerPassword, csrf)
    ownerCreated.value = true
    phase.value = "login"
    if (system.value) system.value = { ...system.value, console_state: "full" }
  } catch (error) {
    showError(error)
  } finally {
    busy.value = false
  }
}

async function signIn(localPassword: string): Promise<void> {
  const csrf = await issuePreAuthCSRF()
  const session = await loginLocalOwner(localPassword, csrf)
  sessionCSRF.value = session.csrf_token
  adoptSession(session)
}

async function submitLogin() {
  if (busy.value || password.value === "") return
  busy.value = true
  errorCode.value = null
  const localPassword = password.value
  password.value = ""
  try {
    await signIn(localPassword)
    phase.value = "authenticated"
    jobsRevision.value += 1
  } catch (error) {
    showError(error)
  } finally {
    busy.value = false
  }
}

async function submitReauth() {
  if (busy.value || reauthPassword.value === "") return
  busy.value = true
  errorCode.value = null
  const localPassword = reauthPassword.value
  reauthPassword.value = ""
  try {
    await signIn(localPassword)
    reauthRequired.value = false
  } catch (error) {
    showError(error)
  } finally {
    busy.value = false
  }
}

function reloadPage() {
  window.location.reload()
}

onMounted(async () => {
  try {
    const { data, error } = await api.GET("/api/v1/system")
    if (error || !data) {
      status.value = "unavailable"
      return
    }
    system.value = data
    phase.value = entryPhase()
    status.value = "ready"
    if (data.console_state === "bootstrap" || data.console_state === "full" || data.console_state === "enrollment") {
      try {
        const session = await refreshAuthSession()
        if (session.state === "bootstrap") {
          sessionCSRF.value = session.csrf_token
          adoptSession(session)
          phase.value = "bootstrap-ready"
        } else if (session.state === "full") {
          sessionCSRF.value = session.csrf_token
          adoptSession(session)
          phase.value = "authenticated"
        } else if (session.state === "enrollment") {
          const handoff = await issueEnrollmentHandoff(session.csrf_token)
          submitEnrollmentHandoff(document, handoff)
        }
      } catch (error) {
        if (data.listener === "trusted_proxy") phase.value = "proxy-auth"
        if (!(error instanceof APIProblemError && (error.code === "unauthenticated" || error.code === "forbidden"))) {
          showError(error)
        }
      }
    }
  } catch {
    status.value = "unavailable"
  } finally {
    // All resolved failures must also close the temporary recovery window.
    // A private deep link is retained only when the real session allows it.
    recoveringSession.value = false
  }
})
</script>

<template>
  <ElConfigProvider :locale="elementLocales[locale]">
  <div :class="['app-shell', shellVisible ? 'with-nav' : 'entry', { 'initial-setup': initialSetup }]">
    <a class="skip-link" :inert="navOpen" href="#main-content" @click.prevent="($refs.main as HTMLElement | undefined)?.focus()">{{ text.skipToContent }}</a>

    <!-- Preferences reachable before and after sign-in. -->
    <template v-if="!shellVisible">
      <main id="main-content" ref="main" class="entry-main" tabindex="-1">
        <ElAlert v-if="insecureTransport" class="banner entry-banner" type="warning" :title="text.lanRiskTitle" :description="text.lanRisk" :closable="false" show-icon role="alert" data-lan-risk-banner />
        <ElCard class="entry-card" shadow="always" aria-live="polite">
          <header class="entry-brand">
            <span class="brand-mark" aria-hidden="true">A</span>
            <div>
              <p class="eyebrow">ANAS</p>
              <h1>{{ text.product }}</h1>
            </div>
          </header>

          <p v-if="status !== 'ready'" :class="['entry-status', status]">{{ text[status] }}</p>

          <template v-else>
            <div v-if="phase === 'm0'">
              <h2>{{ text.m0Title }}</h2>
              <p>{{ text.m0Help }}</p>
            </div>

            <form
              v-else-if="phase === 'bootstrap' || phase === 'enrollment-recovery'"
              class="auth-form"
              @submit.prevent="submitBootstrapToken"
            >
              <h2>{{ phase === "bootstrap" ? text.bootstrapTitle : text.enrollmentRecoveryTitle }}</h2>
              <p>{{ phase === "bootstrap" ? text.bootstrapHelp : text.enrollmentRecoveryHelp }}</p>
              <label for="bootstrap-token">{{ text.bootstrapToken }}</label>
              <ElInput
                id="bootstrap-token"
                v-model="bootstrapToken"
                name="bootstrap-token"
                type="password"
                show-password
                autocomplete="one-time-code"
                spellcheck="false"
                :disabled="busy"
              />
              <ElButton type="primary" native-type="submit" :loading="busy" :disabled="busy || bootstrapToken === ''">
                {{ busy ? text.working : text.continueAction }}
              </ElButton>
            </form>

            <form v-else-if="phase === 'owner'" class="auth-form" @submit.prevent="submitOwner">
              <h2>{{ text.ownerTitle }}</h2>
              <p>{{ text.ownerHelp }}</p>
              <label for="owner-password">{{ text.newPassword }}</label>
              <ElInput
                id="owner-password"
                v-model="password"
                name="owner-password"
                type="password"
                show-password
                autocomplete="new-password"
                :disabled="busy"
              />
              <label for="owner-password-confirmation">{{ text.confirmPassword }}</label>
              <ElInput
                id="owner-password-confirmation"
                v-model="passwordConfirmation"
                name="owner-password-confirmation"
                type="password"
                show-password
                autocomplete="new-password"
                :disabled="busy"
              />
              <ElButton type="primary" native-type="submit" :loading="busy" :disabled="busy || password === ''">
                {{ busy ? text.working : text.createOwner }}
              </ElButton>
            </form>

            <form v-else-if="phase === 'login'" class="auth-form" @submit.prevent="submitLogin">
              <h2>{{ text.loginTitle }}</h2>
              <p>{{ text.loginHelp }}</p>
              <ElAlert v-if="ownerCreated" class="security-reminder" type="info" :title="text.dnsRotationTitle" :description="text.dnsRotation" :closable="false" show-icon role="status" />
              <label for="local-password">{{ text.password }}</label>
              <ElInput
                id="local-password"
                v-model="password"
                name="local-password"
                type="password"
                show-password
                autocomplete="current-password"
                :disabled="busy"
              />
              <ElButton type="primary" native-type="submit" :loading="busy" :disabled="busy || password === ''">
                {{ busy ? text.working : text.login }}
              </ElButton>
            </form>

            <div v-else-if="phase === 'proxy-auth'">
              <h2>{{ text.proxyAuthTitle }}</h2>
              <p>{{ text.proxyAuthHelp }}</p>
            </div>

          </template>

          <ElAlert v-if="errorCode" type="error" :title="text.errorTitle" :description="errorText" :closable="false" show-icon role="alert" />

          <footer class="entry-footer">
            <nav class="utility-links" :aria-label="text.entryTools">
              <ElButton v-if="canRecoverJobs" text type="primary" @click="jobsDrawerOpen = true">{{ text.viewJobs }}</ElButton>
              <a v-if="canDownloadCA" href="/api/v1/system/ca" download="anas-internal-ca.crt">{{ text.caDownload }}</a>
              <a v-if="system?.listener !== 'trusted_proxy'" href="/emergency">{{ text.emergency }}</a>
            </nav>
            <div class="preference-row">
              <label class="compact-select">
                <span>{{ text.languageLabel }}</span>
                <ElSelect v-model="locale" size="small" :aria-label="text.languageLabel">
                  <ElOption v-for="code in locales" :key="code" :value="code" :label="localeLabels[code]" />
                </ElSelect>
              </label>
              <label class="compact-select">
                <span>{{ text.themeLabel }}</span>
                <ElSelect v-model="theme" size="small" :aria-label="text.themeLabel">
                  <ElOption v-for="value in themes" :key="value" :value="value" :label="themeLabel(value)" />
                </ElSelect>
              </label>
            </div>
          </footer>
        </ElCard>
      </main>
    </template>

    <template v-else>
      <aside :inert="narrowNav && !navOpen" :class="['sidebar', { open: navOpen }]" :aria-label="text.navLabel" @keydown.esc="navOpen = false">
        <div class="sidebar-brand">
          <span class="brand-mark" aria-hidden="true">A</span>
          <span>{{ text.product }}</span>
          <ElButton class="sidebar-close" text :aria-label="text.navClose" @click="navOpen = false">×</ElButton>
        </div>
        <nav class="console-nav" :aria-label="text.navLabel">
          <ElMenu :default-active="page" class="console-menu" @select="navOpen = false">
            <template v-for="entry in navGroups" :key="entry.group">
              <ElMenuItemGroup v-if="entry.group !== 'none'" :title="groupLabel(entry.group)">
                <ElMenuItem v-for="item in entry.items" :key="item" :index="item">
                  <a :href="hrefFor(item)" :aria-current="page === item ? 'page' : undefined">{{ pageLabel(item) }}</a>
                </ElMenuItem>
              </ElMenuItemGroup>
              <template v-else>
                <ElMenuItem v-for="item in entry.items" :key="item" :index="item">
                  <a :href="hrefFor(item)" :aria-current="page === item ? 'page' : undefined">{{ pageLabel(item) }}</a>
                </ElMenuItem>
              </template>
            </template>
          </ElMenu>
        </nav>
        <div class="sidebar-preferences">
          <label class="compact-select">
            <span>{{ text.languageLabel }}</span>
            <ElSelect v-model="locale" size="small" :aria-label="text.languageLabel">
              <ElOption v-for="code in locales" :key="code" :value="code" :label="localeLabels[code]" />
            </ElSelect>
          </label>
          <label class="compact-select">
            <span>{{ text.themeLabel }}</span>
            <ElSelect v-model="theme" size="small" :aria-label="text.themeLabel">
              <ElOption v-for="value in themes" :key="value" :value="value" :label="themeLabel(value)" />
            </ElSelect>
          </label>
        </div>
      </aside>
      <div v-if="navOpen" class="sidebar-scrim" aria-hidden="true" @click="navOpen = false" />

      <div class="workspace-area" :inert="navOpen">
        <header class="topbar">
          <ElButton class="menu-button" text :aria-label="text.navMenu" :aria-expanded="navOpen" @click="navOpen = true">☰</ElButton>
          <div v-if="initialSetup" class="setup-brand">
            <span class="brand-mark" aria-hidden="true">A</span>
            <strong>ANAS · {{ text.setupTitle }}</strong>
            <span class="muted">{{ system?.build?.version }}</span>
          </div>
          <label v-if="workspaceIds.length > 1" class="compact-select workspace-switcher">
            <span>{{ text.workspaceSwitcher }}</span>
            <ElSelect :model-value="workspace ?? ''" size="small" :aria-label="text.workspaceSwitcher" @update:model-value="switchWorkspaceTo">
              <ElOption v-for="id in workspaceIds" :key="id" :value="id" :label="id" />
            </ElSelect>
          </label>
          <p v-else-if="workspace" class="workspace-name"><span>{{ text.workspaceSwitcher }}</span> <strong>{{ workspace }}</strong></p>
          <div class="topbar-actions">
            <ElBadge v-if="canRecoverJobs" :value="runningJobCount" :hidden="!runningJobCount" class="jobs-badge">
              <ElButton class="jobs-button" size="small" :aria-label="`${text.jobsOpen} · ${text.jobsRunning} ${runningJobCount}`" @click="page === 'jobs' ? null : (jobsDrawerOpen = true)">
                {{ text.jobsOpen }}
              </ElButton>
            </ElBadge>
            <ElTag v-if="sessionRemaining !== null" class="session-chip" :type="sessionExpiring ? 'warning' : 'info'" effect="plain" disable-transitions>
              {{ text.sessionRemaining }} <time data-session-countdown>{{ sessionCountdown }}</time>
            </ElTag>
            <ElSelect v-model="locale" class="topbar-preference" size="small" :aria-label="text.languageLabel">
              <ElOption v-for="code in locales" :key="code" :value="code" :label="localeLabels[code]" />
            </ElSelect>
            <ElSelect v-model="theme" class="topbar-preference" size="small" :aria-label="text.themeLabel">
              <ElOption v-for="value in themes" :key="value" :value="value" :label="themeLabel(value)" />
            </ElSelect>
            <ElButton
              v-if="phase === 'authenticated' && directListener"
              text
              :disabled="busy"
              @click="signOut"
            >{{ text.signOut }}</ElButton>
          </div>
        </header>

        <div class="banners">
          <ElAlert v-if="insecureTransport" class="banner" type="warning" :title="text.lanRiskTitle" :description="text.lanRisk" :closable="false" show-icon role="alert" data-lan-risk-banner />
          <ElAlert v-if="sessionExpiring" class="banner" type="warning" :title="text.sessionExpiringTitle" :closable="false" show-icon role="alert" data-session-expiry-banner>
            <span>{{ text.sessionExpiring }} <time>{{ sessionCountdown }}</time></span>
            <div class="banner-actions">
              <ElButton size="small" :disabled="busy" @click="extendSession">{{ text.sessionExtend }}</ElButton>
            </div>
          </ElAlert>
          <ElAlert v-if="enrollmentReady" class="banner" type="info" :title="text.enrollmentReadyTitle" :closable="false" show-icon role="status" data-enrollment-ready-banner>
            <span>
              {{ text.certificate }}: {{ system ? text[`certificateIssuer_${system.certificate_issuer}`] : "—" }}.
              {{ system?.certificate_issuer === "internal" ? text.enrollmentReadyInternal : text.enrollmentReadyHelp }}
            </span>
            <div class="banner-actions">
              <ElButton size="small" :disabled="busy" @click="checkEnrollmentReady()">{{ text.enrollmentReadyRefresh }}</ElButton>
              <ElButton size="small" type="primary" :disabled="busy" @click="continueToHTTPS">{{ text.enrollmentReadyContinue }}</ElButton>
            </div>
          </ElAlert>
          <ElAlert v-if="offline" class="banner" type="error" :title="text.offlineTitle" :description="text.offline" :closable="false" show-icon role="alert" data-offline-banner />
          <ElAlert v-for="account in terminalOwnersOutside" :key="account" class="banner" type="warning" :title="text.terminalGroupTitle" :closable="false" show-icon role="status" data-terminal-group-banner>
            <p>{{ text.terminalGroupHelp }}</p>
            <code>sudo usermod -aG anas {{ account }}</code>
          </ElAlert>
        </div>

        <main id="main-content" ref="main" class="page" tabindex="-1">
          <FirstRunGuide
            v-if="page === 'overview' && phase === 'bootstrap-ready' && system?.console_state === 'bootstrap' && workspace && canConfigure"
            :key="`${workspace}:first-run`"
            :workspace-id="workspace"
            :locale="locale"
            :refresh-revision="configRevision + jobsRevision"
          />
          <WorkspaceOverview
            v-if="page === 'overview' && system && workspace && canConfigure"
            :key="`${workspace}:overview`"
            :workspace-id="workspace"
            :locale="locale"
            :system="system"
            :full="phase === 'authenticated'"
            :insecure-transport="insecureTransport"
            :refresh-revision="jobsRevision"
          />
          <template v-else-if="page === 'overview'">
            <!-- Without a workspace the setup wizard is the whole page. -->
            <SetupWizard
              v-if="initialSetup"
              :csrf="sessionCSRF"
              :locale="locale"
              :text="text"
            />
            <ElCard v-else class="status-card" shadow="never" aria-live="polite">
              <h2>{{ phase === "bootstrap-ready" ? text.bootstrapReadyTitle : system?.listener === "trusted_proxy" ? text.proxySignedInTitle : text.signedInTitle }}</h2>
              <p class="muted">{{ phase === "bootstrap-ready" ? text.bootstrapReadyHelp : system?.listener === "trusted_proxy" ? text.proxySignedInHelp : text.signedInHelp }}</p>
              <ElDescriptions :column="3" border>
                <ElDescriptionsItem :label="text.runtimeState">{{ system?.console_state || "—" }}</ElDescriptionsItem>
                <ElDescriptionsItem :label="text.certificate">{{ system?.certificate_issuer || "—" }}</ElDescriptionsItem>
                <ElDescriptionsItem :label="text.workspaces">{{ system?.workspace_ids.length ?? 0 }}</ElDescriptionsItem>
              </ElDescriptions>
            </ElCard>
          </template>

          <template v-else-if="page === 'config' && phase === 'bootstrap-ready' && canConfigure && system && workspace">
            <ConfigTabs
              :key="workspace"
              :workspace-id="workspace"
              :csrf="sessionCSRF"
              :locale="locale"
              :tab="tab"
              :revision="configRevision"
              @saved="onConfigSaved"
            />
          </template>

          <template v-else-if="page === 'config' && canConfigure && system && workspace">
            <SettingsForm
              :key="`${workspace}:global`"
              :workspace-id="workspace"
              :csrf="sessionCSRF"
              :locale="locale"
              scope="global"
              @saved="onConfigSaved"
            />
          </template>

          <template v-else-if="page === 'deployment' && canConfigure && system && workspace">
            <WorkspaceDeployment
              :key="workspace"
              :workspace-id="workspace"
              :csrf="sessionCSRF"
              :locale="locale"
              :console-state="deploymentConsoleState"
              :authentication-source="authenticationSource"
              :config-revision="configRevision"
              @job-created="onJobCreated"
              @job-recorded="onJobRecorded"
            />
          </template>

          <template v-else-if="page === 'modules' && phase === 'bootstrap-ready' && canConfigure && system && workspace">
            <ModuleSelection
              :key="`${workspace}:select`"
              :workspace-id="workspace"
              :csrf="sessionCSRF"
              :locale="locale"
              @saved="onModulesSelected"
              @job-created="onJobCreated"
            />
          </template>

          <template v-else-if="page === 'modules' && phase === 'authenticated' && system && workspace">
            <ModuleDetail
              v-if="tab"
              :key="`${workspace}:module:${tab}`"
              :workspace-id="workspace"
              :module="tab"
              :tab="sub"
              :csrf="sessionCSRF"
              :locale="locale"
              :authentication-source="authenticationSource"
              :backup-target-ids="system.backup_target_ids"
              :can-configure="canConfigure"
              :refresh-revision="configRevision + jobsRevision"
              @job-created="onJobCreated"
              @saved="onConfigSaved"
            />
            <WorkspaceModules
              v-else
              :key="`${workspace}:modules`"
              :workspace-id="workspace"
              :csrf="sessionCSRF"
              :locale="locale"
              :refresh-revision="configRevision + jobsRevision"
              @job-created="onJobCreated"
            />
          </template>

          <template v-else-if="page === 'network' && phase === 'authenticated' && system && workspace">
            <WorkspaceNetwork :key="workspace" :workspace-id="workspace" :locale="locale" />
          </template>

          <section v-else-if="page === 'host' && phase === 'authenticated' && !hostActions" class="page-card" aria-labelledby="host-unavailable-title" data-host-unavailable>
            <h2 id="host-unavailable-title">{{ text.navHost }}</h2>
            <p class="callout">{{ system?.capabilities.host_actions ? text.hostRuntimeOnly : text.hostNotConfigured }}</p>
          </section>

          <template v-else-if="(page === 'backups' || page === 'host') && phase === 'authenticated' && system && workspace">
            <WorkspaceMaintenance
              :key="`${workspace}:${page}`"
              :workspace-id="workspace"
              :backup-target-ids="system.backup_target_ids"
              :csrf="sessionCSRF"
              :locale="locale"
              :authentication-source="authenticationSource"
              :host-actions-available="hostActions"
              :host-provision-available="system.capabilities.host_actions?.incus_provision === true"
              :host-image-prune-available="system.capabilities.host_actions?.incus_image_prune === true"
              :parts="page === 'host' ? ['host'] : ['snapshots', 'backups']"
              @job-created="onJobCreated"
            />
          </template>

          <template v-else-if="page === 'jobs' && canRecoverJobs">
            <WorkspaceJobs :locale="locale" :refresh-revision="jobsRevision" :filter="tab" />
          </template>

          <template v-else-if="page === 'audit' && phase === 'authenticated' && system">
            <WorkspaceAudit :locale="locale" :api-version="system.api_version" :cli-version="system.build.version" />
          </template>

          <ElCard v-else-if="page === 'access'" class="page-card" shadow="never" aria-labelledby="certificate-access-title">
            <div class="config-heading">
              <div>
                <h2 id="certificate-access-title">{{ text.accessTitle }}</h2>
                <p>{{ text.accessHelp }}</p>
              </div>
            </div>
            <dl>
              <div>
                <dt>{{ text.certificate }}</dt>
                <dd>{{ system ? text[`certificateIssuer_${system.certificate_issuer}`] : "—" }}</dd>
              </div>
              <div v-if="system?.certificate_expires_at">
                <dt>{{ text.overviewCertificateExpires }}</dt>
                <dd><time :datetime="system.certificate_expires_at">{{ formatDateTime(locale, system.certificate_expires_at) }}</time></dd>
              </div>
              <div v-if="system?.direct_recovery_urls.length">
                <dt>{{ text.directRecovery }}</dt>
                <dd>
                  <ul class="access-origins" data-direct-recovery-origins>
                    <li v-for="origin in system.direct_recovery_urls" :key="origin"><code>{{ origin }}</code></li>
                  </ul>
                </dd>
              </div>
              <div v-if="system?.proxy_url">
                <dt>{{ text.proxyEntry }}</dt>
                <dd><code>{{ system.proxy_url }}</code></dd>
              </div>
            </dl>
            <nav class="utility-links" :aria-label="text.utilities">
              <a v-if="canDownloadCA" href="/api/v1/system/ca" download="anas-internal-ca.crt">{{ text.caDownload }}</a>
              <a v-if="system?.listener !== 'trusted_proxy'" href="/emergency">{{ text.emergency }}</a>
            </nav>
            <template v-if="canDownloadCA">
              <h3>{{ text.caInstallTitle }}</h3>
              <p class="muted">{{ text.caInstallHelp }}</p>
              <ElCollapse class="install-steps">
                <ElCollapseItem v-for="os in (['windows', 'macos', 'ios', 'android', 'linux'] as const)" :key="os" :name="os" :title="text[`caInstallOS_${os}`]">
                  <p>{{ text[`caInstall_${os}`] }}</p>
                </ElCollapseItem>
              </ElCollapse>
            </template>
            <p v-if="system?.listener !== 'trusted_proxy'" class="muted">{{ text.emergencyHelp }}</p>
          </ElCard>

          <ElAlert v-if="errorCode && !reauthRequired" type="error" :title="text.errorTitle" :description="errorText" :closable="false" show-icon role="alert" />
        </main>
      </div>
    </template>

    <ModalDialog
      :open="jobsDrawerOpen && canRecoverJobs"
      :title="text.jobsOpen"
      :close-label="text.close"
      variant="drawer"
      @close="jobsDrawerOpen = false"
    >
      <WorkspaceJobs v-if="jobsDrawerOpen" :locale="locale" :refresh-revision="jobsRevision" />
    </ModalDialog>

    <ModalDialog :open="reauthRequired" :title="text.reauthTitle" :close-label="text.close" :dismissable="false">
      <form v-if="directListener" class="auth-form" @submit.prevent="submitReauth">
        <p>{{ text.reauthHelp }}</p>
        <label for="reauth-password">{{ text.password }}</label>
        <ElInput
          id="reauth-password"
          v-model="reauthPassword"
          name="reauth-password"
          type="password"
          show-password
          autocomplete="current-password"
          :disabled="busy"
        />
        <ElAlert v-if="errorCode" type="error" :title="text.errorTitle" :description="errorText" :closable="false" show-icon role="alert" />
        <ElButton type="primary" native-type="submit" :loading="busy" :disabled="busy || reauthPassword === ''">
          {{ busy ? text.working : text.login }}
        </ElButton>
      </form>
      <template v-else>
        <p>{{ text.reauthProxyHelp }}</p>
        <ElButton type="primary" @click="reloadPage">{{ text.reload }}</ElButton>
      </template>
    </ModalDialog>

    <ConfirmDialog
      :open="unsavedDialogOpen"
      :title="text.unsavedTitle"
      :help="text.unsavedHelp"
      :confirm-label="text.unsavedLeave"
      :cancel-label="text.stay"
      danger
      @confirm="discardAndLeave"
      @cancel="stayOnPage"
    />

    <NoticeRegion :dismiss-label="text.dismiss" />
  </div>
  </ElConfigProvider>
</template>
