<script setup lang="ts">
// REQUIREMENTS: CONSOLE-R-054 CONSOLE-R-115 CONSOLE-R-117 CONSOLE-R-118 CONSOLE-R-122 CONSOLE-R-131
// REQUIREMENTS: CONSOLEUX-R-017 CONSOLEUX-R-018 CONSOLEUX-R-019 CONSOLEUX-R-026
// Three steps: generate a plan, review what it changes per Module, apply.
import { rememberSelection } from "../preferences"
import { applySetupValues, bootstrapDraft, clearBootstrapDraft, getBootstrapConfig } from "../config/bootstrapDraft"
import { putWorkspaceConfig, validateWorkspaceConfig, type ConfigSnapshotResult } from "../api/config"
import { valueLabel } from "../config/controls"
import { buildConfigCandidate, validatorFromETag } from "../config/model"
import { routeHref } from "../nav"
import { bootstrapReview } from "./bootstrap"
import { waitForConsoleRestart } from "./restart"
import TempSwitchNotice from "./TempSwitchNotice.vue"
import WorkspaceRollbackPreview from "./WorkspaceRollbackPreview.vue"
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch, toRef } from "vue"
import ConfirmDialog from "../components/ConfirmDialog.vue"
import StatusBadge from "../components/StatusBadge.vue"
import StepUpDialog from "../components/StepUpDialog.vue"
import { ElAlert } from "../ui"
import { getWorkspaceModules, updateWorkspaceModules } from "../api/modules"
import { listDeployments, type DeploymentState } from "../api/workspace"
import type { ModuleState } from "../modules/selection"
import { planModuleDiff, type ModuleDiffRow } from "../modules/model"

import {
  applyWorkspaceDeployment,
  getJob,
  issueDeploymentStepUp,
  newIdempotencyKey,
  planWorkspaceDeployment,
} from "../api/deployment"
import { openJobEventStream } from "../api/job-events"
import { clockSkewMs } from "../api/session"
import { appendVisibleJobEvent, jobProgressText, type VisibleJobEvent } from "../jobs/model"
import { APIProblemError, problemMessage, jobFailureMessage } from "../api/problems"
import type { components } from "../api/schema"
import { formatDateTime, formatList } from "../i18n/format"
import { messages, type Locale } from "../i18n/messages"
import {
  canPreviewRollback,
  confirmationExpired,
  confirmsRiskyApply,
  deploymentDisplayState,
  guardedChangeBlockers,
  postgresMaintenance,
  sortedEntries,
  sortedNestedEntries,
  terminalJobStatus,
} from "./model"

type DeploymentPlanResponse = components["schemas"]["DeploymentPlanResponse"]
type JobDetail = components["schemas"]["JobDetail"]

const props = defineProps<{
  workspaceId: string
  csrf: string
  locale: Locale
  consoleState: "bootstrap" | "full"
	authenticationSource: "local" | "oidc_proxy"
  configRevision: number
}>()
// A plan comes back already computed; its job is only recorded, without a
// notice asking the operator to follow it.
const emit = defineEmits<{ jobCreated: [jobID: string]; jobRecorded: [jobID: string]; leftBootstrap: [] }>()

const selectedWorkspace = toRef(props, "workspaceId")
const stepUpOpen = ref(false)
const applyConfirmOpen = ref(false)
const diff = ref<ModuleDiffRow[] | null>(null)
const history = ref<DeploymentState[]>([])
const rollbackTarget = ref("")
const planResponse = ref<DeploymentPlanResponse | null>(null)
const idempotencyKey = ref("")
const riskyWord = ref("")
const blockedChanges = ref<string[]>([])
const job = ref<JobDetail | null>(null)
const jobEvents = ref<VisibleJobEvent[]>([])
const activity = ref<"plan" | "apply" | "job" | null>(null)
const errorCode = ref<string | null>(null)
// Why dependency resolution failed, as the server explains it.
const errorDetail = ref("")
const lockRefreshing = ref(false)

// A stale lock is refreshed with the Module update job, then planned again
// (CONSOLEUX-R-066).
async function refreshLock(): Promise<void> {
  if (lockRefreshing.value) return
  lockRefreshing.value = true
  try {
    const result = await updateWorkspaceModules(selectedWorkspace.value, { mode: "update" }, props.csrf, newIdempotencyKey())
    emit("jobCreated", result.job.id)
    errorCode.value = null
    errorDetail.value = ""
  } catch (error) {
    showError(error)
  } finally {
    lockRefreshing.value = false
  }
}
let pollGeneration = 0
let jobEventStream: { close(): void } | null = null
let finishJobWait: (() => void) | null = null

