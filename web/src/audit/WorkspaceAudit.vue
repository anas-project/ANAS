<script setup lang="ts">
// REQUIREMENTS: CONSOLE-R-128 CONSOLE-R-152 CONSOLE-R-153 CONSOLE-R-156 CONSOLE-R-180 CONSOLEUX-R-021 CONSOLEUX-R-029
import { computed, onMounted, reactive, ref } from "vue"

import { listAuditEvents, type AuditFilter } from "../api/audit"
import EmptyState from "../components/EmptyState.vue"
import SkeletonList from "../components/SkeletonList.vue"
import StatusBadge from "../components/StatusBadge.vue"
import { APIProblemError, problemMessage } from "../api/problems"
import { formatDateTime } from "../i18n/format"
import { messages, type Locale } from "../i18n/messages"
import { appendAuditPage, auditActorLabel, auditDateRange, auditEventLabel, auditOutcome, auditOutcomeChoices, auditOutcomeFilter, nextAuditCursor, type VisibleAuditEvent } from "./model"

const props = defineProps<{
  locale: Locale
  apiVersion: string
  cliVersion: string
}>()

const pageSize = 50
const events = ref<VisibleAuditEvent[]>([])
const text = computed(() => messages[props.locale])
const rows = computed(() => events.value.map((event) => {
  const outcome = auditOutcome(text.value, event.outcome)
  return {
    event,
    eventLabel: auditEventLabel(text.value, event),
    actorLabel: auditActorLabel(text.value, event.actor),
    outcome,
    outcomeText: outcome.label === null ? text.value : { ...text.value, [`state_${outcome.state}`]: outcome.label },
  }
}))
const cursor = ref<string | null>(null)
const activity = ref<"load" | "more" | null>(null)
const loaded = ref(false)
const errorCode = ref<string | null>(null)
// The form is edited freely; `applied` is what the shown pages were read with,
// so "load more" continues the same filtered sequence.
const form = reactive({ from: "", to: "", actor: "", type: "", outcome: "" })
const applied = ref<AuditFilter>({})
const filtered = computed(() => Object.keys(applied.value).length > 0)
const actionPrefixes = ["local_owner.", "workspace.config.", "deployment.", "module.", "snapshot.", "backup.", "local_admin.", "host_action.", "console."]

function showError(error: unknown): void {
  errorCode.value = error instanceof APIProblemError ? error.code : "request_failed"
}

async function load(mode: "load" | "more"): Promise<void> {
  if (activity.value !== null) return
  activity.value = mode
  errorCode.value = null
  try {
    const page = await listAuditEvents(pageSize, mode === "more" ? (cursor.value ?? undefined) : undefined, applied.value)
    events.value = mode === "more" ? appendAuditPage(events.value, page.items) : appendAuditPage([], page.items)
    cursor.value = nextAuditCursor(page.next_cursor)
    loaded.value = true
  } catch (error) {
    showError(error)
  } finally {
    activity.value = null
  }
}

function applyFilter(): void {
  const next: AuditFilter = { ...auditDateRange(form.from, form.to) }
  if (form.actor.trim()) next.actor = form.actor.trim()
  if (form.type.trim()) next.type = form.type.trim()
  if (form.outcome) next.outcome = auditOutcomeFilter(form.outcome)
  applied.value = next
  cursor.value = null
  void load("load")
}

function clearFilter(): void {
  Object.assign(form, { from: "", to: "", actor: "", type: "", outcome: "" })
  applyFilter()
}

onMounted(() => {
  void load("load")
})
</script>

