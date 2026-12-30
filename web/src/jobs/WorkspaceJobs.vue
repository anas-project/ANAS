<script setup lang="ts">
// REQUIREMENTS: CONSOLE-R-125 CONSOLE-R-126 CONSOLE-R-128 CONSOLE-R-185 CONSOLEUX-R-004 CONSOLEUX-R-021
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue"

import EmptyState from "../components/EmptyState.vue"
import SkeletonList from "../components/SkeletonList.vue"
import StatusBadge from "../components/StatusBadge.vue"
import { formatDateTime } from "../i18n/format"

import { getJob, listJobs } from "../api/deployment"
import { openJobEventStream, type JobEvent } from "../api/job-events"
import { getWorkspaceModules } from "../api/modules"
import { APIProblemError, jobFailureMessage, problemMessage } from "../api/problems"
import type { components } from "../api/schema"
import { reportSession } from "../api/session"
import { terminalJobStatus } from "../deployment/model"
import { messages, type Locale } from "../i18n/messages"
import { moduleTitle } from "../modules/model"
import { ElAlert, ElButton, ElCollapse, ElCollapseItem, ElDescriptions, ElDescriptionsItem, ElRadioButton, ElRadioGroup } from "../ui"
import {
  appendVisibleJobEvent,
  jobEventText,
  jobKindLabel,
  jobProgressText,
  jobWorkspaceLabel,
  replaceJobSummary,
  restoredJobID,
  type VisibleJobEvent,
} from "./model"

type JobSummary = components["schemas"]["JobSummary"]
type JobDetail = components["schemas"]["JobDetail"]

const props = defineProps<{
  locale: Locale
  refreshRevision: number
  // Status filter from the address (#/w/<ws>/jobs/failed); the drawer has none.
  filter?: string | null
}>()

const statusFilters = ["all", "active", "failed", "succeeded"] as const
type StatusFilter = (typeof statusFilters)[number]
const statusFilter = ref<StatusFilter>(
  (statusFilters as readonly string[]).includes(props.filter ?? "") ? (props.filter as StatusFilter) : "all",
)
watch(() => props.filter, (value) => {
  statusFilter.value = (statusFilters as readonly string[]).includes(value ?? "") ? (value as StatusFilter) : "all"
})

const jobs = ref<JobSummary[]>([])
const selected = ref<JobDetail | null>(null)
const nextCursor = ref<string | null>(null)
const available = ref(false)
const activity = ref<"load" | "more" | null>(null)
const followingJobID = ref<string | null>(null)
const errorCode = ref<string | null>(null)
const events = ref<VisibleJobEvent[]>([])
const displayedEvents = computed(() => events.value.map(event => ({ ...event, text: jobEventText(messages[props.locale], event, moduleTitles.value) })))
// Module display names for the log. Without them the log shows Module IDs.
const moduleTitles = ref<ReadonlyMap<string, string>>(new Map())
watch(() => [selected.value?.workspace_id, selected.value?.id, props.locale] as const, async ([workspace, job, locale], _previous, onCleanup) => {
  let stale = false
  onCleanup(() => { stale = true })
  moduleTitles.value = new Map()
  if (!workspace || !job || workspace === "host:setup") return
  try {
    const { data } = await getWorkspaceModules(workspace, locale)
    if (!stale) moduleTitles.value = new Map(data.modules.map((module) => [module.name, moduleTitle(module)]))
  } catch {
    // The names are optional; the job itself reports its own errors.
  }
})
const shownJobs = computed(() => jobs.value.filter((job) => {
  if (statusFilter.value === "active") return !terminalJobStatus(job.status)
  if (statusFilter.value === "failed") return job.status === "failed" || job.status === "interrupted"
  if (statusFilter.value === "succeeded") return job.status === "succeeded"
  return true
}))
let followGeneration = 0
let eventStream: { close(): void } | null = null
let detailRefreshRunning = false
let detailRefreshQueued = false

function showError(error: unknown): void {
  errorCode.value = error instanceof APIProblemError ? error.code : "request_failed"
}

function closeEventStream(): void {
  eventStream?.close()
  eventStream = null
}

async function refreshJobDetail(jobID: string, generation: number): Promise<boolean> {
  const response = await getJob(jobID)
  if (generation !== followGeneration) return false
  selected.value = response.job
  jobs.value = replaceJobSummary(jobs.value, response.job)
  const terminal = terminalJobStatus(response.job.status)
  if (terminal) {
    followingJobID.value = null
  }
  return terminal
}

