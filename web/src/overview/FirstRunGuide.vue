<script setup lang="ts">
// REQUIREMENTS: CONSOLEUX-R-057
// First deployment on the overview: where the bootstrap session stands in
// "choose Modules → fill in settings → deploy", and one button for the next
// step, so the overview never leaves a new owner guessing.
import { computed, onMounted, ref, toRef, watch } from "vue"

import { getWorkspaceConfig } from "../api/config"
import { listJobs } from "../api/deployment"
import { getWorkspaceModules } from "../api/modules"
import type { components } from "../api/schema"
import { credentialFields, missingRequired } from "../config/controls"
import { fieldModuleSelected } from "../config/model"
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
const lastApply = ref<JobSummary | null>(null)

async function load(): Promise<void> {
  try {
    const [config, modules, jobs] = await Promise.all([
      getWorkspaceConfig(workspace.value, props.locale),
      getWorkspaceModules(workspace.value, props.locale).catch(() => null),
      listJobs(25).catch(() => null),
    ])
    const document = config.data.config
    const states = new Map((modules?.data.modules ?? []).map((module: ModuleState) => [module.name, module]))
    const groups = moduleGroups([...states.values()])
    applications.value = [...states.values()]
      .filter((module) => groups.get(module.name)?.kind !== "infrastructure" && module.configuration_state === "selected")
      .map((module) => moduleCardTitle(module))
    const chosen = new Set([...states.values()].filter((module) => module.configuration_state === "selected").map((module) => module.name))
    missingProviders.value = missingCapabilities(chosen, moduleIndex([...states.values()])).map((item) => item.capability)
    const fields = credentialFields(config.data.fields, document, () => "").filter((field) => fieldModuleSelected(document, field))
    missing.value = missingRequired(document, fields, {}).map((field) => ({ module: field.module, label: field.label || field.parameter }))
    lastApply.value = (jobs?.items ?? []).find((job) => job.kind === "deployment.apply" && job.workspace_id === workspace.value) ?? null
  } catch {
    // The rest of the overview reports load errors.
  } finally {
    loaded.value = true
  }
}

type Step = "modules" | "settings" | "deploy"

const next = computed<Step>(() => {
  if (applications.value.length === 0 || missingProviders.value.length > 0) return "modules"
  if (missing.value.length > 0) return "settings"
  return "deploy"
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
  if (next.value === "settings") return text.value.firstRunContinueSettings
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
        <span v-for="capability in missingProviders" :key="capability" class="warning-text">
          ▲ {{ fill(text.firstRunMissingProvider, text[`capability_${capability}` as keyof typeof text] ?? capability) }}
        </span>
      </li>
      <li :class="{ current: next === 'settings', done: next === 'deploy' }">
        <a :href="routeHref({ page: 'config', workspace })"><strong>{{ text.firstRunStepSettings }}</strong></a>
        <span>{{ missing.length === 0 ? text.firstRunSettingsDone : fill(text.firstRunSettingsMissing, missing.map((item) => item.label).join(", ")) }}</span>
      </li>
      <li :class="{ current: next === 'deploy' }">
        <a :href="routeHref({ page: 'deployment', workspace })"><strong>{{ text.firstRunStepDeploy }}</strong></a>
        <span>{{ applyState }}</span>
      </li>
    </ol>
  </section>
</template>
