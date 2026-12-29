<script setup lang="ts">
// REQUIREMENTS: CONSOLEUX-R-019 CONSOLEUX-R-021 CONSOLE-R-047 CONSOLE-R-123 CONSOLE-R-127 CONSOLE-R-132 CONSOLE-R-133 CONSOLE-R-144 CONSOLE-R-149 CONSOLE-R-150
import { computed, onBeforeUnmount, onMounted, ref, watch, toRef } from "vue"

import { newIdempotencyKey } from "../api/deployment"
import {
  changeSnapshot,
  createSnapshot,
  invokeIncusHostPreflight,
  issueLocalAdminRevealStepUp,
  listBackups,
  listLocalAdmins,
  listSnapshots,
  planBackup,
  previewTerminalAction,
  revealLocalAdmin,
  rotateLocalAdmin,
  type BackupPlanRequest,
  type BackupPlanResponse,
  type BackupRecord,
  type LocalAdminRecord,
  type LocalAdminReveal,
  type SnapshotRecord,
  type TerminalActionDescriptor,
  type TerminalActionRequest,
} from "../api/maintenance"
import { getWorkspaceModules } from "../api/modules"
import { APIProblemError, problemMessage } from "../api/problems"
import { formatBytes } from "../i18n/format"
import { messages, type Locale } from "../i18n/messages"
import { beginCredentialExposure, incusEnabled, type MaintenancePart } from "./model"
import IncusHostActions from "./IncusHostActions.vue"
import StepUpDialog from "../components/StepUpDialog.vue"
import ModalDialog from "../components/ModalDialog.vue"
import StatusBadge from "../components/StatusBadge.vue"
import { formatDateTime } from "../i18n/format"
import EmptyState from "../components/EmptyState.vue"
import { ElAlert } from "../ui"
import SkeletonList from "../components/SkeletonList.vue"

type BackupMode = NonNullable<BackupPlanRequest["mode"]>

const props = defineProps<{
  workspaceId: string
  backupTargetIds: string[]
  csrf: string
  locale: Locale
  authenticationSource: "local" | "oidc_proxy"
  hostActionsAvailable: boolean
  hostProvisionAvailable: boolean
  hostImagePruneAvailable: boolean
  // Which sections this page shows; the shell splits maintenance across the
  // backups, host and Module administrator pages.
  parts: readonly MaintenancePart[]
  // A Module detail page shows only that Module's administrators.
  module?: string
}>()
const emit = defineEmits<{ jobCreated: [jobID: string] }>()

const selectedWorkspace = toRef(props, "workspaceId")
const selectedBackupTarget = ref(props.backupTargetIds[0] ?? "")
const snapshots = ref<SnapshotRecord[]>([])
const backups = ref<BackupRecord[]>([])
const admins = ref<LocalAdminRecord[]>([])
const snapshotLabel = ref("")
const includeSnapshotUserData = ref(false)
const restoreSnapshotUserData = ref(false)
const forceSnapshotDelete = ref(false)
const backupMode = ref<BackupMode>("copy")
const backupNoStop = ref(false)
const backupSkipUserData = ref(false)
const backupPlan = ref<BackupPlanResponse | null>(null)
const descriptor = ref<TerminalActionDescriptor | null>(null)
const revealTarget = ref<LocalAdminRecord | null>(null)
const snapshotDialogOpen = ref(false)
const loaded = ref(false)
const revealed = ref<LocalAdminReveal | null>(null)
const queuedJobID = ref("")
const busy = ref(false)
const loading = ref(false)
const errorCode = ref<string | null>(null)
// null until the Module list is known; only a certain "no" shows the notice.
const incusSelected = ref<boolean | null>(null)
let stopCredentialExposure: (() => void) | null = null

const text = computed(() => messages[props.locale])
const errorText = computed(() => errorCode.value === null ? "" : problemMessage(props.locale, errorCode.value))
const localAuthentication = computed(() => props.authenticationSource === "local")
const descriptorTarget = computed(() => {
  const target = descriptor.value?.target
  if (!target) return "—"
  return target.snapshot_id ?? target.backup_id ?? target.backup_plan_id ?? target.backup_target_id ?? "—"
})

