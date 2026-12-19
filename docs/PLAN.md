# Plan

Build and release lightweight, web-compatible **Chromium** and **Android System WebView** Stable APKs for `popcan-app/device` without external third-party APK dependencies.

## Goals

- Track only the latest Android Stable channel for 64-bit `x86_64` and `arm64`.
- Cut CPU, RAM, and APK footprint while preserving standard web and TLS/HTTP2 compatibility.
- Eliminate `userdebug` requirements for inspecting third-party Android WebViews via `popcan-web`.
- Provide deterministic per-display/per-slot `BrowserContext` isolation and `animate_only` Zero-Render Idle mode.

## Non-goals

- Shipping historical Chromium milestones, 32-bit ABIs, or Beta channel builds.
- Modifying BoringSSL cipher suites, ALPN, HTTP/2 frames, or User-Agent strings.
- Executing arbitrary JavaScript in pages outside explicit user-approved device API calls.

## Phases

1. Repository scaffold, `Apache-2.0` licensing, `internal/recipe` + `cmd/browserctl` verifier, Chromium 160 patches, and hardened GitHub Actions workflows — done.
2. Integration in `popcan-app/device` (`debug.popcan.hwc.idle` signaling, `popcan-web` `displayId`/`slot`, per-slot `Browser.java` routing, `Web.java` shell WebView detection, and `bump-browser.sh`) and `popcan-app/popcan` (per-slot `browser.open` and `web_navigate` routing) — done.
3. Initial GitHub Actions Stable APK build (`160.0.8195.35`) and checksum/signer pinning in `device/versions/16.yaml` and `device/build/chromium/fetch.sh` — done.
4. Trichrome release set (`trichrome-library`, Chromium and WebView sharing `libmonochrome_64.so`, Decision 19) first released as `v1.1.0` — built in CI; boot and install on a device are verified in `popcan-app/device`.
