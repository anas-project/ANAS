<script setup lang="ts">
// Shown while anasd has no registered workspace and first-time setup cannot
// run in the console: it explains the terminal steps instead, and why.
defineProps<{
  text: {
    noWorkspaces: string
    noWorkspacesStepInit: string
    noWorkspacesStepRegister: string
    noWorkspacesStepReload: string
    noWorkspacesHelp: string
    setupUnavailable_setup_disabled: string
    setupUnavailable_host_actions_off: string
    setupUnavailable_runtime_identity: string
  }
  reason?: string | undefined
}>()
</script>

<template>
  <div class="next-step workspace-setup" role="note">
    <p v-if="reason === 'setup_disabled' || reason === 'host_actions_off' || reason === 'runtime_identity'">{{ text[`setupUnavailable_${reason}`] }}</p>
    <p>{{ text.noWorkspaces }}</p>
    <ol>
      <li>{{ text.noWorkspacesStepInit }} <code>anas init</code></li>
      <li>{{ text.noWorkspacesStepRegister }} <code>sudo anas console register /srv/anas</code></li>
      <li>{{ text.noWorkspacesStepReload }}</li>
    </ol>
    <p>{{ text.noWorkspacesHelp }} <code>anas doctor</code></p>
  </div>
</template>

<style scoped>
.workspace-setup p {
  margin: 0;
}

.workspace-setup ol {
  margin: 0.6rem 0;
  padding-left: 1.4rem;
}

.workspace-setup li + li {
  margin-top: 0.35rem;
}

.workspace-setup code {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
</style>
