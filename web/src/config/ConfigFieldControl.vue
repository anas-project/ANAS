<script setup lang="ts">
// REQUIREMENTS: CONSOLEUX-R-035 CONSOLEUX-R-036 CONSOLEUX-R-037 CONSOLEUX-R-038 CONSOLEUX-R-039
// One parameter of a settings form. The control is chosen from the field's
// type and display shape; every edit is converted back to the spelling the
// Module stores and handed to the form, which owns the draft.
import { computed, ref, watch } from "vue"

import { locales, type Locale, type Messages } from "../i18n/messages"
import {
  controlKind,
  defaultDisplay,
  displayUnit,
  effectMark,
  fieldReadOnly,
  joinJSONObject,
  joinList,
  joinPair,
  joinUnitValue,
  optionLabel,
  splitJSONObject,
  splitList,
  splitPair,
  splitUnitValue,
  storedText,
  unsetValue,
  validJSONObject,
  valueLabel,
  type FieldUnit,
  type JSONEntries,
} from "./controls"
import { parseFieldValue, type ConfigField, type SensitiveOperation } from "./model"

const props = defineProps<{
  field: ConfigField
  value: { present: boolean; text: string }
  text: Messages
  locale: Locale
  disabled: boolean
  baseDomain: string
  secretOperation: SensitiveOperation
  secretValue: string
  conflict: boolean
  error: string
}>()
const emit = defineEmits<{
  set: [value: unknown]
  unset: []
  invalid: [code: string]
  secret: [operation: SensitiveOperation, value: string]
}>()

const kind = computed(() => controlKind(props.field))
const readOnly = computed(() => fieldReadOnly(props.field))
const mark = computed(() => effectMark(props.field))
const source = computed(() => defaultDisplay(props.field))
const id = computed(() => `setting-${props.field.path}`)
const label = computed(() => props.field.label || props.field.parameter)
const defaultText = computed(() => unsetValue(props.field))
// The value the service will use: the explicit one, or else the default.
const effective = computed(() => (props.value.present ? props.value.text : defaultText.value))

const raw = ref(false)
const listDraft = ref("")
const unitDraft = ref<{ amount: string; unit: FieldUnit } | null>(null)
const pairDraft = ref<[string, string]>(["", ""])
const jsonDraft = ref<JSONEntries>([])

// Structured controls start from the stored value and fall back to the raw
// editor when the value has a shape the control cannot show.
function resetDrafts(): void {
  const current = effective.value
  if (kind.value === "duration" || kind.value === "size") {
    const split = current === "" ? null : splitUnitValue(props.field, current)
    unitDraft.value = split ?? (current === "" ? { amount: "", unit: props.field.units?.[0] ?? "B" } : null)
  } else if (kind.value === "pair") {
    const split = current === "" ? ["", ""] as [string, string] : splitPair(current)
    if (split !== null) pairDraft.value = split
    if (split === null) raw.value = true
  } else if (kind.value === "json") {
    const split = splitJSONObject(current)
    if (split !== null) jsonDraft.value = split.map((entry) => ({ ...entry }))
    if (split === null) raw.value = true
  }
  if ((kind.value === "duration" || kind.value === "size") && unitDraft.value === null) raw.value = true
}
// The last value this control wrote. When the stored value comes back equal
// to it the user is still typing, so the drafts are left alone: re-deriving
// them would turn 60 seconds into 1 minute under the cursor.
let written: { present: boolean; text: string } | null = null
watch(() => [props.value.present, props.value.text, props.field.path], () => {
  if (written !== null && written.present === props.value.present && written.text === props.value.text) return
  written = null
  resetDrafts()
}, { immediate: true })

const structured = computed(() => ["duration", "size", "list", "pair", "json"].includes(kind.value))
// Whether the current value can be shown in the structured control at all;
// otherwise only the raw editor is offered.
const formFits = computed(() => {
  const current = effective.value
  if (current.trim() === "") return true
  switch (kind.value) {
    case "duration":
    case "size":
      return splitUnitValue(props.field, current) !== null
    case "pair":
      return splitPair(current) !== null
    case "json":
      return splitJSONObject(current) !== null
    default:
      return true
  }
})
const showRaw = computed(() => structured.value && raw.value)

function fill(template: string, value: string): string {
  return template.replace("{v}", value)
}