function shows(part: MaintenancePart): boolean {
  return props.parts.includes(part)
}

function showError(error: unknown): void {
  errorCode.value = error instanceof APIProblemError ? error.code : "request_failed"
}

function clearCredential(): void {
  if (revealed.value !== null) revealed.value.password = ""
  revealed.value = null
  stopCredentialExposure?.()
  stopCredentialExposure = null
}

function clearSensitiveViews(): void {
  clearCredential()
  descriptor.value = null
  backupPlan.value = null
}

async function load(): Promise<void> {
  if (selectedWorkspace.value === "" || loading.value) return
  loading.value = true
  errorCode.value = null
  try {
    if (shows("snapshots")) {
      const snapshotResult = await listSnapshots(selectedWorkspace.value)
      if (snapshotResult.workspace_id !== selectedWorkspace.value) throw new APIProblemError({ code: "maintenance_response_invalid" })
      snapshots.value = snapshotResult.snapshots
    }
    if (shows("localAdmins")) {
      const adminResult = await listLocalAdmins(selectedWorkspace.value)
      if (adminResult.workspace_id !== selectedWorkspace.value) throw new APIProblemError({ code: "maintenance_response_invalid" })
      admins.value = props.module === undefined ? adminResult.accounts : adminResult.accounts.filter((account) => account.module === props.module)
    }
    if (shows("backups")) await loadBackupList()
    loaded.value = true
  } catch (error) {
    snapshots.value = []
    admins.value = []
    backups.value = []
    showError(error)
  } finally {
    loading.value = false
  }
}

async function loadIncusSelection(): Promise<void> {
  if (!shows("host")) return
  const workspace = selectedWorkspace.value
  incusSelected.value = null
  try {
    const { data } = await getWorkspaceModules(workspace, props.locale)
    if (workspace === selectedWorkspace.value) incusSelected.value = incusEnabled(data.modules)
  } catch {
    // The notice only adds advice; a failed read leaves it hidden.
  }
}

async function loadBackupList(): Promise<void> {
  backups.value = []
  if (selectedBackupTarget.value === "") return
  const response = await listBackups(selectedWorkspace.value, selectedBackupTarget.value)
  if (response.workspace_id !== selectedWorkspace.value || response.target_id !== selectedBackupTarget.value) {
    throw new APIProblemError({ code: "maintenance_response_invalid" })
  }
  backups.value = response.backups
}

function recordJob(jobID: string): void {
  queuedJobID.value = jobID
  emit("jobCreated", jobID)
}

async function queueSnapshotCreate(): Promise<void> {
  if (busy.value) return
  busy.value = true
  errorCode.value = null
  try {
    const response = await createSnapshot(selectedWorkspace.value, snapshotLabel.value, includeSnapshotUserData.value, props.csrf, newIdempotencyKey())
    snapshotLabel.value = ""
    includeSnapshotUserData.value = false
    snapshotDialogOpen.value = false
    recordJob(response.job.id)
  } catch (error) {
    showError(error)
  } finally {
    busy.value = false
  }
}

async function queueIncusPreflight(): Promise<void> {
  if (busy.value) return
  busy.value = true
  errorCode.value = null
  try {
    const response = await invokeIncusHostPreflight(selectedWorkspace.value, props.csrf, newIdempotencyKey())
    recordJob(response.job.id)
  } catch (error) {
    showError(error)
  } finally {
    busy.value = false
  }
}

async function queueSnapshotAction(snapshot: SnapshotRecord, action: "pin" | "unpin" | "verify"): Promise<void> {
  if (busy.value) return
  busy.value = true
  errorCode.value = null
  try {
    const response = await changeSnapshot(selectedWorkspace.value, snapshot.id, action, snapshot.label, props.csrf, newIdempotencyKey())
    recordJob(response.job.id)
  } catch (error) {
    showError(error)
  } finally {
    busy.value = false
  }
}

