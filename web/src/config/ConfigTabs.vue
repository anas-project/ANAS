<script setup lang="ts">
// REQUIREMENTS: CONSOLEUX-R-053
// First-run configuration: global settings plus one tab per selected Module
// that has parameters, so a bootstrap session can fill in everything the first
// apply needs. After enrollment the Module tabs live on each Module's page.
import { computed, onMounted, ref, toRef, watch } from "vue"

import { getBootstrapConfig } from "../config/bootstrapDraft"
import { getWorkspaceModules } from "../api/modules"
import { messages, type Locale } from "../i18n/messages"
import { moduleCardTitle, type ModuleState } from "../modules/selection"
import { routeHref } from "../nav"
import { moduleSelected } from "./model"
import SettingsForm from "./SettingsForm.vue"

const props = defineProps<{
  workspaceId: string
  csrf: string
  locale: Locale
  tab: string | null
  revision: number
}>()
const emit = defineEmits<{ saved: [workspace: string] }>()

const workspace = toRef(props, "workspaceId")
const text = computed(() => messages[props.locale])
const moduleNames = ref<string[]>([])
const titles = ref<Map<string, string>>(new Map())

const active = computed(() => (props.tab !== null && moduleNames.value.includes(props.tab) ? props.tab : null))
// Tabs in order: global first, then each Module. Saving one opens the next;
// the last one continues to the deployment plan.
const order = computed(() => [null, ...moduleNames.value])
const next = computed(() => {
  const position = order.value.indexOf(active.value)
  return position >= 0 && position < order.value.length - 1 ? (order.value[position + 1] as string) : null
})
const saveLabel = computed(() =>
  text.value.configTabsSaveNext.replace("{next}", next.value === null ? text.value.reviewConfig : titles.value.get(next.value) ?? next.value),
)

function saved(id: string): void {
  if (next.value === null) emit("saved", id)
  else window.location.hash = routeHref({ page: "config", workspace: workspace.value, tab: next.value })
}

async function load(): Promise<void> {
  try {
    const [config, modules] = await Promise.all([
      getBootstrapConfig(workspace.value, props.locale),
      getWorkspaceModules(workspace.value, props.locale).catch(() => null),
    ])
    const withFields = new Set(config.data.fields.filter((field) => field.module !== "global").map((field) => field.module))
    moduleNames.value = [...withFields].filter((name) => moduleSelected(config.data.config, name)).sort()
    titles.value = new Map((modules?.data.modules ?? []).map((module: ModuleState) => [module.name, moduleCardTitle(module)]))
  } catch {
    // The forms below report their own load errors.
    moduleNames.value = []
  }
}

onMounted(load)
watch([workspace, () => props.revision, () => props.locale], load)
</script>

<template>
  <div class="config-tabs-page">
    <nav v-if="moduleNames.length > 0" class="config-tabs" :aria-label="text.configTabsLabel" data-config-tabs>
      <a :href="routeHref({ page: 'config', workspace })" :aria-current="active === null ? 'page' : undefined">{{ text.configTabsGlobal }}</a>
      <a
        v-for="name in moduleNames"
        :key="name"
        :href="routeHref({ page: 'config', workspace, tab: name })"
        :aria-current="active === name ? 'page' : undefined"
      >{{ titles.get(name) ?? name }}</a>
    </nav>
    <SettingsForm
      v-if="active === null"
      :key="`${workspace}:global`"
      :workspace-id="workspace"
      :csrf="csrf"
      :locale="locale"
      scope="global"
      :save-label="saveLabel"
      allow-continue
      @saved="saved"
    />
    <SettingsForm
      v-else
      :key="`${workspace}:module:${active}`"
      :workspace-id="workspace"
      :csrf="csrf"
      :locale="locale"
      scope="module"
      :module="active"
      :save-label="saveLabel"
      allow-continue
      @saved="saved"
    />
  </div>
</template>
