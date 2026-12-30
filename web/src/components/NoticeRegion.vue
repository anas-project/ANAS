<script setup lang="ts">
// REQUIREMENTS: CONSOLEUX-R-016
import { computed } from "vue"

import { dismissNotice, notices } from "../shell/notify"
import { ElAlert } from "../ui"

// The shell shows this twice: in the corner, and docked in the page flow for
// failures that have left the corner.
const props = defineProps<{ dismissLabel: string; docked?: boolean }>()
const shown = computed(() => notices.filter((notice) => (notice.docked ?? false) === props.docked))

const types = { error: "error", success: "success", info: "info" } as const
</script>

<template>
  <div :class="docked ? 'docked-notices' : 'notice-region'" :aria-live="docked ? 'off' : 'polite'">
    <ElAlert
      v-for="notice in shown"
      :key="notice.id"
      :class="['notice', notice.kind]"
      :type="types[notice.kind]"
      :title="notice.text"
      :role="docked ? undefined : notice.kind === 'error' ? 'alert' : 'status'"
      :aria-label="notice.text"
      show-icon
      @close="dismissNotice(notice.id)"
    >
      <code v-if="notice.detail">{{ notice.detail }}</code>
    </ElAlert>
  </div>
</template>
