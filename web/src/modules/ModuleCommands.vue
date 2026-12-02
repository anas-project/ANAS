<script setup lang="ts">
// REQUIREMENTS: CONSOLEUX-R-017 CONSOLEUX-R-027
// Commands a Module freezes into the active deployment. A query runs at once;
// a change is confirmed with the Module it touches. Destructive commands need a
// recent-authentication proof the console cannot obtain for this action, so
// the page shows the equivalent CLI command instead of a disabled button.
import { computed, ref } from "vue"

import { newIdempotencyKey } from "../api/deployment"
import { APIProblemError, problemMessage } from "../api/problems"
import { invokeModuleCommand, type ModuleCommand } from "../api/workspace"
import ConfirmDialog from "../components/ConfirmDialog.vue"
import ModalDialog from "../components/ModalDialog.vue"
import { messages, type Locale } from "../i18n/messages"

type Value = string | number | boolean

const props = defineProps<{
  workspaceId: string
  csrf: string
  locale: Locale
  commands: readonly ModuleCommand[]
}>()
const emit = defineEmits<{ jobCreated: [jobID: string] }>()

const text = computed(() => messages[props.locale])
const editing = ref<ModuleCommand | null>(null)
const confirming = ref(false)
const values = ref<Record<string, Value>>({})
const busy = ref(false)
const errorCode = ref<string | null>(null)

function cliCommand(command: ModuleCommand): string {
  return `anas module invoke ${command.module} ${command.id} -w ${props.workspaceId}`
}

function open(command: ModuleCommand): void {
  errorCode.value = null
  const initial: Record<string, Value> = {}
  for (const parameter of command.parameters) {
    if (parameter.default !== undefined) initial[parameter.name] = parameter.default
    else if (parameter.type === "bool") initial[parameter.name] = false
  }
  values.value = initial
  if (command.parameters.length === 0 && command.mode === "query") void run(command)
  else editing.value = command
}

function setValue(name: string, type: string, event: Event): void {
  const input = event.target as HTMLInputElement | HTMLSelectElement
  if (type === "bool") values.value[name] = (input as HTMLInputElement).checked
  else if (type === "int") {
    if (input.value === "") delete values.value[name]
    else values.value[name] = Number(input.value)
  } else if (input.value === "") delete values.value[name]
  else values.value[name] = input.value
}

function submit(): void {
  const command = editing.value
  if (command === null) return
  if (command.mode === "change") confirming.value = true
  else void run(command)
}

async function run(command: ModuleCommand): Promise<void> {
  if (busy.value) return
  busy.value = true
  confirming.value = false
  errorCode.value = null
  try {
    const response = await invokeModuleCommand(props.workspaceId, command, { ...values.value }, props.csrf, newIdempotencyKey())
    editing.value = null
    emit("jobCreated", response.job.id)
  } catch (error) {
    errorCode.value = error instanceof APIProblemError ? error.code : "request_failed"
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="command-list">
    <p v-if="errorCode && editing === null" class="error-message" role="alert"><strong>{{ text.errorTitle }}</strong> {{ problemMessage(locale, errorCode) }}</p>
    <article v-for="command in commands" :key="command.id" class="command-item" :data-command="command.id">
      <div class="command-heading">
        <h3>{{ command.title || command.id }}</h3>
        <span class="status-badge tone-info"><span aria-hidden="true">◆</span> {{ command.mode === "query" ? text.commandQuery : text.commandChange }}</span>
        <span v-if="command.risk === 'destructive'" class="status-badge tone-danger"><span aria-hidden="true">✕</span> {{ text.commandDestructive }}</span>
      </div>
      <p class="muted">{{ command.description }}</p>
      <template v-if="command.risk === 'destructive'">
        <p class="muted">{{ text.commandCLIOnly }}</p>
        <pre><code>{{ cliCommand(command) }}</code></pre>
      </template>
      <p v-else-if="!command.available" class="muted">{{ text.commandUnavailable }} {{ command.unavailable_reason }}</p>
      <button v-else type="button" class="secondary-button" :disabled="busy" @click="open(command)">{{ text.commandRun }}</button>
    </article>

    <ModalDialog :open="editing !== null && !confirming" :title="editing?.title || editing?.id || ''" :close-label="text.cancel" @close="editing = null">
      <form v-if="editing" class="command-form" @submit.prevent="submit">
        <p class="muted">{{ editing.description }}</p>
        <label v-for="parameter in editing.parameters" :key="parameter.name" class="field">
          <span>{{ parameter.title || parameter.name }}<template v-if="parameter.required"> *</template></span>
          <select v-if="parameter.type === 'enum'" :value="values[parameter.name] ?? ''" :required="parameter.required" @change="setValue(parameter.name, parameter.type, $event)">
            <option v-if="!parameter.required" value="">—</option>
            <option v-for="choice in parameter.allowed_values" :key="choice" :value="choice">{{ choice }}</option>
          </select>
          <input v-else-if="parameter.type === 'bool'" type="checkbox" :checked="values[parameter.name] === true" @change="setValue(parameter.name, parameter.type, $event)" />
          <input
            v-else
            :type="parameter.type === 'int' ? 'number' : 'text'"
            :value="values[parameter.name] ?? ''"
            :required="parameter.required"
            @input="setValue(parameter.name, parameter.type, $event)"
          />
          <small v-if="parameter.description" class="muted">{{ parameter.description }}</small>
        </label>
        <p v-if="errorCode" class="error-message" role="alert">{{ problemMessage(locale, errorCode) }}</p>
        <div class="dialog-actions">
          <button type="button" class="secondary-button" @click="editing = null">{{ text.cancel }}</button>
          <button type="submit" class="primary-button" :disabled="busy">{{ text.commandRun }}</button>
        </div>
      </form>
    </ModalDialog>

    <ConfirmDialog
      :open="confirming && editing !== null"
      :title="editing?.title || editing?.id || ''"
      :help="text.commandChangeHelp"
      :impact-label="text.commandAffects"
      :impact="editing ? [editing.module] : []"
      :confirm-label="text.commandRun"
      :cancel-label="text.cancel"
      @confirm="editing && run(editing)"
      @cancel="confirming = false"
    />
  </div>
</template>
