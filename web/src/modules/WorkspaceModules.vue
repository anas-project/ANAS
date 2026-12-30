<script setup lang="ts">
// REQUIREMENTS: CONSOLE-R-032 CONSOLEUX-R-004 CONSOLEUX-R-017 CONSOLEUX-R-021 CONSOLEUX-R-051
// Module list: name from the application catalog, versions, live state and
// what the next apply would change. Start/stop/restart and enable/disable are
// row actions; every other Module operation lives on the Module's own page.
import { computed, onMounted, ref, toRef, watch } from "vue"

import { newIdempotencyKey } from "../api/deployment"
import { getModuleCatalog, getWorkspaceModules, updateWorkspaceModules } from "../api/modules"
import { APIProblemError, problemMessage } from "../api/problems"
import type { components } from "../api/schema"
import ConfirmDialog from "../components/ConfirmDialog.vue"
import EmptyState from "../components/EmptyState.vue"
import SkeletonList from "../components/SkeletonList.vue"
import ModuleRuntimeLog from "./ModuleRuntimeLog.vue"
import StatusBadge from "../components/StatusBadge.vue"
import { messages, type Locale } from "../i18n/messages"
import { routeHref } from "../nav"
import UserInstances from "./UserInstances.vue"
import WorkspaceLifecycle from "../lifecycle/WorkspaceLifecycle.vue"
import ModuleLifecycleActions from "./ModuleLifecycleActions.vue"
import ModuleToggle from "./ModuleToggle.vue"
import { moduleSummary, moduleTitle, pendingModuleChange, primaryEntryPoint } from "./model"

type ModuleList = components["schemas"]["ModuleListResponse"]
type ModuleCatalog = components["schemas"]["ModuleCatalogResponse"]
type ModuleState = components["schemas"]["ModuleState"]

const props = defineProps<{
  workspaceId: string
  csrf: string
  locale: Locale
  refreshRevision: number
}>()
const emit = defineEmits<{ jobCreated: [jobID: string] }>()

const workspace = toRef(props, "workspaceId")
const snapshot = ref<ModuleList | null>(null)
const etag = ref("")
const catalog = ref<ModuleCatalog | null>(null)
const loading = ref(false)
const busy = ref(false)
const confirmUpdate = ref(false)
const query = ref("")
const showAvailable = ref(false)
const errorCode = ref<string | null>(null)

const text = computed(() => messages[props.locale])
const catalogReleases = computed(() => new Map((catalog.value?.catalog.modules ?? []).map((item) => [item.module, item.release])))

// Configured or deployed Modules come first; the rest of the catalog is behind
// a toggle so the list shows what this workspace actually runs.
const rows = computed(() => {
  const needle = query.value.trim().toLowerCase()
  return (snapshot.value?.modules ?? []).filter((module) => {
    const inUse = module.configuration_state !== "available" || module.deployed_release !== null
    if (!inUse && !showAvailable.value && needle === "") return false
    if (needle === "") return true
    return [module.name, moduleTitle(module), moduleSummary(module)].some((value) => value.toLowerCase().includes(needle))
  })
})
const hiddenCount = computed(() =>
  (snapshot.value?.modules ?? []).filter((module) => module.configuration_state === "available" && module.deployed_release === null).length,
)

function detailHref(module: ModuleState): string {
  return routeHref({ page: "modules", workspace: workspace.value, tab: module.name })
}

function updateAvailable(module: ModuleState): boolean {
  const release = catalogReleases.value.get(module.name)
  return module.configuration_state === "selected" && release !== undefined && module.installed_release !== null && release !== module.installed_release
}

// What "update selected" covers: every Module selected in the configuration.
const updateImpact = computed(() => (snapshot.value?.modules ?? [])
  .filter((module) => module.configuration_state === "selected")
  .map((module) => {
    const newer = updateAvailable(module) ? ` · ${text.value.modulesCatalogNewer} ${catalogReleases.value.get(module.name)}` : ""
    return `${moduleTitle(module)} (${module.name})${newer}`
  }))

function changeLabel(module: ModuleState): string {
  const change = pendingModuleChange(module)
  return change === null ? "" : text.value[`change_${change}`]
}

async function load(): Promise<void> {
  if (workspace.value === "" || loading.value) return
  loading.value = true
  errorCode.value = null
  try {
    const [modules, catalogResult] = await Promise.all([
      getWorkspaceModules(workspace.value, props.locale),
      getModuleCatalog(workspace.value).catch(() => null),
    ])
    if (modules.data.workspace_id !== workspace.value) throw new APIProblemError({ code: "module_response_invalid" })
    snapshot.value = modules.data
    etag.value = modules.etag
    catalog.value = catalogResult
  } catch (error) {
    snapshot.value = null
    errorCode.value = error instanceof APIProblemError ? error.code : "request_failed"
  } finally {
    loading.value = false
  }
}

async function queueRefresh(mode: "sync" | "update"): Promise<void> {
  confirmUpdate.value = false
  if (busy.value) return
  busy.value = true
  errorCode.value = null
  try {
    const result = await updateWorkspaceModules(workspace.value, { mode }, props.csrf, newIdempotencyKey())
    emit("jobCreated", result.job.id)
  } catch (error) {
    errorCode.value = error instanceof APIProblemError ? error.code : "request_failed"
  } finally {
    busy.value = false
  }
}

watch(workspace, () => void load())
watch(() => [props.refreshRevision, props.locale], () => void load())
onMounted(() => void load())
</script>