async function calculateBackupPlan(): Promise<void> {
  if (busy.value || selectedBackupTarget.value === "") return
  busy.value = true
  descriptor.value = null
  backupPlan.value = null
  errorCode.value = null
  const request: BackupPlanRequest = {
    target_id: selectedBackupTarget.value,
    mode: backupMode.value,
    no_stop: backupNoStop.value,
    skip_userdata: backupSkipUserData.value,
  }
  try {
    const response = await planBackup(selectedWorkspace.value, request, props.csrf)
    if (response.workspace_id !== selectedWorkspace.value || response.target_id !== selectedBackupTarget.value) {
      throw new APIProblemError({ code: "maintenance_response_invalid" })
    }
    backupPlan.value = response
  } catch (error) {
    showError(error)
  } finally {
    busy.value = false
  }
}

async function showTerminalDescriptor(request: TerminalActionRequest): Promise<void> {
  if (busy.value) return
  busy.value = true
  descriptor.value = null
  errorCode.value = null
  try {
    const response = await previewTerminalAction(selectedWorkspace.value, request, props.csrf)
    if (response.workspace_id !== selectedWorkspace.value || response.operation !== request.operation) {
      throw new APIProblemError({ code: "maintenance_response_invalid" })
    }
    descriptor.value = response
  } catch (error) {
    showError(error)
  } finally {
    busy.value = false
  }
}

function showSnapshotRestore(snapshot: SnapshotRecord): void {
  void showTerminalDescriptor({ operation: "snapshot.restore", snapshot: { id: snapshot.id, restore_userdata: restoreSnapshotUserData.value } })
}

function showSnapshotDelete(snapshot: SnapshotRecord): void {
  void showTerminalDescriptor({ operation: "snapshot.delete", snapshot: { id: snapshot.id, force: forceSnapshotDelete.value } })
}

function showBackupCreate(): void {
  const planned = backupPlan.value
  if (planned === null) return
  void showTerminalDescriptor({
    operation: "backup.create",
    backup: {
      target_id: planned.target_id,
      plan_id: planned.plan_id,
      mode: backupMode.value,
      no_stop: backupNoStop.value,
      skip_userdata: backupSkipUserData.value,
    },
  })
}

function showBackupAction(backup: BackupRecord, operation: "backup.restore" | "backup.verify"): void {
  void showTerminalDescriptor({ operation, backup: { target_id: selectedBackupTarget.value, backup_id: backup.id } })
}

async function rotate(account: LocalAdminRecord): Promise<void> {
  if (busy.value) return
  clearCredential()
  busy.value = true
  errorCode.value = null
  try {
    const response = await rotateLocalAdmin(selectedWorkspace.value, account, props.csrf, newIdempotencyKey())
    recordJob(response.job.id)
  } catch (error) {
    showError(error)
  } finally {
    busy.value = false
  }
}

// With a local owner the password is asked for in a dialog right when it is
// needed (CONSOLEUX-R-019); a proxy identity proves recent sign-in itself.
function askReveal(account: LocalAdminRecord): void {
  if (busy.value) return
  errorCode.value = null
  if (localAuthentication.value) revealTarget.value = account
  else void reveal(account, "")
}

async function revealWithPassword(password: string): Promise<void> {
  const account = revealTarget.value
  if (account === null) return
  await reveal(account, password)
  if (errorCode.value === null) revealTarget.value = null
}

async function reveal(account: LocalAdminRecord, password: string): Promise<void> {
  if (busy.value) return
  clearCredential()
  busy.value = true
  errorCode.value = null
  let proof = ""
  try {
    const stepUp = await issueLocalAdminRevealStepUp(
      selectedWorkspace.value,
      account.target_id,
      localAuthentication.value ? password : undefined,
      props.csrf,
    )
    proof = stepUp.proof
    const response = await revealLocalAdmin(selectedWorkspace.value, account, proof, props.csrf)
    proof = ""
    revealed.value = response
    stopCredentialExposure = beginCredentialExposure(clearCredential)
  } catch (error) {
    proof = ""
    showError(error)
  } finally {
    busy.value = false
  }
}

watch(() => props.backupTargetIds, (ids) => {
  if (!ids.includes(selectedBackupTarget.value)) selectedBackupTarget.value = ids[0] ?? ""
})
watch(selectedWorkspace, () => {
  clearSensitiveViews()
  void load()
  void loadIncusSelection()
})
watch(selectedBackupTarget, () => {
  descriptor.value = null
  backupPlan.value = null
  void loadBackupList().catch(showError)
})
onMounted(() => {
  void load()
  void loadIncusSelection()
})
onBeforeUnmount(clearCredential)
</script>

