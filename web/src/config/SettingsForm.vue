<script setup lang="ts">
// REQUIREMENTS: CONSOLE-R-120 CONSOLE-R-121 CONSOLE-R-126 CONSOLEUX-R-022 CONSOLEUX-R-037 CONSOLEUX-R-040 CONSOLEUX-R-041
// The settings form shared by the global settings page and a Module's settings
// tab. It edits an in-memory draft of the whole configuration document, shows
// only the fields in its scope, and saves through validate → review → PUT with
// the snapshot's version so a concurrent change is detected, not overwritten.
import { computed, nextTick, onBeforeUnmount, ref, toRef, watch } from "vue"

import { bootstrapDraft, getBootstrapConfig, stageBootstrapConfig } from "./bootstrapDraft"
import { getWorkspaceConfig, putWorkspaceConfig, validateWorkspaceConfig } from "../api/config"
import { APIProblemError, problemMessage } from "../api/problems"
import type { components } from "../api/schema"
import ConfirmDialog from "../components/ConfirmDialog.vue"
import ModalDialog from "../components/ModalDialog.vue"
import { messages, type Locale } from "../i18n/messages"
import { notify } from "../shell/notify"
import { trackUnsavedChanges } from "../shell/unsaved"
import ConfigFieldControl from "./ConfigFieldControl.vue"
import {
  constraintIssue,
  credentialFields,
  effectMark,
  fieldSections,
  fieldValue,
  inheritedFields,
  missingRequired,
  pendingChanges,
  replayChanges,
  settledOperations,
  unsetValue,
  type FieldGroup,
  type PendingChange,
} from "./controls"
import {
  buildConfigCandidate,
  cloneConfig,
  documentValue,
  moduleSelected,
  removeDocumentValue,
  setDocumentValue,
  validatorFromETag,
  type ConfigCandidate,
  type ConfigDocument,
  type ConfigField,
  type SensitiveOperation,
} from "./model"

type ConfigSnapshot = components["schemas"]["ConfigSnapshotResponse"]
type ConfigValidation = components["schemas"]["ConfigValidationResponse"]
type ConfigChange = components["schemas"]["ConfigChange"]

const props = defineProps<{
  workspaceId: string
  csrf: string
  locale: Locale
  scope: "global" | "module"
  // A Module detail page fixes the Module and hides the picker.
  module?: string
  // Replaces "save and plan" when saving leads somewhere else first.
  saveLabel?: string | undefined
  // Bootstrap tabs stage changes until final confirmation.
  allowContinue?: boolean
}>()
const emit = defineEmits<{ saved: [workspace: string] }>()

const workspace = toRef(props, "workspaceId")
const snapshot = ref<ConfigSnapshot | null>(null)
const etag = ref<string | null>(null)
const draft = ref<ConfigDocument>({})
const sensitiveOperations = ref<Record<string, SensitiveOperation>>({})
const sensitiveValues = ref<Record<string, string>>({})
const fieldErrors = ref<Record<string, string>>({})
const activity = ref<"load" | "validate" | "save" | null>(null)
const errorCode = ref<string | null>(null)
const query = ref("")
const selectedModule = ref("")
const validation = ref<ConfigValidation | null>(null)
const validatedCandidate = ref<ConfigCandidate | null>(null)
const reviewOpen = ref(false)
const migrateOpen = ref(false)
const conflictOpen = ref(false)
const conflicts = ref<string[]>([])

const text = computed(() => messages[props.locale])
// DNS provider credentials appear as secret fields after the provider field.
const fields = computed(() =>
  credentialFields(inheritedFields(snapshot.value?.fields ?? [], draft.value), draft.value, (provider, key) =>
    text.value.credentialHelp.replace("{provider}", provider).replace("{key}", key)).map(field => {
      const operation = props.allowContinue && bootstrapDraft()?.operations[field.path]
      return operation === "set" || operation === "unset" ? { ...field, sensitive_state: operation } : field
    }),
)
// A credential of a provider no longer chosen is not sent.
watch(fields, (current) => {
  const paths = new Set(current.map((field) => field.path))
  for (const path of Object.keys(sensitiveOperations.value)) {
    if (path.startsWith("secrets.") && !paths.has(path)) {
      sensitiveValues.value[path] = ""
      delete sensitiveOperations.value[path]
      delete sensitiveValues.value[path]
    }
  }
})

