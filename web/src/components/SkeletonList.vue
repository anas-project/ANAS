<script setup lang="ts">
// REQUIREMENTS: CONSOLEUX-R-021
// Placeholder rows while a list loads for the first time. The label is read by
// screen readers; the bars are decoration.
defineProps<{ label: string; rows?: number }>()
</script>

<template>
  <div class="skeleton-list" role="status" :aria-label="label">
    <span class="visually-hidden">{{ label }}</span>
    <div v-for="row in rows ?? 3" :key="row" class="skeleton-row" aria-hidden="true">
      <span class="skeleton-bar wide" />
      <span class="skeleton-bar" />
    </div>
  </div>
</template>
