<script setup lang="ts">
// REQUIREMENTS: SETUP-R-001 SETUP-R-004 SETUP-R-005 SETUP-R-006 SETUP-R-007 SETUP-R-008 SETUP-R-009 SETUP-R-012 SETUP-R-013 SETUP-R-016
// First-time setup while no workspace is registered: check the server and
// the chosen owner's Docker access, fix what is missing, create and register
// the workspace, restart the console. Every host change is a plan the
// operator confirms; anas-hostd runs it and its output is shown here.
// Without setup (switched off, non-root console) the terminal steps show.
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue"

import { errorMessage } from "../api/problems"
import {
  checkHost,
  confirmAndApply,
  currentPhase,
  defaultWorkspaceID,
  getSetupLog,
  getSetupStatus,
  jobValue,
  planPackages,
  planWorkspace,
  restartConsole,
  suggestedWorkspacePath,
  waitForJob,
  type SetupCheck,
  type SetupCheckResult,
  type SetupPackagesPlan,
  type SetupPathReport,
  type SetupStatus,
  type SetupWorkspacePlan,
} from "../api/setup"
import { formatBytes } from "../i18n/format"
import type { Locale, Messages } from "../i18n/messages"
import {
  ElAlert,
  ElButton,
  ElCheckbox,
  ElCollapse,
  ElCollapseItem,
  ElForm,
  ElFormItem,
  ElInput,
  ElOption,
  ElProgress,
  ElRadio,
  ElRadioGroup,
  ElResult,
  ElSelect,
  ElStep,
  ElSteps,
  ElTag,
} from "../ui"
import WorkspaceSetupHint from "./WorkspaceSetupHint.vue"

const props = defineProps<{ csrf: string; locale: Locale; text: Messages }>()

type Stage = "loading" | "unavailable" | "environment" | "workspace" | "finish"
const stage = ref<Stage>("loading")
const stepHeading = ref<HTMLElement | null>(null)
watch(stage, (_, previous) => {
  if (previous !== "loading") stepHeading.value?.focus()
}, { flush: "post" })
const status = ref<SetupStatus | null>(null)
const busy = ref(false)
const failure = ref("")
const check = ref<SetupCheckResult | null>(null)
const dockerSource = ref("distro")
const speedup = ref(false)
const packagesPlan = ref<{ job: string; plan: SetupPackagesPlan } | null>(null)
const fixed = ref<string[] | null>(null)
const continueAnyway = ref(false)
const ownerUID = ref<number | null>(null)
const path = ref("/srv/anas")
// A path the operator typed or picked is never replaced by a later check.
const pathTouched = ref(false)
const workspaceID = ref("anas")
const idTouched = ref(false)
const report = ref<SetupPathReport | null>(null)
const useNonEmpty = ref(false)
const acceptNonBtrfs = ref(false)
const workspacePlan = ref<{ job: string; plan: SetupWorkspacePlan } | null>(null)
// The job running now, or the last one that failed, with its output.
const running = ref<{ job: string; phase: string; log: string; done: boolean } | null>(null)
const outputOpen = ref<string[]>([])
const restarting = ref(false)
let stopped = false

const t = computed(() => props.text)
const fill = (template: string, values: Record<string, string | number>) =>
  Object.entries(values).reduce((out, [key, value]) => out.replaceAll(`{${key}}`, String(value)), template)

const stepIndex = computed(() => ({ loading: 0, unavailable: 0, environment: 0, workspace: 1, finish: restarting.value ? 3 : 2 })[stage.value])
const errors = computed(() => check.value?.checks.filter((c) => c.level === "error") ?? [])
const owner = computed(() => check.value?.accounts.find((a) => a.uid === ownerUID.value) ?? null)
const losses = computed(() => [t.value.setupLoss_snapshots, t.value.setupLoss_upgrade, t.value.setupLoss_backup, t.value.setupLoss_quota])
const missing = computed(() => check.value?.missing ?? [])
const dockerMissing = computed(() => missing.value.includes("docker"))
// Checks that are not fine and that this page cannot fix: their own fix
// text is shown under them.
const manualFix = (c: SetupCheck) => c.level !== "ok" && !c.install && c.fix
// A directory that already is a workspace of the chosen owner is resumed:
// hostd only registers it (an earlier setup stopped after `anas init`).
const resumable = computed(() => report.value?.problem === "workspace_exists" && report.value.workspace === true && report.value.owner_uid === ownerUID.value)
const pathReady = computed(
  () =>
    report.value !== null &&
    report.value.path === path.value &&
    (resumable.value ||
      (!report.value.problem &&
        (!report.value.exists || report.value.empty || useNonEmpty.value) &&
        (report.value.btrfs || acceptNonBtrfs.value))),
)
const reportType = computed(() => {
  if (report.value === null) return "info"
  if (resumable.value) return "success"
  if (report.value.problem) return "error"
  return report.value.btrfs && (!report.value.exists || report.value.empty) ? "success" : "warning"
})

