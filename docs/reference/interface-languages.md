# 界面语言支持

本页列出 ANAS 自身各个界面支持哪些语言、语言如何选定、缺译时怎样回退、新增一种语言要改哪些地方，以及由哪些测试把关。
各应用自己的界面语言、时区与 locale 见 [Module 时区与语言支持矩阵](./module-localization)。

## 支持的语言

所有界面使用同一组八种语言代码，顺序与显示名称也相同：

| 代码 | 显示名称 |
| --- | --- |
| `zh-CN` | 简体中文 |
| `zh-TW` | 繁體中文 |
| `en` | English |
| `ja` | 日本語 |
| `ko` | 한국어 |
| `fr` | Français |
| `de` | Deutsch |
| `es` | Español |

任意 BCP 47 语言标签按同一规则归到这八种之一：中文的繁体文字（`Hant`）或台湾、香港、澳门地区归 `zh-TW`，其余中文归
`zh-CN`；其他语言取主语言代码，不在列表中或无法解析时归 `en`。浏览器端实现在 `web/src/i18n/locales.ts`，服务端在
`internal/appcatalog/language.go`。

## 各界面

| 界面 | 语言 | 如何选定 | 缺译时 |
| --- | --- | --- | --- |
| 管理控制台 | 八种 | 本浏览器中保存的选择（`localStorage` 键 `anas.console.language`）；没有时取浏览器语言列表的第一项，第一项不受支持就用 `en`，不会跳到后面的语言 | 不会缺译：每种语言的文本键集合由测试保证完全一致 |
| 应急页 `/emergency` | 八种 | 与控制台相同，共用同一个保存的选择 | 同上 |
| 控制台错误说明 | 八种 | 跟随控制台语言，按 API 问题码显示 | 每个服务端问题码都必须有八种语言说明 |
| Module 参数名称与说明（设置页） | 八种 | 控制台读取配置时发送 `Accept-Language`，`anasd` 取权重最高且可解析的语言 | `zh-TW` 依次回退 `zh-CN`、`en`；其他语言依次回退 `en`、`zh-CN` |
| 应用目录（门户卡片、控制台 Module 名称与简介） | 内置条目八种；第三方条目至少 `zh-CN` 与 `en` | 门户：已登录用户在门户中保存的语言偏好 → URL 的 `lang` 参数 → `Accept-Language` → 部署默认语言 `global.default_language` → `en`；控制台：同上表 `Accept-Language` 规则 | 与参数说明相同，不显示空白 |
| 用户门户界面文字 | 八种 | 与应用目录相同 | 回退 `en` |
| CLI（`anas`） | 仅英文 | — | 机器可读输出用固定的 `code`，`message` 只供人阅读，因此以后增加语言不需要改动输出结构 |

控制台中的日期、时间、数字与文件大小一律通过浏览器的 `Intl` 按当前界面语言格式化。只有界面语言与主题偏好存放在浏览器存储中，
敏感值从不写入。

## 新增一种语言

以下各处缺少任何一处，对应测试都会失败：

1. 在 `web/src/i18n/locales.ts` 与 `internal/appcatalog/language.go` 的语言列表中加入代码和显示名称，门户的
   `modules/user_portal/portal/ui/i18n.js` 保持相同顺序与名称。
2. 为 `web/src/i18n/pages/` 下每个页面文件、`web/src/api/problems.ts` 的错误码说明和 `web/emergency/messages.ts` 补齐该语言。
3. 为 `internal/runner/globals.presentation.yml` 和每个 Module 的 `presentation.yml` 补齐参数名称与说明。
4. 为内置应用目录条目（各 `module.yml` 中 `applications[].display_name` 与 `summary`）以及门户界面文字补齐该语言。
5. 运行 `npm --prefix web test`、`go test ./internal/api/... ./internal/runner/ ./internal/appcatalog/...`，并重新运行
   `scripts/ci/module-revisions.sh --write`，因为 `presentation.yml` 与目录文本属于 Module 内容。

## 负责校验的测试

| 测试 | 校验内容 |
| --- | --- |
| `web/src/i18n/messages.test.ts` | 语言列表与门户一致、标签匹配规则、各页面与应急页每种语言的键完全一致、不出现里程碑代号、`Intl` 格式化 |
| `web/src/api/problems.test.ts`；`TestProblemCodesHaveConsoleMessagesInEveryLanguage` | 每个服务端问题码在八种语言中都有说明 |
| `TestLanguagePrecedenceAndFallback`（`internal/appcatalog`） | 服务端语言选择优先级与缺译回退顺序 |
| `TestBuiltinParametersHaveCompletePresentation` | 全局参数与全部内置 Module 参数都有八种语言的名称与说明 |
| `TestPresentationFileRejectsUnknownKeysAndVocabulary` | `presentation.yml` 拒绝非界面语言与空文本 |
| `TestGetConfigLocalizesFieldPresentationFromAcceptLanguage` | 配置接口按 `Accept-Language` 选择参数文本 |
| `TestBuiltinCatalogEntriesNameAndSummaryInEveryLanguage` | 内置应用目录条目的显示名与简介覆盖八种语言 |
| `TestModuleReadRoutesExposePublicStateAndConfigETag` | Module 列表按请求语言解析应用目录文本并使用回退顺序 |