<template>
  <section class="config-card" aria-labelledby="audit-title" aria-live="polite">
    <div class="config-heading">
      <div>
        <p class="eyebrow">{{ messages[props.locale].auditEyebrow }}</p>
        <h2 id="audit-title">{{ messages[props.locale].auditTitle }}</h2>
        <p>{{ messages[props.locale].auditHelp }}</p>
      </div>
      <button type="button" class="secondary-button" :disabled="activity !== null" @click="load('load')">
        {{ messages[props.locale].auditReload }}
      </button>
    </div>

    <p v-if="errorCode" class="error-message" role="alert">
      <strong>{{ messages[props.locale].errorTitle }}</strong> {{ problemMessage(props.locale, errorCode) }}
    </p>
    <form class="filter-bar" :aria-label="messages[props.locale].auditFilter" @submit.prevent="applyFilter">
      <label class="field"><span>{{ messages[props.locale].auditFrom }}</span><input v-model="form.from" type="date" /></label>
      <label class="field"><span>{{ messages[props.locale].auditTo }}</span><input v-model="form.to" type="date" /></label>
      <label class="field"><span>{{ messages[props.locale].auditActor }}</span><input v-model="form.actor" type="search" autocomplete="off" /></label>
      <label class="field">
        <span>{{ messages[props.locale].auditType }}</span>
        <input v-model="form.type" type="search" list="audit-action-prefixes" autocomplete="off" />
        <datalist id="audit-action-prefixes"><option v-for="prefix in actionPrefixes" :key="prefix" :value="prefix" /></datalist>
      </label>
      <label class="field">
        <span>{{ messages[props.locale].auditOutcome }}</span>
        <select v-model="form.outcome">
          <option value="">{{ messages[props.locale].filterAll }}</option>
          <option v-for="outcome in auditOutcomeChoices" :key="outcome" :value="outcome">{{ (messages[props.locale] as Record<string, string>)[`state_${outcome}`] ?? outcome }}</option>
        </select>
      </label>
      <div class="filter-actions">
        <button type="submit" class="primary-button" :disabled="activity !== null">{{ messages[props.locale].filterApply }}</button>
        <button v-if="filtered" type="button" class="text-button" :disabled="activity !== null" @click="clearFilter">{{ messages[props.locale].filterClear }}</button>
      </div>
    </form>

    <SkeletonList v-if="activity === 'load'" :label="messages[props.locale].auditLoading" :rows="5" />
    <EmptyState
      v-else-if="loaded && events.length === 0"
      :title="filtered ? messages[props.locale].searchNoMatch : messages[props.locale].auditEmpty"
      :help="filtered ? messages[props.locale].auditFilterEmptyHelp : undefined"
    />

    <div v-else-if="events.length" class="audit-scroll">
      <table class="audit-table audit-journal">
        <thead>
          <tr>
            <th scope="col">{{ messages[props.locale].auditSequence }}</th>
            <th scope="col">{{ messages[props.locale].auditTimestamp }}</th>
            <th scope="col">{{ messages[props.locale].auditType }}</th>
            <th scope="col">{{ messages[props.locale].auditActor }}</th>
            <th scope="col">{{ messages[props.locale].auditWorkspace }}</th>
            <th scope="col">{{ messages[props.locale].auditOutcome }}</th>
            <th scope="col">{{ messages[props.locale].auditDetails }}</th>
          </tr>
        </thead>
        <tbody>
          <!-- Every cell is interpolated, never rendered as raw markup:
               journal text stays untrusted even after the writer redacts it. -->
          <tr v-for="{ event, eventLabel, actorLabel, outcome, outcomeText } in rows" :key="event.sequence">
            <td>{{ event.sequence }}</td>
            <td><time :datetime="event.timestamp">{{ formatDateTime(props.locale, event.timestamp) }}</time></td>
            <td><template v-if="eventLabel">{{ eventLabel }}</template><code :class="{ 'audit-raw': eventLabel }" :title="event.type">{{ event.type }}</code></td>
            <td><template v-if="actorLabel">{{ actorLabel }}<code class="audit-raw" :title="event.actor">{{ event.actor }}</code></template><template v-else>{{ event.actor }}</template></td>
            <td>{{ event.workspace }}</td>
            <td>
              <template v-if="event.outcome !== '—'"><StatusBadge :state="outcome.state" :text="outcomeText" /><code v-if="outcome.raw" class="audit-raw" :title="outcome.raw">{{ outcome.raw }}</code></template>
              <template v-else>—</template>
            </td>
            <td class="audit-details">
              <ul v-if="event.details.length" class="audit-chips">
                <li v-for="detail in event.details" :key="detail.key" :title="`${detail.key}: ${detail.value}`"><span>{{ detail.key }}</span> <code>{{ detail.value }}</code></li>
              </ul>
              <span v-if="event.redacted" class="audit-redacted">{{ text.auditRedacted.replace("{n}", String(event.redacted)) }}</span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <button
      v-if="cursor !== null"
      type="button"
      class="secondary-button"
      :disabled="activity !== null"
      @click="load('more')"
    >
      {{ activity === "more" ? messages[props.locale].auditLoading : messages[props.locale].auditLoadMore }}
    </button>

    <p class="muted" data-audit-versions>{{ text.auditAPIVersion }} <code>{{ props.apiVersion }}</code> · {{ text.auditCLIVersion }} <code>{{ props.cliVersion }}</code></p>
  </section>
</template>
