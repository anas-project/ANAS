# Module timezone and language matrix

This generated reference records the behavior verified against each current upstream version. Edit `modules/*/localization.yml`, then run `go run ./cmd/gen-module-docs`; do not edit this page directly.

When omitted, timezone and language inherit the host. Locale uses an explicit region-bearing language first, then host locale, CLDR inference, and finally `en-US`. `TZ` is a widely consumed runtime convention, but `DEFAULT_LANGUAGE` and `DEFAULT_LOCALE` affect an application only when the matrix marks them `applied` or `fallback`. Browser-selected modules continue to prefer the user's or browser's language. The languages of ANAS's own interfaces (console, portal, application catalog) are listed in [Interface languages](./interface-languages).

| Module | Version | Timezone | Language | Selection | Global language | Global locale | Count |
| --- | --- | --- | --- | --- | --- | --- | ---: |
| [ai_agent](#ai_agent) | 0.1.0-r4 | configured | supported | deployment_default | applied | not_consumed | 2 |
| [authelia](#authelia) | 4.39.28-r1 | container | supported | browser | not_consumed | not_consumed | 58 |
| [bookkeeping](#bookkeeping) | 0.1.0-r1 | configured | supported | application | applied | not_consumed | 8 |
| [casdoor](#casdoor) | 3.143.0-r13 | container | supported | application | applied | not_consumed | 2 |
| [collabora](#collabora) | 26.4.2-r7 | container | supported | integration | not_consumed | not_consumed | 43 |
| [ddns_go](#ddns_go) | 6.17.4-r7 | container | supported | application | not_consumed | not_consumed | 2 |
| [ddns_updater](#ddns_updater) | 2.10.0-r5 | application | fixed | fixed | not_consumed | not_consumed | 1 |
| [eturnal](#eturnal) | 1.12.2-r7 | container | not_applicable | none | not_applicable | not_applicable | 0 |
| [forgejo](#forgejo) | 17.0.1-r2 | configured | supported | application | fallback | not_consumed | 31 |
| [freeradius](#freeradius) | 3.2.10-r5 | container | not_applicable | none | not_applicable | not_applicable | 0 |
| [gopeed](#gopeed) | 0.1.0-r1 | utc | supported | application | not_consumed | not_consumed | 3 |
| [immich](#immich) | 3.2.4-r2 | container | supported | browser | not_consumed | not_consumed | 88 |
| [incus](#incus) | 7.3.0-r4 | not_applicable | not_applicable | none | not_consumed | not_consumed | 0 |
| [lam](#lam) | 9.6.0-r9 | application | supported | deployment_default | applied | not_consumed | 15 |
| [lego](#lego) | 5.3.1-r6 | container | not_applicable | none | not_applicable | not_applicable | 0 |
| [llng](#llng) | 2.23.4-r14 | container | supported | browser | not_consumed | not_consumed | 17 |
| [mail](#mail) | 0.1.0-r1 | configured | supported | application | applied | not_consumed | 8 |
| [mariadb](#mariadb) | 12.3.2-r5 | container | supported | browser | not_consumed | not_consumed | 47 |
| [meshcentral](#meshcentral) | 1.2.4-r9 | container | supported | browser | not_consumed | not_consumed | 30 |
| [netbird](#netbird) | 0.76.1-r7 | partial | fixed | fixed | not_consumed | not_consumed | 1 |
| [nextcloud](#nextcloud) | 34.0.2-r12 | partial | supported | browser | fallback | fallback | 58 |
| [oauth2_proxy](#oauth2_proxy) | 7.15.3-r6 | container | fixed | fixed | not_consumed | not_consumed | 1 |
| [postgres](#postgres) | 18.4.0-r5 | container | supported | browser | not_consumed | not_consumed | 47 |
| [samba_dc](#samba_dc) | 4.23.6-r13 | system | not_applicable | none | not_applicable | not_applicable | 0 |
| [samba_fs](#samba_fs) | 4.23.6-r8 | container | not_applicable | client | not_applicable | not_applicable | 0 |
| [traefik](#traefik) | 3.7.10-r8 | container | fixed | fixed | not_consumed | not_consumed | 1 |
| [user_portal](#user_portal) | 0.1.0-r1 | container | supported | application | applied | not_consumed | 2 |
| [versitygw](#versitygw) | 1.7.0-r4 | container | not_applicable | none | not_consumed | not_consumed | 0 |
| [vikunja](#vikunja) | 2.8.0-r1 | configured | supported | application | fallback | not_consumed | 32 |

## ai_agent

- **Version / 版本：** `0.1.0-r4`; reviewed 2026-09-05
- **Timezone / 时区：** `configured` — The orchestrator inherits ANAS TZ and renders every timestamp it writes into a status comment, a schedule or an audit record in that zone; the database stores UTC.
- **Language / 语言：** `supported`, `deployment_default` — the orchestrator's own writing -- status comments, refusal and downgrade explanations, and generated issue form templates
- **ANAS globals / 全局默认：** `default_language=applied`; `default_locale=not_consumed`
- **Fallback / 回退：** An unsupported value warns and falls back to English. This setting does not constrain the language a model replies in; that follows the issue's own conversation.
- **Supported / 支持语言：** `en`, `zh-CN`
- **Notes / 说明：** The two values are the languages the orchestrator's own strings exist in. Agent replies are model output and are not translated by this module.
- **Evidence / 证据：** [0.1.0 — agentLanguages](https://github.com/anas-project/ANAS/blob/master/modules/ai_agent/hook/main.go)

## authelia

- **Version / 版本：** `4.39.28-r1`; reviewed 2026-12-02
- **Timezone / 时区：** `container` — The Compose service consumes TZ.
- **Language / 语言：** `supported`, `browser` — Authelia sign-in portal
- **ANAS globals / 全局默认：** `default_language=not_consumed`; `default_locale=not_consumed`
- **Fallback / 回退：** Upstream browser language selection with English fallback.
- **Supported / 支持语言：** `af-ZA`, `ar-SA`, `bg-BG`, `cs-CZ`, `cy-GB`, `da-DK`, `de-DE`, `el-GR`, `en`, `es-ES`, `et-EE`, `eu-ES`, `fi-FI`, `fil-PH`, `fr-FR`, `ga-IE`, `hi-IN`, `hr-HR`, `hu-HU`, `id-ID`, `it-IT`, `ja-JP`, `ko-KR`, `ku-TR`, `lt-LT`, `lv-LV`, `ms-MY`, `mt-MT`, `nb-NO`, `ne-NP`, `nl-NL`, `no-NO`, `pl-PL`, `pt-BR`, `pt-PT`, `ro-RO`, `ru-RU`, `sc-IT`, `sk-SK`, `sl-SI`, `so-SO`, `sr`, `ss-ZA`, `su-ID`, `sv-SE`, `sw-KE`, `ta-IN`, `th-TH`, `tr-TR`, `ty-PF`, `uk-UA`, `vec-IT`, `vi-VN`, `yi-DE`, `zh-CN`, `zh-HK`, `zh-SG`, `zh-TW`
- **Notes / 说明：** Upstream locale aliases srp and tl-PH are recorded under sr and fil-PH.
- **Evidence / 证据：** [v4.39.28 — internal/server/locales](https://github.com/authelia/authelia/tree/v4.39.28/internal/server/locales)

## bookkeeping

- **Version / 版本：** `0.1.0-r1`; reviewed 2026-11-11
- **Timezone / 时区：** `configured` — Inherits TZ; persistent timestamps use PostgreSQL timestamptz and UTC. No user timezone selector exists yet.
- **Language / 语言：** `supported`, `application` — Bookkeeping pages (sign-in, home, originals, Mail settings and error pages); JSON API error codes stay language-neutral
- **ANAS globals / 全局默认：** `default_language=applied`; `default_locale=not_consumed`
- **Fallback / 回退：** Order: in-app choice (page switcher, kept only in this application), portal language (?lang on launch, remembered), Accept-Language, DEFAULT_LANGUAGE, then English; an unsupported explicit choice resolves to English. All eight dictionaries use the same named keys.
- **Supported / 支持语言：** `zh-CN`, `zh-TW`, `en`, `ja`, `ko`, `fr`, `de`, `es`
- **Notes / 说明：** Unit tests cover selection, fallback and dictionary completeness; real ANAS installation and IAM browser acceptance remain pending. Portal launch links carrying lang are an uncommitted candidate not yet tested end to end with this application; the IAM sign-in page language is not passed through yet.
- **Evidence / 证据：** [0.1.0 — modules/bookkeeping/service/i18n.go](https://github.com/anas-project/ANAS/blob/master/modules/bookkeeping/service/i18n.go)

## casdoor

- **Version / 版本：** `3.143.0-r13`; reviewed 2026-08-27
- **Timezone / 时区：** `container` — Casdoor receives TZ through the module environment; no separate application timezone is forced.
- **Language / 语言：** `supported`, `application` — Casdoor Web UI default
- **ANAS globals / 全局默认：** `default_language=applied`; `default_locale=not_consumed`
- **Fallback / 回退：** ANAS maps zh-prefixed defaults to zh and all other values to en; users may change the UI language in Casdoor.
- **Supported / 支持语言：** `en`, `zh`
- **Notes / 说明：** This inventory records the two ANAS-selected defaults, not every translation shipped by upstream.
- **Evidence / 证据：** [v3.143.0 — web/src/locales English and Chinese resources](https://github.com/casdoor/casdoor/tree/v3.143.0/web/src/locales)

## collabora

- **Version / 版本：** `26.4.2-r7`; reviewed 2026-08-13
- **Timezone / 时区：** `container` — The Collabora service receives TZ through the module .env.
- **Language / 语言：** `supported`, `integration` — Collabora Online editor UI and document locale
- **ANAS globals / 全局默认：** `default_language=not_consumed`; `default_locale=not_consumed`
- **Fallback / 回退：** Nextcloud/WOPI passes the user or browser locale; Collabora defaults to en-US when the integration supplies none.
- **Supported / 支持语言：** `sq`, `ar`, `hy`, `eu`, `bg`, `ca`, `zh-Hans`, `zh-Hant`, `hr`, `cs`, `da`, `nl`, `en-GB`, `en-US`, `eo`, `fi`, `fr`, `gl`, `de`, `el`, `he`, `hu`, `is`, `id`, `ga`, `it`, `ja`, `kk`, `nb`, `pl`, `pt`, `pt-BR`, `ro`, `ru`, `sk`, `sl`, `es`, `sv`, `ta`, `tr`, `uk`, `vi`, `cy`
- **Notes / 说明：** Do not set container LANG to select the editor UI. Language is a per-session WOPI value.
- **Evidence / 证据：** [26.04.2.4.1 — WOPI lang parameter and published UI language inventory](https://sdk.collaboraonline.com/CO-SDK-manual.pdf)

## ddns_go

- **Version / 版本：** `6.17.4-r7`; reviewed 2026-08-13
- **Timezone / 时区：** `container` — The service receives TZ through the module .env; upstream does not expose a separate timezone setting.
- **Language / 语言：** `supported`, `application` — ddns-go Web UI and logs
- **ANAS globals / 全局默认：** `default_language=not_consumed`; `default_locale=not_consumed`
- **Fallback / 回退：** The persisted application setting defaults to English; users can switch language in the Web UI.
- **Supported / 支持语言：** `en`, `zh-CN`
- **Notes / 说明：** ddns-go uses zh-cn internally; ANAS documentation exposes the canonical BCP 47 tag zh-CN.
- **Evidence / 证据：** [v6.17.4 — static/i18n.js I18N_MAP](https://github.com/jeessy2/ddns-go/blob/v6.17.4/static/i18n.js); [v6.17.4 — persisted language selector](https://github.com/jeessy2/ddns-go/blob/v6.17.4/web/set_lang.go)

## ddns_updater

- **Version / 版本：** `2.10.0-r5`; reviewed 2026-08-13
- **Timezone / 时区：** `application` — Upstream officially accepts the IANA TZ environment variable for Web UI and log timestamps.
- **Language / 语言：** `fixed`, `fixed` — DDNS Updater Web UI
- **ANAS globals / 全局默认：** `default_language=not_consumed`; `default_locale=not_consumed`
- **Fallback / 回退：** English is the only UI language in the fixed source version.
- **Supported / 支持语言：** `en`
- **Evidence / 证据：** [v2.10.0 — source tree contains no locale or translation resources](https://github.com/qdm12/ddns-updater/tree/v2.10.0)

## eturnal

- **Version / 版本：** `1.12.2-r7`; reviewed 2026-08-17
- **Timezone / 时区：** `container` — The TURN service receives TZ for process and log timestamps.
- **Language / 语言：** `not_applicable`, `none` — TURN protocol service
- **ANAS globals / 全局默认：** `default_language=not_applicable`; `default_locale=not_applicable`
- **Fallback / 回退：** No user-facing language exists.
- **Supported / 支持语言：** not applicable / 不适用
- **Evidence / 证据：** [1.12.2 — protocol service without a localized UI](https://github.com/processone/eturnal/tree/1.12.2)

## forgejo

- **Version / 版本：** `17.0.1-r2`; reviewed 2026-10-30
- **Timezone / 时区：** `configured` — Forgejo time.DEFAULT_UI_LOCATION inherits ANAS TZ; signed-in users may retain their own UI preference.
- **Language / 语言：** `supported`, `application` — Forgejo Web UI
- **ANAS globals / 全局默认：** `default_language=fallback`; `default_locale=not_consumed`
- **Fallback / 回退：** The matched ANAS language is moved to the first position; unmatched values warn and fall back to en-US, while browser and saved user choices take precedence.
- **Supported / 支持语言：** `en-US`, `zh-CN`, `zh-HK`, `zh-TW`, `da`, `de-DE`, `nds`, `fr-FR`, `nl-NL`, `lv-LV`, `ru-RU`, `uk-UA`, `ja-JP`, `es-ES`, `pt-BR`, `pt-PT`, `pl-PL`, `bg`, `it-IT`, `fi-FI`, `fil`, `eo`, `tr-TR`, `cs-CZ`, `sl`, `sv-SE`, `ko-KR`, `el-GR`, `fa-IR`, `hu-HU`, `id-ID`
- **Notes / 说明：** The v17.0.1 custom/conf/app.example.ini LANGS/NAMES list was checked against the hook and is unchanged. Forgejo uses the first configured locale only when the browser does not match a listed locale. The hook keeps the complete pinned list and reorders the selected default instead of removing choices.
- **Evidence / 证据：** [v17.0 — i18n LANGS and NAMES](https://forgejo.org/docs/v17.0/admin/config-cheat-sheet/)

## freeradius

- **Version / 版本：** `3.2.10-r5`; reviewed 2026-08-13
- **Timezone / 时区：** `container` — The RADIUS service receives TZ for process and log timestamps.
- **Language / 语言：** `not_applicable`, `none` — RADIUS protocol service
- **ANAS globals / 全局默认：** `default_language=not_applicable`; `default_locale=not_applicable`
- **Fallback / 回退：** No user-facing language exists.
- **Supported / 支持语言：** not applicable / 不适用
- **Evidence / 证据：** [3.2.10 — protocol service without a localized UI](https://github.com/FreeRADIUS/freeradius-server/tree/release_3_2_10)

## gopeed

- **Version / 版本：** `0.1.0-r1`; reviewed 2026-11-15
- **Timezone / 时区：** `utc` — Controller revocation timestamps use absolute time. Engine timezone integration has not been accepted.
- **Language / 语言：** `supported`, `application` — ANAS recovery confirmation and seeding control pages only; generic API diagnostics and upstream Flutter language selection remain independent
- **ANAS globals / 全局默认：** `default_language=not_consumed`; `default_locale=not_consumed`
- **Fallback / 回退：** Recovery and seeding pages choose an explicit language or Accept-Language, then English. Other controller diagnostics remain English; no global language configuration is consumed.
- **Supported / 支持语言：** `en`, `zh-CN`, `zh-TW`
- **Notes / 说明：** Recovery and seeding text covers English and simplified/traditional Chinese, not every official Flutter page. Eight-language administrator metadata is separate.
- **Evidence / 证据：** [0.1.0 — modules/gopeed/auth/recovery.go](https://github.com/anas-project/ANAS/blob/master/modules/gopeed/auth/recovery.go); [0.1.0 — modules/gopeed/gateway/seeding.go](https://github.com/anas-project/ANAS/blob/master/modules/gopeed/gateway/seeding.go)

## immich

- **Version / 版本：** `3.2.4-r2`; reviewed 2026-10-03
- **Timezone / 时区：** `container` — The server and ML container receive ANAS TZ; media timestamps remain owned by Immich metadata.
- **Language / 语言：** `supported`, `browser` — Immich Web UI
- **ANAS globals / 全局默认：** `default_language=not_consumed`; `default_locale=not_consumed`
- **Fallback / 回退：** Saved user preference or browser language selects the closest available locale; unmatched languages fall back to English. Script variants remain separate.
- **Supported / 支持语言：** `af`, `ar`, `az`, `be`, `bg`, `bi`, `bn`, `br`, `bs`, `ca`, `cs`, `cv`, `da`, `de`, `de-CH`, `el`, `en`, `en-GB`, `eo`, `es`, `et`, `eu`, `fa`, `fi`, `fil`, `fr`, `ga`, `gl`, `gsw`, `gu`, `he`, `hi`, `hr`, `hu`, `hy`, `id`, `is`, `it`, `ja`, `ka`, `kab`, `kk`, `km`, `kmr`, `kn`, `ko`, `kxm`, `lb`, `lmo`, `lt`, `lv`, `mfa`, `mi`, `mk`, `ml`, `mn`, `mr`, `ms`, `nb-NO`, `ne`, `nl`, `nn`, `pa`, `pl`, `pt`, `pt-BR`, `ro`, `ru`, `si`, `sk`, `sl`, `sq`, `sr-Cyrl`, `sr-Latn`, `sv`, `sw`, `swg`, `ta`, `te`, `th`, `tr`, `uk`, `ur`, `uz`, `vi`, `yue-Hant`, `zh-Hans`, `zh-Hant`
- **Notes / 说明：** No module language override is exposed; application preferences and browser negotiation remain native.
- **Evidence / 证据：** [3.2.4 — translation JSON filenames](https://github.com/immich-app/immich/tree/v3.2.4/i18n); [3.2.4 — langCodes, convertBCP47, aliases, getPreferredLocale](https://github.com/immich-app/immich/blob/v3.2.4/web/src/lib/utils/i18n.ts)

## incus

- **Version / 版本：** `7.3.0-r4`; reviewed 2026-09-21
- **Timezone / 时区：** `not_applicable` — The provisioner is a one-shot process with no scheduling, retention or timestamp output; the remote Incus daemon keeps its own clock.
- **Language / 语言：** `not_applicable`, `none` — no user interface; the provisioner emits machine-readable JSON only
- **ANAS globals / 全局默认：** `default_language=not_consumed`; `default_locale=not_consumed`
- **Fallback / 回退：** Diagnostics are English-only operator output on stderr.
- **Supported / 支持语言：** not applicable / 不适用
- **Evidence / 证据：** [7.3.0 — Incus REST API; this module ships no upstream user interface](https://github.com/lxc/incus/tree/v7.3.0)

## lam

- **Version / 版本：** `9.6.0-r9`; reviewed 2026-08-13
- **Timezone / 时区：** `application` — ANAS writes the IANA TZ value to the LAM profile timeZone setting.
- **Language / 语言：** `supported`, `deployment_default` — LDAP Account Manager Web UI
- **ANAS globals / 全局默认：** `default_language=applied`; `default_locale=not_consumed`
- **Fallback / 回退：** CLDR language matching chooses the closest same-script LAM locale, then English.
- **Supported / 支持语言：** `de-DE`, `en-GB`, `en-US`, `es-ES`, `fr-FR`, `el-GR`, `it-IT`, `nl-NL`, `pl-PL`, `pt-BR`, `sk-SK`, `uk-UA`, `ja-JP`, `zh-TW`, `zh-CN`
- **Notes / 说明：** The ANAS image generates every listed POSIX locale. BCP 47 input is converted by the localization library, not by string replacement.
- **Evidence / 证据：** [9.6 — active entries in lam/config/language](https://github.com/LDAPAccountManager/lam/blob/9.6/lam/config/language)

## lego

- **Version / 版本：** `5.3.1-r6`; reviewed 2026-08-13
- **Timezone / 时区：** `container` — The certificate worker receives TZ for process and log timestamps.
- **Language / 语言：** `not_applicable`, `none` — certificate automation CLI
- **ANAS globals / 全局默认：** `default_language=not_applicable`; `default_locale=not_applicable`
- **Fallback / 回退：** No user-facing language exists.
- **Supported / 支持语言：** not applicable / 不适用
- **Evidence / 证据：** [v5.3.1 — CLI without localized UI resources](https://github.com/go-acme/lego/tree/v5.3.1)

## llng

- **Version / 版本：** `2.23.4-r14`; reviewed 2026-10-23
- **Timezone / 时区：** `container` — LLNG receives TZ through the module .env; no deployment-wide application timezone is forced.
- **Language / 语言：** `supported`, `browser` — LemonLDAP::NG Portal and language selector
- **ANAS globals / 全局默认：** `default_language=not_consumed`; `default_locale=not_consumed`
- **Fallback / 回退：** Portal language selector and Accept-Language are used; unmatched requests fall back to English.
- **Supported / 支持语言：** `ar`, `en`, `es`, `fi`, `fr`, `he`, `it`, `mfe`, `pl`, `pt-BR`, `pt`, `ru`, `sk`, `tr`, `vi`, `zh-TW`, `zh`
- **Notes / 说明：** Manager and mail templates have separate translation resources; the list records the user-facing Portal inventory.
- **Evidence / 证据：** [v2.23.4 — Portal JSON language directory](https://gitlab.ow2.org/lemonldap-ng/lemonldap-ng/-/tree/v2.23.4/lemonldap-ng-portal/site/htdocs/static/languages)

## mail

- **Version / 版本：** `0.1.0-r1`; reviewed 2026-10-26
- **Timezone / 时区：** `configured` — The foundation inherits TZ; database timestamps are stored as timestamptz and diagnostics use RFC 3339 UTC.
- **Language / 语言：** `supported`, `application` — Optional candidate Go mail home and handoff/logout pages; formal module UI deployment remains pending.
- **ANAS globals / 全局默认：** `default_language=applied`; `default_locale=not_consumed`
- **Fallback / 回退：** Unconfigured language uses English; all eight Go UI dictionaries are complete. Roundcube locale mapping is wired but native eight-language acceptance remains pending.
- **Supported / 支持语言：** `en`, `zh-CN`, `zh-TW`, `de`, `es`, `fr`, `ja`, `ko`
- **Notes / 说明：** Candidate UI tests are separate from actual Roundcube and formal module acceptance; no shared theme integration is claimed yet.
- **Evidence / 证据：** [0.1.0 — modules/mail/service/ui/mail.js](https://github.com/anas-project/ANAS/blob/master/modules/mail/service/ui/mail.js)

## mariadb

- **Version / 版本：** `12.3.2-r5`; reviewed 2026-08-13
- **Timezone / 时区：** `container` — MariaDB and optional Adminer receive TZ; this does not populate MariaDB timezone tables or change SQL session time_zone.
- **Language / 语言：** `supported`, `browser` — optional Adminer 5.5.0 Web UI; MariaDB itself has no UI language
- **ANAS globals / 全局默认：** `default_language=not_consumed`; `default_locale=not_consumed`
- **Fallback / 回退：** Adminer negotiates browser language and falls back to English.
- **Supported / 支持语言：** `ar`, `bg`, `bn`, `bs`, `ca`, `cs`, `da`, `de`, `el`, `en`, `es`, `et`, `fa`, `fi`, `fr`, `gl`, `he`, `hi`, `hr`, `hu`, `id`, `it`, `ja`, `ka`, `ko`, `lt`, `lv`, `ms`, `nl`, `no`, `pl`, `pt-BR`, `pt`, `ro`, `ru`, `sk`, `sl`, `sr`, `sv`, `ta`, `th`, `tr`, `uk`, `uz`, `vi`, `zh-TW`, `zh`
- **Evidence / 证据：** [v5.5.0 — Adminer language files; xx test locale excluded](https://github.com/vrana/adminer/tree/v5.5.0/adminer/lang)

## meshcentral

- **Version / 版本：** `1.2.4-r9`; reviewed 2026-08-21
- **Timezone / 时区：** `container` — MeshCentral receives TZ through the module .env for process and log timestamps.
- **Language / 语言：** `supported`, `browser` — MeshCentral Web UI
- **ANAS globals / 全局默认：** `default_language=not_consumed`; `default_locale=not_consumed`
- **Fallback / 回退：** User localization preference and browser language are used; unmatched languages fall back to English.
- **Supported / 支持语言：** `ar`, `bs`, `ca`, `cs`, `da`, `de`, `el`, `en`, `es`, `fi`, `fr`, `he`, `hi`, `hr`, `hu`, `it`, `ja`, `ko`, `nl`, `pl`, `pt`, `pt-BR`, `ro`, `ru`, `sr`, `sv`, `tr`, `uk`, `zh-Hans`, `zh-Hant`
- **Notes / 说明：** Upstream zh-chs and zh-cht are documented as canonical zh-Hans and zh-Hant.
- **Evidence / 证据：** [1.2.4 — unique language keys in translate.json](https://github.com/Ylianst/MeshCentral/blob/1.2.4/translate/translate.json)

## netbird

- **Version / 版本：** `0.76.1-r7`; reviewed 2026-08-13
- **Timezone / 时区：** `partial` — Dashboard, signal, and management receive the module environment; the relay service does not currently receive TZ.
- **Language / 语言：** `fixed`, `fixed` — NetBird Dashboard v2.90.9
- **ANAS globals / 全局默认：** `default_language=not_consumed`; `default_locale=not_consumed`
- **Fallback / 回退：** English is the only Dashboard language in the fixed source version.
- **Supported / 支持语言：** `en`
- **Notes / 说明：** NetBird desktop client's i18n package is a different component and must not be used to claim Dashboard languages.
- **Evidence / 证据：** [v2.90.9 — source tree contains no locale, i18n, or translation resources](https://github.com/netbirdio/dashboard/tree/v2.90.9)

## nextcloud

- **Version / 版本：** `34.0.2-r12`; reviewed 2026-08-21
- **Timezone / 时区：** `partial` — Main, cron, push, Imaginary, and Talk services receive TZ; Redis has no localization behavior.
- **Language / 语言：** `supported`, `browser` — Nextcloud Web UI
- **ANAS globals / 全局默认：** `default_language=fallback`; `default_locale=fallback`
- **Fallback / 回退：** User preference, then browser language, then ANAS default_language, then English.
- **Supported / 支持语言：** `en`, `ar`, `ast`, `be`, `bg`, `ca`, `cs`, `da`, `de`, `de-DE`, `el`, `en-GB`, `eo`, `es`, `es-EC`, `es-MX`, `et-EE`, `eu`, `fa`, `fi`, `fr`, `ga`, `gl`, `hr`, `hu`, `id`, `is`, `it`, `ja`, `ka`, `ko`, `lo`, `lt-LT`, `lv`, `mk`, `mn`, `nb`, `nl`, `pl`, `pt-BR`, `pt-PT`, `ro`, `ru`, `sc`, `sk`, `sl`, `sr`, `sv`, `sw`, `th`, `tr`, `ug`, `uk`, `uz`, `vi`, `zh-CN`, `zh-HK`, `zh-TW`
- **Notes / 说明：** ANAS writes default_language and default_locale only. It never writes force_language or force_locale.
- **Evidence / 证据：** [v34.0.2 — core/l10n JSON files plus English source language](https://github.com/nextcloud/server/tree/v34.0.2/core/l10n); [34 — default_language and default_locale precedence](https://docs.nextcloud.com/server/stable/admin_manual/configuration_server/language_configuration.html)

## oauth2_proxy

- **Version / 版本：** `7.15.3-r6`; reviewed 2026-08-13
- **Timezone / 时区：** `container` — oauth2-proxy receives TZ for process and log timestamps.
- **Language / 语言：** `fixed`, `fixed` — oauth2-proxy built-in error and sign-in pages
- **ANAS globals / 全局默认：** `default_language=not_consumed`; `default_locale=not_consumed`
- **Fallback / 回退：** Built-in pages are English; protected applications manage their own language.
- **Supported / 支持语言：** `en`
- **Evidence / 证据：** [v7.15.3 — built-in page templates without locale resources](https://github.com/oauth2-proxy/oauth2-proxy/tree/v7.15.3)

## postgres

- **Version / 版本：** `18.4.0-r5`; reviewed 2026-10-03
- **Timezone / 时区：** `container` — PostgreSQL and optional Adminer receive TZ; database timezone remains an independent SQL setting.
- **Language / 语言：** `supported`, `browser` — optional Adminer 5.5.0 Web UI; PostgreSQL itself has no UI language
- **ANAS globals / 全局默认：** `default_language=not_consumed`; `default_locale=not_consumed`
- **Fallback / 回退：** Adminer negotiates browser language and falls back to English.
- **Supported / 支持语言：** `ar`, `bg`, `bn`, `bs`, `ca`, `cs`, `da`, `de`, `el`, `en`, `es`, `et`, `fa`, `fi`, `fr`, `gl`, `he`, `hi`, `hr`, `hu`, `id`, `it`, `ja`, `ka`, `ko`, `lt`, `lv`, `ms`, `nl`, `no`, `pl`, `pt-BR`, `pt`, `ro`, `ru`, `sk`, `sl`, `sr`, `sv`, `ta`, `th`, `tr`, `uk`, `uz`, `vi`, `zh-TW`, `zh`
- **Evidence / 证据：** [v5.5.0 — Adminer language files; xx test locale excluded](https://github.com/vrana/adminer/tree/v5.5.0/adminer/lang)

## samba_dc

- **Version / 版本：** `4.23.6-r13`; reviewed 2026-08-13
- **Timezone / 时区：** `system` — Startup validates TZ against /usr/share/zoneinfo and installs /etc/localtime and /etc/timezone.
- **Language / 语言：** `not_applicable`, `none` — directory, Kerberos, and DNS protocol services
- **ANAS globals / 全局默认：** `default_language=not_applicable`; `default_locale=not_applicable`
- **Fallback / 回退：** No user-facing Web UI exists; automation should keep LC_ALL=C where stable machine-readable output is required.
- **Supported / 支持语言：** not applicable / 不适用
- **Evidence / 证据：** [4.23.6 — protocol and command-line services without a Module UI](https://www.samba.org/samba/docs/current/man-html/)

## samba_fs

- **Version / 版本：** `4.23.6-r8`; reviewed 2026-08-13
- **Timezone / 时区：** `container` — The file server receives TZ and includes tzdata; client-visible timestamps are also affected by SMB client behavior.
- **Language / 语言：** `not_applicable`, `client` — SMB protocol service
- **ANAS globals / 全局默认：** `default_language=not_applicable`; `default_locale=not_applicable`
- **Fallback / 回退：** File-manager language belongs to each SMB client, not the server Module.
- **Supported / 支持语言：** not applicable / 不适用
- **Evidence / 证据：** [4.23.6 — server protocol configuration; no Module Web UI](https://www.samba.org/samba/docs/current/man-html/smb.conf.5.html)

## traefik

- **Version / 版本：** `3.7.10-r8`; reviewed 2026-08-13
- **Timezone / 时区：** `container` — Traefik receives TZ for process and access-log timestamps.
- **Language / 语言：** `fixed`, `fixed` — Traefik Proxy built-in Dashboard
- **ANAS globals / 全局默认：** `default_language=not_consumed`; `default_locale=not_consumed`
- **Fallback / 回退：** The built-in Dashboard is English and exposes no supported language selector.
- **Supported / 支持语言：** `en`
- **Evidence / 证据：** [v3.7.10 — Dashboard and static configuration expose no localization setting](https://github.com/traefik/traefik/tree/v3.7.10)

## user_portal

- **Version / 版本：** `0.1.0-r1`; reviewed 2026-10-16
- **Timezone / 时区：** `container` — TZ is supplied to the process; audit timestamps use UTC and the browser displays local time.
- **Language / 语言：** `supported`, `application` — All portal pages and catalog presentation
- **ANAS globals / 全局默认：** `default_language=applied`; `default_locale=not_consumed`
- **Fallback / 回退：** Unsupported selected languages immediately use English. Individual catalog fields fall back to English then simplified Chinese.
- **Supported / 支持语言：** `en`, `zh-CN`
- **Notes / 说明：** Changing language does not replace the authenticated identity.
- **Evidence / 证据：** [v0.1.0 — modules/user_portal/portal/ui/app.js](https://github.com/anas-project/ANAS/blob/master/modules/user_portal/portal/ui/app.js)

## versitygw

- **Version / 版本：** `1.7.0-r4`; reviewed 2026-08-22
- **Timezone / 时区：** `container` — The gateway receives TZ through the Module .env for process and access-log timestamps.
- **Language / 语言：** `not_applicable`, `none` — S3 HTTP protocol service
- **ANAS globals / 全局默认：** `default_language=not_consumed`; `default_locale=not_consumed`
- **Fallback / 回退：** S3 responses are protocol-defined and the Module exposes no WebUI.
- **Supported / 支持语言：** not applicable / 不适用
- **Notes / 说明：** Client tools choose their own display language; it is not a gateway setting.
- **Evidence / 证据：** [1.7.0 — cmd/versitygw CLI and S3 API server; WebUI is not enabled by this Module](https://github.com/versity/versitygw/tree/v1.7.0)

## vikunja

- **Version / 版本：** `2.8.0-r1`; reviewed 2026-08-21
- **Timezone / 时区：** `configured` — Vikunja service.timezone and the default timezone for new users inherit ANAS TZ; signed-in users may override their own timezone.
- **Language / 语言：** `supported`, `application` — Vikunja Web UI and localized notifications
- **ANAS globals / 全局默认：** `default_language=fallback`; `default_locale=not_consumed`
- **Fallback / 回退：** New users inherit the matched ANAS default language; unsupported values warn and fall back to English, while saved user preferences take precedence.
- **Supported / 支持语言：** `en`, `de-DE`, `de-CH`, `ru-RU`, `fr-FR`, `vi-VN`, `it-IT`, `cs-CZ`, `pl-PL`, `nl-NL`, `pt-PT`, `zh-CN`, `zh-TW`, `no-NO`, `es-ES`, `da-DK`, `ja-JP`, `hu-HU`, `ar-SA`, `fa-IR`, `sl-SI`, `pt-BR`, `hr-HR`, `uk-UA`, `lt-LT`, `bg-BG`, `ko-KR`, `tr-TR`, `fi-FI`, `he-IL`, `sv-SE`, `el-GR`
- **Notes / 说明：** Browser language is used when the account has no saved language; the ANAS value is a new-user default and does not override an existing preference. Canonical de-CH maps to Vikunja's upstream de-swiss key.
- **Evidence / 证据：** [v2.8.0 — SUPPORTED_LOCALES and DEFAULT_LANGUAGE](https://github.com/go-vikunja/vikunja/blob/v2.8.0/frontend/src/i18n/index.ts)
