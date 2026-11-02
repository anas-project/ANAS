#!/bin/sh
# TEST_CASES: AUTHUX-T-009
set -eu
: "${ANAS_CASDOOR_TEST_SOURCE:?point to the verified fixed Casdoor source with patches applied}"
cd "$ANAS_CASDOOR_TEST_SOURCE"
go test ./routers -run 'TestAnasPortalEntry|TestAnasPortalNavigationHTML' -count=1
go test ./object -run '^TestAnasApplicationCards$' -count=1
