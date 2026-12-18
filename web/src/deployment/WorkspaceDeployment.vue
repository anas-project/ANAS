<script setup lang="ts">
// REQUIREMENTS: CONSOLE-R-054 CONSOLE-R-115 CONSOLE-R-117 CONSOLE-R-118 CONSOLE-R-122 CONSOLE-R-131
// REQUIREMENTS: CONSOLEUX-R-017 CONSOLEUX-R-018 CONSOLEUX-R-019 CONSOLEUX-R-026
// Three steps: generate a plan, review what it changes per Module, apply.
import TempSwitchNotice from "./TempSwitchNotice.vue"
import WorkspaceRollbackPreview from "./WorkspaceRollbackPreview.vue"
import { computed, onBeforeUnmount, onMounted, ref, watch, toRef } from "vue"
import ConfirmDialog from "../components/ConfirmDialog.vue"
import StatusBadge from "../components/StatusBadge.vue"
import StepUpDialog from "../components/StepUpDialog.vue"
import { getWorkspaceModules, updateWorkspaceModules } from "../api/modules"
import { listDeployments, type DeploymentState } from "../api/workspace"
import { planModuleDiff, type ModuleDiffRow } from "../modules/model"

import {
  applyWorkspaceDeployment,
  getJob,
  issueDeploymentStepUp,
  newIdempotencyKey,
  planWorkspaceDeployment,
} from "../api/deployment"
import { openJobEventStream } from "../api/job-events"
import { APIProblemError, problemMessage, jobFailureMessage } from "../api/problems"
import type { components } from "../api/schema"
import { formatDateTime } from "../i18n/format"
import { messages, type Locale } from "../i18n/messages"
import {
  confirmsRiskyApply,
  guardedChangeBlockers,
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
// A plan comes back already computed; its job is only recorded, so the jobs
// drawer is not opened over the changes the operator is about to review.
const emit = defineEmits<{ jobCreated: [jobID: string]; jobRecorded: [jobID: string] }>()

const selectedWorkspace = toRef(props, "workspaceId")
const stepUpOpen = ref(false)
const applyConfirmOpen = ref(false)
const diff = ref<ModuleDiffRow[] | null>(null)
const history = ref<DeploymentState[]>([])
const rollbackTarget = ref("")
const planResponse = ref<DeploymentPlanResponse | null>(null)
const stepUpProof = ref("")
const idempotencyKey = ref("")
const riskyWord = ref("")
const blockedChanges = ref<string[]>([])
const job = ref<JobDetail | null>(null)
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
  const failed = job.value?.error
  if (failed && failed.code === errorCode.value) return jobFailureMessage(props.locale, failed)
  const message = problemMessage(props.locale, errorCode.value)
  return errorDetail.value ? `${message} ${errorDetail.value}` : message
})
const canPlan = computed(() => selectedWorkspace.value !== "" && activity.value === null)
const step = computed(() => (job.value !== null ? 3 : plan.value !== null ? 2 : 1))
const applyImpact = computed(() =>
  diff.value !== null && diff.value.length > 0
    ? diff.value.map((row) => `${row.module} · ${text.value[`planChange_${row.change}`]}`)
    : (plan.value?.modules ?? []),
)
const allowRisky = computed(() => blockedChanges.value.length > 0)
const canApply = computed(
  () =>
    planResponse.value !== null &&
    activity.value === null &&
    (!allowRisky.value || confirmsRiskyApply(riskyWord.value, selectedWorkspace.value)),
)
const modulePlans = computed(() => sortedNestedEntries(plan.value?.module_plans ?? {}))
const capabilityBindings = computed(() => sortedNestedEntries(plan.value?.capability_bindings ?? {}))
const dnsPlatforms = computed(() => sortedEntries(plan.value?.dns_platforms ?? {}))

function showError(error: unknown): void {
  errorCode.value = error instanceof APIProblemError ? error.code : "request_failed"
  errorDetail.value = error instanceof APIProblemError ? error.detail : ""
}

function startPlan(): void {
  if (!canPlan.value) return
  errorCode.value = null
  if (fullState.value && localAuthentication.value) stepUpOpen.value = true
  else void generatePlan("")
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
  stepUpProof.value = ""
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

async function generatePlan(password: string): Promise<void> {
  if (!canPlan.value) return
  discardPlan()
  job.value = null
  errorCode.value = null
  activity.value = "plan"
  let proof = ""
  try {
    if (fullState.value) {
	  const stepUp = await issueDeploymentStepUp(
		selectedWorkspace.value,
		localAuthentication.value ? password : undefined,
		props.csrf,
	  )
      proof = stepUp.proof
    }
    const response = await planWorkspaceDeployment(
      selectedWorkspace.value,
      props.csrf,
      proof === "" ? undefined : proof,
    )
    if (!validPlanBinding(response)) throw new APIProblemError({ code: "plan_response_invalid" })
    emit("jobRecorded", response.job.id)
    stepUpProof.value = proof
    proof = ""
    planResponse.value = response
    idempotencyKey.value = newIdempotencyKey()
    stepUpOpen.value = false
    void loadDiff(response.plan.modules)
  } catch (error) {
    proof = ""
    discardPlan()
    showError(error)
  } finally {
    activity.value = null
  }
}

async function waitForJob(jobID: string, generation: number): Promise<void> {
  activity.value = "job"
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
          onEvent() {
            if (generation === pollGeneration) void refresh()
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
  } finally {
    if (generation === pollGeneration) activity.value = null
  }
}

async function applyPlan(): Promise<void> {
  applyConfirmOpen.value = false
  const planned = planResponse.value
  if (!canApply.value || planned === null) return
  activity.value = "apply"
  errorCode.value = null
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
    ...(fullState.value ? { step_up_proof: stepUpProof.value } : {}),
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
    stepUpProof.value = ""
    planResponse.value = null
    const generation = ++pollGeneration
    await waitForJob(response.job.id, generation)
    void loadHistory()
  } catch (error) {
    showError(error)
    if (errorCode.value === "confirmation_invalid" || errorCode.value === "plan_changed") {
      discardPlan()
      riskyWord.value = ""
    }
    activity.value = null
  }
}

