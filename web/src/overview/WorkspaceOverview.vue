<script setup lang="ts">
// REQUIREMENTS: CONSOLEUX-R-004 CONSOLEUX-R-014 CONSOLEUX-R-021
// One screen answering "is everything fine, and if not, where do I go": Module
// states, the last deployment, running and failed jobs, the latest backup and
// snapshot, the certificate, and a short list of things that need action.
// Every card links to the page that handles it.
import { computed, onMounted, ref, toRef, watch } from "vue"

import { listJobs } from "../api/deployment"
import { getWorkspaceRuntime } from "../api/lifecycle"
import { listBackups, listSnapshots } from "../api/maintenance"
import { getWorkspaceModules } from "../api/modules"
import type { components } from "../api/schema"
import { listDeployments, type DeploymentState } from "../api/workspace"
import SkeletonList from "../components/SkeletonList.vue"
import StatusBadge from "../components/StatusBadge.vue"
import { currentDeployment, deploymentDisplayState, terminalJobStatus } from "../deployment/model"
import { formatDateTime } from "../i18n/format"
import { messages, type Locale } from "../i18n/messages"
import { pendingModuleChange } from "../modules/model"
import { routeHref, type ConsolePage } from "../nav"

type SystemResponse = components["schemas"]["SystemResponse"]
type ModuleState = components["schemas"]["ModuleState"]
type JobSummary = components["schemas"]["JobSummary"]
type WorkspaceStatus = components["schemas"]["WorkspaceStatusResponse"]

const props = defineProps<{
  workspaceId: string
  locale: Locale
  system: SystemResponse
  full: boolean
  insecureTransport: boolean
  refreshRevision: number
}>()

const workspace = toRef(props, "workspaceId")
const status = ref<WorkspaceStatus | null>(null)
const modules = ref<ModuleState[] | null>(null)
const jobs = ref<JobSummary[] | null>(null)
const deployment = ref<DeploymentState | null>(null)
const lastBackup = ref<{ created_at: string; complete: boolean } | null>(null)
const lastSnapshot = ref<{ created_at: string; healthy: boolean } | null>(null)
const loading = ref(false)
const loaded = ref(false)
const maintenanceLoading = ref(false)
let maintenanceWorkspace = ""

const text = computed(() => messages[props.locale])
// Certificates within this many days of expiry are listed as needing action.
const certificateWarningDays = 14

function href(page: ConsolePage, tab: string | null = null): string {
  return routeHref({ page, workspace: workspace.value, tab })
}

const deployedModules = computed(() => (modules.value ?? []).filter((module) => module.deployed_release !== null))
const moduleCounts = computed(() => {
  const counts = { running: 0, attention: 0, stopped: 0 }
  for (const module of deployedModules.value) {
    if (module.runtime === "running" && (module.health === "healthy" || module.health === "none" || module.health === "not_applicable")) counts.running += 1
    else if (module.runtime === "stopped") counts.stopped += 1
    else counts.attention += 1
  }
  return counts
})
const pendingModules = computed(() => (modules.value ?? []).filter((module) => pendingModuleChange(module) !== null))
const workspaceJobs = computed(() => (jobs.value ?? []).filter((job) => job.workspace_id === workspace.value))
const runningJobs = computed(() => workspaceJobs.value.filter((job) => !terminalJobStatus(job.status)))
const failedJobs = computed(() => workspaceJobs.value.filter((job) => job.status === "failed" || job.status === "interrupted"))
// A bootstrap session cannot read deployments or runtime status; its own jobs
// still tell that the first deployment finished. The certificate read when the
// page opened is then out of date, so it is not shown.
const certificateKnown = computed(() => props.full ||
  !["none", "temporary"].includes(props.system.certificate_issuer) ||
  !workspaceJobs.value.some((job) => job.kind === "deployment.apply" && job.status === "succeeded"))
const certificateDays = computed(() => {
  const expires = props.system.certificate_expires_at
  if (!expires) return null
  return Math.floor((Date.parse(expires) - Date.now()) / 86_400_000)
})