const levelTag: Record<SetupCheck["level"], "success" | "info" | "warning" | "danger"> = { ok: "success", note: "info", warning: "warning", error: "danger" }

watch(path, (value) => {
  report.value = null
  if (!idTouched.value) workspaceID.value = defaultWorkspaceID(value)
  useNonEmpty.value = false
  acceptNonBtrfs.value = false
})

function phaseLabel(phase: string): string {
  const key = `setupPhase_${phase.replaceAll("-", "_")}` as keyof Messages
  return (t.value[key] as string | undefined) ?? phase
}

function fixLabel(group: string): string {
  const key = `setupFix_${group.replaceAll("-", "_")}` as keyof Messages
  const label = (t.value[key] as string | undefined) ?? group
  return fill(label, { name: owner.value?.name ?? "" })
}

// The public job error is one of hostd's fixed messages; show it in the
// interface language and keep the details in the job's output.
function failureText(message: string | undefined): string {
  const known: Record<string, keyof Messages> = {
    "First-time setup is not available": "setupError_unavailable",
    "The host changed after the plan was made; make a new plan": "setupError_host_changed",
    "Software installation failed": "setupError_install",
    "The workspace directory could not be prepared": "setupError_directory",
    "The workspace could not be initialized": "setupError_init",
    "The workspace could not be registered with the console": "setupError_register",
    "The host could not be checked": "setupError_check",
  }
  const key = message === undefined ? undefined : known[message]
  return key === undefined ? (message ?? "") : (t.value[key] as string)
}

// run waits for a setup job and returns its value. Long steps show their
// current phase and the server's output while they run; a failed job keeps
// its output open.
async function run<T>(job: string, visible = false): Promise<T | undefined> {
  if (visible) {
    running.value = { job, phase: "", log: "", done: false }
    outputOpen.value = []
  }
  const finished = await waitForJob(job, async () => {
    if (stopped || !visible) return
    try {
      const log = await getSetupLog(job)
      running.value = { job, phase: currentPhase(log), log, done: false }
    } catch {
      // The output is a convenience; the job state decides.
    }
  })
  if (visible && running.value?.job === job) running.value = { ...running.value, done: true }
  if (finished.status !== "succeeded") {
    failure.value = failureText(finished.error?.message)
    if (visible) outputOpen.value = ["output"]
    return undefined
  }
  return jobValue<T>(finished)
}

async function step(action: () => Promise<void>) {
  busy.value = true
  failure.value = ""
  try {
    await action()
  } catch (error) {
    failure.value = errorMessage(props.locale, error)
  } finally {
    busy.value = false
  }
}

function runCheck(candidate = "") {
  return step(async () => {
    const result = await run<SetupCheckResult>(await checkHost(candidate, ownerUID.value, props.csrf))
    if (result === undefined) return
    if (candidate === "") {
      check.value = result
      packagesPlan.value = null
      if (ownerUID.value === null) {
        ownerUID.value = result.default_owner_uid ?? result.accounts[0]?.uid ?? null
        // The first check ran without an owner; check that owner's Docker access.
        if (ownerUID.value !== null) {
          const again = await run<SetupCheckResult>(await checkHost("", ownerUID.value, props.csrf))
          if (again !== undefined) check.value = again
        }
      }
      if (!pathTouched.value) path.value = suggestedWorkspacePath(result.mounts)
    } else {
      report.value = result.path ?? null
    }
  })
}

