#!/usr/bin/env bash
# Downloads the pinned sccache into a directory and refuses any other file.
#   scripts/sccache.sh <output directory>
set -euo pipefail
export LC_ALL=C

dest=${1:?output directory}
name=sccache-v0.19.0-x86_64-unknown-linux-musl
sha256=aa73c7270c997894038c0d8f0d297865f57569e1687883322bc431713d4bb9dd

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
curl -fsSL --retry 12 --retry-all-errors --retry-delay 30 -o "$work/sccache.tar.gz" \
  "https://github.com/mozilla/sccache/releases/download/v0.19.0/$name.tar.gz"
echo "$sha256  $work/sccache.tar.gz" >"$work/sum"
sha256sum --check --strict "$work/sum"
mkdir -p "$dest"
tar -xzf "$work/sccache.tar.gz" -C "$dest" --strip-components=1 "$name/sccache"
