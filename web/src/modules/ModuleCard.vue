<script setup lang="ts">
// REQUIREMENTS: CONSOLEUX-R-053 CONSOLEUX-R-059
// One Module on the selection page and in the provider chooser: icon, name,
// summary, what it needs and what it provides. The card is one toggle button.
import { ref } from "vue"

import { moduleCardSummary, moduleCardTitle, type ModuleState } from "./selection"

const props = defineProps<{
  module: ModuleState
  workspace: string
  selected: boolean
  locked: boolean
  disabled: boolean
  // Plain-language lines under the summary (dependencies, who needs it).
  notes: string[]
  // Short tags such as "needs single sign-on".
  badges: { text: string; tone: "need" | "provide" }[]
}>()
const emit = defineEmits<{ toggle: [] }>()

const broken = ref(false)

function iconURL(): string {
  return `/api/v1/workspaces/${encodeURIComponent(props.workspace)}/modules/${encodeURIComponent(props.module.name)}/icon`
}

function initial(): string {
  return moduleCardTitle(props.module).trim().charAt(0).toUpperCase() || "?"
}
</script>

<template>
  <button
    type="button"
    :class="['module-card', { selected, locked, unavailable: disabled }]"
    :aria-pressed="selected"
    :aria-disabled="locked || disabled"
    :data-module-card="module.name"
    @click="emit('toggle')"
  >
    <span class="module-card-icon" aria-hidden="true">
      <img v-if="module.has_icon && !broken" :src="iconURL()" alt="" loading="lazy" @error="broken = true" />
      <span v-else class="module-card-initial">{{ initial() }}</span>
    </span>
    <span class="module-card-body">
      <span class="module-card-title">
        <strong>{{ moduleCardTitle(module) }}</strong>
        <code>{{ module.name }}</code>
      </span>
      <span v-if="moduleCardSummary(module)" class="module-card-summary">{{ moduleCardSummary(module) }}</span>
      <span v-if="badges.length > 0" class="module-card-badges">
        <span v-for="badge in badges" :key="badge.text" :class="['badge', `badge-${badge.tone}`]">{{ badge.text }}</span>
      </span>
      <span v-for="note in notes" :key="note" class="module-card-meta">{{ note }}</span>
    </span>
    <span class="module-card-check" aria-hidden="true">{{ selected ? "✓" : "" }}</span>
  </button>
</template>
