<script setup lang="ts">
// REQUIREMENTS: CONSOLE-R-032 CONSOLEUX-R-017 CONSOLEUX-R-027 CONSOLEUX-R-051
// One Module: overview, settings, commands, local administrators and compute
// leases. A tab appears only when the Module has something for it.
import { computed, onMounted, ref, toRef, watch } from "vue"

import { getWorkspaceConfig } from "../api/config"
import { newIdempotencyKey } from "../api/deployment"
import { getWorkspaceRuntime } from "../api/lifecycle"
import { listLocalAdmins } from "../api/maintenance"
import { configureWorkspaceModule, getModuleCatalog, getWorkspaceModules, updateWorkspaceModules } from "../api/modules"
import { getWorkspaceLeaseNetworks } from "../api/network"
import { APIProblemError, problemMessage } from "../api/problems"
import type { components } from "../api/schema"
import { listModuleCommands, type ModuleCommand } from "../api/workspace"
import ConfirmDialog from "../components/ConfirmDialog.vue"
import EmptyState from "../components/EmptyState.vue"
import SkeletonList from "../components/SkeletonList.vue"
import ModuleRuntimeLog from "./ModuleRuntimeLog.vue"
import StatusBadge from "../components/StatusBadge.vue"
import SettingsForm from "../config/SettingsForm.vue"
import { messages, type Locale } from "../i18n/messages"
import TemporaryStorageStatus from "../lifecycle/TemporaryStorageStatus.vue"
import WorkspaceMaintenance from "../maintenance/WorkspaceMaintenance.vue"
import { routeHref, type ModuleTab } from "../nav"
import WorkspaceNetwork from "../network/WorkspaceNetwork.vue"
import ModuleCommands from "./ModuleCommands.vue"
import ModuleLifecycleActions from "./ModuleLifecycleActions.vue"
import { entryPointHost, entryPointLabel, moduleSummary, moduleTitle, moduleTitleOf, pendingModuleChange } from "./model"

type ModuleState = components["schemas"]["ModuleState"]
type ModuleRuntime = components["schemas"]["ModuleRuntimeStatus"]

const props = defineProps<{
  workspaceId: string
  module: string
  tab: ModuleTab | null
  csrf: string
  locale: Locale
  authenticationSource: "local" | "oidc_proxy"
  backupTargetIds: string[]
  canConfigure: boolean
  refreshRevision: number
}>()
const emit = defineEmits<{ jobCreated: [jobID: string]; saved: [workspace: string] }>()

const workspace = toRef(props, "workspaceId")
const state = ref<ModuleState | null>(null)
const modules = ref<ModuleState[]>([])
const etag = ref("")
const catalogRelease = ref<string | null>(null)
const runtime = ref<ModuleRuntime[]>([])
const hasSettings = ref(false)
const commands = ref<ModuleCommand[]>([])
const hasAdmins = ref(false)
const hasLeases = ref(false)
const loading = ref(false)
const busy = ref(false)
const missing = ref(false)
const confirmToggle = ref(false)
const errorCode = ref<string | null>(null)

const text = computed(() => messages[props.locale])
const tabs = computed<ModuleTab[]>(() => {
  const out: ModuleTab[] = ["overview"]
  if (hasSettings.value && props.canConfigure) out.push("settings")
  if (commands.value.length) out.push("commands")
  if (hasAdmins.value) out.push("admins")
  if (hasLeases.value) out.push("leases")
  return out
})
// An address naming a tab this Module does not have shows the overview.
const active = computed<ModuleTab>(() => (props.tab !== null && tabs.value.includes(props.tab) ? props.tab : "overview"))
const pending = computed(() => (state.value === null ? null : pendingModuleChange(state.value)))
const enabled = computed(() => state.value?.configuration_state === "selected")
const updateAvailable = computed(() =>
  enabled.value && catalogRelease.value !== null && state.value?.installed_release !== null && catalogRelease.value !== state.value?.installed_release,
)

function tabHref(target: ModuleTab): string {
  return routeHref({ page: "modules", workspace: workspace.value, tab: props.module, sub: target })
}

function moduleHref(name: string): string {
  return routeHref({ page: "modules", workspace: workspace.value, tab: name })
}

function showError(error: unknown): void {
  errorCode.value = error instanceof APIProblemError ? error.code : "request_failed"
}

