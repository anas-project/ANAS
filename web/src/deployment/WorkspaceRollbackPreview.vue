<script setup lang="ts">
// REQUIREMENTS: TEMP-R-038 TEMP-R-041
import { computed, ref, watch } from "vue"
import { previewWorkspaceRollback } from "../api/lifecycle"
import { APIProblemError, problemMessage } from "../api/problems"
import type { components } from "../api/schema"
import { messages, type Locale } from "../i18n/messages"
import TempSwitchNotice from "./TempSwitchNotice.vue"

// The deployment history list picks the target; this panel previews it.
const props = defineProps<{ workspace: string; target: string; csrf: string; locale: Locale }>()
const preview = ref<components["schemas"]["RollbackPreview"] | null>(null)
const busy = ref(false)
const errorCode = ref<string | null>(null)
const text = computed(() => messages[props.locale])
const errorText = computed(() => errorCode.value === null ? "" : problemMessage(props.locale, errorCode.value))

watch([() => props.workspace, () => props.target.trim()], async ([workspace, deployment], _, onCleanup) => {
  preview.value = null
  errorCode.value = null
  busy.value = false
  if (!workspace || !deployment) return

  // A newer selection owns the result, including its loading and error states.
  let current = true
  onCleanup(() => { current = false })
  busy.value = true
  try {
    const response = await previewWorkspaceRollback(workspace, deployment, props.csrf)
    if (!current) return
    if (response.workspace_id !== workspace || response.preview.target_deployment !== deployment) {
      throw new APIProblemError({ code: "rollback_response_invalid" })
    }
    preview.value = response.preview
  } catch (error) {
    if (current) errorCode.value = error instanceof APIProblemError ? error.code : "request_failed"
  } finally {
    if (current) busy.value = false
  }
}, { immediate: true })
</script>

<template>
  <section class="plan-preview" data-rollback-preview>
    <h3>{{ text.rollbackPreviewTitle }}</h3>
    <p>{{ text.rollbackPreviewHelp }}</p>
    <p v-if="busy" class="muted">{{ text.working }}</p>
    <p v-if="errorCode" class="error-message" role="alert">{{ errorText }}</p>
    <div v-if="preview">
      <p>{{ text.lifecycleDeployment }} <code>{{ preview.active_deployment }}</code></p>
      <p>{{ text.rollbackTarget }}: <code>{{ preview.target_deployment }}</code></p>
      <TempSwitchNotice :plan="preview.temp_switch" :locale="locale" />
      <ul v-if="preview.guarded_changes.length" class="compact-list">
        <li v-for="change in preview.guarded_changes" :key="change">{{ change }}</li>
      </ul>
    </div>
  </section>
</template>
