<script setup lang="ts">
// REQUIREMENTS: CONSOLEUX-R-053 CONSOLEUX-R-059
// First-run Module selection: one card per Module with its icon, name and
// summary. Selecting a card also selects the Modules it requires; the choice
// is staged until the final configuration review.
import { computed, onBeforeUnmount, onMounted, ref, toRef, watch } from "vue"

import { rememberedSelection, rememberSelection } from "../preferences"
import { getBootstrapConfig, stageBootstrapConfig } from "../config/bootstrapDraft"
import { newIdempotencyKey } from "../api/deployment"
import { openJobEventStream } from "../api/job-events"
import { getWorkspaceModules, updateWorkspaceModules } from "../api/modules"
import { waitForJob } from "../api/setup"
import { APIProblemError, problemMessage } from "../api/problems"
import type { components } from "../api/schema"
import ModalDialog from "../components/ModalDialog.vue"
import SkeletonList from "../components/SkeletonList.vue"
import { cloneConfig, selectedModuleNames, setModuleSelected } from "../config/model"
import { appendVisibleJobEvent, jobEventText, type VisibleJobEvent } from "../jobs/model"
import { ElAlert, ElButton, ElCollapse, ElCollapseItem, ElProgress } from "../ui"
import { formatList } from "../i18n/format"
import { messages, type Locale } from "../i18n/messages"
import { routeHref } from "../nav"
import { notify } from "../shell/notify"
import ModuleCard from "./ModuleCard.vue"
import {
  categoryOrder,
  contractProvider,
  consumedCapabilities,
  deselectModule,
  documentPathValue,
  ruleValue,
  exclusiveCapabilityNames,
  exclusiveProvider,
  selectExclusive,
  splitIAMProviders,
  setDocumentPathValue,
  type CapabilityRule,
  missingCapabilities,
  missingDependencies,
  moduleCardSummary,
  moduleCardTitle,
  moduleIndex,
  moduleGroups,
  moduleMatches,
  neededBy,
  selectModule,
  selectionChanges,
  unpreparedModules,
  type ModuleState,
} from "./selection"

type ConfigSnapshot = components["schemas"]["ConfigSnapshotResponse"]

const props = defineProps<{
  workspaceId: string
  csrf: string
  locale: Locale
}>()
const emit = defineEmits<{ saved: [workspace: string] }>()

const workspace = toRef(props, "workspaceId")
const text = computed(() => messages[props.locale])
const modules = ref<ModuleState[]>([])
const config = ref<ConfigSnapshot | null>(null)
const etag = ref<string | null>(null)
const saved = ref<Set<string>>(new Set())
const selected = ref<Set<string>>(new Set())
const query = ref("")
const onlySelected = ref(false)
const loading = ref(false)
const saving = ref(false)
const errorCode = ref<string | null>(null)
const errorDetail = ref("")

const index = computed(() => moduleIndex(modules.value))
const visible = computed(() =>
  modules.value.filter((module) => (!onlySelected.value || selected.value.has(module.name)) && moduleMatches(module, query.value)),
)
// Leaves a person picks come first, grouped by category; infrastructure
// (what other Modules depend on) sits in a folded section, and add-ons appear
// on their parent's card (CONSOLEUX-R-059). A search opens the fold.
const groups = computed(() => moduleGroups(modules.value))
const kindOf = (module: ModuleState) => groups.value.get(module.name)?.kind ?? "selectable"
const selectableGroups = computed(() => {
  const byCategory = new Map<string, ModuleState[]>()
  for (const module of visible.value) {
    const group = groups.value.get(module.name)
    if (group?.kind !== "selectable") continue
    byCategory.set(group.category, [...(byCategory.get(group.category) ?? []), module])
  }
  const rank = (category: string) => (categoryOrder.includes(category) ? categoryOrder.indexOf(category) : categoryOrder.length)
  return [...byCategory.entries()].sort(([left], [right]) => rank(left) - rank(right) || left.localeCompare(right))
})
const systemModules = computed(() => visible.value.filter((module) => kindOf(module) === "infrastructure"))
// Infrastructure is grouped by category too: network, certificates,
// accounts and directory, databases ...
const systemGroups = computed(() => {
  const byCategory = new Map<string, ModuleState[]>()
  for (const module of systemModules.value) {
    const category = module.category || "other"
    byCategory.set(category, [...(byCategory.get(category) ?? []), module])
  }
  const rank = (category: string) => (categoryOrder.includes(category) ? categoryOrder.indexOf(category) : categoryOrder.length)
  return [...byCategory.entries()].sort(([left], [right]) => rank(left) - rank(right) || left.localeCompare(right))
})
function addonsOf(parent: ModuleState): ModuleState[] {
  return modules.value.filter((module) => { const group = groups.value.get(module.name); return group?.kind === "addon" && group.parent === parent.name })
}
function contractName(contract: string): string {
  const key = `contract_${contract}` as keyof typeof text.value
  return (text.value[key] as string | undefined) ?? contract
}