const text = computed(() => messages[props.locale])
const fullState = computed(() => props.consoleState === "full")
const localAuthentication = computed(() => props.authenticationSource === "local")
const plan = computed(() => planResponse.value?.plan ?? null)
// A failed apply job also names the Module that did not start.
const errorText = computed(() => {
  if (errorCode.value === null) return ""
  if (errorCode.value === "gopeed_setup_unavailable") return problemMessage(props.locale, errorCode.value)
  const failed = job.value?.error
  if (failed && failed.code === errorCode.value) return jobFailureMessage(props.locale, failed)
  const message = problemMessage(props.locale, errorCode.value)
  return errorDetail.value ? `${message} ${errorDetail.value}` : message
})
const snapshot = ref<ConfigSnapshotResult | null>(null)
const reviewModules = ref<ModuleState[]>([])
const review = computed(() => snapshot.value && bootstrapReview(snapshot.value, reviewModules.value, bootstrapDraft()?.operations))
function itemLabel(item: { module: string; moduleTitle: string; label: string }): string {
  return `${item.module === "global" ? text.value.configTabsGlobal : item.moduleTitle} · ${item.label}`
}
// Everything that still blocks the first deployment, each with the page that fixes it.
const issues = computed(() => {
  const current = review.value
  if (!current) return []
  const workspace = selectedWorkspace.value
  const modulesPage = routeHref({ page: "modules", workspace })
  return [
    ...(current.modules.length ? [] : [{ key: "modules", label: text.value.firstRunModulesNone, href: modulesPage }]),
    ...current.unavailable.map(name => ({ key: `module-${name}`, label: `${name} · ${text.value.reviewUnavailable}`, href: modulesPage })),
    ...current.unprepared.map(name => ({ key: `host-${name}`, label: `${name} · ${text.value.selectHostPrepare}`, href: modulesPage })),
    ...current.providers.map(name => ({ key: `provider-${name}`, href: modulesPage,
      label: text.value.firstRunMissingProvider.replace("{v}", (text.value as Record<string, string>)[`capability_${name}`] ?? name) })),
    ...current.missing.map(item => ({ key: item.path, label: itemLabel(item),
      href: routeHref({ page: "config", workspace, tab: item.module === "global" ? null : item.module }) })),
  ]
})
async function loadReview(): Promise<void> {
  snapshot.value = null
  if (fullState.value) return
  errorCode.value = null
  const generation = pollGeneration
  try {
    const [result, modules] = await Promise.all([
      getBootstrapConfig(selectedWorkspace.value, props.locale),
      getWorkspaceModules(selectedWorkspace.value, props.locale),
    ])
    if (generation !== pollGeneration) return
    reviewModules.value = modules.data.modules
    snapshot.value = result
  } catch (error) {
    if (generation === pollGeneration) showError(error)
  }
}
const initialApplied = computed(() => !fullState.value && job.value?.kind === "deployment.apply" && job.value.status === "succeeded")
const canPlan = computed(() => !initialApplied.value && selectedWorkspace.value !== "" && activity.value === null &&
  (fullState.value || (review.value !== null && issues.value.length === 0)))
// Why the first deployment cannot be confirmed right now.
const blockedReason = computed(() => {
  if (fullState.value || canPlan.value || review.value === null) return ""
  if (initialApplied.value) return text.value.firstRunDeployDone
  if (activity.value !== null) return text.value.reviewBusy
  return text.value.reviewBlocked.replace("{n}", String(issues.value.length))
})
const steps = computed(() => fullState.value
  ? [text.value.stepPlan, text.value.stepReview, text.value.stepApply]
  : [text.value.stepPlan, text.value.stepApply])
const step = computed(() => job.value?.kind === "deployment.apply" || activity.value === "apply"
  ? steps.value.length : plan.value !== null && fullState.value ? 2 : 1)
const planShortDigest = computed(() => plan.value === null ? "" : `${plan.value.digest.slice(0, 12)}…`)
const applyImpact = computed(() =>
  diff.value !== null && diff.value.length > 0
    ? diff.value.map((row) => `${row.module} · ${text.value[`planChange_${row.change}`]}`)
    : (plan.value?.modules ?? []),
)
const applyStepUpAction = computed(() => plan.value === null ? "" : text.value.applyStepUpAction
  .replace("{v}", planShortDigest.value).replace("{n}", String(applyImpact.value.length)))
