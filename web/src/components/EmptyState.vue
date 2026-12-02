<script setup lang="ts">
// REQUIREMENTS: CONSOLEUX-R-021
// An empty list always says what to do next.
defineProps<{ title: string; help?: string | undefined }>()
</script>

<template>
  <div class="empty-block" role="note">
    <strong>{{ title }}</strong>
    <p v-if="help">{{ help }}</p>
    <slot />
  </div>
</template>
