#!/usr/bin/env bash
set -euo pipefail

target=${1:-latest}
arches=${2:-x86_64,arm64}
publish=${3:-false}
root=$(cd "$(dirname "$0")/.." && pwd)
browserctl=${BROWSERCTL:-$root/bin/browserctl}

releases=$(curl -fsS "https://chromiumdash.appspot.com/fetch_releases?channel=Stable&platform=Android&num=100")

if [[ $target == latest ]]; then
  row=$(jq -c 'max_by(.version | split(".") | map(tonumber)) // error("no Android Stable release")' <<<"$releases")
else
  row=$(jq -c --arg v "$target" 'map(select(.version == $v)) | .[0] // error("no Android Stable release \($v)")' <<<"$releases")
fi

arches=$(jq -rn --arg a "$arches" '$a | split(",") | map(select(. != "")) | join(",")')
[[ -n $arches ]] || { echo "no architectures" >&2; exit 1; }
builds=$(jq -c --arg arches "$arches" \
  '[ . as $r | ($arches | split(",") | .[]) as $a | {version: $r.version, commit: $r.hashes.chromium, milestone: $r.milestone, arch: $a} ]' <<<"$row")
version=$(jq -r '.version' <<<"$row")

echo "builds=$builds"
echo "version=$version"
echo "expected_apks=$(jq 'length * 2' <<<"$builds")"
if [[ $publish == true ]]; then
  gh api --paginate "repos/${GH_REPO:?GH_REPO is required to publish}/releases?per_page=100" \
    | "$browserctl" release-tag --version-file "$root/VERSION" --chromium "$version" --arches "$arches"
else
  echo "tag="
  echo "action=artifact"
fi
