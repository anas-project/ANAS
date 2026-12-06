// TEST_CASES: LLNG-READY-T-008
import base from './llng-passkey.config.mjs';
export default {...base, timeout: 720_000, testMatch: 'llng-upgrade.spec.mjs', outputDir: process.env.ANAS_TEST_BROWSER_OUTPUT_DIR || '/private/tmp/anas-llng-upgrade'};