function categoryName(category: string): string {
  const key = `category_${category}` as keyof typeof text.value
  return (text.value[key] as string | undefined) ?? category
}
const componentsSelected = computed(() => modules.value.filter((module) => kindOf(module) === "infrastructure" && selected.value.has(module.name)).length)
const componentsOpen = ref(false)
watch(query, (value) => { if (value.trim() !== "") componentsOpen.value = true })
const changes = computed(() => selectionChanges(saved.value, selected.value))
// The runner's provider rules, from the Module list (CONSOLEUX-R-065).
const rules = ref<CapabilityRule[]>([])
// identity.iam split by protocol: the page then neither replaces IAM providers
// nor writes identity.iam.provider; the pair is edited in the config file.
const iamSplit = computed(() => (config.value ? splitIAMProviders(config.value.config as Record<string, unknown>) : null))
const exclusive = computed(() => exclusiveCapabilityNames(rules.value).filter((name) => name !== "iam" || iamSplit.value === null))
// Explicit providers (identity.iam.provider) whose saved value no longer
// matches the selection; saving writes them.
const providerChanges = computed(() => rules.value
  .filter((rule) => rule.config_path.length > 0 && (rule.name !== "iam" || iamSplit.value === null))
  .map((rule) => {
    const raw = config.value ? documentPathValue(config.value.config as Record<string, unknown>, rule.config_path) : undefined
    const saved = typeof raw === "string" && raw !== "" ? raw : null
    return { rule, saved, value: ruleValue(rule, selected.value, index.value, saved) }
  })
  .filter(({ saved, value }) => saved !== value))
const dirty = computed(() => changes.value.added.length > 0 || changes.value.removed.length > 0 || providerChanges.value.length > 0)
const missing = computed(() => missingCapabilities(selected.value, index.value))

const dependencies = computed(() => missingDependencies(selected.value, index.value))
// Selected earlier (a remembered or saved selection) but not deployable yet.
const unprepared = computed(() => [...selected.value].filter((name) => index.value.get(name)?.host_prerequisite).sort())
const canContinue = computed(() => !loading.value && selected.value.size > 0 && dependencies.value.length === 0 && unprepared.value.length === 0 &&
  missing.value.length === 0 && conflicts.value.length === 0 && iamOutsideSplit.value.length === 0)

function fill(template: string, values: Record<string, string | number>): string {
  return template.replace(/\{(\w+)\}/g, (_, key: string) => String(values[key] ?? ""))
}

function names(list: readonly string[]): string {
  const titles = list.map((name) => (index.value.get(name) ? moduleCardTitle(index.value.get(name) as ModuleState) : name))
  return formatList(props.locale, titles)
}

const consumed = computed(() => consumedCapabilities(modules.value))

function capabilityName(capability: string): string {
  const key = `capability_${capability}` as keyof typeof text.value
  return (text.value[key] as string | undefined) ?? capability
}

