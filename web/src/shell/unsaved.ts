// REQUIREMENTS: CONSOLEUX-R-022
// Pages report whether they hold unsaved input; the shell asks before leaving
// the page, switching workspace or closing the tab while any page does.
import { computed, getCurrentInstance, onBeforeUnmount, reactive, watch, type Ref } from "vue"

const owners = reactive(new Set<symbol>())

export const hasUnsavedChanges = computed(() => owners.size > 0)

export function trackUnsavedChanges(dirty: Readonly<Ref<boolean>>): void {
  const id = Symbol("unsaved")
  watch(dirty, (value) => {
    if (value) owners.add(id)
    else owners.delete(id)
  }, { immediate: true })
  if (getCurrentInstance() !== null) onBeforeUnmount(() => owners.delete(id))
}

// Used after the operator chose to discard: the page is about to unmount.
export function forgetUnsavedChanges(): void {
  owners.clear()
}