// Modules that are selected in the draft and have at least one field.
const moduleChoices = computed(() => {
  const names = new Set<string>()
  for (const field of fields.value) {
    if (field.module !== "global" && moduleSelected(draft.value, field.module)) names.add(field.module)
  }
  return [...names].sort((left, right) => left.localeCompare(right))
})
watch(moduleChoices, (choices) => {
  if (props.module !== undefined) selectedModule.value = choices.includes(props.module) ? props.module : ""
  else if (!choices.includes(selectedModule.value)) selectedModule.value = choices[0] ?? ""
}, { immediate: true })

const scopedFields = computed(() =>
  fields.value.filter((field) =>
    props.scope === "global" ? field.module === "global" : field.module === selectedModule.value),
)
const missingGopeedService = computed(() => props.allowContinue && selectedModule.value === "gopeed" &&
  scopedFields.value.some(field => field.input_required && field.parameter.startsWith("service_api_") && !fieldValue(draft.value, field).text))
const sections = computed(() => {
  const autoMail = props.allowContinue && selectedModule.value === "samba_dc" &&
    documentValue(draft.value, ["modules", "mail"]).present
  const fields = autoMail ? scopedFields.value.filter(field =>
    !["mail_directory_enabled", "mail_initial_source_domain", "mail_initial_snapshot_id"].includes(field.parameter)) : scopedFields.value
  return fieldSections(fields, query.value, snapshot.value?.config)
})
const advancedCount = computed(() => sections.value.reduce((count, section) => count + section.advanced.length, 0))
const operations = computed(() => settledOperations(sensitiveOperations.value, sensitiveValues.value))
const required = computed(() => props.allowContinue ? [] : missingRequired(draft.value, scopedFields.value, operations.value))
const changes = computed<PendingChange[]>(() =>
  snapshot.value === null ? [] : pendingChanges(snapshot.value.config, draft.value, fields.value, operations.value),
)
const dirty = computed(() => changes.value.length > 0)
const pageErrors = ref<Record<string, string>>({})
function fieldError(path: string): string {
  const code = fieldErrors.value[path]
  return code ? problemMessage(props.locale, code) : pageErrors.value[path] ?? ""
}

function checkPage(): boolean {
  const errors: Record<string, string> = {}
  for (const field of scopedFields.value) {
    const value = field.sensitive ? sensitiveValues.value[field.path] : fieldValue(draft.value, field).text
    const issue = constraintIssue(field, value ?? "")
    if (issue) errors[field.path] = text.value.settingsConstraint.replace("{v}", () => issue)
  }
  pageErrors.value = errors
  const first = scopedFields.value.find(field => fieldError(field.path))
  if (!first) return true
  query.value = ""
  void nextTick(() => {
    const label = document.querySelector('label[for="' + CSS.escape("setting-" + first.path) + '"]')
    const fold = label?.closest("details")
    if (fold) fold.open = true
    label?.scrollIntoView({ block: "center" })
    document.getElementById("setting-" + first.path)?.focus({ preventScroll: true })
  })
  return false
}

const canSubmit = computed(() => dirty.value || props.allowContinue)

function submit(): void {
  if (!props.allowContinue) return void review()
  if (!snapshot.value) return
  if (!checkPage()) return
  if (dirty.value) {
    try {
      stageBootstrapConfig(workspace.value, etag.value, draft.value, snapshot.value.fields, operations.value, sensitiveValues.value)
    } catch (error) {
      showError(error)
      return
    }
    snapshot.value.config = cloneConfig(draft.value)
    clearSecrets()
  }
  emit("saved", workspace.value)
}
trackUnsavedChanges(dirty)