function choosePath(mount: string) {
  pathTouched.value = true
  path.value = mount === "/" ? "/srv/anas" : `${mount}/anas`
}

function chooseOwner(uid: number) {
  ownerUID.value = uid
  fixed.value = null
  report.value = null
  void runCheck()
}

const planFix = () =>
  step(async () => {
    const job = await planPackages(dockerSource.value, speedup.value, ownerUID.value, props.csrf)
    const value = await run<{ plan: SetupPackagesPlan }>(job)
    if (value !== undefined) packagesPlan.value = { job, plan: value.plan }
  })

const applyFix = () =>
  step(async () => {
    if (packagesPlan.value === null) return
    const done = packagesPlan.value.plan.commands.map((c) => c.join(" "))
    const value = await run<{ checks: SetupCheck[] }>(await confirmAndApply("packages", packagesPlan.value.job, props.csrf), true)
    packagesPlan.value = null
    if (value === undefined) return
    fixed.value = null
    await runCheck()
    if (!failure.value && missing.value.length === 0 && errors.value.length === 0) fixed.value = done
  })

const planCreate = () =>
  step(async () => {
    if (ownerUID.value === null) return
    const job = await planWorkspace(
      { path: path.value, owner_uid: ownerUID.value, workspace_id: workspaceID.value, use_nonempty: useNonEmpty.value, accept_non_btrfs: acceptNonBtrfs.value },
      props.csrf,
    )
    const value = await run<{ plan: SetupWorkspacePlan }>(job)
    if (value !== undefined) workspacePlan.value = { job, plan: value.plan }
  })

const create = () =>
  step(async () => {
    if (workspacePlan.value === null) return
    const value = await run<{ registered: boolean }>(await confirmAndApply("workspace", workspacePlan.value.job, props.csrf), true)
    workspacePlan.value = null
    if (value?.registered) {
      running.value = null
      stage.value = "finish"
    }
  })

// Restarting drops this connection; the page reloads once the console
// answers again with the new workspace.
const restart = () =>
  step(async () => {
    await restartConsole(props.csrf)
    restarting.value = true
    await new Promise((resolve) => setTimeout(resolve, 3000))
    for (let attempt = 0; attempt < 120 && !stopped; attempt += 1) {
      try {
        const response = await fetch("/api/v1/system", { credentials: "same-origin" })
        const system = (await response.json()) as { workspace_ids?: string[] }
        if (response.ok && (system.workspace_ids?.length ?? 0) > 0) {
          window.location.reload()
          return
        }
      } catch {
        // Not back yet.
      }
      await new Promise((resolve) => setTimeout(resolve, 2000))
    }
  })

function goWorkspace() {
  running.value = null
  stage.value = "workspace"
}

onMounted(async () => {
  try {
    status.value = await getSetupStatus()
  } catch {
    status.value = { available: false }
  }
  if (status.value.reason === "restart_required") stage.value = "finish"
  else if (!status.value.available) stage.value = "unavailable"
  else {
    stage.value = "environment"
    await runCheck()
  }
})
onBeforeUnmount(() => {
  stopped = true
})
</script>