const markText = computed(() => {
  switch (mark.value) {
    case "sync": return props.text.effectSync
    case "restart": return props.text.effectRestart
    case "rebuild": return props.text.effectRebuild
    case "migrate": return props.text.effectMigrate
    case "rotate": return props.text.effectRotate
    case "locked": return readOnly.value ? props.text.effectLocked : props.text.lockAfterDeploy
    default: return ""
  }
})

const readOnlyReason = computed(() => {
  if (props.field.effect === "credential_rotate") return props.text.readOnlyRotate
  if (props.field.effect === "immutable") return props.text.readOnlyLocked
  return props.text.readOnlyGuarded
})

// A size or duration default reads in the same units as the control.
const defaultShown = computed(() => valueLabel(props.field, defaultText.value, props.locale, props.text))

const sourceText = computed(() => {
  switch (source.value) {
    case "static":
      return defaultText.value === "" ? props.text.defaultEmpty : fill(props.text.defaultIs, defaultShown.value)
    case "inherited":
      return defaultText.value === "" ? props.text.inheritedUnknown : fill(props.text.inheritedFrom, defaultShown.value)
    case "resolved":
      return defaultText.value === "" ? props.text.resolvedUnknown : fill(props.text.resolvedAt, defaultText.value)
    default:
      return ""
  }
})

// The browser's own time zone, language or locale, offered as a one-click
// value next to the host default; it is written only when chosen.
const browserValue = computed(() => {
  if (props.field.module !== "global") return ""
  switch (props.field.format_hint) {
    case "iana_timezone":
      return Intl.DateTimeFormat().resolvedOptions().timeZone ?? ""
    case "language_tag":
    case "locale":
      return typeof navigator === "undefined" ? "" : navigator.language
    default:
      return ""
  }
})
const offerBrowser = computed(() => browserValue.value !== "" && browserValue.value !== effective.value)

function useBrowserValue(): void {
  commitText(browserValue.value)
}

function choiceLabel(value: string): string {
  return optionLabel(props.field, value, props.locale, props.text.optionAuto)
}

// Values offered in a list: an enum's allowed values, or the named options of
// a string field. A stored value outside the list stays selectable.
const choices = computed(() => {
  const values = props.field.allowed_values.length > 0
    ? [...props.field.allowed_values]
    : (props.field.options ?? []).map((option) => option.value)
  if (props.value.present && props.value.text !== "" && !values.includes(props.value.text)) values.push(props.value.text)
  return values
})

const domainPrefix = computed(() => props.field.parameter === "domain_prefix" || props.field.parameter.endsWith("_domain_prefix"))
const fullAddress = computed(() => {
  const prefix = effective.value.trim()
  if (!domainPrefix.value || prefix === "" || props.baseDomain === "") return ""
  return `${prefix}.${props.baseDomain}`
})

const suggestions = computed(() => {
  switch (props.field.format_hint) {
    case "iana_timezone":
      return typeof Intl.supportedValuesOf === "function" ? Intl.supportedValuesOf("timeZone") : []
    case "language_tag":
      return [...locales]
    case "locale":
      return ["zh-CN", "zh-TW", "zh-HK", "en-US", "en-GB", "ja-JP", "ko-KR", "fr-FR", "de-DE", "es-ES"]
    default:
      return []
  }
})

function commit(value: unknown): void {
  written = { present: true, text: storedText(value) }
  emit("set", value)
}

function clear(): void {
  written = { present: false, text: "" }
  emit("unset")
}

// Restoring the default re-derives the drafts from the default value.
function restoreDefault(): void {
  written = null
  emit("unset")
}

function commitText(raw: string): void {
  try {
    commit(parseFieldValue(props.field, raw))
  } catch (error) {
    emit("invalid", error instanceof Error ? error.message : "config_candidate_invalid")
  }
}

function onText(event: Event): void {
  commitText((event.target as HTMLInputElement | HTMLTextAreaElement).value)
}

function onNumber(event: Event): void {
  const raw = (event.target as HTMLInputElement).value
  if (raw === "") {
    clear()
    return
  }
  commitText(raw)
}

function onToggle(event: Event): void {
  commit((event.target as HTMLInputElement).checked)
}

function onChoice(value: string): void {
  commit(value)
}

