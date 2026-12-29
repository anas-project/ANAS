<script setup lang="ts">
// REQUIREMENTS: CONSOLEUX-R-017 CONSOLEUX-R-018
// Two confirmation levels: an impact level that lists what changes, and a
// danger level that also requires typing the target name. The default slot
// holds further details, such as an impact that is still being read.
import { computed, ref, watch } from "vue"

import { ElButton, ElInput } from "../ui"
import ModalDialog from "./ModalDialog.vue"

const props = defineProps<{
  open: boolean
  title: string
  help?: string
  impactLabel?: string
  impact?: readonly string[]
  typedName?: string | undefined
  typedNameLabel?: string
  confirmLabel: string
  cancelLabel: string
  danger?: boolean
  disabled?: boolean
  busy?: boolean
}>()
const emit = defineEmits<{ confirm: []; cancel: [] }>()

const typed = ref("")
const ready = computed(() => props.typedName === undefined || typed.value === props.typedName)

watch([() => props.open, () => props.typedName], () => { typed.value = "" })
</script>

<template>
  <ModalDialog :open="open" :title="title" :close-label="cancelLabel" @close="emit('cancel')">
    <p v-if="help" class="dialog-help">{{ help }}</p>
    <slot />
    <template v-if="impact && impact.length">
      <h3 class="modal-subtitle">{{ impactLabel }}</h3>
      <ul class="compact-list">
        <li v-for="item in impact" :key="item"><code>{{ item }}</code></li>
      </ul>
    </template>
    <label v-if="typedName !== undefined" class="field">
      <span>{{ typedNameLabel }} <code>{{ typedName }}</code></span>
      <ElInput v-model="typed" autocomplete="off" spellcheck="false" />
    </label>
    <template #actions>
      <ElButton @click="emit('cancel')">{{ cancelLabel }}</ElButton>
      <ElButton :type="danger ? 'danger' : 'primary'" :loading="busy" :disabled="!ready || disabled || busy" @click="emit('confirm')">{{ confirmLabel }}</ElButton>
    </template>
  </ModalDialog>
</template>