<template>
  <WorkspaceSetupHint v-if="stage === 'unavailable'" :text="text" :reason="status?.reason" />
  <section v-else class="setup-wizard" aria-labelledby="setup-title" data-setup-wizard>
    <ElSteps class="setup-steps" :active="stepIndex" finish-status="success" process-status="process" align-center>
      <ElStep :aria-current="stepIndex === 0 ? 'step' : undefined" :title="t.setupStepEnvironment" :description="t.setupStepEnvironmentHelp" />
      <ElStep :aria-current="stepIndex === 1 ? 'step' : undefined" :title="t.setupStepWorkspace" :description="t.setupStepWorkspaceHelp" />
      <ElStep :aria-current="stepIndex === 2 ? 'step' : undefined" :title="t.setupStepFinish" :description="t.setupStepFinishHelp" />
    </ElSteps>

    <header class="setup-header">
      <h1 id="setup-title" ref="stepHeading" tabindex="-1">{{ stage === "workspace" ? t.setupStepWorkspace : stage === "finish" ? t.setupStepFinish : t.setupStepEnvironment }}</h1>
      <p v-if="stepIndex === 0" class="muted">{{ t.setupIntro }}</p>
    </header>

    <!-- Step 1: the server and the owner's Docker access. -->
    <div v-if="stage === 'environment' || stage === 'loading'" class="setup-body" data-setup-stage="environment">
      <section class="setup-section setup-account" aria-labelledby="setup-owner-title">
        <h3 id="setup-owner-title">{{ t.setupOwner }}</h3>
        <p class="muted">{{ t.setupOwnerHelp }}</p>
        <ElAlert v-if="check && check.accounts.length === 0" type="error" :title="t.setupOwnerNone" :closable="false" show-icon />
        <ElSelect
          v-else
          class="setup-owner"
          popper-class="setup-owner-options"
          :model-value="ownerUID ?? undefined"
          :disabled="busy || check === null"
          :placeholder="t.setupOwnerPlaceholder"
          :aria-label="t.setupOwner"
          data-setup-owner
          @update:model-value="chooseOwner"
        >
          <ElOption v-for="a in check?.accounts ?? []" :key="a.uid" :value="a.uid" :label="`${a.name} (UID ${a.uid})`">
            <span>{{ a.name }}</span>
            <span class="setup-option-detail">UID {{ a.uid }} · {{ a.docker_access ? t.setupOwnerInDocker : t.setupOwnerNotInDocker }}</span>
          </ElOption>
        </ElSelect>
      </section>

      <section class="setup-section" aria-labelledby="setup-checks-title">
        <div class="setup-section-title">
          <h3 id="setup-checks-title">{{ t.setupChecksTitle }}</h3>
          <ElButton text type="primary" :disabled="busy" @click="runCheck()">{{ t.setupRecheck }}</ElButton>
        </div>
        <p v-if="check === null" class="muted" aria-live="polite">{{ busy ? t.setupChecking : t.setupNotChecked }}</p>
        <ul v-else class="setup-checks" data-setup-checks>
          <li v-for="c in check.checks" :key="c.id" :data-level="c.level" :data-check="c.id">
            <span class="check-mark" aria-hidden="true">{{ c.level === "ok" ? "✓" : c.level === "note" ? "i" : "!" }}</span>
            <div>
              <span>{{ c.summary }}</span>
              <code v-if="manualFix(c)" class="setup-manual-fix">{{ c.fix }}</code>
            </div>
            <ElTag :type="levelTag[c.level]" effect="light" disable-transitions>
              {{ t[`setupLevel_${c.level}`] }}<template v-if="c.install"> · {{ t.setupFixable }}</template>
            </ElTag>
          </li>
        </ul>
        <ElAlert v-if="check && missing.length === 0 && errors.length === 0 && !busy" type="success" :title="t.setupAllGood" :closable="false" show-icon />
      </section>

      <ElAlert v-if="fixed" type="success" :title="t.setupFixed" :closable="false" show-icon data-setup-fixed>
        <ul class="setup-command-list">
          <li v-for="c in fixed" :key="c"><code>{{ c }}</code></li>
        </ul>
        <p v-if="fixed.some((c) => c.startsWith('usermod'))">{{ fill(t.setupDockerGroupRelogin, { name: owner?.name ?? "" }) }}</p>
      </ElAlert>

      <section v-if="check && missing.length > 0" class="setup-section setup-fix" aria-labelledby="setup-fix-title" data-setup-fix>
        <h3 id="setup-fix-title">{{ t.setupFixTitle }}</h3>
        <ul class="setup-fix-items">
          <li v-for="group in missing" :key="group">{{ fixLabel(group) }}</li>
        </ul>
        <ElAlert v-if="!check.apt_supported" type="warning" :title="t.setupUnsupportedOS" :closable="false" show-icon />
        <template v-else-if="packagesPlan === null">
          <p class="muted">{{ t.setupFixHelp }}</p>
          <ElForm label-position="top" class="setup-form" @submit.prevent>
            <ElFormItem v-if="dockerMissing" :label="t.setupDockerSource">
              <ElRadioGroup v-model="dockerSource" class="setup-radios" :disabled="busy">
                <ElRadio value="distro">{{ t.setupDockerDistro }}</ElRadio>
                <ElRadio value="docker-ce">{{ t.setupDockerCE }}</ElRadio>
              </ElRadioGroup>
            </ElFormItem>
            <ElFormItem v-if="missing.some((g) => g !== 'docker-group' && g !== 'anas-group')">
              <ElCheckbox v-model="speedup" :disabled="busy">{{ t.setupSpeedup }}</ElCheckbox>
            </ElFormItem>
          </ElForm>
          <ElButton type="primary" :loading="busy && !running" :disabled="busy" data-setup-plan-fix @click="planFix">{{ t.setupPlanInstall }}</ElButton>
        </template>
        <div v-else class="setup-plan" data-setup-fix-plan>
          <p class="muted">{{ t.setupPlanReview }}</p>
          <dl class="setup-plan-list">
            <template v-if="packagesPlan.plan.packages.length">
              <dt>{{ t.setupPlanPackages }}</dt>
              <dd><code>{{ packagesPlan.plan.packages.join(" ") }}</code></dd>
            </template>
            <template v-if="packagesPlan.plan.files.length">
              <dt>{{ t.setupPlanFiles }}</dt>
              <dd><ul class="setup-command-list"><li v-for="f in packagesPlan.plan.files" :key="f"><code>{{ f }}</code></li></ul></dd>
            </template>
            <dt>{{ t.setupPlanCommands }}</dt>
            <dd><ul class="setup-command-list"><li v-for="(c, i) in packagesPlan.plan.commands" :key="i"><code>{{ c.join(" ") }}</code></li></ul></dd>
          </dl>
          <div class="setup-actions">
            <ElButton :disabled="busy" @click="packagesPlan = null">{{ t.setupBack }}</ElButton>
            <ElButton type="primary" :loading="busy" :disabled="busy" data-setup-apply-fix @click="applyFix">{{ t.setupConfirmInstall }}</ElButton>
          </div>
        </div>
      </section>

      <footer class="setup-footer">
        <ElCheckbox v-if="errors.length > 0 && missing.length === 0" v-model="continueAnyway">{{ t.setupContinueAnyway }}</ElCheckbox>
        <ElButton type="primary" :disabled="busy || check === null || owner === null || (errors.length > 0 && !continueAnyway)" data-setup-next @click="goWorkspace">
          {{ t.setupNext }}
        </ElButton>
      </footer>
    </div>

    <!-- Step 2: the directory. -->
    <div v-else-if="stage === 'workspace' && check" class="setup-body" data-setup-stage="workspace">
      <template v-if="workspacePlan === null">
        <ElForm label-position="top" class="setup-form" @submit.prevent="runCheck(path)">
          <ElFormItem :label="t.setupOwnerShort">
            <span>{{ owner?.name }} (UID {{ owner?.uid }})</span>
          </ElFormItem>
          <ElFormItem :label="t.setupPath">
            <ElInput v-model.trim="path" spellcheck="false" autocomplete="off" :disabled="busy" data-setup-path @input="pathTouched = true" />
            <p class="setup-help muted">{{ t.setupPathHelp }}</p>
          </ElFormItem>
          <ElFormItem v-if="check.mounts.length" :label="t.setupDisks">
            <div class="setup-disks">
              <ElButton
                v-for="m in check.mounts"
                :key="m.mount"
                size="small"
                :type="path.startsWith(m.mount === '/' ? '/srv/' : `${m.mount}/`) ? 'primary' : 'default'"
                plain
                :disabled="busy"
                @click="choosePath(m.mount)"
              >
                {{ m.mount }} · {{ m.type }} · {{ fill(t.setupDiskFree, { free: formatBytes(locale, m.free_bytes) }) }}
              </ElButton>
            </div>
          </ElFormItem>
          <ElFormItem :label="t.setupWorkspaceID">
            <ElInput v-model.trim="workspaceID" spellcheck="false" autocomplete="off" :disabled="busy" @input="idTouched = true" />
          </ElFormItem>
          <ElAlert v-if="!report && !busy" id="setup-check-hint" class="setup-report" type="info" :title="t.setupCheckRequired" :closable="false" show-icon role="status" data-setup-check-hint />
          <ElButton :type="!report ? 'primary' : 'default'" :aria-describedby="!report && !busy ? 'setup-check-hint' : undefined" :loading="busy" :disabled="busy || path === ''" data-setup-check-path @click="runCheck(path)">{{ t.setupCheckPath }}</ElButton>
        </ElForm>

        <ElAlert v-if="report && report.path === path" class="setup-report" :type="reportType" :closable="false" show-icon :title="t.setupPathReportTitle" data-setup-report>
          <p v-if="resumable">{{ fill(t.setupPathResume, { path, owner: owner?.name ?? "" }) }}</p>
          <p v-else-if="report.problem">{{ report.message }}</p>
          <template v-else>
            <p v-if="!report.exists">{{ fill(t.setupPathNew, { path, owner: owner?.name ?? "" }) }}</p>
            <p v-else-if="report.empty">{{ fill(t.setupPathEmpty, { path }) }}</p>
            <template v-else>
              <p>{{ fill(t.setupPathNotEmpty, { path }) }}</p>
              <ul>
                <li v-for="e in report.entries" :key="e"><code>{{ e }}</code></li>
                <li v-if="report.more_entries">{{ fill(t.setupPathMore, { count: report.more_entries }) }}</li>
              </ul>
              <ElCheckbox v-model="useNonEmpty">{{ t.setupUseNonEmpty }}</ElCheckbox>
            </template>
            <p v-if="report.btrfs">{{ fill(t.setupPathBtrfs, { path }) }}</p>
            <template v-else>
              <p>{{ fill(t.setupPathNotBtrfs, { path, fs: report.filesystem }) }}</p>
              <ul><li v-for="l in losses" :key="l">{{ l }}</li></ul>
              <ElCheckbox v-model="acceptNonBtrfs">{{ t.setupAcceptNonBtrfs }}</ElCheckbox>
            </template>
          </template>
        </ElAlert>

        <footer class="setup-footer">
          <ElButton :disabled="busy" @click="stage = 'environment'">{{ t.setupBack }}</ElButton>
          <ElButton :type="pathReady ? 'primary' : 'default'" :disabled="busy || !pathReady || owner === null || workspaceID === ''" data-setup-plan-workspace @click="planCreate">
            {{ t.setupPlanWorkspace }}
          </ElButton>
        </footer>
      </template>
      <section v-else class="setup-section setup-plan" aria-labelledby="setup-plan-title" data-setup-workspace-plan>
        <h3 id="setup-plan-title">{{ t.setupPlanTitle }}</h3>
        <p class="muted">{{ t.setupPlanReview }}</p>
        <ol class="setup-plan-steps">
          <li v-if="workspacePlan.plan.create_directory">{{ fill(t.setupPlanCreate, { path: workspacePlan.plan.path, owner: workspacePlan.plan.owner.name }) }}</li>
          <li v-if="workspacePlan.plan.change_owner">{{ fill(t.setupPlanChown, { path: workspacePlan.plan.path, owner: workspacePlan.plan.owner.name }) }}</li>
          <li v-if="!workspacePlan.plan.resume">{{ fill(t.setupPlanInit, { owner: workspacePlan.plan.owner.name }) }}</li>
          <li>{{ fill(t.setupPlanRegister, { id: workspacePlan.plan.workspace_id, config: workspacePlan.plan.console_config }) }}</li>
          <li v-if="workspacePlan.plan.extra_write_paths.length">{{ fill(t.setupPlanWritePaths, { paths: workspacePlan.plan.extra_write_paths.join(", ") }) }}</li>
        </ol>
        <footer class="setup-footer">
          <ElButton :disabled="busy" @click="workspacePlan = null">{{ t.setupBack }}</ElButton>
          <ElButton type="primary" :loading="busy" :disabled="busy" data-setup-create @click="create">{{ t.setupConfirmCreate }}</ElButton>
        </footer>
      </section>
    </div>

    <!-- Step 3: restart so the console loads the workspace. -->
    <ElResult
      v-else-if="stage === 'finish'"
      class="setup-finish"
      :icon="restarting ? 'info' : 'success'"
      :title="status?.reason === 'restart_required' && !restarting ? t.setupRestartRequired : t.setupDoneTitle"
      :sub-title="restarting ? t.setupRestarting : t.setupDone"
      data-setup-stage="finish"
    >
      <template #extra>
        <ElProgress color="var(--running-accent)" v-if="restarting" class="setup-progress" :percentage="100" :indeterminate="true" :show-text="false" :duration="2" />
        <ElButton v-else type="primary" :loading="busy" :disabled="busy" data-setup-restart @click="restart">{{ t.setupRestart }}</ElButton>
      </template>
    </ElResult>

    <!-- The step running on the server and its output. -->
    <section v-if="running" class="setup-running" aria-live="polite" data-setup-running>
      <div v-if="!running.done" class="setup-running-status">
        <ElProgress color="var(--running-accent)" class="setup-progress" :percentage="100" :indeterminate="true" :show-text="false" :duration="2" />
        <span>{{ running.phase ? fill(t.setupCurrentStep, { step: phaseLabel(running.phase) }) : t.setupWorking }}</span>
      </div>
      <ElCollapse v-if="running.log" v-model="outputOpen">
        <ElCollapseItem name="output" :title="t.setupOutput">
          <pre class="setup-log" data-setup-log>{{ running.log }}</pre>
        </ElCollapseItem>
      </ElCollapse>
    </section>
    <ElAlert v-if="failure" type="error" :title="t.setupFailed" :description="failure" :closable="false" show-icon role="alert" />
  </section>