const restartCount = computed(() =>
  changes.value.filter((change) => ["restart", "rebuild"].includes(effectMark(change.field) ?? "")).length,
)
const migrateCount = computed(() => changes.value.filter((change) => change.field.effect === "data_migrate").length)
const baseDomain = computed(() => {
  const explicit = documentValue(draft.value, ["global", "base_domain"])
  if (explicit.present && typeof explicit.value === "string") return explicit.value
  return fields.value.find((field) => field.path === "global.base_domain")?.default ?? ""
})
const errorText = computed(() => (errorCode.value === null ? "" : problemMessage(props.locale, errorCode.value)))
const lockRefresh = computed(() => validation.value?.changes.some((change) => change.apply === "update-modules-then-apply") ?? false)

const groupLabels = computed<Record<FieldGroup, string>>(() => ({
  access: text.value.groupAccess,
  identity: text.value.groupIdentity,
  storage: text.value.groupStorage,
  features: text.value.groupFeatures,
  resources: text.value.groupResources,
  schedule: text.value.groupSchedule,
  logging: text.value.groupLogging,
  localization: text.value.groupLocalization,
  credentials: text.value.groupCredentials,
  integration: text.value.groupIntegration,
  other: text.value.groupOther,
}))

function fill(template: string, value: number | string): string {
  return template.replace("{n}", String(value)).replace("{v}", String(value))
}

function showError(error: unknown): void {
  if (error instanceof APIProblemError) errorCode.value = error.code
  else if (error instanceof Error && error.message.startsWith("config_")) errorCode.value = error.message
  else errorCode.value = "request_failed"
}

function clearSecrets(): void {
  for (const path of Object.keys(sensitiveValues.value)) sensitiveValues.value[path] = ""
  sensitiveValues.value = {}
  sensitiveOperations.value = {}
}

function discardValidation(): void {
  for (const mutation of Object.values(validatedCandidate.value?.sensitive ?? {})) {
    if (mutation.operation === "set") mutation.value = ""
  }
  validatedCandidate.value = null
  validation.value = null
}

function acceptSnapshot(next: ConfigSnapshot, nextETag: string | null): void {
  snapshot.value = next
  etag.value = nextETag
  draft.value = cloneConfig(next.config)
}

async function load(): Promise<void> {
  if (workspace.value === "" || activity.value !== null) return
  activity.value = "load"
  errorCode.value = null
  clearSecrets()
  discardValidation()
  fieldErrors.value = {}
  pageErrors.value = {}
  try {
    const result = await (props.allowContinue ? getBootstrapConfig : getWorkspaceConfig)(workspace.value, props.locale)
    acceptSnapshot(result.data, result.etag)
  } catch (error) {
    showError(error)
  } finally {
    activity.value = null
  }
}

function edited(field: ConfigField): void {
  discardValidation()
  errorCode.value = null
  delete fieldErrors.value[field.path]
  delete pageErrors.value[field.path]
}

function setField(field: ConfigField, value: unknown): void {
  edited(field)
  setDocumentValue(draft.value, field.document_path, value)
}

function unsetField(field: ConfigField): void {
  edited(field)
  removeDocumentValue(draft.value, field.document_path)
}

function invalidField(field: ConfigField, code: string): void {
  discardValidation()
  fieldErrors.value[field.path] = code
}

function secretField(field: ConfigField, operation: SensitiveOperation, value: string): void {
  edited(field)
  sensitiveOperations.value[field.path] = operation
  sensitiveValues.value[field.path] = operation === "set" ? value : ""
}

function discard(): void {
  if (snapshot.value === null) return
  draft.value = cloneConfig(snapshot.value.config)
  clearSecrets()
  discardValidation()
  fieldErrors.value = {}
  pageErrors.value = {}
  errorCode.value = null
}

async function review(): Promise<void> {
  if (activity.value !== null || snapshot.value === null || !dirty.value) return
  if (Object.keys(fieldErrors.value).length > 0) {
    errorCode.value = "config_candidate_invalid"
    return
  }
  activity.value = "validate"
  errorCode.value = null
  discardValidation()
  try {
    const candidate = buildConfigCandidate(draft.value, operations.value, sensitiveValues.value)
    const result = await validateWorkspaceConfig(workspace.value, candidate, props.csrf)
    const current = validatorFromETag(etag.value)
    if (snapshot.value.managed && (current === null || result.base_validator !== current)) {
      throw new APIProblemError({ code: "config_precondition_failed" })
    }
    validation.value = result
    validatedCandidate.value = {
      config: cloneConfig(result.config),
      ...(candidate.sensitive === undefined ? {} : { sensitive: structuredClone(candidate.sensitive) }),
    }
    reviewOpen.value = true
  } catch (error) {
    if (error instanceof APIProblemError && error.code === "config_precondition_failed") conflictOpen.value = true
    else showError(error)
  } finally {
    activity.value = null
  }
}