function badges(module: ModuleState): { text: string; tone: "need" | "provide" }[] {
  return [
    ...(blocked(module) ? [{ text: text.value.selectHostPrepare, tone: "need" as const }] : []),
    ...(module.lifecycle && module.lifecycle !== "release" ? [{ text: text.value.selectBadgeDeveloping, tone: "need" as const }] : []),
    ...module.required_capabilities.map((capability) => ({ text: fill(text.value.selectBadgeNeeds, { capability: capabilityName(capability) }), tone: "need" as const })),
    ...module.provides.filter((capability) => consumed.value.has(capability))
      .map((capability) => ({ text: fill(text.value.selectBadgeProvides, { capability: capabilityName(capability) }), tone: "provide" as const })),
  ]
}

function notes(module: ModuleState): string[] {
  const out: string[] = []
  if (blocked(module)) out.push(fill(text.value.selectHostPrepareHelp, { names: names(unpreparedModules(module.name, index.value, selected.value)) }))
  const group = groups.value.get(module.name)
  const requires = module.requires.filter((name) => group?.kind !== "addon" || name !== group.parent)
  if (requires.length > 0) out.push(fill(text.value.selectNeeds, { names: names(requires) }))
  for (const contract of module.contracts) {
    if (contract.optional) continue
    const chosen = contractProvider(contract, selected.value, index.value)
    const others = modules.value
      .filter((item) => item.name !== chosen && item.provides_contracts.some((provider) => provider.name === contract.name && contract.interfaces.includes(provider.interface)))
      .map((item) => item.name)
    const label = contractName(contract.name)
    out.push(others.length > 0
      ? fill(text.value.selectContractChoice, { contract: label, chosen: chosen ? names([chosen]) : "—", others: names(others) })
      : fill(text.value.selectContract, { contract: label, chosen: chosen ? names([chosen]) : "—" }))
  }
  if (locked(module)) out.push(fill(text.value.selectAutoBy, { names: names(neededBy(module.name, selected.value, index.value)) }))
  return out
}

// Choosing a provider for a missing capability (iam ...).
const chooser = ref<string | null>(null)
const chooserProviders = computed(() => missing.value.find((item) => item.capability === chooser.value)?.providers.map((name) => index.value.get(name)).filter((module): module is ModuleState => module !== undefined) ?? [])

function chooseProvider(module: ModuleState): void {
  pick(module)
  chooser.value = null
}

// Selecting a Module; an IAM provider replaces the one already selected and
// says so (CONSOLEUX-R-064).
function pick(module: ModuleState): void {
  const result = selectExclusive(selected.value, module.name, index.value, exclusive.value)
  selected.value = result.selected
  if (result.replaced.length > 0) {
    notify("info", text.value.selectReplacedTitle, fill(text.value.selectReplaced, { chosen: names([module.name]), replaced: names(result.replaced) }))
  }
}

function toggle(module: ModuleState): void {
  if (saving.value || (blocked(module) && !selected.value.has(module.name))) return
  if (selected.value.has(module.name)) selected.value = deselectModule(selected.value, module.name, index.value)
  else pick(module)
}

// More than one provider of an exclusive capability, e.g. from an older save.
const conflicts = computed(() => exclusive.value
  .map((capability) => ({ capability, providers: [...selected.value].filter((name) => index.value.get(name)?.provides.includes(capability)).sort() }))
  .filter((item) => item.providers.length > 1))

// Selected IAMs that the split identity.iam does not name.
const iamOutsideSplit = computed(() => {
  const split = iamSplit.value
  if (split === null) return []
  return [...selected.value].filter((name) => index.value.get(name)?.provides.includes("iam") && !split.providers.includes(name)).sort()
})

// Needs a host prepared on the Host page, which opens after the first deployment.
function blocked(module: ModuleState): boolean {
  return unpreparedModules(module.name, index.value, selected.value).length > 0
}

function locked(module: ModuleState): boolean {
  return selected.value.has(module.name) && neededBy(module.name, selected.value, index.value).length > 0
}

function showError(error: unknown): void {
  errorCode.value = error instanceof APIProblemError ? error.code : "request_failed"
  errorDetail.value = error instanceof APIProblemError ? error.detail : ""
}

