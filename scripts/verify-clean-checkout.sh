#!/usr/bin/env bash
# Verify that a commit builds and passes the test suite without anything from
# the working tree: the archive is the commit, so untracked or uncommitted
# files cannot make a broken commit look healthy.
#
# Usage: scripts/verify-clean-checkout.sh [ref]
# The ref defaults to HEAD; use it before committing or in CI on the branch tip.
set -euo pipefail

ref="${1:-HEAD}"
root="$(git rev-parse --show-toplevel)"
hash="$(git rev-parse --short "$ref")"
dir="$(mktemp -d "${TMPDIR:-/tmp}/musme-clean-XXXXXX")"
trap 'rm -rf "$dir"' EXIT

echo "==> checking $ref ($hash) from a clean archive in $dir"
git -C "$root" archive "$ref" | tar -x -C "$dir"
cd "$dir"

echo "==> go build ./..."
go build ./...
echo "==> go test ./internal/..."
go test ./internal/...
echo "==> $ref ($hash) builds and tests cleanly"
