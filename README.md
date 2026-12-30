# Popcan Browser (Chromium & Android System WebView)

Builds lightweight **Android Stable** releases of **Chromium** (`org.chromium.chrome`) and **Android System WebView** (`com.android.webview`) for `x86_64` and `arm64` (`64-bit`), tuned for multi-agent Popcan Android devices (`github.com/popcan-app/device`).

This repository's scripts, patches, and Go verification tooling are open-source under the Apache License, Version 2.0 ([LICENSE](LICENSE)). The built APKs distribute Chromium open-source code under Chromium's BSD-style license and third-party notices ([NOTICE](NOTICE)).

## Features

- **Latest Android Stable only**: resolves and builds the current Stable tag for `x86_64` and `arm64` via GitHub Actions staged builds (`sccache` + `zstd` artifact handoff).
- **Android 16-only build configuration (`default_min_sdk_version = 36`)**: targets Android 16 without legacy compatibility shims and removes PDFium, XR/VR/AR, remoting, `libaom` AV1 encoder, OpenH264, unwind tables, and debug symbols while preserving BoringSSL TLS 1.3, HTTP/2, `dav1d` AVIF decoding (preserving standard `Accept: image/avif,image/webp,...` content negotiation), and standard Blink `window.RTCPeerConnection` web APIs.
- **No UDP leaks behind TCP proxies**: drops `P2PSocketDispatcherHost` raw UDP/STUN/TURN sockets and disables UDP QUIC races by default while keeping TLS/HTTP2 intact.
- **Shell-accessible WebView DevTools on `ro.build.type=user`**: keeps `@webview_devtools_remote_<pid>` available to `uid 0` (`root`) and `uid 2000` (`shell`, `popcan-web`) without `userdebug`, while rejecting same-UID probes when `setWebContentsDebuggingEnabled(false)` is set.
- **Drawing only where somebody looks**: a page on a display that nobody watches keeps running (`document.visibilityState` stays `"visible"`, `requestAnimationFrame` at 4 Hz) without being drawn; the displays that count come from `debug.popcan.hwc.active`. A watched page draws at `debug.popcan.browser.fps` (default 15), a screenshot wakes its page.
- **Per-window persistent disk profile & DevTools display metadata**: maps `app.popcan.browser.SLOT` extras to isolated `popcan_slot_<slot>` profiles sharing Browser/GPU processes, uses `popcan_slot_display_0` for everything that names none, and exports `displayId` and `slot` in DevTools target descriptions.
- **The class of an ordinary phone**: pages and the browser itself see at most 4 GB of memory and pages see 8 cores, whatever the server has; the browser starts threads for at most 4.
- **A request with the cookies of a slot, without a page**: `POST /json/popcan/fetch` on the DevTools socket sends one https request to allowed hosts from an existing `popcan_slot_<slot>` profile. The manifest says so with `app.popcan.browser.FETCH`.
- **Deleting a slot while Chromium runs**: `POST /json/popcan/delete` on the same socket deletes a `popcan_slot_<slot>` profile that no window uses, and answers when its cookies and storage are gone; `POST /json/popcan/clear` empties one, or what one site stored in it. The manifest says so with `app.popcan.browser.DELETE`.
- **Printing**: apps print a WebView and Chromium prints a page as a PDF through Android's print service, without PDFium and without a print preview of its own.
- **System CA trust across clone users**: includes certificates staged in `/dev/.popcan-ca-user` (`system:` keystore aliases) alongside `user:` roots.

## Releases

Releases are tagged with Popcan's own version `v<MAJOR>.<MINOR>.<PATCH>`, while the APKs inside keep the Chromium version: release `v1.0.0` carries `chromium-160.0.8195.60-x86_64.apk`, `webview-160.0.8195.60-x86_64.apk` and `SHA256SUMS-x86_64.txt`. The release name ends in `(Chromium <version>)` and the notes hold a `Chromium: <version>` line. `VERSION` holds the recipe line `MAJOR.MINOR`; bump it to ship a recipe change for a Chromium version that is already released. Only `main` publishes; other branches and runs with `publish: false` leave the APKs as a workflow artifact without a release signature. Older releases tagged with a Chromium version (`160.0.8195.35`, `160.0.8195.60`) stay as they are.

## Local commands

```sh
mise exec -- make check
mise exec -- make network
```
