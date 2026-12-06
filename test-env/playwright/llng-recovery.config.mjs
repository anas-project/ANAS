// TEST_CASES: LLNG-READY-T-005
import base from './llng-passkey.config.mjs';
import { defineConfig } from '@playwright/test';
export default defineConfig({...base, testMatch: 'llng-recovery.spec.mjs',
  outputDir: process.env.ANAS_TEST_BROWSER_OUTPUT_DIR || '/private/tmp/anas-llng-recovery', timeout: 180_000});