interface Attention { key: string; text: string; href: string; tone: "warn" | "danger" }
const attention = computed<Attention[]>(() => {
  const out: Attention[] = []
  if (props.insecureTransport) out.push({ key: "lan", text: text.value.overviewLanRisk, href: href("access"), tone: "danger" })
  if (pendingModules.value.length) out.push({ key: "pending", text: `${text.value.overviewPending} ${pendingModules.value.length}`, href: href("deployment"), tone: "warn" })
  if (failedJobs.value.length) out.push({ key: "failed", text: `${text.value.overviewFailedJobs} ${failedJobs.value.length}`, href: href("jobs", "failed"), tone: "danger" })
  if (moduleCounts.value.attention) out.push({ key: "modules", text: `${text.value.overviewModulesAttention} ${moduleCounts.value.attention}`, href: href("modules"), tone: "warn" })
  // The workspace aggregate still reports trouble when the Module list is
  // unavailable or its per-Module states look fine.
  else if (status.value?.runtime_status === "degraded") out.push({ key: "runtime", text: `${text.value.moduleRuntime} ${text.value.state_degraded}`, href: href("modules"), tone: "warn" })
  if (!certificateKnown.value) return out
  if (props.system.certificate_issuer === "temporary") {
    out.push({ key: "certificate", text: text.value.overviewCertificateTemporary, href: href("access"), tone: "warn" })
  } else if (props.system.certificate_issuer === "none") {
    out.push({ key: "certificate", text: text.value.overviewCertificateNone, href: href("access"), tone: "warn" })
  } else if (certificateDays.value !== null && certificateDays.value <= certificateWarningDays) {
    out.push({ key: "certificate", text: `${text.value.overviewCertificateExpiring} ${Math.max(0, certificateDays.value)}`, href: href("access"), tone: "danger" })
  }
  return out
})

function latest<T extends { created_at: string }>(items: readonly T[]): T | null {
  return [...items].sort((a, b) => Date.parse(b.created_at) - Date.parse(a.created_at))[0] ?? null
}

// Each card loads on its own: one unavailable source leaves its card empty, and
// one slow source (snapshot listing verifies every archive) only keeps its own
// card reading instead of holding back the whole overview.
async function load(): Promise<void> {
  if (loading.value) return
  loading.value = true
  const ws = workspace.value
  const target = props.system.backup_target_ids[0]
  const current = () => ws === workspace.value
  const settle = <T>(request: Promise<T>, apply: (value: T | null) => void): Promise<void> =>
    request.then((value) => { if (current()) apply(value) }, () => { if (current()) apply(null) })
  // A refresh does not start a second snapshot listing while one is still
  // running for this workspace; it would only queue more work on the server.
  const maintenancePending = maintenanceLoading.value && maintenanceWorkspace === ws
  maintenanceWorkspace = ws
  const maintenance = maintenancePending
    ? null
    : props.full
    ? Promise.allSettled([
        settle(listSnapshots(ws), (value) => {
          const snapshot = value === null ? null : latest(value.snapshots)
          lastSnapshot.value = snapshot === null ? null : { created_at: snapshot.created_at, healthy: snapshot.healthy }
        }),
        target === undefined ? Promise.resolve() : settle(listBackups(ws, target), (value) => {
          const backup = value === null ? null : latest(value.backups)
          lastBackup.value = backup === null ? null : { created_at: backup.created_at, complete: backup.complete && !backup.chain_broken }
        }),
      ])
    : Promise.resolve()
  if (maintenance !== null) {
    maintenanceLoading.value = props.full
    void maintenance.then(() => { if (current()) maintenanceLoading.value = false })
  }
  // Runtime status probes containers and can take seconds on a busy host; the
  // deployment card shows it once it arrives.
  if (props.full) void settle(getWorkspaceRuntime(ws), (value) => { status.value = value })
  await Promise.allSettled([
    props.full ? settle(getWorkspaceModules(ws, props.locale), (value) => { modules.value = value?.data.modules ?? null }) : Promise.resolve(),
    settle(listJobs(50), (value) => { jobs.value = value?.items ?? null }),
    props.full ? settle(listDeployments(ws, 100), (value) => { deployment.value = currentDeployment(value?.items ?? []) }) : Promise.resolve(),
  ])
  loading.value = false
  if (current()) loaded.value = true
}

watch(() => [props.workspaceId, props.refreshRevision], () => void load())
onMounted(() => void load())
</script>