const allowRisky = computed(() => blockedChanges.value.length > 0)
const canApply = computed(
  () =>
    planResponse.value !== null &&
    activity.value === null &&
    (!allowRisky.value || confirmsRiskyApply(riskyWord.value, selectedWorkspace.value)),
)
const modulePlans = computed(() => sortedNestedEntries(plan.value?.module_plans ?? {}))
const maintenance = computed(() => postgresMaintenance(plan.value?.module_plans ?? {}))
const capabilityBindings = computed(() => sortedNestedEntries(plan.value?.capability_bindings ?? {}))
const dnsPlatforms = computed(() => sortedEntries(plan.value?.dns_platforms ?? {}))

function showError(error: unknown): void {
  errorCode.value = error instanceof APIProblemError ? error.code : "request_failed"
  errorDetail.value = error instanceof APIProblemError ? error.detail : ""
}

function reloadPage(): void {
  window.location.reload()
}

function startPlan(): void {
  if (!canPlan.value) return
  void generatePlan()
}

// Checked before asking for the password; the server refuses an expired
// confirmation with the same code.
function planExpired(): boolean {
  return planResponse.value !== null && confirmationExpired(planResponse.value.confirmation.expires_at, Date.now() + clockSkewMs())
}

function rejectExpiredPlan(): void {
  stepUpOpen.value = false
  discardPlan()
  errorCode.value = "plan_expired"
  errorDetail.value = ""
}

// Only applying changes the environment, so only applying asks for the
// password (CONSOLE-R-117). A canceled or wrong password keeps the plan.
async function confirmApply(): Promise<void> {
  applyConfirmOpen.value = false
  // The closing dialog first returns focus to the page, so that canceling the
  // password dialog can return it there too.
  await nextTick()
  if (!canApply.value) return
  if (planExpired()) return rejectExpiredPlan()
  errorCode.value = null
  if (fullState.value && localAuthentication.value) stepUpOpen.value = true
  else void applyPlan()
}

function cancelStepUp(): void {
  stepUpOpen.value = false
  errorCode.value = null
}

async function loadDiff(planned: readonly string[]): Promise<void> {
  diff.value = null
  if (!fullState.value) return
  try {
    const modules = await getWorkspaceModules(selectedWorkspace.value, props.locale)
    diff.value = planModuleDiff(planned, modules.data.modules)
  } catch {
    // Without Module state the plan still lists its Modules.
    diff.value = null
  }
}

async function loadHistory(): Promise<void> {
  if (!fullState.value) return
  try {
    history.value = (await listDeployments(selectedWorkspace.value, 10)).items
  } catch {
    history.value = []
  }
}

function discardPlan(): void {
  if (planResponse.value !== null) planResponse.value.confirmation.token = ""
  planResponse.value = null
  idempotencyKey.value = ""
}

function closeJobEventStream(): void {
  jobEventStream?.close()
  jobEventStream = null
}

function cancelJobWait(): void {
  closeJobEventStream()
  finishJobWait?.()
  finishJobWait = null
}

function invalidateForStateChange(): void {
  pollGeneration += 1
  cancelJobWait()
  stepUpOpen.value = false
  applyConfirmOpen.value = false
  discardPlan()
  blockedChanges.value = []
  riskyWord.value = ""
  job.value = null
  errorCode.value = null
  activity.value = null
}

function validPlanBinding(response: DeploymentPlanResponse): boolean {
  return (
    response.workspace_id === selectedWorkspace.value &&
    response.confirmation.action === "deployment.apply" &&
    response.confirmation.plan_job_id === response.job.id &&
    response.confirmation.config_validator === response.plan.config_validator &&
    response.confirmation.plan_digest === response.plan.digest
  )
}