async function queueJobDetailRefresh(jobID: string, generation: number): Promise<void> {
  if (detailRefreshRunning) {
    detailRefreshQueued = true
    return
  }
  detailRefreshRunning = true
  try {
    do {
      detailRefreshQueued = false
      await refreshJobDetail(jobID, generation)
    } while (detailRefreshQueued && generation === followGeneration)
  } catch (error) {
    if (generation === followGeneration) showError(error)
  } finally {
    detailRefreshRunning = false
  }
}

async function followJob(jobID: string, generation: number): Promise<void> {
  followingJobID.value = jobID
  events.value = []
  try {
    const replay = await refreshJobDetail(jobID, generation)
    if (generation !== followGeneration) return
    eventStream = openJobEventStream(jobID, {
      onEvent(event: JobEvent) {
        if (generation !== followGeneration) return
        events.value = appendVisibleJobEvent(events.value, event)
        if (!replay && followingJobID.value !== null) void queueJobDetailRefresh(jobID, generation)
      },
      onProblem(code: string) {
        if (generation !== followGeneration) return
        // The event stream re-authorizes at every batch boundary but never
        // goes through the fetch client, so a session that ends while a job is
        // being followed is reported here instead.
        if (code === "unauthenticated") reportSession({ kind: "unauthenticated" })
        errorCode.value = code
        followingJobID.value = null
        closeEventStream()
      },
      onDisconnect() {
        if (generation !== followGeneration) return
        if (replay || followingJobID.value === null) closeEventStream()
        else void queueJobDetailRefresh(jobID, generation)
      },
    })
  } catch (error) {
    if (generation === followGeneration) {
      followingJobID.value = null
      showError(error)
    }
  }
}

async function reloadJobs(): Promise<void> {
  const generation = ++followGeneration
  closeEventStream()
  activity.value = "load"
  errorCode.value = null
  selected.value = null
  followingJobID.value = null
  try {
    const response = await listJobs()
    if (generation !== followGeneration) return
    available.value = true
    jobs.value = response.items
    nextCursor.value = response.next_cursor
    activity.value = null
    const jobID = restoredJobID(response.items)
    if (jobID !== null) await followJob(jobID, generation)
  } catch (error) {
    if (generation === followGeneration) {
      if (error instanceof APIProblemError && error.code === "unauthenticated") {
        available.value = false
        jobs.value = []
        nextCursor.value = null
      } else {
        available.value = true
        showError(error)
      }
    }
  } finally {
    if (generation === followGeneration && activity.value === "load") activity.value = null
  }
}

async function loadMore(): Promise<void> {
  if (activity.value !== null || nextCursor.value === null) return
  activity.value = "more"
  errorCode.value = null
  try {
    const response = await listJobs(25, nextCursor.value)
    const seen = new Set(jobs.value.map((job) => job.id))
    jobs.value = [...jobs.value, ...response.items.filter((job) => !seen.has(job.id))]
    nextCursor.value = response.next_cursor
  } catch (error) {
    showError(error)
  } finally {
    activity.value = null
  }
}

// The job list is an accordion: opening a job shows its details right under
// it and closes the one open before; closing it stops following.
function toggleJob(value: string | number | (string | number)[]): void {
  const jobID = Array.isArray(value) ? value[0] : value
  if (typeof jobID !== "string" || jobID === "") {
    followGeneration += 1
    closeEventStream()
    selected.value = null
    followingJobID.value = null
    return
  }
  void selectJob(jobID)
}

async function selectJob(jobID: string): Promise<void> {
  if (followingJobID.value === jobID) return
  const generation = ++followGeneration
  closeEventStream()
  errorCode.value = null
  await followJob(jobID, generation)
}

watch(() => props.refreshRevision, reloadJobs)
onMounted(reloadJobs)
onBeforeUnmount(() => {
  followGeneration += 1
  closeEventStream()
})
</script>

