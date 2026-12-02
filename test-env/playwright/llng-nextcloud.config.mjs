// TEST_CASES: LLNG-READY-T-006
import base from './llng-passkey.config.mjs';
import { defineConfig } from '@playwright/test';
export default defineConfig({...base, testMatch: 'llng-nextcloud.spec.mjs',
  // Real logins share a busy host. This includes setup; directory propagation
  // still has its separate 60-second deadline in the test.
  outputDir: process.env.ANAS_TEST_BROWSER_OUTPUT_DIR || '/private/tmp/anas-llng-nextcloud', timeout: 420_000});