</template>

<style scoped>
.setup-wizard {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 1.25rem;
}

.setup-header h1 {
  scroll-margin-top: 9rem;
  font-size: clamp(1.4rem, 3vw, 1.8rem);
  margin: 0 0 0.35rem;
}

.setup-header p {
  margin: 0;
  max-width: 60rem;
}

.setup-steps {
  padding: 0.25rem 0;
}

.setup-body {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 1.25rem;
}

.setup-section {
  display: grid;
  gap: 0.6rem;
  padding: 1rem 1.1rem;
  border: 1px solid var(--border-subtle);
  border-radius: 10px;
  background: var(--surface);
}

.setup-section h3 {
  margin: 0;
  font-size: 1rem;
}

.setup-section p {
  margin: 0;
}

.setup-section-title {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
}

.setup-owner {
  width: 100%;
  max-width: 24rem;
}

.setup-option-detail {
  float: right;
  margin-left: 1.5rem;
  color: var(--text-muted);
  font-size: 0.85em;
}

.setup-checks {
  display: grid;
  margin: 0;
  padding: 0;
  list-style: none;
}

.setup-checks li {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  align-items: center;
  padding-block: 0.75rem;
  border-top: 1px solid var(--border-subtle);
  gap: 0.75rem;
}

.setup-checks li .el-tag {
  justify-content: center;
}

