# Decisions

Numbered and dated; a later decision supersedes an earlier one by number, never by silent edit (docs/RULES.md WORK-6).

## 1. 64-bit `chrome_public_apk` and `system_webview_64_apk` targets instead of Trichrome (2026-12-14)

Upstream public Chromium removed `trichrome_library*`, `trichrome_chrome*`, `trichrome_webview*`, and `monochrome*` GN targets (moving Trichrome exclusively into proprietary internal builds). Verified against tag `refs/tags/160.0.8195.35` (`chrome/android/BUILD.gn` and `android_webview/BUILD.gn`). Building `chrome_public_apk` and `system_webview_64_apk` with `optimize_for_size = true`, `default_min_sdk_version = 36` (Android 16-only target without legacy NDK/R8/resource compatibility shims; `use_thin_lto` is omitted because Chromium 160 Linux hosts default to `use_mold = true` which triggers `assert(use_lld)`), and `exclude_unwind_tables = true` in one shared `out/<arch>` Ninja graph shares compiled object files and `sccache` entries at build time while producing standalone 64-bit `org.chromium.chrome` and `com.android.webview` APKs compatible with Android's `PopcanWebView` overlay; the host Alpine `zram` compresses overlapping pages in RAM.

## 2. Web-compatible feature diet preserving `dav1d` and Blink WebRTC JS interfaces (2026-12-14)

Stripping features blindly via `args.gn` breaks standard web HTTP negotiation and JavaScript APIs expected by modern web apps:
- `enable_dav1d_decoder = true` stays enabled so HTTP `Accept` retains `image/avif,image/webp,...` content negotiation and CDN AVIF assets render cleanly, while the heavy AV1 encoder (`enable_libaom = false`) and `media_use_openh264 = false` / `rtc_use_h264 = false` are disabled.
- Blink's WebRTC JavaScript interfaces (`window.RTCPeerConnection`, `RTCDataChannel`) stay enabled for web compatibility, while `patches/02-network-no-udp-leak.patch` rejects `P2PSocketDispatcherHost` receiver binding (preventing unproxied UDP/STUN/TURN/mDNS sockets and local container IP leaks unless `--popcan-allow-webrtc-udp` is passed) and disables UDP QUIC races by default while keeping BoringSSL TLS 1.3 and HTTP/2 untouched.
- `enable_pdf = false` and `enable_printing = false` are safe on Android (`navigator.pdfViewerEnabled` is `false` on stock mobile Chrome), alongside disabling VR/AR/XR, remoting, `safe_browsing_mode = 0`, unwind tables, and debug symbols (in public non-branded Chromium `build_with_internal_optimization_guide` is already `false`, while `//chrome/browser/ai/BUILD.gn` asserts `build_with_model_execution`).

## 3. Root/shell-only WebView DevTools on `ro.build.type=user` (2026-12-14)

Stock WebView exposes `@webview_devtools_remote_<pid>` only when `android:debuggable="true"` or on `eng`/`userdebug` builds, forcing operators to boot the whole device with `Build.TYPE == "userdebug"` in order to inspect third-party WebViews. `patches/01-webview-shell-devtools.patch` starts `AwDevToolsServer` unconditionally on `PreMainMessageLoopRun`, checks `SO_PEERCRED` so `uid == 0` (`root`) and `uid == 2000` (`shell`, `popcan-web`) are always accepted while same-UID app connections remain rejected unless the app itself called `setWebContentsDebuggingEnabled(true)`, and declares `<meta-data android:name="app.popcan.webview.SHELL_DEVTOOLS" android:value="true" />` on `com.android.webview`.

## 4. Zero-Render Idle via `animate_only` BeginFrames and capped FPS (2026-12-14)

Calling standard `WebContents::WasHidden()` flips `document.visibilityState` to `"hidden"` and pauses `requestAnimationFrame`, stalling foreground timers and interactive widgets on virtual displays with no active video stream. `patches/03-render-fps-cap-and-idle.patch` reads `debug.popcan.hwc.idle` and `debug.popcan.browser.fps` (default `15`, throttled at `250 ms` intervals) inside `ExternalBeginFrameSourceAndroid::OnVSyncImpl`: when idle, frames tick at `4 Hz` with `animate_only = true` so JS stays `"visible"` while `cc::Scheduler` skips GPU `CompositorFrame` rasterization and SwiftShader swaps; transitions out of idle emit immediately on wake. Upstream `content/browser/gpu/compositor_util.cc` already caps Android renderer raster threads to `1`.

## 5. Per-window persistent disk profiles and deterministic DevTools `displayId` metadata (2026-12-14)

Chromium windows across displays share one `Default` profile in stock Chromium for Android, causing concurrent agents on separate virtual displays to overwrite each other's cookies and storage, and DevTools `/json/list` does not carry Android display IDs reliably when multiple displays share the same dimensions. `patches/04-devtools-display-and-multiprofile.patch` enables `kAndroidMultiprofile`, routes `ChromeTabbedActivity` intents carrying `app.popcan.browser.SLOT` through `ProfileManager::CreateProfileAsync` to dedicated disk profiles `popcan_slot_<slot>` inside the shared Browser/GPU processes (preserving standard persistent disk storage quota rather than in-memory Incognito), exposes `WindowAndroid::display_id()`, and emits `"displayId"` and `"slot"` in DevTools target `description` JSON for both Chromium tabs and WebViews.

## 6. Cross-user trust of `/dev/.popcan-ca-user` certificates (2026-12-14)

Multi-agent `PROFILE_CLONE` users (`user 10+`) run without User 0's `/data/misc/user/0/cacerts-added` entries even though `popcan-cacerts.sh` binds staged CAs into `/system/etc/security/cacerts` and records their aliases in `/dev/.popcan-ca-user`. `patches/05-popcan-system-cacerts.patch` updates `X509Util.getUserAddedRoots()` to trust `system:` keystore aliases whose suffix matches an entry in `/dev/.popcan-ca-user`, deduplicating encoded certificates so both User 0 and clone users trust owner-staged CAs uniformly.
