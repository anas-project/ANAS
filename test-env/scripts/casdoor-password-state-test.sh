#!/bin/sh
# TEST_CASES: AUTHUX-T-005
set -eu
: "${ANAS_CASDOOR_TEST_SOURCE:?point to the verified fixed Casdoor source with patches applied}"
cd "$ANAS_CASDOOR_TEST_SOURCE"
go test ./object ./controllers ./routers -run '^TestAnas' -count=1
