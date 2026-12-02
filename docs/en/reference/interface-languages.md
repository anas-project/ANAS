# Interface languages

This page lists which languages each ANAS interface supports, how a language is chosen, how missing text falls back,
what to change to add a language, and which tests enforce it. For each application's own interface language,
timezone and locale, see [Module timezone and language support](./module-localization).

## Supported languages

Every interface uses the same eight language codes, in the same order and with the same display names:

| Code | Display name |
| --- | --- |
| `zh-CN` | 简体中文 |
| `zh-TW` | 繁體中文 |
| `en` | English |
| `ja` | 日本語 |
| `ko` | 한국어 |
| `fr` | Français |
| `de` | Deutsch |
| `es` | Español |

Any BCP 47 tag maps to one of these by the same rule: Chinese in Traditional script (`Hant`) or for Taiwan, Hong
Kong or Macao becomes `zh-TW`, other Chinese becomes `zh-CN`; any other tag uses its primary language, and an
unsupported or malformed tag becomes `en`. The browser implementation is in `web/src/i18n/locales.ts` and the server
implementation in `internal/appcatalog/language.go`.

## Interfaces

| Interface | Languages | How the language is chosen | Missing text |
| --- | --- | --- | --- |
| Administration console | Eight | The choice saved in this browser (`localStorage` key `anas.console.language`); otherwise the first entry of the browser's language list, and `en` if that entry is unsupported — it never skips to a later entry | Cannot happen: tests require identical key sets in every language |
| Emergency page `/emergency` | Eight | As the console, sharing the same saved choice | As above |
| Console error explanations | Eight | Follow the console language, by API problem code | Every server problem code needs all eight languages |
| Module parameter names and help (settings pages) | Eight | The console sends `Accept-Language` when reading configuration; `anasd` uses the highest-weighted parseable language | `zh-TW` falls back to `zh-CN`, then `en`; other languages fall back to `en`, then `zh-CN` |
| Application catalog (portal cards, Module names and summaries in the console) | Eight for built-in entries; at least `zh-CN` and `en` for third-party entries | Portal: the signed-in user's saved language preference → the URL `lang` parameter → `Accept-Language` → the deployment default `global.default_language` → `en`. Console: the `Accept-Language` rule above | As for parameter help; never blank |
| User portal interface text | Eight | As the application catalog | Falls back to `en` |
| CLI (`anas`) | English only | — | Machine-readable output uses fixed `code` values and `message` is for people only, so adding a language later does not change the output structure |

The console formats dates, times, numbers and file sizes with the browser's `Intl` in the current interface language.
Only the interface language and theme preferences are kept in browser storage; secrets never are.

## Adding a language

Leaving out any of these makes the corresponding test fail:

1. Add the code and display name to the language lists in `web/src/i18n/locales.ts` and
   `internal/appcatalog/language.go`, keeping the portal's `modules/user_portal/portal/ui/i18n.js` in the same order
   with the same names.
2. Add the language to every page file under `web/src/i18n/pages/`, to the problem-code explanations in
   `web/src/api/problems.ts`, and to `web/emergency/messages.ts`.
3. Add parameter names and help to `internal/runner/globals.presentation.yml` and to every Module's `presentation.yml`.
4. Add the language to built-in application catalog entries (`applications[].display_name` and `summary` in each
   `module.yml`) and to the portal interface text.
5. Run `npm --prefix web test` and `go test ./internal/api/... ./internal/runner/ ./internal/appcatalog/...`, and rerun
   `scripts/ci/module-revisions.sh --write`, because `presentation.yml` and catalog text are Module content.

## Tests that enforce it

| Test | What it checks |
| --- | --- |
| `web/src/i18n/messages.test.ts` | The language list matches the portal, tag matching, identical keys per language for every page and the emergency page, no milestone codes, `Intl` formatting |
| `web/src/api/problems.test.ts`; `TestProblemCodesHaveConsoleMessagesInEveryLanguage` | Every server problem code has an explanation in all eight languages |
| `TestLanguagePrecedenceAndFallback` (`internal/appcatalog`) | Server-side language precedence and fallback order |
| `TestBuiltinParametersHaveCompletePresentation` | Global parameters and all built-in Module parameters have names and help in all eight languages |
| `TestPresentationFileRejectsUnknownKeysAndVocabulary` | `presentation.yml` rejects non-interface languages and empty text |
| `TestGetConfigLocalizesFieldPresentationFromAcceptLanguage` | The configuration API picks parameter text from `Accept-Language` |
| `TestBuiltinCatalogEntriesNameAndSummaryInEveryLanguage` | Built-in catalog display names and summaries cover all eight languages |
| `TestModuleReadRoutesExposePublicStateAndConfigETag` | The Module list resolves catalog text for the request language with the fallback order |