<template>
  <section v-if="available" class="config-card job-drawer" aria-live="polite">
    <div class="config-heading">
      <div>
        <h2>{{ messages[locale].jobsTitle }}</h2>
        <p>{{ messages[locale].jobsHelp }}</p>
      </div>
      <ElButton :disabled="activity !== null" @click="reloadJobs">{{ messages[locale].jobsReload }}</ElButton>
    </div>

    <ElAlert v-if="errorCode" type="error" :title="messages[locale].errorTitle" :description="problemMessage(locale, errorCode)" :closable="false" show-icon role="alert" />
    <ElRadioGroup v-if="filter !== undefined" v-model="statusFilter" size="small" :aria-label="messages[locale].jobsFilter">
      <ElRadioButton v-for="choice in statusFilters" :key="choice" :value="choice">{{ messages[locale][`jobsFilter_${choice}`] }}</ElRadioButton>
    </ElRadioGroup>

    <SkeletonList v-if="activity === 'load' && jobs.length === 0" :label="messages[locale].jobsLoading" />
    <EmptyState v-else-if="shownJobs.length === 0" :title="jobs.length === 0 ? messages[locale].jobsEmpty : messages[locale].searchNoMatch" :help="jobs.length === 0 ? messages[locale].jobsEmptyHelp : undefined" />

    <ElCollapse v-else class="job-list" accordion :model-value="selected?.id ?? ''" @update:model-value="toggleJob">
      <ElCollapseItem v-for="job in shownJobs" :key="job.id" :name="job.id" :data-job="job.id">
        <template #title>
          <div class="job-summary" :aria-current="selected?.id === job.id ? 'true' : undefined">
            <span><strong>{{ jobKindLabel(messages[locale], job.kind) }}</strong> · {{ jobWorkspaceLabel(messages[locale], job.workspace_id) }}</span>
            <span><StatusBadge job :state="job.status" :text="messages[locale]" /> · <template v-if="jobProgressText(messages[locale], job)">{{ jobProgressText(messages[locale], job) }} · </template><time :datetime="job.created_at">{{ formatDateTime(locale, job.created_at) }}</time></span>
          </div>
        </template>
        <div v-if="selected?.id === job.id" class="job-status" role="status">
          <ElDescriptions :column="2" size="small" border>
            <ElDescriptionsItem :label="messages[locale].jobID"><code>{{ selected.id }}</code></ElDescriptionsItem>
            <ElDescriptionsItem :label="messages[locale].jobStatus"><StatusBadge job :state="selected.status" :text="messages[locale]" /></ElDescriptionsItem>
            <ElDescriptionsItem :label="messages[locale].jobProgress">{{ jobProgressText(messages[locale], selected, events, moduleTitles) || "—" }}</ElDescriptionsItem>
            <ElDescriptionsItem :label="messages[locale].jobWorkspace">{{ jobWorkspaceLabel(messages[locale], selected.workspace_id) }}</ElDescriptionsItem>
          </ElDescriptions>
          <p v-if="followingJobID === selected.id" class="muted">{{ messages[locale].followingJob }}</p>
          <ElAlert v-if="selected.error" type="error" :title="messages[locale].jobError" :description="jobFailureMessage(locale, selected.error)" :closable="false" show-icon />
          <ElAlert v-if="selected.needs_compensation_check" type="warning" :title="messages[locale].jobCompensation" :closable="false" show-icon />
          <div v-if="selected.warnings.length" class="job-warnings">
            <strong>{{ messages[locale].jobWarnings }}</strong>
            <ul><li v-for="warning in selected.warnings" :key="warning">{{ warning }}</li></ul>
          </div>
          <div v-if="events.length" class="job-warnings">
            <strong>{{ messages[locale].jobEvents }}</strong>
            <ol>
              <li v-for="event in displayedEvents" :key="event.id">
                <time :datetime="event.timestamp">{{ formatDateTime(locale, event.timestamp) }}</time>{{ " · " }}
                <span class="job-event-text">{{ event.text }}</span>
              </li>
            </ol>
          </div>
        </div>
      </ElCollapseItem>
    </ElCollapse>

    <ElButton v-if="nextCursor !== null" :loading="activity === 'more'" :disabled="activity !== null" @click="loadMore">
      {{ activity === "more" ? messages[locale].jobsLoading : messages[locale].jobsLoadMore }}
    </ElButton>
  </section>
</template>

<style scoped>
.job-list {
  border-top: 1px solid var(--border-subtle);
}

.job-summary {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.25rem 1rem;
  line-height: 1.4;
  padding: 0.35rem 0;
}

.job-list :deep(.el-collapse-item__header) {
  height: auto;
  min-height: 3rem;
}

.job-status {
  display: grid;
  gap: 0.75rem;
}

.job-status p {
  margin: 0;
}
</style>
