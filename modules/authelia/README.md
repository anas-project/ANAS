# Authelia

通过 `identity.iam.oidc_provider: authelia` 将启用的 OIDC 应用接入 Samba AD。SAML 应用可单独配置 `identity.iam.saml_provider`。此版本处于开发阶段。

<!-- generated:module-facts:start -->
| 项目 | 值 |
| --- | --- |
| Module | `authelia` |
| 版本 / revision | `4.39.28-r1` |
| 状态 | `developing` |
| 类别 | `identity` |
| 运行时 | `compose` |
<!-- generated:module-facts:end -->

<!-- generated:localization:start -->
## 时区与语言 / Timezone and language

> 本节由 `localization.yml` 生成；请勿手工编辑。 / Generated from `localization.yml`; do not edit manually.

- Module version / 版本：`4.39.28-r1`（reviewed 2026-12-02）
- Timezone / 时区：`container` — The Compose service consumes TZ.
- Language scope / 语言范围：Authelia sign-in portal
- Selection / 选择方式：`browser`
- ANAS global defaults / 全局默认：`default_language=not_consumed`; `default_locale=not_consumed`
- Upstream format / 上游格式：BCP 47
- Fallback / 回退：Upstream browser language selection with English fallback.
- Supported languages / 支持语言（58）：`af-ZA`, `ar-SA`, `bg-BG`, `cs-CZ`, `cy-GB`, `da-DK`, `de-DE`, `el-GR`, `en`, `es-ES`, `et-EE`, `eu-ES`, `fi-FI`, `fil-PH`, `fr-FR`, `ga-IE`, `hi-IN`, `hr-HR`, `hu-HU`, `id-ID`, `it-IT`, `ja-JP`, `ko-KR`, `ku-TR`, `lt-LT`, `lv-LV`, `ms-MY`, `mt-MT`, `nb-NO`, `ne-NP`, `nl-NL`, `no-NO`, `pl-PL`, `pt-BR`, `pt-PT`, `ro-RO`, `ru-RU`, `sc-IT`, `sk-SK`, `sl-SI`, `so-SO`, `sr`, `ss-ZA`, `su-ID`, `sv-SE`, `sw-KE`, `ta-IN`, `th-TH`, `tr-TR`, `ty-PF`, `uk-UA`, `vec-IT`, `vi-VN`, `yi-DE`, `zh-CN`, `zh-HK`, `zh-SG`, `zh-TW`
- Notes / 说明：Upstream locale aliases srp and tl-PH are recorded under sr and fil-PH.

Evidence / 证据：

- [v4.39.28 — internal/server/locales](https://github.com/authelia/authelia/tree/v4.39.28/internal/server/locales)
<!-- generated:localization:end -->

## 所有可用配置参数

以下清单来自当前 `module.yml` 和 `anas config list`。`环境变量` 是渲染后的 Module 私有键；不要把它当成首选配置接口。

| 路径 | 类型 | 约束 | 默认值 | 默认来源 | 环境变量 | 输入必填 | 必须解析 | 敏感 | 可编辑性 | 影响 | 作用 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `authelia.domain_prefix` | string | — | `authelia` | `static` | `AUTHELIA_DOMAIN_PREFIX` | 否 | 否 | 否 | 是 | `container_recreate` | OIDC 服务子域名。 |