// Tab discovery reads are independent; one failing (for example no active
// deployment for commands) only hides that tab. The page is filled in one step
// once all of them have answered, so no tab or value appears late.
async function load(): Promise<void> {
  if (loading.value) return
  loading.value = true
  errorCode.value = null
  try {
    const list = await getWorkspaceModules(workspace.value, props.locale)
    const found = list.data.modules.find((item) => item.name === props.module) ?? null
    missing.value = found === null
    if (found === null) {
      state.value = null
      return
    }
    const name = found.name
    const [catalog, status, config, commandList, admins, leases] = await Promise.allSettled([
      getModuleCatalog(workspace.value),
      getWorkspaceRuntime(workspace.value),
      props.canConfigure ? getWorkspaceConfig(workspace.value, props.locale) : Promise.reject(new Error("skip")),
      found.deployed_release === null ? Promise.reject(new Error("skip")) : listModuleCommands(workspace.value, name),
      listLocalAdmins(workspace.value),
      found.deployed_release === null ? Promise.reject(new Error("skip")) : getWorkspaceLeaseNetworks(workspace.value),
    ])
    modules.value = list.data.modules
    state.value = found
    etag.value = list.etag
    catalogRelease.value = catalog.status === "fulfilled" ? (catalog.value.catalog.modules.find((item) => item.module === name)?.release ?? null) : null
    runtime.value = status.status === "fulfilled" ? status.value.module_runtime.filter((item) => item.module === name) : []
    hasSettings.value = config.status === "fulfilled" && found.configuration_state === "selected" && config.value.data.fields.some((field) => field.module === name)
    commands.value = commandList.status === "fulfilled" ? commandList.value.items : []
    hasAdmins.value = admins.status === "fulfilled" && admins.value.accounts.some((account) => account.module === name)
    hasLeases.value = leases.status === "fulfilled" && leases.value.leases.some((lease) => lease.consumer === name)
  } catch (error) {
    showError(error)
  } finally {
    loading.value = false
  }
}

async function toggle(): Promise<void> {
  const current = state.value
  confirmToggle.value = false
  if (current === null || busy.value || etag.value === "") return
  busy.value = true
  errorCode.value = null
  try {
    const result = await configureWorkspaceModule(
      workspace.value, current.name, enabled.value ? "disable" : "enable", etag.value, props.csrf, newIdempotencyKey(),
    )
    emit("jobCreated", result.job.id)
  } catch (error) {
    showError(error)
  } finally {
    busy.value = false
  }
}

async function updateRelease(): Promise<void> {
  if (busy.value || state.value === null) return
  busy.value = true
  errorCode.value = null
  try {
    const result = await updateWorkspaceModules(workspace.value, { mode: "update", modules: [state.value.name] }, props.csrf, newIdempotencyKey())
    emit("jobCreated", result.job.id)
  } catch (error) {
    showError(error)
  } finally {
    busy.value = false
  }
}

watch(() => [props.module, props.workspaceId, props.refreshRevision, props.locale], () => void load())
onMounted(() => void load())
</script>