function confirmReview(): void {
  reviewOpen.value = false
  if (validation.value?.changes.some((change) => change.effect === "data_migrate")) migrateOpen.value = true
  else void save()
}

async function save(): Promise<void> {
  migrateOpen.value = false
  if (snapshot.value === null || validatedCandidate.value === null || activity.value !== null) return
  activity.value = "save"
  errorCode.value = null
  try {
    const result = await putWorkspaceConfig(
      workspace.value, validatedCandidate.value, props.csrf, snapshot.value.managed, etag.value, props.locale,
    )
    acceptSnapshot({
      api_version: result.data.api_version,
      workspace_id: result.data.workspace_id,
      managed: true,
      config: result.data.config,
      available_modules: result.data.available_modules,
      fields: result.data.fields,
    }, result.etag)
    clearSecrets()
    discardValidation()
    conflicts.value = []
    if (!props.allowContinue) notify("success", text.value.savedTitle, text.value.savedNext)
    emit("saved", workspace.value)
  } catch (error) {
    if (error instanceof APIProblemError && error.code === "config_precondition_failed") conflictOpen.value = true
    else showError(error)
  } finally {
    activity.value = null
  }
}

// Loads the latest configuration and replays the local edits on it. Secret
// operations stay as they are; they apply to whatever value is stored.
async function reloadKeepingChanges(): Promise<void> {
  conflictOpen.value = false
  if (activity.value !== null) return
  const local = changes.value
  activity.value = "load"
  errorCode.value = null
  discardValidation()
  try {
    const result = await getWorkspaceConfig(workspace.value, props.locale)
    const latest = cloneConfig(result.data.config)
    conflicts.value = replayChanges(latest, local).map((field) => field.path)
    snapshot.value = result.data
    etag.value = result.etag
    draft.value = latest
  } catch (error) {
    showError(error)
  } finally {
    activity.value = null
  }
}

function changeFor(change: PendingChange): ConfigChange | undefined {
  return validation.value?.changes.find((item) => item.path === change.field.path)
}

// The field as it read before this edit: what it inherited may change too.
function savedField(field: ConfigField): ConfigField {
  if (snapshot.value === null) return field
  return inheritedFields(snapshot.value.fields, snapshot.value.config).find((item) => item.path === field.path) ?? field
}

function shownValue(change: PendingChange, side: "before" | "after"): string {
  const value = change[side]
  if (change.secret !== undefined) {
    if (side === "after" && change.secret === "set") return text.value.reviewSecretReplace
    return value.present ? text.value.reviewSecretSet : text.value.reviewSecretUnset
  }
  if (!value.present) {
    return `${unsetValue(side === "before" ? savedField(change.field) : change.field)} ${text.value.reviewDefault}`.trim()
  }
  return value.text === "" ? "\"\"" : value.text
}

function impactText(effect: string): string {
  switch (effectMark({ effect })) {
    case "sync": return text.value.effectSync
    case "restart": return text.value.effectRestart
    case "rebuild": return text.value.effectRebuild
    case "migrate": return text.value.effectMigrate
    case "rotate": return text.value.effectRotate
    case "locked": return text.value.lockAfterDeploy
    default: return "—"
  }
}

const migrateImpact = computed(() =>
  (validation.value?.changes ?? []).filter((change) => change.effect === "data_migrate").map((change) => change.path),
)
// Server-side changes that no form field explains, such as normalization.
const otherChanges = computed(() =>
  (validation.value?.changes ?? []).filter((item) => !changes.value.some((change) => change.field.path === item.path)),
)

