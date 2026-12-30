<script setup lang="ts">
// REQUIREMENTS: CONSOLEUX-R-023 CONSOLEUX-R-068
// Dialogs and the side drawer use Element Plus, which keeps focus inside
// while open and closes on Escape. Focus returns to the element focused
// when the dialog opened; a dialog opened after an async action (a lifecycle
// preview) finds focus on <body>, because the triggering button was disabled
// while its request ran, so the last element focused outside any dialog is
// remembered and focused on close.
import { nextTick, watch } from "vue"

import { ElDialog, ElDrawer } from "../ui"

let lastFocusedOutside: HTMLElement | null = null
if (typeof document !== "undefined") {
  document.addEventListener("focusin", (event) => {
    const target = event.target
    if (target instanceof HTMLElement && target.closest(".el-dialog, .el-drawer") === null) lastFocusedOutside = target
  })
}

const props = withDefaults(defineProps<{
  open: boolean
  title: string
  closeLabel: string
  variant?: "dialog" | "drawer"
  dismissable?: boolean
}>(), { variant: "dialog", dismissable: true })
const emit = defineEmits<{ close: [] }>()

let opener: HTMLElement | null = null
watch(() => props.open, (open) => {
  if (typeof document === "undefined") return
  if (open) {
    const active = document.activeElement
    opener = active instanceof HTMLElement && active !== document.body ? active : lastFocusedOutside
    return
  }
  const target = opener
  opener = null
  void nextTick(() => {
    const active = document.activeElement
    if (target?.isConnected && (active === null || active === document.body || active.closest(".el-dialog, .el-drawer") !== null)) target.focus()
  })
})

function update(value: boolean): void {
  if (!value && props.open) emit("close")
}
</script>

<template>
  <ElDrawer
    v-if="variant === 'drawer'"
    :model-value="open"
    :title="title"
    :aria-label="title"
    size="min(44rem, 100vw)"
    :show-close="dismissable"
    :close-on-press-escape="dismissable"
    :close-on-click-modal="dismissable"
    append-to-body
    class="console-drawer"
    @update:model-value="update"
  >
    <slot />
    <template v-if="$slots.actions" #footer>
      <div class="modal-actions"><slot name="actions" /></div>
    </template>
  </ElDrawer>
  <ElDialog
    v-else
    :model-value="open"
    :title="title"
    :aria-label="title"
    width="min(36rem, calc(100vw - 2rem))"
    :show-close="dismissable"
    :close-on-press-escape="dismissable"
    :close-on-click-modal="false"
    append-to-body
    align-center
    class="console-dialog"
    @update:model-value="update"
  >
    <slot />
    <template v-if="$slots.actions" #footer>
      <div class="modal-actions"><slot name="actions" /></div>
    </template>
  </ElDialog>
</template>
