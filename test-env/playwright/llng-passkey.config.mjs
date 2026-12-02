// TEST_CASES: LLNG-READY-T-002
import { defineConfig } from '@playwright/test';

export default defineConfig({
  testDir: '.', testMatch: 'llng-passkey.spec.mjs',
  timeout: 240_000, expect: { timeout: 20_000 },
  workers: 1, retries: 0,
  reporter: [['line'], ['./sanitized-reporter.mjs', { outputFile: process.env.ANAS_TEST_REPORT_FILE }]],
  use: {
    browserName: 'chromium', ignoreHTTPSErrors: true,
    screenshot: 'off', trace: 'off', video: 'off',
    ...(process.env.ANAS_TEST_BROWSER_WS_ENDPOINT ? {connectOptions: {wsEndpoint: process.env.ANAS_TEST_BROWSER_WS_ENDPOINT}} : {}),
    launchOptions: {
      executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || undefined,
      args: [`--host-resolver-rules=MAP *.llngtest.invalid ${process.env.ANAS_TEST_ENTRY_IP || '127.0.0.1'}`, '--no-proxy-server'],
    },
  },
  outputDir: process.env.ANAS_TEST_BROWSER_OUTPUT_DIR || '/private/tmp/anas-llng-passkey',
});
