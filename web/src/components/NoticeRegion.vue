<script setup lang="ts">
// REQUIREMENTS: CONSOLEUX-R-016
import { dismissNotice, notices } from "../shell/notify"
import { ElAlert } from "../ui"

defineProps<{ dismissLabel: string }>()

const types = { error: "error", success: "success", info: "info" } as const
</script>

<template>
  <div class="notice-region" aria-live="polite">
    <ElAlert
      v-for="notice in notices"
      :key="notice.id"
      :class="['notice', notice.kind]"
      :type="types[notice.kind]"
      :title="notice.text"
      :role="notice.kind === 'error' ? 'alert' : 'status'"
      :aria-label="notice.text"
      show-icon
      @close="dismissNotice(notice.id)"
    >
      <code v-if="notice.detail">{{ notice.detail }}</code>
    </ElAlert>
  </div>
</template>
