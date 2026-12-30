<script setup lang="ts">
// REQUIREMENTS: CONSOLE-R-032 CONSOLEUX-R-017
// Enable or disable one Module, for the Module list and the Module's own page.
// Both only change the desired configuration.
import { computed, ref } from "vue"

import { newIdempotencyKey } from "../api/deployment"
import { configureWorkspaceModule } from "../api/modules"
import { APIProblemError, problemMessage } from "../api/problems"
import type { components } from "../api/schema"
import ConfirmDialog from "../components/ConfirmDialog.vue"
import { messages, type Locale } from "../i18n/messages"
import { moduleTitle } from "./model"

const props = defineProps<{
  workspaceId: string
  csrf: string
  locale: Locale
  module: components["schemas"]["ModuleState"]
  // The configuration version the Module was read with.
  etag: string
}>()
const emit = defineEmits<{ jobCreated: [jobID: string] }>()

const open = ref(false)
const busy = ref(false)
const errorCode = ref<string | null>(null)
const text = computed(() => messages[props.locale])
const enabled = computed(() => props.module.configuration_state === "selected")
const label = computed(() => enabled.value ? text.value.moduleDisable : text.value.moduleEnable)
// Another Module needs it, so its own switch has no effect.
const dependency = computed(() => props.module.configuration_state === "dependency")

async function toggle(): Promise<void> {
  open.value = false
  if (busy.value || props.etag === "") return
  busy.value = true
  errorCode.value = null
  try {
    const result = await configureWorkspaceModule(
      props.workspaceId, props.module.name, enabled.value ? "disable" : "enable", props.etag, props.csrf, newIdempotencyKey(),
    )
    emit("jobCreated", result.job.id)
  } catch (error) {
    errorCode.value = error instanceof APIProblemError ? error.code : "request_failed"
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <button
    type="button"
    class="button-small"
    :class="enabled ? 'secondary-button button-danger' : 'primary-button'"
    :disabled="busy || etag === '' || dependency"
    :title="dependency ? text.moduleConfigStateDependency : undefined"
    data-module-toggle
    @click="open = true"
  >{{ label }}</button>
  <p v-if="errorCode" class="inline-error" role="alert">{{ problemMessage(locale, errorCode) }}</p>
  <ConfirmDialog
    :open="open"
    :title="`${label} · ${moduleTitle(module)}`"
    :help="enabled ? text.moduleDisableHelp : text.moduleEnableHelp"
    :impact-label="text.commandAffects"
    :impact="[module.name]"
    :confirm-label="label"
    :cancel-label="text.cancel"
    :danger="enabled"
    @confirm="toggle"
    @cancel="open = false"
  />
</template>