// A workspace fresh from setup has no Modules until the first Module
// update downloads them. That runs here on its own, with its progress and
// activity shown, and the list loads when it is done.
interface ModuleFetch {
  job: string
  current: number
  total: number
  item: string
  events: VisibleJobEvent[]
  failed: string
}
const fetching = ref<ModuleFetch | null>(null)
const fetchLogOpen = ref<string[]>([])
const fetchPercent = computed(() => (fetching.value && fetching.value.total > 0 ? Math.round((fetching.value.current / fetching.value.total) * 100) : 0))
let fetchAttempted = false
let closeFetchStream: (() => void) | null = null

async function fetchModules(): Promise<void> {
  fetchAttempted = true
  errorCode.value = null
  closeFetchStream?.()
  let id: string
  try {
    id = (await updateWorkspaceModules(workspace.value, { mode: "update" }, props.csrf, newIdempotencyKey())).job.id
  } catch (error) {
    showError(error)
    return
  }
  fetching.value = { job: id, current: 0, total: 0, item: "", events: [], failed: "" }
  const source = openJobEventStream(id, {
    onEvent(event) {
      const current = fetching.value
      if (current === null || current.job !== id) return
      const data = event.data ?? {}
      current.events = appendVisibleJobEvent(current.events, event)
      if (event.kind === "progress" && data.phase === "module-update") {
        if (typeof data.current === "number") current.current = data.current
        if (typeof data.total === "number") current.total = data.total
        if (typeof data.item === "string") current.item = data.item
      }
    },
    // The job state below decides; the stream only shows activity.
    onProblem() {},
    onDisconnect() {},
  })
  closeFetchStream = () => source.close()
  const finished = await waitForJob(id)
  source.close()
  if (fetching.value?.job !== id) return
  if (finished.status !== "succeeded") {
    const error = finished.error as { code?: string; message?: string } | undefined
    fetching.value.failed = error?.code ? problemMessage(props.locale, error.code) : (error?.message ?? finished.status)
    fetchLogOpen.value = ["log"]
    return
  }
  fetching.value = null
  await load()
}

async function load(): Promise<void> {
  loading.value = true
  errorCode.value = null
  try {
    const [list, snapshot] = await Promise.all([
      getWorkspaceModules(workspace.value, props.locale),
      getBootstrapConfig(workspace.value, props.locale),
    ])
    modules.value = list.data.modules
    rules.value = list.data.capabilities
    config.value = snapshot.data
    etag.value = snapshot.etag
    const current = new Set(selectedModuleNames(snapshot.data.config))
    saved.value = current
    const remembered = rememberedSelection(workspace.value, snapshot.etag)
    const valid = remembered?.every(name => index.value.has(name))
    selected.value = new Set(remembered && valid ? remembered : current)
    if (remembered && !valid) rememberSelection(workspace.value, null, null)
  } catch (error) {
    if (error instanceof APIProblemError && error.code === "module_view_missing" && !fetchAttempted) {
      loading.value = false
      await fetchModules()
      return
    }
    showError(error)
  } finally {
    loading.value = false
  }
}

function discard(): void {
  selected.value = new Set(saved.value)
}

async function save(): Promise<void> {
  if (config.value === null || !canContinue.value || saving.value) return
  saving.value = true
  errorCode.value = null
  try {
    if (!dirty.value) return emit("saved", workspace.value)
    const draft = cloneConfig(config.value.config)
    for (const name of changes.value.added) setModuleSelected(draft, name, true)
    for (const name of changes.value.removed) setModuleSelected(draft, name, false)
    // The runner signs everyone in through identity.iam.provider; it follows
    // the IAM provider chosen here.
    for (const { rule, value } of providerChanges.value) setDocumentPathValue(draft as Record<string, unknown>, rule.config_path, value)
    stageBootstrapConfig(workspace.value, etag.value, draft, config.value.fields)
    config.value.config = draft
    saved.value = new Set(selected.value)
    // Refresh the lock only after the bootstrap configuration review.
    emit("saved", workspace.value)
  } catch (error) {
    showError(error)
  } finally {
    saving.value = false
  }
}

watch(selected, names => {
  if (!loading.value && config.value) rememberSelection(workspace.value, etag.value, names)
}, { flush: "sync" })

onMounted(load)
watch(workspace, () => {
  fetchAttempted = false
  fetching.value = null
  void load()
})
onBeforeUnmount(() => closeFetchStream?.())
</script>