async function generatePlan(): Promise<void> {
  if (!canPlan.value) return
  discardPlan()
  job.value = null
  errorCode.value = null
  activity.value = "plan"
  const generation = pollGeneration
  let reviewed = snapshot.value
  try {
    if (!fullState.value && reviewed) {
      const latest = await getBootstrapConfig(selectedWorkspace.value, props.locale)
      if (generation !== pollGeneration) return
      const draft = bootstrapDraft()
      const currentInputs = new Map(latest.data.fields.map(field => [field.path, field.setup_value]))
      if (latest.etag !== reviewed.etag || (draft && reviewed.data.fields.some(field => field.setup_value !== currentInputs.get(field.path)))) {
        await loadReview()
        throw new APIProblemError({ code: "config_precondition_failed" })
      }
      // A failed host registration leaves the workspace save intact. Retry
      // with its current validator and without replaying secret mutations.
      const retry = !draft && latest.data.gopeed_setup === "pending"
      if (draft || retry) {
        const workspace = selectedWorkspace.value
        if (draft && (draft.workspace !== workspace || draft.etag !== reviewed.etag)) {
          throw new APIProblemError({ code: "config_precondition_failed" })
        }
        const candidate = buildConfigCandidate(draft?.config ?? latest.data.config, draft?.operations ?? {}, draft?.values ?? {})
        applySetupValues(candidate.config, reviewed.data.fields)
        const validation = await validateWorkspaceConfig(workspace, candidate, props.csrf)
        if (generation !== pollGeneration || draft !== bootstrapDraft()) return
        if (reviewed.data.managed && validation.base_validator !== validatorFromETag(reviewed.etag)) {
          throw new APIProblemError({ code: "config_precondition_failed" })
        }
        candidate.config = validation.config
        const saved = await putWorkspaceConfig(workspace, candidate, props.csrf, reviewed.data.managed, reviewed.etag, props.locale)
        rememberSelection(workspace, null, null)
        if (draft === bootstrapDraft()) clearBootstrapDraft()
        if (generation !== pollGeneration) return
        if (saved.data.gopeed_setup === "failed") {
          await loadReview()
          throw new APIProblemError({ code: "gopeed_setup_unavailable" })
        }
        if (saved.data.gopeed_setup === "restarting") {
          // Only read while waiting. Never repeat a PUT or queue a job
          // until the replacement daemon has loaded this exact registration.
          const expected = review.value?.modules.includes("gopeed") ? "ready" : "available"
          const restarted = await waitForConsoleRestart(async () => {
            const current = await getBootstrapConfig(workspace, props.locale)
            return current.etag !== saved.etag || current.data.gopeed_setup === expected ? current : null
          }, () => generation !== pollGeneration)
          if (generation !== pollGeneration || restarted.kind === "canceled") return
          if (restarted.kind === "state") {
            // Bootstrap is over, so this page can no longer deploy.
            if (restarted.state === "enrollment") emit("leftBootstrap")
            else reloadPage()
            return
          }
          if (restarted.kind === "timeout") throw new APIProblemError({ code: "console_restart_timeout" })
          if (restarted.value.etag !== saved.etag) {
            await loadReview()
            throw new APIProblemError({ code: "config_precondition_failed" })
          }
          reviewed = restarted.value
        } else {
          const { gopeed_setup, ...data } = saved.data
          reviewed = { data: { ...reviewed.data, ...data, ...(gopeed_setup ? { gopeed_setup } : {}), managed: true }, etag: saved.etag }
        }
        snapshot.value = reviewed
      }
      const update = await updateWorkspaceModules(selectedWorkspace.value, { mode: "update" }, props.csrf, newIdempotencyKey())
      if (generation !== pollGeneration) return
      emit("jobRecorded", update.job.id)
      const finished = await waitForJob(update.job.id, generation)
      if (generation !== pollGeneration) return
      if (finished?.status !== "succeeded") {
        errorCode.value ??= "module_update_failed"
        return
      }
      job.value = null
      activity.value = "plan"
    }
    const response = await planWorkspaceDeployment(selectedWorkspace.value, props.csrf)
    if (generation !== pollGeneration) return
    if (reviewed?.etag && validatorFromETag(reviewed.etag) !== response.plan.config_validator) {
      await loadReview()
      throw new APIProblemError({ code: "config_precondition_failed" })
    }
    if (!validPlanBinding(response)) throw new APIProblemError({ code: "plan_response_invalid" })
    emit("jobRecorded", response.job.id)
    planResponse.value = response
    idempotencyKey.value = newIdempotencyKey()
    // Initial setup authorizes one ordinary apply for this bound plan only.
    // Guarded changes still need the operator's explicit override.
    if (!fullState.value && !allowRisky.value) {
      activity.value = null
      await applyPlan()
    } else {
      void loadDiff(response.plan.modules)
    }
  } catch (error) {
    if (generation !== pollGeneration) return
    discardPlan()
    showError(error)
  } finally {
    if (generation === pollGeneration) activity.value = null
  }
}

