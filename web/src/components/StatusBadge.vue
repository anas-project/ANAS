<script setup lang="ts">
// REQUIREMENTS: CONSOLEUX-R-004
// A state always shows a mark and a word, never colour alone.
import { computed } from "vue"

import { stateKey, stateTone, toneMarks, type Tone } from "../shell/status"
import { ElTag } from "../ui"

const props = defineProps<{
  state: string
  text: Readonly<Record<string, string>>
  tone?: Tone
}>()

const tone = computed(() => props.tone ?? stateTone(props.state))
const label = computed(() => props.text[stateKey(props.state)] ?? props.state)
const tagTypes: Record<Tone, "success" | "warning" | "danger" | "primary" | "info"> = { ok: "success", warn: "warning", danger: "danger", info: "primary", muted: "info" }
const tagType = computed(() => tagTypes[tone.value])
</script>

<template>
  <ElTag :class="['status-badge', `tone-${tone}`]" :type="tagType" effect="light" disable-transitions><span aria-hidden="true">{{ toneMarks[tone] }}</span> {{ label }}</ElTag>
</template>