<template>
  <section class="deployment-card maintenance-card" aria-live="polite" data-workspace-maintenance>
    <div v-if="shows('snapshots') || shows('backups')" class="config-heading">
      <div>
        <h2>{{ text.maintenanceTitle }}</h2>
        <p>{{ text.maintenanceHelp }}</p>
      </div>
    </div>

    <div v-if="shows('host')" class="config-heading" data-host-heading>
      <div>
        <h2>{{ text.navHost }}</h2>
        <p>{{ text.hostPageHelp }}</p>
      </div>
    </div>
    <ElAlert v-if="shows('host') && incusSelected === false" type="info" :title="text.hostIncusNotEnabledTitle" :description="text.hostIncusNotEnabledHelp" :closable="false" show-icon role="status" data-incus-not-enabled />

    <div v-if="!shows('host')" class="config-actions">
      <button type="button" class="secondary-button" :disabled="busy || loading" @click="load">
        {{ loading ? text.maintenanceLoading : text.reloadConfig }}
      </button>
    </div>
    <p v-if="errorCode" class="error-message" role="alert"><strong>{{ text.errorTitle }}</strong> {{ errorText }}</p>
    <p v-if="queuedJobID" role="status">{{ text.maintenanceJobQueued }} <code>{{ queuedJobID }}</code></p>

    <section v-if="shows('host') && hostActionsAvailable" class="maintenance-section">
      <h3>{{ text.incusPreflightTitle }}</h3>
      <p class="muted">{{ text.incusPreflightHelp }}</p>
      <div class="maintenance-form-row">
        <button type="button" class="secondary-button" :disabled="busy || loading" @click="queueIncusPreflight">
          {{ text.incusPreflightRun }}
        </button>
      </div>
      <IncusHostActions v-if="hostProvisionAvailable || hostImagePruneAvailable" :workspace="selectedWorkspace" :csrf="csrf" :locale="locale" :disabled="busy || loading" :provision-available="hostProvisionAvailable" :image-prune-available="hostImagePruneAvailable" @job-created="recordJob" />
    </section>

    <section v-if="shows('snapshots')" class="maintenance-section">
      <header class="section-header">
        <div>
          <h3>{{ text.snapshotTitle }}</h3>
          <p class="muted">{{ text.snapshotHelp }}</p>
        </div>
        <button type="button" class="primary-button" :disabled="busy" @click="snapshotDialogOpen = true">{{ text.snapshotCreate }}</button>
      </header>
      <ModalDialog :open="snapshotDialogOpen" :title="text.snapshotCreate" :close-label="text.cancel" @close="snapshotDialogOpen = false">
        <form class="auth-form" @submit.prevent="queueSnapshotCreate">
          <label class="field"><span>{{ text.snapshotLabel }}</span><input v-model="snapshotLabel" type="text" :disabled="busy" /></label>
          <label class="checkbox-line"><input v-model="includeSnapshotUserData" type="checkbox" :disabled="busy" /> {{ text.snapshotIncludeUserData }}</label>
          <p v-if="errorCode" class="error-message" role="alert">{{ errorText }}</p>
          <div class="dialog-actions">
            <button type="button" class="secondary-button" @click="snapshotDialogOpen = false">{{ text.cancel }}</button>
            <button type="submit" class="primary-button" :disabled="busy">{{ text.snapshotCreate }}</button>
          </div>
        </form>
      </ModalDialog>
      <SkeletonList v-if="loading && !loaded" :label="text.maintenanceLoading" />
      <EmptyState v-else-if="loaded && snapshots.length === 0" :title="text.snapshotEmpty" :help="text.snapshotEmptyHelp" />
      <div v-else class="maintenance-form-row">
        <label class="checkbox-line"><input v-model="restoreSnapshotUserData" type="checkbox" /> {{ text.snapshotRestoreUserData }}</label>
        <label class="checkbox-line"><input v-model="forceSnapshotDelete" type="checkbox" /> {{ text.snapshotForceDelete }}</label>
      </div>
      <ul class="maintenance-list">
        <li v-for="snapshot in snapshots" :key="snapshot.id">
          <div>
            <strong>{{ snapshot.label || snapshot.id }}</strong>
            <span class="row-sub"><code>{{ snapshot.id }}</code> · {{ snapshot.kind }} · <time :datetime="snapshot.created_at">{{ formatDateTime(locale, snapshot.created_at) }}</time></span>
            <span class="badge-stack">
              <StatusBadge :state="snapshot.healthy ? 'healthy' : 'unhealthy'" :text="text" />
              <span class="status-badge tone-muted">{{ snapshot.includes_userdata ? text.userdataIncluded : text.userdataExcluded }}</span>
              <span v-if="snapshot.pinned" class="status-badge tone-info"><span aria-hidden="true">◆</span> {{ text.snapshotPinned }}</span>
            </span>
          </div>
          <div class="config-actions">
            <button type="button" class="text-button" :disabled="busy" @click="queueSnapshotAction(snapshot, snapshot.pinned ? 'unpin' : 'pin')">{{ snapshot.pinned ? text.snapshotUnpin : text.snapshotPin }}</button>
            <button type="button" class="text-button" :disabled="busy" @click="queueSnapshotAction(snapshot, 'verify')">{{ text.verify }}</button>
            <button type="button" class="text-button" :disabled="busy" @click="showSnapshotRestore(snapshot)">{{ text.showRestoreCommand }}</button>
            <button type="button" class="text-button" :disabled="busy" @click="showSnapshotDelete(snapshot)">{{ text.showDeleteCommand }}</button>
          </div>
        </li>
      </ul>
    </section>

    <section v-if="shows('backups')" class="maintenance-section">
      <h3>{{ text.backupTitle }}</h3>
      <p class="muted">{{ text.backupHelp }}</p>
      <EmptyState v-if="backupTargetIds.length === 0" :title="text.backupNoTargets" :help="text.backupNoTargetsHelp" />
      <div v-else class="maintenance-form-row">
        <label>{{ text.backupTarget }}
          <select v-model="selectedBackupTarget" :disabled="busy">
            <option v-for="target in backupTargetIds" :key="target" :value="target">{{ target }}</option>
          </select>
        </label>
        <label>{{ text.backupMode }}
          <select v-model="backupMode" :disabled="busy">
            <option value="copy">copy</option><option value="snapshot">snapshot</option><option value="send">send</option><option value="send-file">send-file</option>
          </select>
        </label>
        <label class="checkbox-line"><input v-model="backupNoStop" type="checkbox" :disabled="busy" /> {{ text.backupNoStop }}</label>
        <label class="checkbox-line"><input v-model="backupSkipUserData" type="checkbox" :disabled="busy" /> {{ text.backupSkipUserData }}</label>
        <button type="button" class="secondary-button" :disabled="busy" @click="calculateBackupPlan">{{ text.backupPlan }}</button>
      </div>
      <article v-if="backupPlan" class="plan-preview">
        <h4>{{ text.backupPlanResult }}</h4>
        <p>{{ text.backupRecommended }} <strong>{{ backupPlan.capabilities.recommended || text.none }}</strong> · {{ text.backupTransfer }} {{ formatBytes(props.locale, backupPlan.plan.transfer_bytes) }}</p>
        <p>{{ text.backupIncludes }} {{ backupPlan.plan.includes.join(", ") }}</p>
        <button type="button" class="secondary-button" :disabled="busy" @click="showBackupCreate">{{ text.showBackupCreateCommand }}</button>
      </article>
      <EmptyState v-if="loaded && backupTargetIds.length && backups.length === 0" :title="text.backupEmpty" :help="text.backupEmptyHelp" />
      <ul class="maintenance-list">
        <li v-for="backup in backups" :key="backup.id">
          <div>
            <strong><time :datetime="backup.created_at">{{ formatDateTime(locale, backup.created_at) }}</time></strong>
            <span class="row-sub"><code>{{ backup.id }}</code> · {{ backup.mode }} · {{ formatBytes(locale, backup.size_bytes) }}</span>
            <span class="badge-stack">
              <StatusBadge :state="backup.complete && !backup.chain_broken ? 'succeeded' : 'failed'" :text="text" />
              <span class="status-badge tone-muted">{{ backup.includes_userdata ? text.userdataIncluded : text.userdataExcluded }}</span>
            </span>
          </div>
          <div class="config-actions">
            <button type="button" class="text-button" :disabled="busy" @click="showBackupAction(backup, 'backup.restore')">{{ text.showRestoreCommand }}</button>
            <button type="button" class="text-button" :disabled="busy" @click="showBackupAction(backup, 'backup.verify')">{{ text.showVerifyCommand }}</button>
          </div>
        </li>
      </ul>
    </section>

    <section v-if="shows('localAdmins')" class="maintenance-section">
      <h3>{{ text.localAdminTitle }}</h3>
      <p class="muted">{{ text.localAdminHelp }}</p>
      <p v-if="!localAuthentication" class="muted">{{ text.proxyStepUpHelp }}</p>
      <SkeletonList v-if="loading && !loaded" :label="text.maintenanceLoading" />
      <EmptyState v-else-if="loaded && admins.length === 0" :title="text.localAdminEmpty" />
      <ul class="maintenance-list">
        <li v-for="account in admins" :key="account.target_id">
          <div><strong>{{ account.module }} / {{ account.account }}</strong> · {{ account.username }} · {{ account.purpose }}</div>
          <div class="config-actions">
            <button type="button" class="text-button" :disabled="busy" @click="rotate(account)">{{ text.localAdminRotate }}</button>
            <button type="button" class="text-button" :disabled="busy" @click="askReveal(account)">{{ text.localAdminReveal }}</button>
          </div>
        </li>
      </ul>
      <aside v-if="revealed" class="credential-reveal" role="status" data-credential-reveal>
        <strong>{{ revealed.module }} / {{ revealed.account }}</strong>
        <span>{{ text.username }} <code>{{ revealed.username }}</code></span>
        <span>{{ text.password }} <code>{{ revealed.password }}</code></span>
        <button type="button" class="text-button" @click="clearCredential">{{ text.clearCredential }}</button>
      </aside>
      <StepUpDialog
        :open="revealTarget !== null"
        :title="revealTarget ? `${text.localAdminReveal} · ${revealTarget.module} / ${revealTarget.account}` : ''"
        :action="revealTarget ? text.localAdminRevealAction.replace('{v}', `${revealTarget.module} / ${revealTarget.account}`) : ''"
        :help="text.stepUpDialogHelp"
        :password-label="text.stepUpPassword"
        :confirm-label="text.localAdminReveal"
        :cancel-label="text.cancel"
        :busy="busy"
        :error="revealTarget && errorCode ? errorText : ''"
        @submit="revealWithPassword"
        @cancel="revealTarget = null"
      />
    </section>

    <section v-if="descriptor" class="terminal-descriptor" data-terminal-descriptor>
      <h3>{{ text.terminalCommandTitle }}</h3>
      <p class="muted">{{ text.terminalCommandHelp }}</p>
      <dl>
        <div><dt>{{ text.workspace }}</dt><dd>{{ descriptor.workspace_id }}</dd></div>
        <div><dt>{{ text.target }}</dt><dd>{{ descriptorTarget }}</dd></div>
        <div><dt>data/</dt><dd>{{ descriptor.impact.data ? text.yes : text.no }}</dd></div>
        <div><dt>userdata/</dt><dd>{{ descriptor.impact.userdata ? text.yes : text.no }}</dd></div>
        <div><dt>{{ text.reversible }}</dt><dd>{{ descriptor.impact.reversible ? text.yes : text.no }}</dd></div>
      </dl>
      <pre><code>{{ descriptor.display }}</code></pre>
      <p>{{ text.cliContract }} <code>{{ descriptor.cli_contract }}</code></p>
      <details><summary>{{ text.argvTokens }}</summary><ol><li v-for="(token, index) in descriptor.argv" :key="index"><code>{{ token }}</code></li></ol></details>
    </section>
  </section>
</template>