function onSelect(event: Event): void {
  const value = (event.target as HTMLSelectElement).value
  if (value === "") clear()
  else commit(value)
}

function onUnitAmount(event: Event): void {
  if (unitDraft.value === null) return
  unitDraft.value = { ...unitDraft.value, amount: (event.target as HTMLInputElement).value }
  onUnit()
}

function onUnitChoice(event: Event): void {
  if (unitDraft.value === null) return
  unitDraft.value = { ...unitDraft.value, unit: (event.target as HTMLSelectElement).value as FieldUnit }
  onUnit()
}

function onUnit(): void {
  const draft = unitDraft.value
  if (draft === null) return
  if (draft.amount.trim() === "") {
    clear()
    return
  }
  try {
    commit(joinUnitValue(props.field, draft))
  } catch (error) {
    emit("invalid", error instanceof Error ? error.message : "config_integer_invalid")
  }
}

const listItems = computed(() => splitList(effective.value))

function addListItem(): void {
  const items = splitList(listDraft.value)
  if (items.length === 0) return
  commit(joinList([...listItems.value, ...items]))
  listDraft.value = ""
}

function removeListItem(index: number): void {
  const items = [...listItems.value]
  items.splice(index, 1)
  commit(joinList(items))
}

function onPair(index: 0 | 1, event: Event): void {
  const next: [string, string] = [...pairDraft.value]
  next[index] = (event.target as HTMLInputElement).value
  pairDraft.value = next
  const [first, second] = next
  if (first.trim() === "" && second.trim() === "") {
    clear()
    return
  }
  try {
    commit(joinPair(first, second))
  } catch (error) {
    emit("invalid", error instanceof Error ? error.message : "config_integer_invalid")
  }
}

function onJSONEntry(index: number, side: "key" | "value", event: Event): void {
  const entry = jsonDraft.value[index]
  if (entry === undefined) return
  entry[side] = (event.target as HTMLInputElement).value
  onJSON()
}

function onJSON(): void {
  try {
    commit(joinJSONObject(jsonDraft.value))
  } catch (error) {
    emit("invalid", error instanceof Error ? error.message : "config_json_object_invalid")
  }
}

function addJSONEntry(): void {
  jsonDraft.value.push({ key: "", value: "" })
}

function removeJSONEntry(index: number): void {
  jsonDraft.value.splice(index, 1)
  onJSON()
}

function onRaw(event: Event): void {
  const value = (event.target as HTMLInputElement | HTMLTextAreaElement).value
  if (kind.value === "json" && !validJSONObject(value)) {
    emit("invalid", "config_json_object_invalid")
    return
  }
  commitText(value)
}

function toggleRaw(): void {
  if (raw.value) {
    raw.value = false
    resetDrafts()
    return
  }
  raw.value = true
}

function onSecretOperation(operation: SensitiveOperation): void {
  emit("secret", operation, "")
}

function onSecretValue(event: Event): void {
  emit("secret", "set", (event.target as HTMLInputElement).value)
}
</script>

