// TEST_CASES: LLNG-READY-T-005
import base from './llng-passkey.config.mjs';
export default {...base, timeout: 360_000, testMatch: 'llng-client-rotation.spec.mjs', outputDir: process.env.ANAS_TEST_BROWSER_OUTPUT_DIR || '/private/tmp/anas-llng-client-rotation'};
