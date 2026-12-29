<script setup lang="ts">
// REQUIREMENTS: CONSOLE-R-034 CONSOLE-R-054 CONSOLE-R-124 CONSOLEUX-R-017
// Start, stop and restart one Module. The server previews the real chain of
// affected Modules (dependants follow a stop); the confirmation lists it, and
// execution is bound to that preview's deployment and digest.
import { computed, ref } from "vue"

import { newIdempotencyKey } from "../api/deployment"
import { executeModuleLifecycle, previewModuleLifecycle } from "../api/lifecycle"
import { APIProblemError, problemMessage } from "../api/problems"
import type { components } from "../api/schema"
import ConfirmDialog from "../components/ConfirmDialog.vue"
import { messages, type Locale } from "../i18n/messages"
import { moduleTitle } from "./model"

type LifecyclePreview = components["schemas"]["LifecyclePreviewResponse"]
type LifecycleAction = components["schemas"]["LifecyclePreview"]["action"]
type ModuleState = components["schemas"]["ModuleState"]

const props = defineProps<{
  workspaceId: string
  csrf: string
  locale: Locale
  module: ModuleState
}>()
const emit = defineEmits<{ jobCreated: [jobID: string] }>()

const preview = ref<LifecyclePreview | null>(null)
const busy = ref(false)
const errorCode = ref<string | null>(null)
const text = computed(() => messages[props.locale])

const actions = computed<LifecycleAction[]>(() => {
  if (props.module.deployed_release === null) return []
  if (props.module.runtime === "running") return ["restart", "stop"]
  if (props.module.runtime === "stopped") return ["start"]
  return ["start", "restart", "stop"]
})

function label(action: LifecycleAction): string {
  if (action === "start") return text.value.lifecycleStart
  if (action === "stop") return text.value.lifecycleStop
  return text.value.lifecycleRestart
}

async function ask(action: LifecycleAction): Promise<void> {
  if (busy.value) return
  busy.value = true
  errorCode.value = null
  try {
    const response = await previewModuleLifecycle(props.workspaceId, action, [props.module.name], props.csrf)
    if (response.workspace_id !== props.workspaceId || response.preview.action !== action) {
      throw new APIProblemError({ code: "lifecycle_response_invalid" })
    }
    preview.value = response
  } catch (error) {
    errorCode.value = error instanceof APIProblemError ? error.code : "request_failed"
  } finally {
    busy.value = false
  }
}

async function confirm(): Promise<void> {
  const current = preview.value
  if (current === null || busy.value) return
  busy.value = true
  preview.value = null
  try {
    const response = await executeModuleLifecycle(
      props.workspaceId,
      current.preview.action,
      {
        modules: [...current.preview.requested_modules],
        expected_deployment_id: current.preview.deployment_id,
        expected_digest: current.preview.digest,
        confirmed_modules: [...current.preview.affected_modules],
      },
      props.csrf,
      newIdempotencyKey(),
    )
    emit("jobCreated", response.job.id)
  } catch (error) {
    errorCode.value = error instanceof APIProblemError ? error.code : "request_failed"
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <!-- The caller's own controls for the Module share this one row. -->
  <div class="row-actions">
    <slot name="before" />
    <button
      v-for="action in actions"
      :key="action"
      type="button"
      class="secondary-button button-small"
      :class="{ 'button-danger': action === 'stop' }"
      :disabled="busy"
      @click="ask(action)"
    >{{ label(action) }}</button>
    <slot />
    <p v-if="errorCode" class="inline-error" role="alert">{{ problemMessage(locale, errorCode) }}</p>
    <ConfirmDialog
      :open="preview !== null"
      :title="preview ? `${label(preview.preview.action)} · ${moduleTitle(module)}` : ''"
      :help="text.lifecycleDialogHelp"
      :impact-label="text.lifecycleActualChain"
      :impact="preview?.preview.affected_modules ?? []"
      :confirm-label="preview ? label(preview.preview.action) : ''"
      :cancel-label="text.cancel"
      :danger="preview?.preview.action === 'stop'"
      @confirm="confirm"
      @cancel="preview = null"
    />
  </div>
</template>
