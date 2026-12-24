#!/usr/bin/env bash
# Publishes a directory as the release <tag>. An unfinished draft of the same tag is deleted first, a published one is left alone.
#   scripts/publish.sh <Chromium version> <tag> <directory> <notes file>
set -euo pipefail
export LC_ALL=C

version=${1:?version}
tag=${2:?tag}
dir=${3:?directory}
notes=${4:?notes file}
[[ $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "publish: invalid release tag '$tag'" >&2; exit 1; }

releases=$(gh api --paginate "repos/${GH_REPO:?}/releases?per_page=100")
published=$(jq -r --arg t "$tag" '.[] | select((.draft | not) and .tag_name == $t) | .id' <<<"$releases")
[[ -z $published ]] || { echo "publish: $tag is already published" >&2; exit 1; }
for id in $(jq -r --arg t "$tag" '.[] | select(.draft and .tag_name == $t) | .id' <<<"$releases"); do
  gh api -X DELETE "repos/$GH_REPO/releases/$id"
  echo "publish: deleted the unfinished draft $id of $tag"
done

newest=$({ jq -r '.[] | select(.draft | not) | .tag_name' <<<"$releases"; echo "$tag"; } | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | sort -V | tail -1)
latest=false
[[ $newest != "$tag" ]] || latest=true

gh release create "$tag" --draft --target "${GITHUB_SHA:?}" --title "Popcan Chromium and WebView $tag (Chromium $version)" --notes-file "$notes" "$dir"/*
gh release edit "$tag" --draft=false --latest="$latest"