<template>
  <section class="page-card module-selection" aria-labelledby="module-selection-title" data-module-selection>
    <div class="page-header">
      <h2 id="module-selection-title">{{ text.selectTitle }}</h2>
      <p class="muted">{{ text.selectIntro }}</p>
    </div>

    <div class="toolbar">
      <input v-model="query" type="search" :placeholder="text.selectSearch" :aria-label="text.selectSearch" />
      <label class="checkbox-line">
        <input v-model="onlySelected" type="checkbox" />
        <span>{{ text.selectOnlySelected }}</span>
      </label>
    </div>

    <section v-if="fetching" class="module-fetch" aria-live="polite" data-module-fetch>
      <ElAlert v-if="fetching.failed" type="error" :title="text.selectFetchFailed" :description="fetching.failed" :closable="false" show-icon />
      <template v-else>
        <h3>{{ text.selectFetchTitle }}</h3>
        <p class="muted">{{ text.selectFetchHelp }}</p>
        <ElProgress color="var(--running-accent)" v-if="fetching.total > 0" :percentage="fetchPercent" :stroke-width="10" />
        <ElProgress color="var(--running-accent)" v-else :percentage="100" :indeterminate="true" :show-text="false" :duration="2" />
        <p class="muted">{{ fetching.total > 0 ? fill(text.selectFetchProgress, { current: fetching.current, total: fetching.total, item: fetching.item }) : text.selectFetchStarting }}</p>
      </template>
      <ElCollapse v-if="fetching.events.length" v-model="fetchLogOpen">
        <ElCollapseItem name="log" :title="text.selectFetchLog">
          <ol class="module-fetch-log" data-module-fetch-log>
            <li v-for="event in fetching.events" :key="event.id">{{ jobEventText(text, event) }}</li>
          </ol>
        </ElCollapseItem>
      </ElCollapse>
      <ElButton v-if="fetching.failed" type="primary" data-module-fetch-retry @click="fetchModules">{{ text.selectFetchRetry }}</ElButton>
    </section>
    <p v-if="errorCode" class="error-message" role="alert">{{ problemMessage(locale, errorCode) }} {{ errorDetail }}</p>
    <SkeletonList v-if="fetching && !fetching.failed" :rows="4" :label="text.selectFetchTitle" />
    <SkeletonList v-else-if="loading && modules.length === 0" :rows="4" :label="text.selectLoading" />
    <p v-else-if="visible.length === 0 && !fetching" class="empty-state">{{ text.selectEmpty }}</p>

    <template v-else>
      <section v-for="[category, items] in selectableGroups" :key="category" class="module-category" :data-module-category="category">
        <h3>{{ categoryName(category) }}</h3>
        <ul class="module-cards" role="list">
        <li v-for="module in items" :key="module.name">
          <ModuleCard
            :module="module" :workspace="workspace" :selected="selected.has(module.name)" :locked="locked(module)"
            :disabled="saving || (blocked(module) && !selected.has(module.name))" :notes="notes(module)" :badges="badges(module)" @toggle="toggle(module)"
          />
          <div v-if="addonsOf(module).length > 0" class="module-addons" data-module-addons>
            <span class="module-addons-title">{{ text.selectAddons }}</span>
            <label v-for="addon in addonsOf(module)" :key="addon.name" class="checkbox-line" :data-module-addon="addon.name">
              <input type="checkbox" :checked="selected.has(addon.name)" :disabled="saving || locked(addon) || (blocked(addon) && !selected.has(addon.name))" @change="toggle(addon)" />
              <span><strong>{{ moduleCardTitle(addon) }}</strong> — {{ moduleCardSummary(addon) }}<template v-if="blocked(addon)"> · {{ text.selectHostPrepare }}</template></span>
            </label>
          </div>
        </li>
        </ul>
      </section>
      <details v-if="systemModules.length > 0" class="module-components" :open="componentsOpen" data-module-components @toggle="componentsOpen = ($event.target as HTMLDetailsElement).open">
        <summary>{{ fill(text.selectComponents, { selected: componentsSelected, total: systemModules.length }) }}</summary>
        <p class="muted">{{ text.selectComponentsHelp }}</p>
        <section v-for="[category, items] in systemGroups" :key="category" class="module-category" :data-system-category="category">
          <h4>{{ categoryName(category) }}</h4>
          <ul class="module-cards" role="list">
            <li v-for="module in items" :key="module.name">
              <ModuleCard
                :module="module" :workspace="workspace" :selected="selected.has(module.name)" :locked="locked(module)"
                :disabled="saving || (blocked(module) && !selected.has(module.name))" :notes="notes(module)" :badges="badges(module)" @toggle="toggle(module)"
              />
            </li>
          </ul>
        </section>
      </details>
    </template>

    <div class="module-selection-bar" data-selection-bar>
      <div class="module-selection-summary">
        <strong>{{ fill(text.selectCount, { count: selected.size }) }}</strong>
        <!-- Everything counted, including Modules a new workspace starts with. -->
        <span v-if="selected.size > 0" data-selected-names>{{ names([...selected].sort()) }}</span>
        <span v-if="changes.removed.length > 0">{{ fill(text.selectRemoved, { names: names(changes.removed) }) }}</span>
        <span v-for="item in conflicts" :key="`conflict-${item.capability}`" class="module-selection-missing" role="status" data-capability-conflict>
          ▲ {{ fill(text.selectConflict, { capability: capabilityName(item.capability), names: names(item.providers) }) }}
        </span>
        <span v-if="iamSplit !== null" role="status" data-iam-split>
          {{ fill(text.selectIAMSplit, { oidc: iamSplit.oidc ? names([iamSplit.oidc]) : "—", saml: iamSplit.saml ? names([iamSplit.saml]) : "—" }) }}
        </span>
        <span v-if="iamOutsideSplit.length > 0" class="module-selection-missing" role="status" data-capability-conflict>
          ▲ {{ fill(text.selectIAMOutsideSplit, { names: names(iamOutsideSplit) }) }}
        </span>
        <span v-if="!selected.size && !loading" class="module-selection-missing" role="status">{{ text.firstRunModulesNone }}</span>
        <span v-if="unprepared.length" class="module-selection-missing" role="status" data-host-unprepared>
          ▲ {{ fill(text.selectHostPrepareHelp, { names: names(unprepared) }) }}
        </span>
        <span v-if="dependencies.length" class="module-selection-missing" role="status" data-missing-dependencies>
          ▲ {{ fill(text.selectNeeds, { names: names(dependencies) }) }}
        </span>
        <span v-for="item in missing" :key="item.capability" class="module-selection-missing" role="status" data-missing-capability>
          ▲ {{ fill(item.providers.length > 0 ? text.selectMissingProvider : text.selectNoProvider, { capability: capabilityName(item.capability), names: names(item.neededBy) }) }}
          <button v-if="item.providers.length > 0" type="button" class="text-button" :disabled="saving" @click="chooser = item.capability">{{ text.selectChooseProvider }}</button>
        </span>
      </div>
      <div class="config-actions">
        <button v-if="dirty" type="button" class="secondary-button" :disabled="saving" @click="discard">{{ text.selectDiscard }}</button>
        <button type="button" class="primary-button" :disabled="!canContinue || saving" @click="save">{{ text.selectSave }}</button>
      </div>
    </div>
    <ModalDialog
      :open="chooser !== null"
      :title="fill(text.selectProviderTitle, { capability: chooser ? capabilityName(chooser) : '' })"
      :close-label="text.selectProviderClose"
      @close="chooser = null"
    >
      <p class="muted">{{ chooserProviders.length === 1 ? text.selectProviderHelpOne : text.selectProviderHelp }}</p>
      <ul class="module-cards module-provider-cards" role="list" data-provider-chooser>
        <li v-for="module in chooserProviders" :key="module.name">
          <ModuleCard
            :module="module" :workspace="workspace" :selected="selected.has(module.name)" :locked="false"
            :disabled="saving" :notes="notes(module)" :badges="[]" @toggle="chooseProvider(module)"
          />
        </li>
      </ul>
    </ModalDialog>
  </section>
</template>