async function waitForJob(jobID: string, generation: number): Promise<JobDetail | null> {
  activity.value = "job"
  jobEvents.value = []
  try {
    await new Promise<void>((resolve) => {
      let settled = false
      let refreshRunning = false
      let refreshQueued = false

      const finish = (): void => {
        if (settled) return
        settled = true
        closeJobEventStream()
        if (finishJobWait === finish) finishJobWait = null
        resolve()
      }

      const refresh = async (): Promise<void> => {
        if (refreshRunning) {
          refreshQueued = true
          return
        }
        refreshRunning = true
        try {
          do {
            refreshQueued = false
            const response = await getJob(jobID)
            if (generation !== pollGeneration) {
              finish()
              return
            }
            job.value = response.job
            if (terminalJobStatus(response.job.status)) {
              const blockers = guardedChangeBlockers(response.job)
              if (blockers.length > 0) {
                blockedChanges.value = blockers
                riskyWord.value = ""
                discardPlan()
              } else if (response.job.status === "failed" || response.job.status === "interrupted") {
                errorCode.value = response.job.error?.code ?? "apply_failed"
              }
              finish()
              return
            }
          } while (refreshQueued && generation === pollGeneration)
        } catch (error) {
          if (generation === pollGeneration) showError(error)
          finish()
        } finally {
          refreshRunning = false
        }
      }

      finishJobWait = finish
      void (async () => {
        await refresh()
        if (settled || generation !== pollGeneration) return
        jobEventStream = openJobEventStream(jobID, {
          onEvent(event) {
            if (generation !== pollGeneration) return
            jobEvents.value = appendVisibleJobEvent(jobEvents.value, event)
            void refresh()
          },
          onProblem(code: string) {
            if (generation === pollGeneration) errorCode.value = code
            finish()
          },
          onDisconnect() {
            if (generation === pollGeneration) void refresh()
          },
        })
      })()
    })
    return job.value
  } finally {
    if (generation === pollGeneration) activity.value = null
  }
}

async function applyPlan(password?: string): Promise<void> {
  const planned = planResponse.value
  if (!canApply.value || planned === null) return
  if (planExpired()) return rejectExpiredPlan()
  activity.value = "apply"
  errorCode.value = null
  let proof = ""
  if (fullState.value) {
    const generation = pollGeneration
    try {
      proof = (await issueDeploymentStepUp(selectedWorkspace.value, password, props.csrf)).proof
    } catch (error) {
      if (generation !== pollGeneration) return
      activity.value = null
      if (password === undefined || stepUpOpen.value) showError(error)
      return
    }
    if (generation !== pollGeneration) return
    // Closing the dialog while the password is being checked cancels applying.
    if (password !== undefined && !stepUpOpen.value) {
      activity.value = null
      return
    }
    stepUpOpen.value = false
  }
  job.value = null
  const request: components["schemas"]["DeploymentApplyRequest"] = {
    plan_job_id: planned.confirmation.plan_job_id,
    confirmation_token: planned.confirmation.token,
    expected_config_validator: planned.plan.config_validator,
    expected_plan_digest: planned.plan.digest,
    build: false,
    update_lock: false,
    allow_risky: allowRisky.value,
    snapshot: false,
    no_snapshot: false,
    ...(fullState.value ? { step_up_proof: proof } : {}),
  }
  try {
    const response = await applyWorkspaceDeployment(
      selectedWorkspace.value,
      request,
      props.csrf,
      idempotencyKey.value,
    )
    emit("jobCreated", response.job.id)
    planned.confirmation.token = ""
    request.confirmation_token = ""
    if (request.step_up_proof !== undefined) request.step_up_proof = ""
    planResponse.value = null
    const generation = ++pollGeneration
    await waitForJob(response.job.id, generation)
    void loadHistory()
  } catch (error) {
    showError(error)
    // The proof was issued a moment ago for the current plan, so a mismatch
    // means the plan changed after it was reviewed.
    if (errorCode.value === "step_up_invalid") errorCode.value = "plan_changed"
    if (!fullState.value || ["confirmation_invalid", "confirmation_consumed", "plan_changed", "plan_expired"].includes(errorCode.value ?? "")) {
      discardPlan()
      riskyWord.value = ""
    }
    activity.value = null
  }
}

// A submitted rollback replaces the running deployment, so the reviewed plan's
// comparison no longer applies.
async function followRollback(jobID: string): Promise<void> {
  rollbackTarget.value = ""
  discardPlan()
  errorCode.value = null
  const generation = ++pollGeneration
  emit("jobCreated", jobID)
  await waitForJob(jobID, generation)
  if (generation === pollGeneration) void loadHistory()
}

watch(selectedWorkspace, () => {
  rollbackTarget.value = ""
  invalidateForStateChange()
  void loadHistory()
})
onMounted(() => void loadHistory())
watch([() => props.configRevision, fullState], invalidateForStateChange)
watch([selectedWorkspace, () => props.configRevision, fullState], loadReview, { immediate: true })
onBeforeUnmount(() => {
  pollGeneration += 1
  cancelJobWait()
  riskyWord.value = ""
  discardPlan()
})
</script>