<template>
  <section class="page-card" aria-labelledby="module-title" :data-module-detail="module">
    <nav class="breadcrumb" :aria-label="text.breadcrumb">
      <a :href="routeHref({ page: 'modules', workspace: workspaceId })">{{ text.navModules }}</a>
      <span aria-hidden="true">/</span>
      <span>{{ state ? moduleTitle(state) : module }}</span>
    </nav>

    <SkeletonList v-if="loading && state === null && !missing" :label="text.moduleLoading" />
    <EmptyState v-else-if="missing" :title="text.moduleMissing" :help="text.moduleMissingHelp" />

    <p v-else-if="state === null && errorCode" class="error-message" role="alert"><strong>{{ text.errorTitle }}</strong> {{ problemMessage(locale, errorCode) }}</p>

    <template v-else-if="state">
      <header class="page-header">
        <div>
          <h2 id="module-title">{{ moduleTitle(state) }}</h2>
          <p><code>{{ state.name }}</code><template v-if="moduleSummary(state)"> · {{ moduleSummary(state) }}</template></p>
        </div>
        <span class="badge-stack">
          <StatusBadge :state="state.runtime" :text="text" />
          <StatusBadge v-if="state.deployed_release !== null" :state="state.health" :text="text" />
        </span>
      </header>

      <nav v-if="tabs.length > 1" class="tabs" :aria-label="moduleTitle(state)">
        <a v-for="item in tabs" :key="item" :href="tabHref(item)" :aria-current="active === item ? 'page' : undefined">{{ text[`moduleTab_${item}`] }}</a>
      </nav>

      <p v-if="errorCode" class="error-message" role="alert"><strong>{{ text.errorTitle }}</strong> {{ problemMessage(locale, errorCode) }}</p>

      <div v-if="active === 'overview'" class="detail-grid">
        <section class="detail-panel">
          <h3>{{ text.moduleStateTitle }}</h3>
          <dl class="facts">
            <div><dt>{{ text.moduleConfiguration }}</dt><dd>{{ enabled ? text.moduleConfigStateSelected : state.configuration_state === "dependency" ? text.moduleConfigStateDependency : text.moduleConfigStateAvailable }}</dd></div>
            <div><dt>{{ text.moduleDeployed }}</dt><dd>{{ state.deployed_release ?? "—" }}</dd></div>
            <div><dt>{{ text.moduleInstalled }}</dt><dd>{{ state.installed_release ?? "—" }}</dd></div>
            <div><dt>{{ text.moduleCatalog }}</dt><dd>{{ catalogRelease ?? "—" }}</dd></div>
            <div><dt>{{ text.moduleContainers }}</dt><dd>{{ state.containers }}</dd></div>
            <div><dt>{{ text.moduleDependencies }}</dt><dd>
              <span v-if="state.dependencies.length" class="link-list" data-module-dependencies>
                <a v-for="name in state.dependencies" :key="name" :href="moduleHref(name)">{{ moduleTitleOf(name, modules) }}</a>
              </span>
              <template v-else>{{ text.none }}</template>
            </dd></div>
          </dl>
          <p v-if="pending" class="callout callout-warning" role="note">
            <strong>{{ text[`change_${pending}`] }}</strong>
            <span>{{ text.modulePendingHelp }}</span>
            <a :href="routeHref({ page: 'deployment', workspace: workspaceId })">{{ text.navDeployment }}</a>
          </p>
        </section>

        <section class="detail-panel">
          <h3>{{ text.moduleActionsTitle }}</h3>
          <nav v-if="state.entry_points.length" class="module-entry-points" :aria-label="text.moduleEntryPoints">
            <a v-for="entry in state.entry_points" :key="entry.id" :href="entry.uri" target="_blank" rel="noopener noreferrer">
              <span>{{ entryPointLabel(entry.id, text) }} <span aria-hidden="true">↗</span></span>
              <small>{{ entryPointHost(entry.uri) }}</small>
            </a>
          </nav>
          <ModuleLifecycleActions :workspace-id="workspaceId" :csrf="csrf" :locale="locale" :module="state" @job-created="emit('jobCreated', $event)">
            <button v-if="updateAvailable" type="button" class="secondary-button button-small" :disabled="busy" @click="updateRelease">
              {{ text.moduleUpdateTo }} {{ catalogRelease }}
            </button>
            <button type="button" class="button-small" :class="enabled ? 'secondary-button button-danger' : 'primary-button'" :disabled="busy || etag === '' || state.configuration_state === 'dependency'" @click="confirmToggle = true">
              {{ enabled ? text.moduleDisable : text.moduleEnable }}
            </button>
          </ModuleLifecycleActions>
          <p class="muted">{{ text.moduleToggleHelp }}</p>
        </section>

        <ModuleRuntimeLog :events="state.container_events" :locale="locale" />
        <TemporaryStorageStatus :modules="runtime" :locale="locale" />
      </div>

      <SettingsForm
        v-else-if="active === 'settings'"
        :key="`${workspaceId}:${module}:settings`"
        :workspace-id="workspaceId"
        :csrf="csrf"
        :locale="locale"
        scope="module"
        :module="module"
        @saved="emit('saved', $event)"
      />
      <ModuleCommands v-else-if="active === 'commands'" :workspace-id="workspaceId" :csrf="csrf" :locale="locale" :commands="commands" @job-created="emit('jobCreated', $event)" />
      <WorkspaceMaintenance
        v-else-if="active === 'admins'"
        :key="`${workspaceId}:${module}:admins`"
        :workspace-id="workspaceId"
        :backup-target-ids="backupTargetIds"
        :csrf="csrf"
        :locale="locale"
        :authentication-source="authenticationSource"
        :host-actions-available="false"
        :host-provision-available="false"
        :host-image-prune-available="false"
        :parts="['localAdmins']"
        :module="module"
        @job-created="emit('jobCreated', $event)"
      />
      <WorkspaceNetwork v-else-if="active === 'leases'" :key="`${workspaceId}:${module}:leases`" :workspace-id="workspaceId" :locale="locale" :consumer="module" />

      <ConfirmDialog
        :open="confirmToggle"
        :title="`${enabled ? text.moduleDisable : text.moduleEnable} · ${moduleTitle(state)}`"
        :help="enabled ? text.moduleDisableHelp : text.moduleEnableHelp"
        :impact-label="text.commandAffects"
        :impact="[state.name]"
        :confirm-label="enabled ? text.moduleDisable : text.moduleEnable"
        :cancel-label="text.cancel"
        :danger="enabled"
        @confirm="toggle"
        @cancel="confirmToggle = false"
      />
    </template>
  </section>
</template>
