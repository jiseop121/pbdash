#!/bin/sh
# Run from the repo root. Both binaries use disposable configuration homes.
set -eu
dir=$(mktemp -d "${TMPDIR:-/tmp}/pbdash-compat.XXXXXXXX")
trap 'rm -rf "$dir"' EXIT
git archive "${PBDASH_BASE_REF:-503dcaf}" > "$dir/base.tar"
tar -xf "$dir/base.tar" -C "$dir"
(cd "$dir" && go build -o baseline ./cmd/pbdash)
export PBDASH_BASELINE_BIN="$dir/baseline"
# Share one build across integration tests and the optional server suite.
go build -o "$dir/candidate" ./cmd/pbdash
export PBDASH_TEST_BIN="$dir/candidate"
go test -count=1 -tags=integration ./e2e "$@"
if [ -n "${POCKETBASE_BIN:-}" ]; then
    go test -count=1 -tags=e2e ./e2e "$@"
fi
