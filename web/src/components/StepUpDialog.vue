<script setup lang="ts">
// REQUIREMENTS: CONSOLEUX-R-019
// Re-enters the owner password for an operation that needs recent
// authentication, then hands it to the caller to continue that operation. The
// page behind the dialog stays as it was, so nothing typed there is lost. The
// password lives only in this component's memory and is cleared on close.
import { ref, watch } from "vue"

import { ElAlert, ElButton, ElInput } from "../ui"
import ModalDialog from "./ModalDialog.vue"

const props = defineProps<{
  open: boolean
  title: string
  // What the password authorizes and on which target.
  action: string
  help: string
  passwordLabel: string
  confirmLabel: string
  cancelLabel: string
  busy?: boolean
  error?: string
}>()
const emit = defineEmits<{ submit: [password: string]; cancel: [] }>()

const password = ref("")
watch(() => props.open, () => { password.value = "" })

function submit(): void {
  if (password.value === "" || props.busy) return
  const value = password.value
  password.value = ""
  emit("submit", value)
}
</script>

<template>
  <ModalDialog :open="open" :title="title" :close-label="cancelLabel" @close="emit('cancel')">
    <form class="auth-form" @submit.prevent="submit">
      <p class="callout" data-step-up-action>{{ action }}</p>
      <p>{{ help }}</p>
      <label class="field">
        <span>{{ passwordLabel }}</span>
        <ElInput v-model="password" type="password" show-password autocomplete="current-password" :disabled="busy" />
      </label>
      <ElAlert v-if="error" type="error" :title="error" :closable="false" show-icon role="alert" />
      <div class="dialog-actions">
        <ElButton @click="emit('cancel')">{{ cancelLabel }}</ElButton>
        <ElButton type="primary" native-type="submit" :loading="busy" :disabled="busy || password === ''">{{ confirmLabel }}</ElButton>
      </div>
    </form>
  </ModalDialog>
</template>