.check-mark {
  display: grid;
  place-items: center;
  width: 1.5rem;
  height: 1.5rem;
  font-weight: 700;
  border-radius: 50%;
  color: var(--warn-text);
  background: var(--warn-bg);
}

[data-level="ok"] .check-mark { color: var(--ok-text); background: var(--ok-bg); }
[data-level="error"] .check-mark { color: var(--danger-text); background: var(--danger-bg); }
[data-level="note"] .check-mark { color: var(--accent); background: var(--accent-soft); }

.setup-manual-fix {
  display: block;
  margin-top: 0.25rem;
  color: var(--text-muted);
}

.setup-fix {
  border-color: var(--warn-border);
}

.setup-fix-items {
  margin: 0;
  padding-left: 1.2rem;
}

.setup-form {
  max-width: 40rem;
}

.setup-radios {
  display: grid;
  gap: 0.25rem;
}

.setup-help {
  margin: 0.25rem 0 0;
  font-size: 0.85rem;
  line-height: 1.4;
}

.setup-disks {
  display: flex;
  flex-wrap: wrap;
  gap: 0.5rem;
}

.setup-disks .el-button {
  margin: 0;
}

.setup-plan-list {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 3fr);
  gap: 0.5rem 1rem;
  margin: 0;
}

.setup-plan-list dt {
  font-weight: 600;
}