watch(selectedWorkspace, () => {
  rollbackTarget.value = ""
  invalidateForStateChange()
  void loadHistory()
})
onMounted(() => void loadHistory())
watch(() => props.configRevision, invalidateForStateChange)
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
        <p>{{ text.deploymentHelp }}</p>
      </div>
    </header>

    <ol class="stepper" :aria-label="text.deploymentSteps">
      <li v-for="(label, index) in [text.stepPlan, text.stepReview, text.stepApply]" :key="label" :class="{ current: step === index + 1, done: step > index + 1 }" :aria-current="step === index + 1 ? 'step' : undefined">
        <span class="step-number" aria-hidden="true">{{ step > index + 1 ? "✓" : index + 1 }}</span> {{ label }}
      </li>
    </ol>

    <p v-if="fullState && !localAuthentication" class="muted">{{ text.proxyStepUpHelp }}</p>
    <p v-else-if="!fullState" class="muted">{{ text.bootstrapPlanAuthorization }}</p>

    <div class="page-actions">
      <button type="button" :class="plan ? 'secondary-button' : 'primary-button'" :disabled="!canPlan" @click="startPlan">
        {{ activity === "plan" ? text.planning : plan ? text.regeneratePlan : text.generatePlan }}
      </button>
    </div>

    <p v-if="errorCode && !stepUpOpen" class="error-message" role="alert">
      <strong>{{ text.errorTitle }}</strong> {{ errorText }}
      <button v-if="errorCode === 'lock_stale'" type="button" class="secondary-button" :disabled="lockRefreshing" data-refresh-lock @click="refreshLock">
        {{ text.deployRefreshLock }}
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

    <section v-if="plan" class="plan-preview" aria-labelledby="plan-diff-title">
      <div class="plan-heading">
        <div>
          <h3 id="plan-diff-title">{{ text.planPreview }}</h3>
          <p>{{ text.planExpires }} <time :datetime="planResponse?.confirmation.expires_at">{{ planResponse ? formatDateTime(props.locale, planResponse.confirmation.expires_at) : "" }}</time></p>
        </div>
        <code>{{ plan.digest.slice(0, 12) }}…</code>
      </div>

      <TempSwitchNotice :plan="plan.temp_switch" :locale="locale" />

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
      <h3>{{ text.applyJob }}</h3>
      <dl>
        <div><dt>{{ text.jobID }}</dt><dd><code>{{ job.id }}</code></dd></div>
        <div><dt>{{ text.jobStatus }}</dt><dd><StatusBadge :state="job.status" :text="text" /></dd></div>
        <div><dt>{{ text.jobProgress }}</dt><dd>{{ job.progress }}%</dd></div>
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
              <th scope="col"><span class="visually-hidden">{{ text.modulesColumnActions }}</span></th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="item in history" :key="item.id">
              <td :data-label="text.deploymentID"><code>{{ item.id }}</code></td>
              <td :data-label="text.modulesColumnStatus"><StatusBadge :state="item.failure ? 'failed' : item.status || 'unknown'" :text="text" /></td>
              <td :data-label="text.deploymentCreated"><time :datetime="item.created_at">{{ formatDateTime(locale, item.created_at) }}</time></td>
              <td>
                <button v-if="item.status !== 'active'" type="button" class="text-button" @click="rollbackTarget = item.id">{{ text.rollbackPreviewAction }}</button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <WorkspaceRollbackPreview v-if="rollbackTarget" :workspace="selectedWorkspace" :target="rollbackTarget" :csrf="csrf" :locale="locale" />
    </section>

    <StepUpDialog
      :open="stepUpOpen"
      :title="text.generatePlan"
      :help="text.stepUpDialogHelp"
      :password-label="text.stepUpPassword"
      :confirm-label="text.generatePlan"
      :cancel-label="text.cancel"
      :busy="activity === 'plan'"
      :error="stepUpOpen && errorCode ? errorText : ''"
      @submit="generatePlan"
      @cancel="stepUpOpen = false"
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
      @confirm="applyPlan"
      @cancel="applyConfirmOpen = false"
    />
  </section>
</template>
