<script setup lang="ts">
// REQUIREMENTS: CONSOLE-R-034 CONSOLE-R-054 CONSOLE-R-124
import TemporaryStorageStatus from "./TemporaryStorageStatus.vue"
import { computed, onMounted, ref, watch, toRef } from "vue"

import {
  executeModuleLifecycle,
  getWorkspaceRuntime,
  previewModuleLifecycle,
} from "../api/lifecycle"
import { newIdempotencyKey } from "../api/deployment"
import { APIProblemError, problemMessage } from "../api/problems"
import type { components } from "../api/schema"
import { messages, type Locale } from "../i18n/messages"
import { moduleTitleOf } from "../modules/model"

type LifecyclePreview = components["schemas"]["LifecyclePreviewResponse"]
type LifecycleAction = components["schemas"]["LifecyclePreview"]["action"]

const props = defineProps<{
  workspaceId: string
  csrf: string
  locale: Locale
  // The page's Module list, for the names shown beside the keys.
  modules?: components["schemas"]["ModuleState"][]
}>()
const emit = defineEmits<{ jobCreated: [jobID: string] }>()

const selectedWorkspace = toRef(props, "workspaceId")
const action = ref<LifecycleAction>("restart")
const availableModules = ref<string[]>([])
const runtimeModules = ref<components["schemas"]["ModuleRuntimeStatus"][]>([])
const loadingStatus = ref(false)
const selectedModules = ref<string[]>([])
const preview = ref<LifecyclePreview | null>(null)
const queuedJobID = ref("")
const busy = ref(false)
const errorCode = ref<string | null>(null)
let statusRequest = 0

const text = computed(() => messages[props.locale])
const errorText = computed(() => errorCode.value === null ? "" : problemMessage(props.locale, errorCode.value))
const canPreview = computed(() => selectedWorkspace.value !== "" && !busy.value)
const canExecute = computed(() => preview.value !== null && !busy.value)

function title(module: string): string {
  return moduleTitleOf(module, props.modules ?? [])
}

function invalidatePreview(): void {
  preview.value = null
  queuedJobID.value = ""
  errorCode.value = null
}

function showError(error: unknown): void {
  errorCode.value = error instanceof APIProblemError ? error.code : "request_failed"
}

async function loadModules(resetTargets = true): Promise<void> {
  const request = ++statusRequest
  const workspace = selectedWorkspace.value
  if (resetTargets) {
    availableModules.value = []
    runtimeModules.value = []
    selectedModules.value = []
    invalidatePreview()
  }
  if (workspace === "") {
    loadingStatus.value = false
    return
  }
  loadingStatus.value = true
  try {
    const status = await getWorkspaceRuntime(workspace)
    if (request !== statusRequest || workspace !== selectedWorkspace.value) return
    availableModules.value = status.module_runtime.map((item) => item.module)
    runtimeModules.value = status.module_runtime
    errorCode.value = null
  } catch (error) {
    if (request === statusRequest && workspace === selectedWorkspace.value) showError(error)
  } finally {
    if (request === statusRequest) loadingStatus.value = false
  }
}

async function generateLifecyclePreview(): Promise<void> {
  if (!canPreview.value) return
  busy.value = true
  invalidatePreview()
  try {
    const response = await previewModuleLifecycle(
      selectedWorkspace.value,
      action.value,
      [...selectedModules.value],
      props.csrf,
    )
    if (response.workspace_id !== selectedWorkspace.value || response.preview.action !== action.value) {
      throw new APIProblemError({ code: "lifecycle_response_invalid" })
    }
    preview.value = response
  } catch (error) {
    showError(error)
  } finally {
    busy.value = false
  }
}

async function confirmLifecycle(): Promise<void> {
  const current = preview.value
  if (!canExecute.value || current === null) return
  busy.value = true
  errorCode.value = null
  try {
    const response = await executeModuleLifecycle(
      selectedWorkspace.value,
      action.value,
      {
        modules: [...current.preview.requested_modules],
        expected_deployment_id: current.preview.deployment_id,
        expected_digest: current.preview.digest,
        confirmed_modules: [...current.preview.affected_modules],
      },
      props.csrf,
      newIdempotencyKey(),
    )
    queuedJobID.value = response.job.id
    emit("jobCreated", response.job.id)
    preview.value = null
  } catch (error) {
    showError(error)
  } finally {
    busy.value = false
  }
}

watch(selectedWorkspace, () => void loadModules())
watch(action, invalidatePreview)
watch(selectedModules, invalidatePreview, { deep: true })
onMounted(() => void loadModules())
</script>

<template>
  <!-- The disclosure around this panel already carries its title. -->
  <section class="lifecycle-panel" aria-live="polite" :aria-label="text.lifecycleTitle" data-module-lifecycle>
    <p class="muted">{{ text.lifecycleHelp }}</p>

    <fieldset class="option-group" :disabled="busy">
      <legend>{{ text.lifecycleTargets }}</legend>
      <label v-for="module in availableModules" :key="module" class="checkbox-line">
        <input v-model="selectedModules" type="checkbox" :value="module" />
        <span>{{ title(module) }} <code v-if="title(module) !== module">{{ module }}</code></span>
      </label>
    </fieldset>

    <div class="filter-bar">
      <label class="field">
        <span>{{ text.lifecycleAction }}</span>
        <select v-model="action" :disabled="busy">
          <option value="start">{{ text.lifecycleStart }}</option>
          <option value="stop">{{ text.lifecycleStop }}</option>
          <option value="restart">{{ text.lifecycleRestart }}</option>
        </select>
      </label>
      <div class="filter-actions">
        <button type="button" class="secondary-button" :disabled="!canPreview" @click="generateLifecyclePreview">
          {{ busy ? text.working : text.lifecyclePreviewAction }}
        </button>
        <button type="button" class="secondary-button" :disabled="busy || loadingStatus" @click="loadModules(false)">
          {{ text.tempStorageRefresh }}
        </button>
      </div>
    </div>

    <p v-if="errorCode" class="error-message" role="alert">
      <strong>{{ text.errorTitle }}</strong> {{ errorText }}
    </p>

    <section v-if="preview" class="plan-preview" data-lifecycle-chain>
      <h3>{{ text.lifecycleActualChain }}</h3>
      <p>{{ text.lifecycleDeployment }} <code>{{ preview.preview.deployment_id }}</code></p>
      <ol class="compact-list">
        <li v-for="module in preview.preview.affected_modules" :key="module">{{ title(module) }} <code v-if="title(module) !== module">{{ module }}</code></li>
      </ol>
      <p class="muted">{{ text.lifecycleConfirmHelp }}</p>
      <button type="button" class="primary-button" :disabled="!canExecute" @click="confirmLifecycle">
        {{ text.lifecycleConfirm }}
      </button>
    </section>

    <p v-if="queuedJobID" role="status">
      {{ text.lifecycleQueued }} <code>{{ queuedJobID }}</code>
    </p>

    <TemporaryStorageStatus :modules="runtimeModules" :locale="locale" />
  </section>
</template>
