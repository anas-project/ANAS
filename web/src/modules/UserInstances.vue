<script setup lang="ts">
import { computed, ref } from "vue"
import { administerUserInstances } from "../api/modules"
import type { components } from "../api/schema"
import { messages, type Locale } from "../i18n/messages"
import { moduleTitleOf } from "./model"

type Row = components["schemas"]["UserInstanceEntry"]
type Action = "stop" | "enable" | "disable" | "restrict" | "unrestrict" | "delete"

const props = defineProps<{ workspaceId: string; csrf: string; locale: Locale; modules: components["schemas"]["ModuleState"][] }>()
const text = computed(() => messages[props.locale])
const rows = ref<Row[]>([])
const busy = ref(false)
const failed = ref(false)
const pending = ref<{ row: Row; action: Action; confirmation?: string }>()
const labels = computed(() => ({
  delete: text.value.instanceDelete,
  stop: text.value.lifecycleStop,
  restrict: text.value.instanceRestrict,
  unrestrict: text.value.instanceUnrestrict,
  enable: text.value.moduleEnable,
  disable: text.value.moduleDisable,
}))

function dangerous(action: Action): boolean {
  return action === "stop" || action === "disable" || action === "delete"
}

function state(value: string) {
  const t = text.value
  switch (value) {
    case "deleting": return t.instanceDeleting
    case "running": return t.state_running
    case "created":
    case "exited": return t.state_stopped
    case "directory":
    case "container": return t.instancePending
    default: return t.state_unknown
  }
}

async function refresh(apply = false) {
  if (busy.value) return
  busy.value = true
  failed.value = false
  const command = pending.value
  pending.value = undefined
  try {
    if (apply && command) {
      const { module, instance, deployment, generation } = command.row
      await administerUserInstances(props.workspaceId, props.csrf, { action: command.action, module, instance, deployment, generation, ...(command.confirmation ? { confirm_instance: command.confirmation } : {}) })
    }
    rows.value = await administerUserInstances(props.workspaceId, props.csrf, { action: "list" })
  } catch {
    rows.value = []
    failed.value = true
  } finally {
    busy.value = false
  }
}

function toggle(event: Event) {
  pending.value = undefined
  if ((event.target as HTMLDetailsElement).open) void refresh()
}
</script>

<template>
  <details class="plan-details" @toggle="toggle">
    <summary>{{ text.instanceTitle }}</summary>
    <button type="button" class="secondary-button button-small" :disabled="busy" @click="refresh()">{{ text.refresh }}</button>
    <p v-if="failed" role="alert">{{ text.instanceError }}</p>
    <p v-else-if="busy" role="status">{{ text.moduleLoading }}</p>
    <p v-else-if="!rows.length">{{ text.none }}</p>
    <div v-else class="table-wrap">
      <table class="data-table">
        <thead><tr>
          <th>{{ text.modulesColumnModule }}</th><th>{{ text.instanceOwner }}</th>
          <th>{{ text.instanceAccess }}</th><th>{{ text.modulesColumnStatus }}</th>
          <th>{{ text.instancePolicy }}</th><th>{{ text.instanceVisit }}</th>
          <th>{{ text.instanceMemory }}</th><th>{{ text.modulesColumnActions }}</th>
        </tr></thead>
        <tbody>
          <tr v-for="row in rows" :key="row.module + '/' + row.instance">
            <td>{{ moduleTitleOf(row.module, modules) }}</td>
            <td><code>{{ row.owner }}</code></td>
            <td>{{ row.access === "allowed" ? text.state_authorized : row.access === "denied" ? text.state_denied : text.state_unknown }}</td>
            <td>{{ state(row.state) }} <span v-if="row.manual_stop">· {{ text.instanceManual }}</span></td>
            <td>{{ row.policy === "always" ? text.instanceAlways : row.policy === "background" ? text.instanceBackground : text.instanceIdle }} <span v-if="row.default_only">· {{ text.instanceDefaultOnly }}</span></td>
            <td>{{ row.last_visit ? new Date(row.last_visit * 1000).toLocaleString(locale) : "—" }}</td>
            <td>{{ row.memory || "—" }}</td>
            <td>
              <div class="row-actions">
              <template v-if="pending?.row === row">
                <label v-if="pending.action === 'delete'">
                  {{ text.instanceDeleteWarning }} <code>{{ row.instance }}</code>
                  <input v-model="pending.confirmation" autocomplete="off" />
                </label>
                <button type="button" :disabled="pending.action === 'delete' && pending.confirmation !== row.instance" class="secondary-button button-small" :class="{ 'button-danger': dangerous(pending.action) }" @click="refresh(true)">{{ text.confirm }} · {{ labels[pending.action] }}</button>
                <button type="button" class="secondary-button button-small" @click="pending = undefined">{{ text.cancel }}</button>
              </template>
              <template v-else-if="row.generation">
                <button v-if="row.state === 'running'" type="button" class="secondary-button button-small button-danger" @click="pending = { row, action: 'stop' }">{{ labels.stop }}</button>
                <button v-if="row.disabled && row.manual_stop && ['created', 'exited', 'deleting'].includes(row.state)" type="button" class="secondary-button button-small button-danger" @click="pending = { row, action: 'delete' }">{{ labels.delete }}</button>
                <button v-if="row.state !== 'deleting'" type="button" class="secondary-button button-small" :class="{ 'button-danger': !row.disabled }" @click="pending = { row, action: row.disabled ? 'enable' : 'disable' }">{{ row.disabled ? labels.enable : labels.disable }}</button>
                <button v-if="row.state === 'created' || row.state === 'exited'" type="button" class="secondary-button button-small" @click="pending = { row, action: row.default_only ? 'unrestrict' : 'restrict' }">{{ row.default_only ? labels.unrestrict : labels.restrict }}</button>
              </template>
              <template v-else>—</template>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </details>
</template>
