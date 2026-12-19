#!/usr/bin/env bash
set -euo pipefail

version=${1:?version}
tag=${2:?tag}
release=$(curl -fsS "https://chromiumdash.appspot.com/fetch_releases?channel=Stable&platform=Android&num=100" | jq -c --arg v "$version" 'map(select(.version == $v)) | .[0] // {}')
released=$(jq -r '.time // empty | ./1000 | todate' <<<"$release")

cat <<NOTES
Popcan Chromium & Android System WebView \`$tag\`, built from Chromium \`$version\` (Android Stable: ${released:-unknown}).

Chromium: $version

Built from upstream tag [\`$version\`](https://chromium.googlesource.com/chromium/src/+/refs/tags/$version) for 64-bit \`x86_64\` and \`arm64\` with Popcan's lightweight build configuration and patches:
- Root/shell-only WebView DevTools on \`user\` builds (\`app.popcan.webview.SHELL_DEVTOOLS\`)
- Blocked raw WebRTC UDP/STUN sockets while keeping Blink \`RTCPeerConnection\` APIs intact
- Idle-aware BeginFrame throttling (\`debug.popcan.hwc.idle\`, \`debug.popcan.browser.fps\`)
- Per-window persistent slot profiles (\`app.popcan.browser.SLOT\`) and \`displayId\` target metadata
- Trust for \`/dev/.popcan-ca-user\` certificates across clone users
- Trichrome: Chromium and WebView share one native library from \`org.chromium.trichromelibrary\`

| Asset | Package |
| --- | --- |
| \`trichrome-library-$version-<arch>.apk\` | \`org.chromium.trichromelibrary\` (install first) |
| \`chromium-$version-<arch>.apk\` | \`org.chromium.chrome\` |
| \`webview-$version-<arch>.apk\` | \`com.android.webview\` |
| \`SHA256SUMS-<arch>.txt\` | Checksums |
NOTES
