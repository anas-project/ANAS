# ANAS Console Web

This is the independent Vue/TypeScript/Vite project for the embedded `anasd` console. It deliberately has its own `package.json`, lockfile, and dependency tree; it does not import the VitePress documentation build.

`npm run build` regenerates OpenAPI types, type-checks both packages, runs unit tests, and writes deterministic main/emergency bundles to `internal/webui/dist/`. The emergency package uses only browser APIs so a broken Vue bundle cannot prevent the recovery page from rendering.

## Shell, themes and languages

- `src/App.vue` is the shell: an entry card before sign-in, then a grouped sidebar, top bar and one page. Addresses are hash routes `#/w/<workspace>/<page>[/<tab>]` (`src/nav.ts`); the daemon serves no extra routes.
- Colours exist only as tokens in `src/theme.css` (light, system dark, forced dark). Components and `src/styles.css` / `src/shell.css` use the tokens. `src/style-contract.test.ts` rejects colour literals elsewhere, checks WCAG AA contrast for both palettes, and pins the runtime dependencies to `vue` and `openapi-fetch`.
- Interface text lives per page in `src/i18n/pages/*.ts` for zh-CN, zh-TW, en, ja, ko, fr, de and es; error codes are in `src/api/problems.ts`, recovery-page text in `emergency/messages.ts`. Every language must carry the same keys; the types and `src/i18n/messages.test.ts` fail otherwise. Language matching mirrors the user portal (`src/i18n/locales.ts`).
- `src/preferences.ts` is the only code that touches browser storage, and only for the theme and language choice.
