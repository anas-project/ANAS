#!/bin/sh
# TEST_CASES: AUTHUX-T-010
set -eu
# Run inside the fixed LLNG 2.23.4 test image with this source mounted/copied.
: "${ANAS_LLNG_TEST_SOURCE:?point to modules/llng/llng in the isolated LLNG test image}"
prove "$ANAS_LLNG_TEST_SOURCE/tests/revoke.t" "$ANAS_LLNG_TEST_SOURCE/tests/oidc.t" "$ANAS_LLNG_TEST_SOURCE/tests/watch.t" "$ANAS_LLNG_TEST_SOURCE/tests/journal.t"