// Field names and help come from the server in the requested language. A
// language switch refetches them but keeps the draft and its base version.
async function reloadFieldText(): Promise<void> {
  if (snapshot.value === null || activity.value !== null) return
  try {
    const result = await (props.allowContinue ? getBootstrapConfig : getWorkspaceConfig)(workspace.value, props.locale)
    if (snapshot.value !== null) snapshot.value = { ...snapshot.value, fields: result.data.fields }
  } catch (error) {
    showError(error)
  }
}

watch(workspace, load, { immediate: true })
watch(() => props.locale, reloadFieldText)
onBeforeUnmount(() => {
  clearSecrets()
  discardValidation()
})
</script>

<template>
  <section class="settings" aria-live="polite">
    <header class="settings-header">
      <div>
        <h2>{{ scope === "global" ? text.settingsGlobalTitle : text.settingsModuleTitle }}</h2>
        <p>{{ scope === "global" ? text.settingsGlobalHelp : text.settingsModuleHelp }}</p>
      </div>
      <label v-if="scope === 'module' && module === undefined && moduleChoices.length" class="field settings-module">
        <span>{{ text.settingsModulePick }}</span>
        <select v-model="selectedModule">
          <option v-for="name in moduleChoices" :key="name" :value="name">{{ name }}</option>
        </select>
      </label>
    </header>

    <p v-if="activity === 'load' && snapshot === null" class="muted">{{ text.settingsLoading }}</p>
    <p v-if="errorCode" class="error-message" role="alert"><strong>{{ text.errorTitle }}</strong> {{ errorText }}</p>

    <template v-if="snapshot">
      <p v-if="scope === 'module' && selectedModule === ''" class="empty-state">{{ text.settingsModuleEmpty }}</p>
      <p v-else-if="scopedFields.length === 0" class="empty-state">{{ text.settingsNoFields }}</p>

      <template v-else>
        <aside v-if="missingGopeedService" class="callout callout-warning" role="note">{{ text.gopeedServiceHelp }}</aside>
        <aside v-if="required.length" class="callout callout-warning" role="note">
          <strong>{{ text.requiredTitle }}</strong>
          <span>{{ required.map((field) => field.label || field.parameter).join(", ") }}</span>
        </aside>
        <aside v-if="conflicts.length" class="callout callout-warning" role="note">
          <strong>{{ text.conflictFields }}</strong>
          <code v-for="path in conflicts" :key="path">{{ path }}</code>
        </aside>

        <label class="field settings-search">
          <span class="visually-hidden">{{ text.settingsSearch }}</span>
          <input v-model="query" type="search" :placeholder="text.settingsSearchPlaceholder" :aria-label="text.settingsSearch" />
        </label>
        <p v-if="sections.length === 0" class="empty-state">{{ text.settingsSearchEmpty }}</p>

        <!-- Everyday fields by section; every advanced field sits in one fold
             at the end, still grouped by section (CONSOLEUX-R-040). -->
        <section v-for="section in sections.filter((item) => item.fields.length > 0)" :key="section.group" class="settings-section">
          <h3>{{ groupLabels[section.group] }}</h3>
          <ConfigFieldControl
              v-for="field in section.fields"
              :key="field.path"
              :field="field"
              :value="fieldValue(draft, field)"
              :text="text"
              :locale="locale"
              :disabled="activity !== null"
              :base-domain="baseDomain"
              :secret-operation="sensitiveOperations[field.path] ?? 'unchanged'"
              :secret-value="sensitiveValues[field.path] ?? ''"
              :conflict="conflicts.includes(field.path)"
              :error="fieldError(field.path)"
              @set="setField(field, $event)"
              @unset="unsetField(field)"
              @invalid="invalidField(field, $event)"
              @secret="(operation, value) => secretField(field, operation, value)"
            />
        </section>
        <details v-if="advancedCount > 0" class="settings-advanced" :open="query.trim() !== ''" data-settings-advanced>
          <summary>{{ fill(text.settingsAdvanced, advancedCount) }}</summary>
          <section v-for="section in sections.filter((item) => item.advanced.length > 0)" :key="section.group" class="settings-section">
            <h4>{{ groupLabels[section.group] }}</h4>
            <ConfigFieldControl
                v-for="field in section.advanced"
                :key="field.path"
                :field="field"
                :value="fieldValue(draft, field)"
                :text="text"
                :locale="locale"
                :disabled="activity !== null"
                :base-domain="baseDomain"
                :secret-operation="sensitiveOperations[field.path] ?? 'unchanged'"
                :secret-value="sensitiveValues[field.path] ?? ''"
                :conflict="conflicts.includes(field.path)"
                :error="fieldError(field.path)"
                @set="setField(field, $event)"
                @unset="unsetField(field)"
                @invalid="invalidField(field, $event)"
                @secret="(operation, value) => secretField(field, operation, value)"
              />
          </section>
        </details>
      </template>

      <div class="save-bar" role="region" :aria-label="text.reviewTitle">
        <p>
          <template v-if="dirty">
            <strong>{{ fill(text.saveBarCount, changes.length) }}</strong>
            <span v-if="restartCount"> · {{ fill(text.saveBarRestart, restartCount) }}</span>
            <span v-if="migrateCount" class="warning-text"> · {{ fill(text.saveBarMigrate, migrateCount) }}</span>
          </template>
          <span v-else class="muted">{{ text.saveBarNone }}</span>
        </p>
        <div class="save-bar-actions">
          <button type="button" class="secondary-button" :disabled="!dirty || activity !== null" @click="discard">{{ text.discardChanges }}</button>
          <button type="button" class="primary-button" :disabled="!canSubmit || activity !== null" @click="submit">
            {{ activity === "validate" ? text.validating : activity === "save" ? text.saving : saveLabel ?? text.saveAndPlan }}
          </button>
        </div>
      </div>
    </template>

    <ModalDialog :open="reviewOpen" :title="text.reviewTitle" :close-label="text.reviewBack" variant="drawer" @close="reviewOpen = false">
      <p>{{ text.reviewHelp }}</p>
      <p v-if="lockRefresh && !allowContinue" class="callout callout-warning">{{ text.lockRefreshHint }}</p>
      <div class="table-wrap">
        <table class="review-table">
          <thead>
            <tr>
              <th>{{ text.reviewSetting }}</th>
              <th>{{ text.reviewBefore }}</th>
              <th>{{ text.reviewAfter }}</th>
              <th>{{ text.reviewImpact }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="change in changes" :key="change.field.path">
              <td>{{ change.field.label || change.field.parameter }}<br /><code>{{ change.field.path }}</code></td>
              <td>{{ shownValue(change, "before") }}</td>
              <td>{{ shownValue(change, "after") }}</td>
              <td :class="{ 'warning-text': change.field.effect === 'data_migrate' }">
                {{ impactText(changeFor(change)?.effect ?? change.field.effect) }}
              </td>
            </tr>
            <tr v-for="item in otherChanges" :key="`server:${item.path}`">
              <td><code>{{ item.path }}</code></td>
              <td colspan="2">{{ item.change }}</td>
              <td>{{ impactText(item.effect) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <template #actions>
        <button type="button" class="secondary-button" @click="reviewOpen = false">{{ text.reviewBack }}</button>
        <button type="button" class="primary-button" :disabled="validatedCandidate === null" @click="confirmReview">{{ text.reviewConfirm }}</button>
      </template>
    </ModalDialog>

    <ConfirmDialog
      :open="migrateOpen"
      :title="text.migrateTitle"
      :help="text.migrateHelp"
      :impact-label="text.reviewImpact"
      :impact="migrateImpact"
      :typed-name="workspaceId"
      :typed-name-label="text.migrateTyped"
      :confirm-label="text.reviewConfirm"
      :cancel-label="text.reviewBack"
      danger
      @confirm="save"
      @cancel="migrateOpen = false"
    />

    <ModalDialog :open="conflictOpen" :title="text.conflictTitle" :close-label="text.reviewBack" @close="conflictOpen = false">
      <p>{{ text.conflictHelp }}</p>
      <template #actions>
        <button type="button" class="secondary-button" @click="conflictOpen = false">{{ text.reviewBack }}</button>
        <button type="button" class="primary-button" @click="reloadKeepingChanges">{{ text.conflictReload }}</button>
      </template>
    </ModalDialog>
  </section>
</template>
