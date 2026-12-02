// REQUIREMENTS: CONSOLE-R-008 CONSOLE-R-010
// TEST_CASES: TEMP-T-010
/// <reference types="vitest/config" />
import { fileURLToPath, URL } from "node:url"

import vue from "@vitejs/plugin-vue"
import { defineConfig } from "vite"

export default defineConfig({
  plugins: [vue()],
  // style-contract.test.ts reads stylesheets as ?raw text.
  // Element Plus ships its styles as .css imports, which Node cannot load;
  // inlining lets Vite handle them in tests as in the build.
  test: { css: { include: [/.+/] }, server: { deps: { inline: ["element-plus"] } } },
  resolve: {
    alias: {
      "@": fileURLToPath(new URL("./src", import.meta.url)),
      "vitest-environment-vue-host": fileURLToPath(new URL("./src/lifecycle/temporary-storage-test-environment.ts", import.meta.url)),
    },
  },
  build: {
    outDir: fileURLToPath(new URL("../internal/webui/dist/main", import.meta.url)),
    emptyOutDir: true,
    sourcemap: false,
    rollupOptions: {
      output: {
        entryFileNames: "assets/main.js",
        chunkFileNames: "assets/chunk-[name].js",
        assetFileNames: (assetInfo) =>
          assetInfo.names.some((name) => name.endsWith(".css"))
            ? "assets/main.css"
            : "assets/[name][extname]",
      },
    },
  },
})
