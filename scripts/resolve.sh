#!/usr/bin/env bash
set -euo pipefail

target=${1:-latest}
arches=${2:-x86_64,arm64}

releases=$(curl -fsS "https://chromiumdash.appspot.com/fetch_releases?channel=Stable&platform=Android&num=100")

if [[ $target == latest ]]; then
  row=$(jq -c 'max_by(.version | split(".") | map(tonumber)) // error("no Android Stable release")' <<<"$releases")
else
  row=$(jq -c --arg v "$target" 'map(select(.version == $v)) | .[0] // error("no Android Stable release \($v)")' <<<"$releases")
fi

jq -c --arg arches "$arches" \
  '[ . as $r | ($arches | split(",") | .[] | select(. != "")) as $a | {version: $r.version, commit: $r.hashes.chromium, milestone: $r.milestone, arch: $a} ]' <<<"$row"
