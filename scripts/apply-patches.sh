#!/usr/bin/env bash
set -euo pipefail

root=${CHROMIUM_ROOT:-$PWD/chromium}
repo_dir=${1:-$PWD}
marker="$root/src/.popcan-patched"

if [[ -f $marker ]]; then
  exit 0
fi

for patch in "$repo_dir"/patches/*.patch; do
  [[ -e $patch ]] || continue
  git -C "$root/src" apply --check "$patch"
  git -C "$root/src" apply "$patch"
done

date -u +%Y-%m-%dT%H:%M:%SZ >"$marker"
