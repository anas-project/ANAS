<script setup lang="ts">
// REQUIREMENTS: CONSOLEUX-R-004
import { computed } from "vue"
import type { components } from "../api/schema"
import { messages, type Locale } from "../i18n/messages"
import { formatDateTime } from "../i18n/format"
import StatusBadge from "../components/StatusBadge.vue"

type Entry = components["schemas"]["ContainerEvent"]
const props = defineProps<{ events: Entry[] | undefined; locale: Locale; compact?: boolean }>()
const text = computed(() => messages[props.locale])
const entries = computed(() => (props.events ?? []).filter(e =>
  !props.compact || (e.state !== "running" && e.state !== "completed") || e.health === "unhealthy" || e.health === "starting"))
</script>

<template>
  <div v-if="entries.length" :class="compact ? 'row-sub' : 'detail-panel'">
    <h3 v-if="!compact">{{ text.containerStatus }}</h3>
    <div v-for="(e,i) in entries" :key="i" class="container-entry">
      <strong>{{ e.service }}</strong>
      <span v-if="e.state === 'completed'">{{ text.containerDone }}</span>
      <strong v-else-if="e.state === 'restarting'">{{ text.containerRestarting }}</strong>
      <StatusBadge v-else :state="e.state === 'exited' ? 'stopped' : e.state" :text="text" />
      <StatusBadge v-if="e.health" :state="e.health" :text="text" />
      <span v-if="e.exit_code != null">{{ text.containerExit }} {{ e.exit_code }}</span>
      <strong v-if="e.oom_killed">{{ text.containerOOM }}</strong>
      <span v-if="e.restarts">{{ text.containerRestarts }} {{ e.restarts }}</span>
      <template v-if="!compact">
        <span v-if="e.started_at">{{ text.containerStarted }} {{ formatDateTime(locale, e.started_at) }}</span>
        <span v-if="e.finished_at">{{ text.containerEnded }} {{ formatDateTime(locale, e.finished_at) }}</span>
      </template>
    </div>
  </div>
</template>

<style scoped>
.container-entry { display: flex; flex-wrap: wrap; align-items: center; gap: .4rem .75rem; overflow-wrap: anywhere; padding-block: .5rem; }
.container-entry strong { min-width: 0; }
</style>