.setup-plan-list dd {
  margin: 0;
}

.setup-command-list {
  margin: 0;
  padding: 0;
  list-style: none;
}

.setup-plan-steps {
  margin: 0;
  padding-left: 1.4rem;
}

.setup-report p,
.setup-report ul {
  margin: 0.25rem 0;
}

.setup-footer,
.setup-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: flex-end;
  gap: 0.75rem;
}

.setup-footer {
  padding-top: 1rem;
  border-top: 1px solid var(--border-subtle);
}

.setup-running {
  display: grid;
  gap: 0.5rem;
}

.setup-running-status {
  display: grid;
  gap: 0.35rem;
}

.setup-progress {
  width: 100%;
  max-width: 32rem;
}

.setup-finish .setup-progress {
  margin: 0 auto;
}

.setup-log {
  max-height: 20rem;
  margin: 0;
  overflow: auto;
  padding: 0.75rem;
  border-radius: 6px;
  background: var(--code-bg);
  color: var(--code-text);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  font-size: 0.85rem;
}

code {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

/* Keep plans, long paths and translated control labels inside their cards. */
.setup-wizard :deep(.el-button),
.setup-wizard :deep(.el-radio),
.setup-wizard :deep(.el-checkbox),
.setup-wizard :deep(.el-select__wrapper),
.setup-wizard :deep(.el-input__wrapper) {
  min-height: 44px;
  height: auto;
  max-width: 100%;
  border-radius: 8px;
}

.setup-wizard :deep(.el-button),
.setup-wizard :deep(.el-radio__label),
.setup-wizard :deep(.el-checkbox__label) {
  white-space: normal;
  line-height: 1.45;
}

.setup-wizard :deep(.el-button + .el-button) { margin-left: 0; }
.setup-wizard :deep(.el-button > span) { min-width: 0; }
.setup-wizard :deep(.el-form-item__content),
.setup-section,
.setup-plan,
.setup-running { min-width: 0; grid-template-columns: minmax(0, 1fr); }
.setup-steps :deep(.el-step__title) { line-height: 1.4; margin: 0.45rem 0 0.2rem; }
.setup-steps :deep(.el-step__description) { color: var(--text-muted); }
.setup-steps :deep(.el-step__title.is-success) { color: var(--ok-text); }
.setup-steps :deep(.el-step__title.is-wait) { color: var(--text-muted); }
.setup-steps :deep(.el-step__head.is-wait) { color: var(--text-muted); border-color: var(--border-strong); }
.setup-steps :deep(.el-step__head.is-process .el-step__icon) {
  background: var(--accent);
  border-color: var(--accent);
  color: var(--on-accent);
}
.setup-steps :deep(.el-step__title.is-process) { color: var(--accent); }
.setup-steps :deep(.el-step__line) { background: var(--border); }
.setup-plan { display: grid; gap: 1rem; }
.setup-fix > .el-button { justify-self: end; }
.setup-section-title { flex-wrap: wrap; gap: 0.25rem; }
.setup-checks li .el-tag { height: auto; padding-block: 0.3rem; white-space: normal; line-height: 1.4; }
.setup-wizard :deep(.el-radio) { margin: 0; }
.setup-wizard :deep(.el-form-item__label) { height: auto; line-height: 1.45; }

@media (min-width: 768px) {
  .setup-account { grid-template-columns: minmax(0, 3fr) minmax(0, 2fr); column-gap: 2rem; }
  .setup-account .el-alert { grid-column: 1 / -1; }
  .setup-account .setup-owner { grid-column: 2; grid-row: 1 / 3; align-self: center; }
}

@media (max-width: 767px) {
  .setup-section { padding: 0.85rem; }
  .setup-header p { font-size: 0.9rem; }
  .setup-body, .setup-wizard { gap: 1rem; }
  .setup-steps :deep(.el-step__description) { display: none; }
  .setup-steps :deep(.el-step__title) { font-size: 0.85rem; padding-inline: 0.15rem; }
  .setup-checks li { gap: 0.5rem; font-size: 0.9rem; }
  .setup-checks li .el-tag { max-width: 32vw; text-align: center; }
  .setup-fix > .el-button, .setup-footer .el-button, .setup-actions .el-button { width: 100%; }
  .setup-wizard :deep(.el-result) { padding: 1rem 0; }
  .setup-wizard :deep(.el-result__extra) { max-width: 100%; }

  .setup-plan-list {
    grid-template-columns: 1fr;
  }

  .setup-option-detail {
    float: none;
    display: block;
    margin: 0;
  }
}
</style>