<template>
  <section class="page-card" aria-labelledby="modules-title" data-workspace-modules>
    <header class="page-header">
      <div>
        <h2 id="modules-title">{{ text.modulesTitle }}</h2>
        <p>{{ text.modulesHelp }}</p>
      </div>
      <div class="page-actions">
        <button type="button" class="secondary-button" :disabled="busy || loading" @click="queueRefresh('sync')">{{ text.moduleSync }}</button>
        <button type="button" class="primary-button" :disabled="busy || loading || updateImpact.length === 0" data-modules-update @click="confirmUpdate = true">{{ text.moduleUpdate }}</button>
      </div>
    </header>

    <div class="toolbar">
      <input v-model="query" type="search" :placeholder="text.modulesSearch" :aria-label="text.modulesSearch" />
      <label v-if="hiddenCount" class="checkbox-line">
        <input v-model="showAvailable" type="checkbox" /> {{ text.modulesShowAvailable }} ({{ hiddenCount }})
      </label>
      <button type="button" class="secondary-button" :disabled="loading" @click="load">{{ text.refresh }}</button>
    </div>

    <p v-if="errorCode" class="error-message" role="alert"><strong>{{ text.errorTitle }}</strong> {{ problemMessage(locale, errorCode) }}</p>

    <SkeletonList v-if="loading && snapshot === null" :label="text.moduleLoading" :rows="4" />
    <EmptyState v-else-if="snapshot && rows.length === 0" :title="text.modulesEmpty" :help="text.modulesEmptyHelp" />

    <div v-else-if="snapshot" class="table-wrap">
      <table class="data-table">
        <thead>
          <tr>
            <th scope="col">{{ text.modulesColumnModule }}</th>
            <th scope="col">{{ text.modulesColumnVersion }}</th>
            <th scope="col">{{ text.modulesColumnStatus }}</th>
            <th scope="col">{{ text.modulesColumnPending }}</th>
            <th scope="col"><span class="visually-hidden">{{ text.modulesColumnActions }}</span></th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="module in rows" :key="module.name" :data-module="module.name">
            <td :data-label="text.modulesColumnModule">
              <a :href="detailHref(module)" class="row-title">{{ moduleTitle(module) }}</a>
              <span class="row-sub"><code>{{ module.name }}</code><template v-if="moduleSummary(module)"> · {{ moduleSummary(module) }}</template></span>
            </td>
            <td :data-label="text.modulesColumnVersion">
              <span>{{ module.deployed_release ?? module.installed_release ?? "—" }}</span>
              <span v-if="updateAvailable(module)" class="row-sub">{{ text.modulesCatalogNewer }} {{ catalogReleases.get(module.name) }}</span>
            </td>
            <td :data-label="text.modulesColumnStatus">
              <span class="badge-stack">
                <StatusBadge :state="module.runtime" :text="text" />
                <StatusBadge v-if="module.deployed_release !== null" :state="module.health" :text="text" />
              </span>
              <ModuleRuntimeLog compact :events="module.container_events" :locale="locale" />
            </td>
            <td :data-label="text.modulesColumnPending">
              <span v-if="changeLabel(module)" class="status-badge tone-warn"><span aria-hidden="true">▲</span> {{ changeLabel(module) }}</span>
              <span v-else class="muted">{{ module.configuration_state === "available" ? text.moduleConfigStateAvailable : "—" }}</span>
            </td>
            <td>
              <ModuleLifecycleActions :workspace-id="workspaceId" :csrf="csrf" :locale="locale" :module="module" @job-created="emit('jobCreated', $event)">
                <template #before>
                  <a
                    v-if="primaryEntryPoint(module)"
                    class="secondary-button button-small"
                    :href="primaryEntryPoint(module)?.uri"
                    :aria-label="`${text.moduleOpen} · ${moduleTitle(module)}`"
                    target="_blank"
                    rel="noopener noreferrer"
                    data-module-open
                  >{{ text.moduleOpen }}</a>
                </template>
                <ModuleToggle :workspace-id="workspaceId" :csrf="csrf" :locale="locale" :module="module" :etag="etag" @job-created="emit('jobCreated', $event)" />
              </ModuleLifecycleActions>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <p v-if="snapshot" class="muted">
      {{ text.moduleActiveDeployment }} <code>{{ snapshot.active_deployment ?? text.none }}</code>
      <template v-if="catalog"> · {{ text.moduleCatalogSource }} <code>{{ catalog.catalog.source }}</code></template>
    </p>

    <!-- Several Modules at once, with temporary-storage status per Module. -->
    <details v-if="snapshot?.active_deployment" class="plan-details">
      <summary>{{ text.lifecycleTitle }}</summary>
      <WorkspaceLifecycle :workspace-id="workspaceId" :modules="snapshot.modules" :csrf="csrf" :locale="locale" @job-created="emit('jobCreated', $event)" />
    </details>
    <UserInstances v-if="snapshot?.active_deployment || errorCode === 'config_unavailable'" :key="workspaceId + (snapshot?.active_deployment ?? '')" :workspace-id="workspaceId" :csrf="csrf" :locale="locale" :modules="snapshot?.modules ?? []" />
    <ConfirmDialog
      :open="confirmUpdate"
      :title="text.moduleUpdate"
      :help="text.moduleUpdateHelp"
      :impact-label="text.commandAffects"
      :impact="updateImpact"
      :confirm-label="text.moduleUpdate"
      :cancel-label="text.cancel"
      @confirm="queueRefresh('update')"
      @cancel="confirmUpdate = false"
    />
  </section>
</template>