<template>
  <section class="overview" aria-labelledby="overview-title">
    <header class="page-header">
      <div>
        <h2 id="overview-title">{{ text.overviewTitle }}</h2>
        <p>{{ text.overviewHelp }}</p>
      </div>
      <button type="button" class="secondary-button" :disabled="loading" @click="load">{{ text.refresh }}</button>
    </header>

    <SkeletonList v-if="!loaded" :label="text.overviewLoading" :rows="4" />

    <template v-else>
      <section class="attention" :aria-label="text.overviewAttention">
        <h3>{{ text.overviewAttention }} <span v-if="attention.length" class="count-badge">{{ attention.length }}</span></h3>
        <p v-if="!attention.length && (!jobs || (full && (!modules || !status)))" class="muted" role="status">{{ text.state_unknown }}</p>
        <p v-else-if="attention.length === 0" class="status-badge tone-ok"><span aria-hidden="true">●</span> {{ text.overviewAllClear }}</p>
        <ul v-else class="attention-list">
          <li v-for="item in attention" :key="item.key">
            <a :href="item.href" :class="['status-badge', `tone-${item.tone}`]"><span aria-hidden="true">{{ item.tone === "danger" ? "✕" : "▲" }}</span> {{ item.text }} <span aria-hidden="true" class="attention-arrow">→</span></a>
          </li>
        </ul>
      </section>

      <div class="card-grid">
        <a v-if="full" class="summary-card" :href="href('modules')">
          <h3>{{ text.navModules }}</h3>
          <p class="summary-figure">{{ modules ? deployedModules.length : text.state_unknown }}</p>
          <p v-if="modules" class="badge-stack">
            <span class="status-badge tone-ok"><span aria-hidden="true">●</span> {{ text.state_running }} {{ moduleCounts.running }}</span>
            <span v-if="moduleCounts.attention" class="status-badge tone-warn"><span aria-hidden="true">▲</span> {{ text.overviewNeedsCheck }} {{ moduleCounts.attention }}</span>
            <span v-if="moduleCounts.stopped" class="status-badge tone-muted"><span aria-hidden="true">○</span> {{ text.state_stopped }} {{ moduleCounts.stopped }}</span>
          </p>
        </a>

        <a v-if="full" class="summary-card" :href="href('deployment')" data-deployment-card>
          <h3>{{ text.overviewLastDeployment }}</h3>
          <template v-if="deployment">
            <p><code>{{ deployment.id }}</code></p>
            <p class="badge-stack"><StatusBadge :state="deploymentDisplayState(deployment)" :text="text" /></p>
            <p class="muted"><time :datetime="deployment.activated_at ?? deployment.created_at">{{ formatDateTime(locale, deployment.activated_at ?? deployment.created_at) }}</time></p>
          </template>
          <p v-else class="muted">{{ text.overviewNoDeployment }}</p>
          <p v-if="status?.runtime_status" class="badge-stack">{{ text.moduleRuntime }} <StatusBadge :state="status.runtime_status" :text="text" /></p>
        </a>

        <a v-if="jobs" class="summary-card" :href="href('jobs')">
          <h3>{{ text.navJobs }}</h3>
          <p class="summary-figure" data-job-count>{{ full ? runningJobs.length : workspaceJobs.length }}</p>
          <p class="badge-stack">
            <span :class="['status-badge', runningJobs.length ? 'job-running' : 'tone-muted']"><span aria-hidden="true">◷</span> {{ text.state_running }} {{ runningJobs.length }}</span>
            <span :class="['status-badge', failedJobs.length ? 'tone-danger' : 'tone-muted']"><span aria-hidden="true">{{ failedJobs.length ? "✕" : "○" }}</span> {{ text.state_failed }} {{ failedJobs.length }}</span>
          </p>
        </a>

        <a v-if="full" class="summary-card" :href="href('backups')">
          <h3>{{ text.navBackups }}</h3>
          <p v-if="lastBackup">
            {{ text.overviewLastBackup }}
            <time :datetime="lastBackup.created_at">{{ formatDateTime(locale, lastBackup.created_at) }}</time>
            <StatusBadge :state="lastBackup.complete ? 'succeeded' : 'failed'" :text="text" />
          </p>
          <p v-else-if="maintenanceLoading" class="muted" aria-live="polite">{{ text.overviewCardLoading }}</p>
          <p v-else class="muted">{{ system.backup_target_ids.length ? text.overviewNoBackup : text.backupNoTargets }}</p>
          <p v-if="lastSnapshot">
            {{ text.overviewLastSnapshot }}
            <time :datetime="lastSnapshot.created_at">{{ formatDateTime(locale, lastSnapshot.created_at) }}</time>
            <StatusBadge :state="lastSnapshot.healthy ? 'healthy' : 'unhealthy'" :text="text" />
          </p>
        </a>

        <a v-if="certificateKnown" class="summary-card" :href="href('access')" data-certificate-card>
          <h3>{{ text.certificate }}</h3>
          <p>{{ text[`certificateIssuer_${system.certificate_issuer}`] }}</p>
          <p v-if="system.certificate_expires_at" class="muted">
            {{ text.overviewCertificateExpires }}
            <time :datetime="system.certificate_expires_at">{{ formatDateTime(locale, system.certificate_expires_at) }}</time>
          </p>
        </a>
      </div>
    </template>
  </section>
</template>
