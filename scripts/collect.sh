#!/usr/bin/env bash
# Copies the APKs of a finished build, without a release signature, and their checksums to a directory.
#   scripts/collect.sh <version> <arch> <output directory>
set -euo pipefail
export LC_ALL=C

version=${1:?version}
arch=${2:?arch}
dest=${3:?output directory}
apks=${CHROMIUM_ROOT:-$PWD/chromium}/src/out/$arch/apks

webview=$(find "$apks" -maxdepth 1 -name 'SystemWebView*.apk' ! -name '*Shell*' | sort | head -1)
[[ -f $apks/ChromePublic.apk ]] || { echo "collect: ChromePublic.apk not found in $apks" >&2; exit 1; }
[[ -n $webview ]] || { echo "collect: SystemWebView APK not found in $apks" >&2; exit 1; }

rm -rf "$dest"
mkdir -p "$dest"
cp "$apks/ChromePublic.apk" "$dest/chromium-$version-$arch.apk"
cp "$webview" "$dest/webview-$version-$arch.apk"
cd "$dest"
sha256sum "chromium-$version-$arch.apk" "webview-$version-$arch.apk" >"UNSIGNED-$arch.txt"
