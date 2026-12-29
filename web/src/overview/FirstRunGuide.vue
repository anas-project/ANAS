<script setup lang="ts">
// REQUIREMENTS: CONSOLEUX-R-057
// First deployment follows the same five steps as the bootstrap pages.
import { computed, onMounted, ref, toRef, watch } from "vue"

import { bootstrapDraft, getBootstrapConfig } from "../config/bootstrapDraft"
import { listJobs } from "../api/deployment"
import { getWorkspaceModules } from "../api/modules"
import type { components } from "../api/schema"
import { credentialFields, missingRequired } from "../config/controls"
import { documentValue, fieldModuleSelected, selectedModuleNames } from "../config/model"
import { messages, type Locale } from "../i18n/messages"
import { routeHref } from "../nav"
import { missingCapabilities, moduleCardTitle, moduleGroups, moduleIndex, type ModuleState } from "../modules/selection"

type JobSummary = components["schemas"]["JobSummary"]

const props = defineProps<{
  workspaceId: string
  locale: Locale
  refreshRevision: number
}>()

const workspace = toRef(props, "workspaceId")
const text = computed(() => messages[props.locale])
const loaded = ref(false)
const applications = ref<string[]>([])
const missing = ref<{ module: string; label: string }[]>([])
// Capabilities such as iam that a selected Module needs and no selected
// Module provides; step 1 is not done until a provider is chosen.
const missingProviders = ref<string[]>([])
// Selected Modules whose host is not prepared yet (Incus).
const unprepared = ref<string[]>([])
const domain = ref("")
const firstModule = ref<string | null>(null)
const globalMissing = computed(() => missing.value.filter(item => item.module === "global"))
const moduleMissing = computed(() => missing.value.filter(item => item.module !== "global"))
const lastApply = ref<JobSummary | null>(null)

async function load(): Promise<void> {
  try {
    const [config, modules, jobs] = await Promise.all([
      getBootstrapConfig(workspace.value, props.locale),
      getWorkspaceModules(workspace.value, props.locale).catch(() => null),
      listJobs(25).catch(() => null),
    ])
    const document = config.data.config
    const states = new Map((modules?.data.modules ?? []).map((module: ModuleState) => [module.name, module]))
    const groups = moduleGroups([...states.values()])
    const chosen = new Set(selectedModuleNames(document))
    applications.value = [...states.values()]
      .filter((module) => groups.get(module.name)?.kind !== "infrastructure" && chosen.has(module.name))
      .map((module) => moduleCardTitle(module))
    missingProviders.value = missingCapabilities(chosen, moduleIndex([...states.values()])).map((item) => item.capability)
    unprepared.value = [...states.values()].filter((module) => chosen.has(module.name) && module.host_prerequisite).map((module) => moduleCardTitle(module))
    const fields = credentialFields(config.data.fields.filter(field => fieldModuleSelected(document, field)), document, () => "")
    domain.value = String(documentValue(document, ["global", "base_domain"]).value ?? "")
    firstModule.value = fields.find(field => field.module !== "global")?.module ?? null
    missing.value = missingRequired(document, fields, bootstrapDraft()?.operations ?? {}).map((field) => ({ module: field.module, label: field.label || field.parameter }))
    lastApply.value = (jobs?.items ?? []).find((job) => job.kind === "deployment.apply" && job.workspace_id === workspace.value) ?? null
  } catch {
    // The rest of the overview reports load errors.
  } finally {
    loaded.value = true
  }
}

type Step = "modules" | "global" | "settings" | "review" | "deploy"

const next = computed<Step>(() => {
  if (applications.value.length === 0 || missingProviders.value.length > 0 || unprepared.value.length > 0) return "modules"
  if (globalMissing.value.length || !domain.value || domain.value === "example.test") return "global"
  if (moduleMissing.value.length) return "settings"
  return lastApply.value ? "deploy" : "review"
})