<template>
  <section class="page-card" aria-labelledby="deployment-title">
    <header class="page-header">
      <div>
        <h2 id="deployment-title">{{ text.deploymentTitle }}</h2>
        <p>{{ fullState ? text.deploymentHelp : text.firstRunHelp }}</p>
      </div>
    </header>

    <p v-if="!fullState && !snapshot && !errorCode">{{ text.settingsLoading }}</p>
    <button v-if="!fullState && !snapshot && errorCode" type="button" class="secondary-button" @click="loadReview">{{ text.refresh }}</button>
    <section v-if="review" data-bootstrap-review>
      <h3>{{ text.reviewConfig }}</h3>
      <ElAlert v-if="initialApplied" type="success" :title="text.firstRunDeployDone" :description="text.firstRunAfterDeploy" :closable="false" show-icon role="status" data-review-status />
      <ElAlert v-else-if="issues.length" type="error" :title="text.reviewMissingCount.replace('{n}', String(issues.length))" :closable="false" show-icon role="alert" data-review-status>
        <ul class="compact-list">
          <li v-for="issue in issues" :key="issue.key"><a :href="issue.href">{{ issue.label }}</a></li>
        </ul>
      </ElAlert>
      <ElAlert v-else type="success" :title="text.reviewReady" :closable="false" show-icon role="status" data-review-status />
      <dl class="facts">
        <div><dt>{{ review.domainLabel }}</dt><dd>{{ review.domain || "—" }} · {{ review.internal ? text.domainInternal : text.domainPublic }}</dd></div>
        <div><dt>{{ text.reviewApplications }}</dt><dd>{{ review.applications.length ? formatList(locale, review.applications) : text.firstRunModulesNone }}</dd></div>
        <div v-if="review.dependencies.length"><dt>{{ text.reviewDependencies }}</dt><dd>{{ formatList(locale, review.dependencies) }}</dd></div>
        <div v-if="review.configured.length">
          <dt>{{ text.reviewSetting }}</dt>
          <dd>
            <details>
              <summary>{{ text.reviewSetting }} ({{ review.configured.length }})</summary>
              <ul class="compact-list"><li v-for="item in review.configured" :key="item.path" :title="item.path">{{ itemLabel(item) }}: <strong>{{ valueLabel(item.field, item.value, locale, text) || "—" }}</strong><template v-if="item.isDefault"> {{ text.reviewDefault }}</template></li></ul>
            </details>
          </dd>
        </div>
      </dl>
      <p v-if="review.mail" class="callout" data-mail-setup>{{ text.mailDirectorySetup
        .replace("{domain}", review.mail.domain).replace("{boxes}", String(review.mail.boxes))
        .replace("{aliases}", String(review.mail.aliases)).replace("{size}", review.mail.size)
        .replace("{rate}", String(review.mail.rate)) }}</p>
      <p v-if="snapshot?.data.gopeed_setup && snapshot.data.gopeed_setup !== 'ready' && review.modules.includes('gopeed')" class="callout" role="status">{{ text.gopeedRegistration }}</p>
      <div class="page-actions">
        <a :href="routeHref({ page: 'modules', workspace: selectedWorkspace })">{{ text.firstRunStepModules }}</a>
        <a :href="routeHref({ page: 'config', workspace: selectedWorkspace })">{{ text.firstRunContinueSettings }}</a>
      </div>
    </section>
    <ol class="stepper" :aria-label="text.deploymentSteps">
      <li v-for="(label, index) in steps" :key="label" :class="{ current: step === index + 1, done: step > index + 1 }" :aria-current="step === index + 1 ? 'step' : undefined">
        <span class="step-number" aria-hidden="true">{{ step > index + 1 ? "✓" : index + 1 }}</span> {{ label }}
      </li>
    </ol>

    <p v-if="fullState && !localAuthentication" class="muted">{{ text.proxyStepUpHelp }}</p>

    <div class="page-actions">
      <button type="button" :class="plan ? 'secondary-button' : 'primary-button'" :disabled="!canPlan" :aria-describedby="blockedReason ? 'bootstrap-blocked' : undefined" @click="startPlan">
        {{ activity === "plan" ? text.planning : !fullState ? text.confirmPlan : plan ? text.regeneratePlan : text.generatePlan }}
      </button>
      <span v-if="blockedReason" id="bootstrap-blocked" class="muted" data-blocked-reason>{{ blockedReason }}</span>
    </div>

    <p v-if="errorCode && !stepUpOpen" class="error-message" role="alert">
      <strong>{{ text.errorTitle }}</strong> {{ errorText }}
      <button v-if="fullState && errorCode === 'lock_stale'" type="button" class="secondary-button" :disabled="lockRefreshing" data-refresh-lock @click="refreshLock">
        {{ text.deployRefreshLock }}
      </button>
      <button v-if="errorCode === 'console_restart_timeout'" type="button" class="secondary-button" data-restart-reload @click="reloadPage">
        {{ text.reload }}
      </button>
    </p>

    <aside v-if="blockedChanges.length" class="risk-confirmation" role="alert">
      <strong>{{ text.riskyChangesTitle }}</strong>
      <p>{{ text.riskyChangesHelp }}</p>
      <ul>
        <li v-for="item in blockedChanges" :key="item">{{ item }}</li>
      </ul>
      <label for="risky-confirmation-word">
        {{ text.typedNameLabel }} <code>{{ selectedWorkspace }}</code>
      </label>
      <input
        id="risky-confirmation-word"
        v-model="riskyWord"
        type="text"
        autocomplete="off"
        spellcheck="false"
        :disabled="activity !== null"
      />
      <p>{{ text.riskyReplanHelp }}</p>
    </aside>

    <section v-if="plan && (fullState || allowRisky)" class="plan-preview" aria-labelledby="plan-diff-title">
      <div class="plan-heading">
        <div>
          <h3 id="plan-diff-title">{{ text.planPreview }}</h3>
          <p>{{ text.planExpires }} <time :datetime="planResponse?.confirmation.expires_at">{{ planResponse ? formatDateTime(props.locale, planResponse.confirmation.expires_at) : "" }}</time></p>
        </div>
        <code>{{ planShortDigest }}</code>
      </div>

      <TempSwitchNotice :plan="plan.temp_switch" :locale="locale" />
      <aside v-if="maintenance" class="risk-confirmation" role="alert" data-postgres-maintenance>
        <strong>{{ maintenance === "required" ? text.postgresMaintenanceTitle : text.postgresMaintenancePossibleTitle }}</strong>
        <p>{{ maintenance === "required" ? text.postgresMaintenanceHelp : text.postgresMaintenancePossibleHelp }}</p>
      </aside>

      <div v-if="diff !== null" class="table-wrap">
        <p v-if="diff.length === 0" class="status-badge tone-ok"><span aria-hidden="true">●</span> {{ text.planNoModuleChanges }}</p>
        <table v-else class="data-table" data-plan-diff>
          <thead>
            <tr>
              <th scope="col">{{ text.modulesColumnModule }}</th>
              <th scope="col">{{ text.planChange }}</th>
              <th scope="col">{{ text.modulesColumnVersion }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in diff" :key="row.module" :class="{ 'row-risky': row.risky }">
              <td :data-label="text.modulesColumnModule"><code>{{ row.module }}</code></td>
              <td :data-label="text.planChange">
                <span :class="['status-badge', row.change === 'remove' ? 'tone-danger' : row.change === 'update' ? 'tone-warn' : 'tone-ok']">
                  <span aria-hidden="true">{{ row.change === "remove" ? "−" : row.change === "update" ? "~" : "+" }}</span> {{ text[`planChange_${row.change}`] }}
                </span>
              </td>
              <td :data-label="text.modulesColumnVersion">{{ row.from ?? "—" }} → {{ row.to ?? "—" }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <div v-else>
        <h4>{{ text.plannedModules }}</h4>
        <ul class="compact-list"><li v-for="module in plan.modules" :key="module">{{ module }}</li></ul>
      </div>

      <details class="plan-details">
        <summary>{{ text.planDetails }}</summary>
        <div class="plan-grid">
          <article>
            <h4>{{ text.iamPlan }}</h4>
            <p>{{ text.provider }}: <strong>{{ plan.iam.provider ?? text.none }}</strong></p>
            <ul class="compact-list">
              <li v-for="consumer in plan.iam.consumers" :key="`${consumer.module}:${consumer.interface}`">
                {{ consumer.module }} → {{ consumer.interface }}
              </li>
            </ul>
          </article>
          <article>
            <h4>{{ text.dynamicDNSPlan }}</h4>
            <p>{{ text.provider }}: <strong>{{ plan.dynamic_dns.provider ?? text.none }}</strong></p>
            <p>{{ text.automatic }}: {{ plan.dynamic_dns.automatic }}</p>
            <ul class="compact-list"><li v-for="module in plan.dynamic_dns.self_managed" :key="module">{{ module }}</li></ul>
          </article>
          <article>
            <h4>{{ text.moduleLifecycle }}</h4>
            <ul class="compact-list">
              <li v-for="item in plan.module_lifecycles" :key="item.module">{{ item.module }}: {{ item.status }}</li>
            </ul>
          </article>
        </div>
        <dl v-for="[module, values] in modulePlans" :key="`plan-${module}`" class="plan-record">
          <dt>{{ module }}</dt>
          <dd v-for="[name, value] in values" :key="name"><code>{{ name }}</code>: {{ value }}</dd>
        </dl>
        <dl v-for="[module, values] in capabilityBindings" :key="`binding-${module}`" class="plan-record">
          <dt>{{ module }} · {{ text.capabilityBindings }}</dt>
          <dd v-for="[name, value] in values" :key="name"><code>{{ name }}</code>: {{ value }}</dd>
        </dl>
        <ul v-if="dnsPlatforms.length || plan.dns_credential_compatibility.length" class="compact-list">
          <li v-for="[module, platform] in dnsPlatforms" :key="module">{{ module }} → {{ platform }}</li>
          <li v-for="item in plan.dns_credential_compatibility" :key="`${item.left}:${item.right}:${item.platform}`">
            {{ item.left }} / {{ item.right }}: {{ item.platform }} ({{ item.compatibility }})
          </li>
        </ul>
      </details>

      <button type="button" class="primary-button" :disabled="!canApply" @click="applyConfirmOpen = true">
        {{ activity === "apply" ? text.queueingApply : text.applyPlan }}
      </button>
    </section>

    <section v-if="job" class="job-status" role="status">
      <h3>{{ job.kind === "deployment.apply" ? text.applyJob : job.kind === "deployment.rollback" ? text.jobKind_deployment_rollback : text.deployRefreshLock }}</h3>
      <dl>
        <div><dt>{{ text.jobID }}</dt><dd><code>{{ job.id }}</code></dd></div>
        <div><dt>{{ text.jobStatus }}</dt><dd><StatusBadge job :state="job.status" :text="text" /></dd></div>
        <div><dt>{{ text.jobProgress }}</dt><dd><strong>{{ jobProgressText(text, job, jobEvents) || "—" }}</strong></dd></div>
      </dl>
      <p v-if="activity === 'job'" class="muted">{{ text.followingJob }}</p>
    </section>

    <section v-if="fullState" class="history" aria-labelledby="deployment-history-title">
      <h3 id="deployment-history-title">{{ text.deploymentHistory }}</h3>
      <p v-if="history.length === 0" class="muted">{{ text.overviewNoDeployment }}</p>
      <div v-else class="table-wrap">
        <table class="data-table">
          <thead>
            <tr>
              <th scope="col">{{ text.deploymentID }}</th>
              <th scope="col">{{ text.modulesColumnStatus }}</th>
              <th scope="col">{{ text.deploymentCreated }}</th>
              <th scope="col">{{ text.modulesColumnActions }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="item in history" :key="item.id">
              <td :data-label="text.deploymentID"><code>{{ item.id }}</code></td>
              <td :data-label="text.modulesColumnStatus"><StatusBadge :state="deploymentDisplayState(item)" :text="text" /></td>
              <td :data-label="text.deploymentCreated"><time :datetime="item.created_at">{{ formatDateTime(locale, item.created_at) }}</time></td>
              <td>
                <button v-if="canPreviewRollback(item)" type="button" class="text-button" @click="rollbackTarget = item.id">{{ text.rollbackPreviewAction }}</button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <WorkspaceRollbackPreview
        :workspace="selectedWorkspace"
        :target="rollbackTarget"
        :csrf="csrf"
        :locale="locale"
        :local-authentication="localAuthentication"
        :blocked="activity !== null"
        @job-created="followRollback"
        @close="rollbackTarget = ''"
      />
    </section>

    <StepUpDialog
      :open="stepUpOpen"
      :title="text.applyPlan"
      :action="applyStepUpAction"
      :help="text.stepUpDialogHelp"
      :password-label="text.stepUpPassword"
      :confirm-label="text.applyPlan"
      :cancel-label="text.cancel"
      :busy="activity === 'apply'"
      :error="stepUpOpen && errorCode ? errorText : ''"
      @submit="applyPlan"
      @cancel="cancelStepUp"
    />
    <ConfirmDialog
      :open="applyConfirmOpen"
      :title="text.applyPlan"
      :help="text.applyConfirmHelp"
      :impact-label="text.applyAffects"
      :impact="applyImpact"
      :confirm-label="text.applyPlan"
      :cancel-label="text.cancel"
      :danger="allowRisky || (diff ?? []).some((row) => row.risky)"
      @confirm="confirmApply"
      @cancel="applyConfirmOpen = false"
    />
  </section>
</template>
