<script setup lang="ts">
// REQUIREMENTS: TEMP-R-038 TEMP-R-041 CONSOLE-R-117 CONSOLEUX-R-018 CONSOLEUX-R-019
import { computed, onBeforeUnmount, ref, watch } from "vue"
import { issueDeploymentStepUp, newIdempotencyKey } from "../api/deployment"
import { executeWorkspaceRollback, previewWorkspaceRollback } from "../api/lifecycle"
import { APIProblemError, problemMessage } from "../api/problems"
import type { components } from "../api/schema"
import ConfirmDialog from "../components/ConfirmDialog.vue"
import StepUpDialog from "../components/StepUpDialog.vue"
import { messages, type Locale } from "../i18n/messages"
import TempSwitchNotice from "./TempSwitchNotice.vue"

// The deployment history list picks the target; this dialog opens at once,
// reads the impact and submits the rollback once it is confirmed. It stays
// mounted while closed so that focus can return to the button that opened it.
const props = defineProps<{
  workspace: string
  // Empty while no preview is open.
  target: string
  csrf: string
  locale: Locale
  localAuthentication: boolean
  // Another deployment operation of this page is still running.
  blocked: boolean
}>()
const emit = defineEmits<{ jobCreated: [jobID: string]; close: [] }>()
const preview = ref<components["schemas"]["RollbackPreview"] | null>(null)
const busy = ref(false)
const submitting = ref(false)
const stepUpOpen = ref(false)
const reload = ref(0)
const errorCode = ref<string | null>(null)
let idempotencyKey = ""
const text = computed(() => messages[props.locale])
const errorText = computed(() => errorCode.value === null ? "" : problemMessage(props.locale, errorCode.value))
const stepUpAction = computed(() => preview.value === null ? "" : text.value.rollbackStepUpAction
  .replace("{v}", preview.value.target_deployment).replace("{active}", preview.value.active_deployment))

function showError(error: unknown): void {
  errorCode.value = error instanceof APIProblemError ? error.code : "request_failed"
}

function reset(): void {
  preview.value = null
  stepUpOpen.value = false
}

watch([() => props.workspace, () => props.target.trim(), reload], async ([workspace, deployment], _, onCleanup) => {
  reset()
  errorCode.value = null
  busy.value = false
  submitting.value = false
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
    idempotencyKey = newIdempotencyKey()
  } catch (error) {
    if (current) showError(error)
  } finally {
    if (current) busy.value = false
  }
}, { immediate: true })

// Previewing changes nothing, so only a confirmed rollback asks for the
// password (CONSOLE-R-117), on top of this dialog. A canceled or wrong
// password keeps the preview.
function confirmRollback(): void {
  if (preview.value === null || props.blocked) return
  errorCode.value = null
  if (props.localAuthentication) stepUpOpen.value = true
  else void rollback()
}

function cancelStepUp(): void {
  stepUpOpen.value = false
  errorCode.value = null
}

async function rollback(password?: string): Promise<void> {
  const reviewed = preview.value
  if (reviewed === null || submitting.value) return
  const workspace = props.workspace
  submitting.value = true
  errorCode.value = null
  let proof = ""
  try {
    proof = (await issueDeploymentStepUp(workspace, password, props.csrf, reviewed.target_deployment, "deployment.rollback")).proof
  } catch (error) {
    if (preview.value !== reviewed) return
    submitting.value = false
    if (password === undefined || stepUpOpen.value) showError(error)
    return
  }
  // Leaving this preview cancels the rollback, and so does closing the dialog
  // while the password is being checked.
  if (preview.value !== reviewed) return
  if (password !== undefined && !stepUpOpen.value) {
    submitting.value = false
    return
  }
  stepUpOpen.value = false
  try {
    const response = await executeWorkspaceRollback(workspace, reviewed, proof, props.csrf, idempotencyKey)
    emit("jobCreated", response.job.id)
  } catch (error) {
    if (preview.value !== reviewed) return
    showError(error)
    // The proof was issued a moment ago for the current impact, so a mismatch
    // means the impact changed after it was reviewed.
    if (errorCode.value === "step_up_invalid") errorCode.value = "rollback_preview_changed"
    if (errorCode.value === "rollback_preview_changed") reset()
  }
  submitting.value = false
}

onBeforeUnmount(reset)
</script>

<template>
  <ConfirmDialog
    :open="target !== ''"
    :title="text.rollbackPreviewTitle"
    :help="preview ? text.rollbackConfirmHelp.replace('{v}', preview.target_deployment) : text.rollbackPreviewHelp"
    :impact-label="text.rollbackImpact"
    :impact="preview?.guarded_changes ?? []"
    :typed-name="preview ? workspace : undefined"
    :typed-name-label="text.typedNameLabel"
    :confirm-label="text.jobKind_deployment_rollback"
    :cancel-label="text.cancel"
    :disabled="!preview || blocked"
    :busy="submitting"
    danger
    @confirm="confirmRollback"
    @cancel="emit('close')"
  >
    <p v-if="busy" class="muted" role="status" data-rollback-loading>{{ text.working }}</p>
    <p v-if="errorCode && !stepUpOpen" class="error-message" role="alert">
      {{ errorText }}
      <button v-if="!preview && !busy" type="button" class="secondary-button" data-rollback-retry @click="reload += 1">{{ text.rollbackPreviewAction }}</button>
    </p>
    <template v-if="preview">
      <p data-rollback-preview>{{ text.rollbackTarget }}: <code>{{ preview.target_deployment }}</code></p>
      <p>{{ text.lifecycleDeployment }} <code>{{ preview.active_deployment }}</code></p>
      <TempSwitchNotice :plan="preview.temp_switch" :locale="locale" />
    </template>
  </ConfirmDialog>
  <StepUpDialog
    :open="stepUpOpen"
    :title="text.jobKind_deployment_rollback"
    :action="stepUpAction"
    :help="text.stepUpDialogHelp"
    :password-label="text.stepUpPassword"
    :confirm-label="text.jobKind_deployment_rollback"
    :cancel-label="text.cancel"
    :busy="submitting"
    :error="stepUpOpen && errorCode ? errorText : ''"
    @submit="rollback"
    @cancel="cancelStepUp"
  />
</template>
