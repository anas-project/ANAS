// REQUIREMENTS: CONSOLEUX-R-005
// The console's base components come from Element Plus. Pages import them
// from here so the component set and its styles stay in one place; the
// colours are mapped to the console theme in element-theme.css.
import "element-plus/es/components/alert/style/css"
import "element-plus/es/components/button/style/css"
import "element-plus/es/components/checkbox/style/css"
import "element-plus/es/components/collapse/style/css"
import "element-plus/es/components/collapse-item/style/css"
import "element-plus/es/components/config-provider/style/css"
import "element-plus/es/components/form/style/css"
import "element-plus/es/components/form-item/style/css"
import "element-plus/es/components/input/style/css"
import "element-plus/es/components/option/style/css"
import "element-plus/es/components/progress/style/css"
import "element-plus/es/components/radio/style/css"
import "element-plus/es/components/radio-group/style/css"
import "element-plus/es/components/radio-button/style/css"
import "element-plus/es/components/result/style/css"
import "element-plus/es/components/select/style/css"
import "element-plus/es/components/step/style/css"
import "element-plus/es/components/steps/style/css"
import "element-plus/es/components/tag/style/css"
import "element-plus/es/components/dialog/style/css"
import "element-plus/es/components/drawer/style/css"
import "element-plus/es/components/menu/style/css"
import "element-plus/es/components/menu-item/style/css"
import "element-plus/es/components/menu-item-group/style/css"
import "element-plus/es/components/card/style/css"
import "element-plus/es/components/descriptions/style/css"
import "element-plus/es/components/descriptions-item/style/css"
import "element-plus/es/components/badge/style/css"
import "element-plus/es/components/divider/style/css"
import "element-plus/es/components/empty/style/css"
import "element-plus/es/components/skeleton/style/css"
import "element-plus/es/components/switch/style/css"
import "element-plus/es/components/tabs/style/css"
import "element-plus/es/components/tab-pane/style/css"
import "element-plus/es/components/table/style/css"
import "element-plus/es/components/table-column/style/css"
import "element-plus/es/components/link/style/css"
import "element-plus/es/components/space/style/css"
import "./element-theme.css"

export { ElAlert } from "element-plus/es/components/alert/index.mjs"
export { ElButton } from "element-plus/es/components/button/index.mjs"
export { ElCheckbox } from "element-plus/es/components/checkbox/index.mjs"
export { ElCollapse, ElCollapseItem } from "element-plus/es/components/collapse/index.mjs"
export { ElForm, ElFormItem } from "element-plus/es/components/form/index.mjs"
export { ElInput } from "element-plus/es/components/input/index.mjs"
export { ElProgress } from "element-plus/es/components/progress/index.mjs"
export { ElRadio, ElRadioButton, ElRadioGroup } from "element-plus/es/components/radio/index.mjs"
export { ElResult } from "element-plus/es/components/result/index.mjs"
export { ElStep, ElSteps } from "element-plus/es/components/steps/index.mjs"
export { ElTag } from "element-plus/es/components/tag/index.mjs"

export { ElDialog } from "element-plus/es/components/dialog/index.mjs"
export { ElDrawer } from "element-plus/es/components/drawer/index.mjs"
export { ElMenu, ElMenuItem, ElMenuItemGroup } from "element-plus/es/components/menu/index.mjs"
export { ElCard } from "element-plus/es/components/card/index.mjs"
export { ElDescriptions, ElDescriptionsItem } from "element-plus/es/components/descriptions/index.mjs"
export { ElBadge } from "element-plus/es/components/badge/index.mjs"
export { ElDivider } from "element-plus/es/components/divider/index.mjs"
export { ElEmpty } from "element-plus/es/components/empty/index.mjs"
export { ElSkeleton } from "element-plus/es/components/skeleton/index.mjs"
export { ElSwitch } from "element-plus/es/components/switch/index.mjs"
export { ElTabs, ElTabPane } from "element-plus/es/components/tabs/index.mjs"
export { ElTable, ElTableColumn } from "element-plus/es/components/table/index.mjs"
export { ElLink } from "element-plus/es/components/link/index.mjs"

import de from "element-plus/es/locale/lang/de.mjs"
import en from "element-plus/es/locale/lang/en.mjs"
import es from "element-plus/es/locale/lang/es.mjs"
import fr from "element-plus/es/locale/lang/fr.mjs"
import ja from "element-plus/es/locale/lang/ja.mjs"
import ko from "element-plus/es/locale/lang/ko.mjs"
import zhCN from "element-plus/es/locale/lang/zh-cn.mjs"
import zhTW from "element-plus/es/locale/lang/zh-tw.mjs"

import type { Locale } from "./i18n/messages"

import { ElConfigProvider as RawConfigProvider } from "element-plus/es/components/config-provider/index.mjs"
import { ElOption as RawOption, ElSelect as RawSelect } from "element-plus/es/components/select/index.mjs"
import type { DefineComponent } from "vue"

// Element Plus 2.14.8 declares these components' props in a form vue-tsc
// with Vue 3.5 cannot read (every prop types as its own definition). They
// are re-typed with the props the console uses; the runtime is unchanged.
type OptionValue = string | number | boolean
export const ElSelect = RawSelect as unknown as DefineComponent<{
  modelValue?: OptionValue | OptionValue[] | undefined
  disabled?: boolean
  placeholder?: string
  clearable?: boolean
  filterable?: boolean
  multiple?: boolean
  size?: "large" | "default" | "small"
}>
export const ElOption = RawOption as unknown as DefineComponent<{ value: OptionValue; label?: string | number; disabled?: boolean }>
export const ElConfigProvider = RawConfigProvider as unknown as DefineComponent<{ locale?: typeof en }>

// Element Plus's own text (empty lists, placeholders) in the console language.
export const elementLocales: Record<Locale, typeof en> = { "zh-CN": zhCN, "zh-TW": zhTW, en, ja, ko, fr, de, es }