const applyState = computed(() => {
  const job = lastApply.value
  if (job === null) return text.value.firstRunDeployNone
  if (job.status === "running" || job.status === "queued") return text.value.firstRunDeployRunning
  if (job.status === "succeeded") return text.value.firstRunDeployDone
  return text.value.firstRunDeployFailed
})

const nextHref = computed(() => {
  switch (next.value) {
    case "modules":
      return routeHref({ page: "modules", workspace: workspace.value })
    case "global":
      return routeHref({ page: "config", workspace: workspace.value })
    case "settings": {
      const module = missing.value[0]?.module
      return routeHref({ page: "config", workspace: workspace.value, tab: module && module !== "global" ? module : null })
    }
    default:
      return routeHref({ page: "deployment", workspace: workspace.value })
  }
})

const nextLabel = computed(() => {
  if (next.value === "modules") return missingProviders.value.length > 0 ? text.value.firstRunChooseProvider : text.value.firstRunStartModules
  if (next.value === "review") return text.value.reviewConfig
  if (next.value === "settings" || next.value === "global") return text.value.firstRunContinueSettings
  return lastApply.value?.status === "failed" ? text.value.firstRunRetryDeploy : text.value.firstRunDeploy
})

function fill(template: string, value: string | number): string {
  return template.replace("{v}", String(value))
}

onMounted(load)
watch([workspace, () => props.refreshRevision, () => props.locale], load)
</script>

<template>
  <section v-if="loaded" class="page-card first-run" aria-labelledby="first-run-title" data-first-run>
    <div class="page-header">
      <div>
        <h2 id="first-run-title">{{ text.firstRunTitle }}</h2>
        <p>{{ text.firstRunHelp }}</p>
      </div>
      <a class="primary-button" :href="nextHref" data-first-run-next>{{ nextLabel }}</a>
    </div>
    <ol class="first-run-steps">
      <li :class="{ current: next === 'modules', done: next !== 'modules' }">
        <a :href="routeHref({ page: 'modules', workspace })"><strong>{{ text.firstRunStepModules }}</strong></a>
        <span>{{ applications.length === 0 ? text.firstRunModulesNone : fill(text.firstRunModulesChosen, applications.join(" · ")) }}</span>
        <span v-for="name in unprepared" :key="name" class="warning-text">▲ {{ name }} · {{ text.selectHostPrepare }}</span>
        <span v-for="capability in missingProviders" :key="capability" class="warning-text">
          ▲ {{ fill(text.firstRunMissingProvider, text[`capability_${capability}` as keyof typeof text] ?? capability) }}
        </span>
      </li>
      <li :class="{ current: next === 'global', done: !['modules', 'global'].includes(next) }">
        <a :href="routeHref({ page: 'config', workspace })"><strong>{{ text.settingsGlobalTitle }}</strong></a>
        <span>{{ globalMissing.length ? fill(text.firstRunSettingsMissing, globalMissing.map(item => item.label).join(", ")) : domain }}</span>
      </li>
      <li :class="{ current: next === 'settings', done: next === 'review' || next === 'deploy' }">
        <a :href="routeHref({ page: 'config', workspace, tab: moduleMissing[0]?.module ?? firstModule })"><strong>{{ text.settingsModuleTitle }}</strong></a>
        <span>{{ moduleMissing.length ? fill(text.firstRunSettingsMissing, moduleMissing.map(item => item.label).join(", ")) : next === 'modules' ? text.firstRunSettingsPending : text.firstRunSettingsDone }}</span>
      </li>
      <li :class="{ current: next === 'review', done: next === 'deploy' }">
        <a :href="routeHref({ page: 'deployment', workspace })"><strong>{{ text.reviewConfig }}</strong></a>
      </li>
      <li :class="{ current: next === 'deploy' }">
        <a :href="routeHref({ page: 'deployment', workspace })"><strong>{{ text.firstRunStepDeploy }}</strong></a>
        <span :class="{ 'job-running': lastApply?.status === 'running' }">{{ applyState }}</span>
      </li>
    </ol>
  </section>
</template>