<template>
  <article :class="['setting', { 'setting-conflict': conflict, 'setting-changed': value.present }]">
    <div class="setting-text">
      <div class="setting-heading">
        <label :for="id" class="setting-label">{{ label }}</label>
        <span v-if="field.input_required" class="badge badge-required">{{ text.requiredMark }}</span>
        <span v-if="markText" :class="['badge', `badge-${mark}`]">{{ markText }}</span>
      </div>
      <p v-if="field.help" class="setting-help">{{ field.help }}</p>
      <code class="setting-key" :title="text.settingsKey">{{ field.path }}</code>
    </div>

    <div class="setting-control">

    <!-- Read-only: show the effective value and why it cannot change here. -->
    <template v-if="readOnly">
      <p class="setting-readonly">
        <span v-if="kind === 'secret'">{{ field.sensitive_state === "set" ? text.reviewSecretSet : text.reviewSecretUnset }}</span>
        <code v-else-if="effective !== ''">{{ ["segmented", "select", "suggest"].includes(kind) ? choiceLabel(effective) : effective }}</code>
        <span>{{ readOnlyReason }}</span>
      </p>
      <p v-if="field.edit_command" class="setting-hint">{{ text.editWith }} <code>{{ field.edit_command }}</code></p>
    </template>

    <template v-else-if="kind === 'secret'">
      <div class="setting-secret">
        <span>{{ field.sensitive_state === "set" ? text.reviewSecretSet : text.reviewSecretUnset }}</span>
        <template v-if="secretOperation === 'unchanged'">
          <button type="button" class="text-button" :disabled="disabled" @click="onSecretOperation('set')">{{ field.sensitive_state === "set" ? text.secretReplaceAction : text.secretEnterAction }}</button>
          <button
            v-if="field.sensitive_state === 'set'"
            type="button"
            class="text-button"
            :disabled="disabled"
            @click="onSecretOperation('unset')"
          >{{ text.secretClearAction }}</button>
        </template>
        <template v-else>
          <span v-if="secretOperation === 'unset'" class="badge badge-migrate">{{ text.secretClearAction }}</span>
          <input
            v-else
            :id="id"
            type="password"
            autocomplete="new-password"
            :value="secretValue"
            :disabled="disabled"
            required
            @input="onSecretValue"
          />
          <button type="button" class="text-button" :disabled="disabled" @click="onSecretOperation('unchanged')">{{ text.secretKeepAction }}</button>
        </template>
      </div>
    </template>

    <p v-else-if="kind === 'generated'" class="setting-hint">{{ text.generatedValue }}</p>

    <template v-else>
      <!-- Inherited values show the inherited value until the user overrides it. -->
      <div v-if="source === 'inherited' && !value.present" class="setting-source">
        <span>{{ sourceText }}</span>
        <button type="button" class="text-button" :disabled="disabled" @click="commitText(defaultText)">{{ text.overrideInherited }}</button>
      </div>

      <template v-else>
        <div v-if="field.path === 'global.virtual_domain'" class="segmented" role="radiogroup" :aria-label="label">
          <button v-for="internal in [true, false]" :key="String(internal)" type="button" role="radio"
            :aria-checked="(effective === 'true') === internal" :class="{ selected: (effective === 'true') === internal }"
            :disabled="disabled" @click="commit(internal)"
          >{{ internal ? text.domainInternal : text.domainPublic }}</button>
        </div>
        <label v-else-if="kind === 'toggle'" class="switch">
          <input :id="id" type="checkbox" role="switch" :checked="effective === 'true'" :disabled="disabled" @change="onToggle" />
          <span>{{ effective === "true" ? text.toggleOn : text.toggleOff }}</span>
        </label>

        <div v-else-if="kind === 'segmented'" class="segmented" role="radiogroup" :aria-labelledby="id">
          <button
            v-for="option in field.allowed_values"
            :key="option"
            type="button"
            role="radio"
            :aria-checked="effective === option"
            :class="{ selected: effective === option }"
            :disabled="disabled"
            @click="onChoice(option)"
          >{{ choiceLabel(option) }}</button>
        </div>

        <select v-else-if="kind === 'select'" :id="id" :value="value.present ? value.text : ''" :disabled="disabled" @change="onSelect">
          <option value="">{{ defaultText === "" ? (source === "inherited" ? text.inheritedUnknown : text.defaultEmpty) : `${choiceLabel(defaultText)} ${text.reviewDefault}` }}</option>
          <option v-for="option in choices" :key="option" :value="option">{{ choiceLabel(option) }}</option>
        </select>

        <template v-else-if="showRaw">
          <textarea
            v-if="kind === 'json'"
            :id="id"
            class="setting-raw"
            rows="4"
            spellcheck="false"
            :value="value.text"
            :placeholder="defaultText"
            :disabled="disabled"
            @input="onRaw"
          ></textarea>
          <input v-else :id="id" type="text" :value="value.text" :placeholder="defaultText" :disabled="disabled" @input="onRaw" />
        </template>

        <div v-else-if="(kind === 'duration' || kind === 'size') && unitDraft" class="unit-input">
          <input
            :id="id"
            :value="unitDraft.amount"
            type="number"
            min="0"
            step="1"
            inputmode="numeric"
            :disabled="disabled"
            @input="onUnitAmount"
          />
          <select :value="unitDraft.unit" :aria-label="label" :disabled="disabled" @change="onUnitChoice">
            <option v-for="unit in field.units" :key="unit" :value="unit">{{ displayUnit(field, unit, locale) }}</option>
          </select>
        </div>

        <div v-else-if="kind === 'list'" class="list-input">
          <ul v-if="listItems.length" class="chips">
            <li v-for="(item, index) in listItems" :key="`${index}:${item}`">
              <span>{{ item }}</span>
              <button type="button" class="chip-remove" :aria-label="`${text.removeItem} ${item}`" :disabled="disabled" @click="removeListItem(index)">×</button>
            </li>
          </ul>
          <div class="list-add">
            <input
              :id="id"
              v-model="listDraft"
              type="text"
              :placeholder="text.listInput"
              :disabled="disabled"
              @keydown.enter.prevent="addListItem"
            />
            <button type="button" class="secondary-button" :disabled="disabled || listDraft.trim() === ''" @click="addListItem">{{ text.addItem }}</button>
          </div>
        </div>

        <div v-else-if="kind === 'pair'" class="pair-input">
          <input :id="id" :value="pairDraft[0]" type="number" min="0" step="1" :aria-label="text.pairFirst" :disabled="disabled" @input="onPair(0, $event)" />
          <span aria-hidden="true">,</span>
          <input :value="pairDraft[1]" type="number" min="0" step="1" :aria-label="text.pairSecond" :disabled="disabled" @input="onPair(1, $event)" />
        </div>

        <div v-else-if="kind === 'json'" class="json-input">
          <div v-for="(entry, index) in jsonDraft" :key="index" class="json-row">
            <input :value="entry.key" type="text" :aria-label="text.jsonKey" :placeholder="text.jsonKey" :disabled="disabled" @input="onJSONEntry(index, 'key', $event)" />
            <input :value="entry.value" type="text" :aria-label="text.jsonValue" :placeholder="text.jsonValue" :disabled="disabled" @input="onJSONEntry(index, 'value', $event)" />
            <button type="button" class="text-button" :disabled="disabled" @click="removeJSONEntry(index)">{{ text.removeItem }}</button>
          </div>
          <button :id="id" type="button" class="secondary-button" :disabled="disabled" @click="addJSONEntry">{{ text.addItem }}</button>
        </div>

        <template v-else-if="kind === 'suggest'">
          <input
            :id="id"
            type="text"
            :list="`${id}-options`"
            :value="value.text"
            :placeholder="defaultText"
            :disabled="disabled"
            autocomplete="off"
            @change="onText"
          />
          <datalist :id="`${id}-options`">
            <option v-for="option in suggestions" :key="option" :value="option" :label="choiceLabel(option)"></option>
          </datalist>
        </template>

        <input
          v-else-if="kind === 'number'"
          :id="id"
          type="number"
          step="1"
          :value="value.text"
          :placeholder="defaultText"
          :min="field.constraints.minimum"
          :max="field.constraints.maximum"
          :disabled="disabled"
          @input="onNumber"
        />

        <input
          v-else
          :id="id"
          :type="field.format_hint === 'url' ? 'url' : 'text'"
          :value="value.text"
          :placeholder="defaultText"
          :minlength="field.constraints.min_length"
          :maxlength="field.constraints.max_length"
          :pattern="field.constraints.pattern"
          :disabled="disabled"
          spellcheck="false"
          @input="onText"
        />

        <div class="setting-source">
          <span v-if="sourceText">{{ sourceText }}</span>
          <span v-if="fullAddress">{{ text.fullAddress }} <code>{{ fullAddress }}</code></span>
          <button v-if="structured && (formFits || !raw)" type="button" class="text-button" :disabled="disabled" @click="toggleRaw">
            {{ raw ? text.editForm : text.editRaw }}
          </button>
          <!-- Without a default, removing the value would only leave it empty. -->
          <button v-if="offerBrowser" type="button" class="text-button" :disabled="disabled" data-use-browser @click="useBrowserValue">
            {{ text.useBrowserValue.replace("{v}", choiceLabel(browserValue)) }}
          </button>
          <button v-if="value.present && source !== 'none' && source !== 'required'" type="button" class="text-button" :disabled="disabled" @click="restoreDefault">
            {{ source === "inherited" ? text.useInherited : text.restoreDefault }}
          </button>
        </div>
      </template>
    </template>

    <p v-if="error" class="inline-error" role="alert">{{ error }}</p>
    </div>
  </article>
</template>
