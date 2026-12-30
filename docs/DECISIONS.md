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

## 7. No-op Safe Browsing WebUI deep-scan stubs for `safe_browsing_mode = 0` (2026-12-14)

Upstream `components/enterprise/connectors/core/BUILD.gn` compiles `cloud_content_scanning` unconditionally on Android (`if (enterprise_cloud_content_analysis || is_android)`), and callers (`files_request_handler_base.cc`, `resumable_uploader.cc`, `multipart_uploader.cc`, `cloud_binary_upload_service_base.cc`) invoke `safe_browsing::WebUIContentInfoSingleton::GetInstance()->AddToDeepScanRequests`, `AddHeadersToDeepScanRequests`, and `AddToDeepScanResponses` guarded only by `#if !BUILDFLAG(IS_IOS)`. With `safe_browsing_mode = 0`, `SAFE_BROWSING_DOWNLOAD_PROTECTION` is `false`, so `WebUIInfoSingleton` omits those methods and compilation fails. Rather than relaxing `safe_browsing_mode = 0` or invalidating existing `out/<arch>` build directories on the runner, `patches/06-safe-browsing-webui-stubs.patch` adds `#else` no-op inline stubs for `AddToDeepScanRequests`, `AddHeadersToDeepScanRequests`, `AddToDeepScanResponses`, and `ClearDeepScans` in `components/safe_browsing/core/browser/web_ui/web_ui_info_singleton.h`.

## 8. Guard Android notification Safe Browsing calls behind `SAFE_BROWSING_AVAILABLE` (2026-12-14)

Upstream `chrome/browser/notifications/` assumes `is_android` implies `safe_browsing_mode == 2`: `persistent_notification_handler.cc`, `notification_platform_bridge_android.cc`, and `platform_notification_service_impl.cc` include `notification_content_detection_manager_android.h` and call `NotificationContentDetectionUkmUtil::RecordSuspiciousNotificationInteractionUkm`, `UpdateSuspiciousNotificationIds`, `kAutoRevokeSuspiciousNotification`, and `kSuspiciousNotificationShowOriginalKey` under `#if BUILDFLAG(IS_ANDROID)` (or unconditionally) without checking `BUILDFLAG(SAFE_BROWSING_AVAILABLE)`, even though `chrome/browser/safe_browsing/BUILD.gn` only compiles those targets when `safe_browsing_mode != 0`. `patches/07-safe-browsing-disabled-notifications.patch` gates those includes and calls with `BUILDFLAG(SAFE_BROWSING_AVAILABLE)` so Android builds with `safe_browsing_mode = 0` compile and link cleanly.

## 9. Guard Enterprise Connectors Safe Browsing lookups behind `SAFE_BROWSING_AVAILABLE` (2026-12-14)

Upstream `chrome/browser/enterprise/BUILD.gn` compiles `content_analysis_delegate.cc`, `files_request_handler.cc`, `referrer_cache_utils.cc`, and `content_analysis_info.cc` unconditionally on Android (`if (enterprise_cloud_content_analysis || is_android)`), while `GetBinaryUploadServiceForConnector`, `SafeBrowsingNavigationObserverManagerFactory`, `safe_browsing::FileAnalysisRequest`, and `GetOrIdentifyReferrerChainForEnterprise` are omitted or guarded when `safe_browsing_mode == 0`. `patches/08-safe-browsing-disabled-enterprise.patch` gates those calls behind `BUILDFLAG(SAFE_BROWSING_AVAILABLE)` and returns `nullptr` or an empty `ReferrerChain` when Safe Browsing is disabled.

## 10. Guard Glic counter-abuse Safe Browsing interstitial behind `SAFE_BROWSING_AVAILABLE` (2026-12-14)

Upstream `chrome/browser/glic/host/glic_web_client_handler.cc` accesses `g_browser_process->safe_browsing_service()` inside `ProcessCounterAbuseVerdict()` without checking `BUILDFLAG(SAFE_BROWSING_AVAILABLE)`, even though `BrowserProcess::safe_browsing_service()` is only declared when `BUILDFLAG(SAFE_BROWSING_AVAILABLE)` is true (`safe_browsing_mode != 0`). `patches/09-safe-browsing-disabled-glic.patch` gates that interstitial lookup behind `BUILDFLAG(SAFE_BROWSING_AVAILABLE)`.

## 11. Guard interstitial Safe Browsing prefs and settings helpers behind `SAFE_BROWSING_AVAILABLE` (2026-12-14)

Upstream `chrome/browser/interstitials/` references `prefs::kSafeBrowsingProceedAnywayDisabled`, `SafeBrowsingNavigationObserverManagerFactory`, `safe_browsing::ShowSafeBrowsingSettings`, and `safe_browsing::ShowAdvancedProtectionSettings` without checking `BUILDFLAG(SAFE_BROWSING_AVAILABLE)`, which fails to compile or link when `safe_browsing_mode = 0` on Android. `patches/10-safe-browsing-disabled-interstitials.patch` gates those calls behind `BUILDFLAG(SAFE_BROWSING_AVAILABLE)` and defaults `proceed_anyway_disabled` to `false` when Safe Browsing is disabled.

## 12. Guard download obfuscation deep-scan check behind `SAFE_BROWSING_DOWNLOAD_PROTECTION` (2026-12-14)

Upstream `chrome/browser/download/chrome_download_manager_delegate.cc` calls `safe_browsing::ShouldUploadBinaryForDeepScanning(item)` inside `ShouldObfuscateDownload()` under `#if BUILDFLAG(ENTERPRISE_CONTENT_ANALYSIS) || BUILDFLAG(IS_ANDROID)`, even though `ShouldUploadBinaryForDeepScanning` is only declared when `BUILDFLAG(SAFE_BROWSING_DOWNLOAD_PROTECTION)` is true (`safe_browsing_mode != 0`). `patches/11-safe-browsing-disabled-download.patch` gates that body with `BUILDFLAG(SAFE_BROWSING_DOWNLOAD_PROTECTION)` and returns `false` when Safe Browsing download protection is disabled.

## 13. Link Android NDK `libicu` in Skia and guard WebView Safe Browsing linker targets (2026-12-14)

When linking `./libwebviewchromium.so` under `default_min_sdk_version = 36` and `safe_browsing_mode = 0`, `mold` fails on six undefined symbols:
- `SkFontMgr_android_ndk.cpp` calls `::u_strFromUTF8`, `::u_strFoldCase`, and `::u_strToUTF8` directly whenever `__ANDROID_API__ >= __ANDROID_API_S__` (31), but `skia/BUILD.gn` does not pass `libs = [ "icu" ]` to link Android NDK `libicu.so`. `patches/12-skia-android-ndk-icu-link.patch` adds `libs = [ "icu" ]` under `if (is_android)`.
- `components/safe_browsing/android/remote_database_manager.cc` calls `RealTimeUrlChecksAllowlist` even though `components/safe_browsing/android/BUILD.gn` only links `:real_time_url_checks_allowlist` when `safe_browsing_mode == 2`, and `android_webview/renderer/aw_url_loader_throttle_provider.cc` instantiates `safe_browsing::RendererURLLoaderThrottle` even though `RendererURLLoaderThrottle` is only compiled when `SAFE_BROWSING_AVAILABLE` is true. `patches/13-safe-browsing-disabled-webview-link.patch` adds `//components/safe_browsing:buildflags` and gates those two call sites on `BUILDFLAG(SAFE_BROWSING_DB_REMOTE)` and `BUILDFLAG(SAFE_BROWSING_AVAILABLE)`.

## 14. Guard Chrome Android Safe Browsing linker targets behind buildflags (2026-12-14)

When linking `./libchrome.so` under `safe_browsing_mode = 0` on Android, `mold` fails on 11 undefined symbols across 5 call sites whose targets are only compiled when `SAFE_BROWSING_AVAILABLE` or `SAFE_BROWSING_DB_REMOTE` (`safe_browsing_mode == 2`) is enabled:
- `chrome/browser/component_updater/registration.cc` unconditionally calls `RegisterRealTimeUrlChecksAllowlistComponent()`, which is only compiled when `safe_browsing_mode == 2`.
- `chrome/browser/safe_browsing/android/safe_browsing_bridge.cc` calls `safe_browsing::FileTypePolicies`, which is only linked when `safe_browsing_mode != 0`.
- `chrome/browser/password_manager/android/all_passwords_bottom_sheet_controller.cc` references `ChromePasswordReuseDetectionManagerClient::FromWebContents()`, which is only compiled when `SAFE_BROWSING_AVAILABLE` is true.
- `chrome/browser/ui/android/safe_browsing/suspicious_site_dialog_view_android.cc` and `password_protection/password_reuse_dialog_view_android.cc` call methods on `SuspiciousSiteControllerAndroid` and `PasswordReuseControllerAndroid`, which are only compiled when `safe_browsing_mode == 2`.

`patches/14-safe-browsing-disabled-chrome-link.patch` adds `//components/safe_browsing:buildflags` to those four targets and guards the five call sites on `BUILDFLAG(SAFE_BROWSING_DB_REMOTE)` / `BUILDFLAG(SAFE_BROWSING_AVAILABLE)`.

## 15. Switch to Android default `safe_browsing_mode = 2` and drop `safe_browsing_mode = 0` patches (2026-12-14)

Supersedes Decision 2 (`safe_browsing_mode = 0` requirement only) and Decisions 7, 8, 9, 10, 11, 12, 13 (Safe Browsing WebView guards only), and 14.

Upstream Chromium on Android assumes `safe_browsing_mode = 2` (`SAFE_BROWSING_DB_REMOTE`) across notifications, enterprise connectors, interstitials, downloads, password reuse, component updater, and WebView, requiring eight maintenance-heavy source patches when `safe_browsing_mode = 0`. Unlike desktop `safe_browsing_mode = 1`, `safe_browsing_mode = 2` does not download local Safe Browsing hash databases (`SAFE_BROWSING_DB_LOCAL` is `false`), and in unbranded Chromium `SafeBrowsingApiBridge`'s GMS handler remains `null` (`NOT_AVAILABLE`) with no background Google network traffic (microG's `SafetyNetClientService.lookupUri` is likewise a no-op stub). Switching `args.gn` and `internal/recipe` to `safe_browsing_mode = 2` removes those eight Safe Browsing patches while keeping the Skia Android NDK `libicu` linker fix from Decision 13 as `patches/06-skia-android-ndk-icu-link.patch`.

## 16. Per-release A1 policy-support check in `browserctl` (2026-12-17)

Supersedes no earlier decision.

The A1 policy set (BROWSER-PLAN section A) is delivered device-side as `org.chromium.chrome` application restrictions; the browser repository carries no policy values. But a policy Chromium silently drops for Android between Stable milestones would be written and ignored, weakening the guarantee (AI/Gemini off, `BrowserSignin = 0`, `DnsOverHttpsMode = "off"`, feed/translate/suggest/metrics off) with no visible failure. To catch that per release, `internal/recipe` holds the committed A1 policy-name list (`A1PolicyNames`) and a parser/checker for Chromium policy metadata (`ParsePolicyMetadata`, `CheckAndroidPolicySupport`), and `browserctl check-policies --metadata <file> --version N` reports any A1 name not Android-supported at milestone N. A policy listed for Android only under `future_on` counts as unsupported, matching the plan's reason for leaving `SyncDisabled` out of A1. Policy metadata is untrusted input (SEC-2): it is parsed as a bounded byte slice with capped counts and name lengths, has a fuzz target (`FuzzParsePolicyMetadata`, TEST-7), and never panics. The offline gate runs the checker against a committed fixture; the live "still Android-supported" fetch sits behind `//go:build network` and runs only under `make network` (TEST-3), never in `make check`. The exact upstream metadata source is still an open maintainer decision (docs/QUESTIONS.md).

## 17. Strip XR libraries, drop pseudolocales, and let Chromium use the Popcan autofill service (2026-12-18)

Supersedes no earlier decision.

`enable_vr`, `enable_arcore` and `enable_openxr` are already `false`, yet `ChromePublic.apk` still carries about 19.5 MB of XR native libraries pulled in by Java dependencies: `libimpress_api_jni.so`, `libandroidx.xr.arcore.openxr.so`, `libandroidx.xr.runtime.openxr.so`, `libarcore_sdk_c.so` and `libarcore_sdk_jni.so`. `libchrome.so` does not link them; only XR Java classes load them. `scripts/package.sh` removes them by exact name before `zipalign` and release signing, and fails when a listed library is missing or an unknown `lib*.so` appears, so upstream changes surface as a build failure. Removal invalidates the upstream signature, so it runs only on the release-signing path.

`enable_pseudolocales = false` removes the `en-XA` and `ar-XB` test locales (about 1.5 MB of `.pak` plus part of `resources.arsc`). It is a required `args.gn` setting in `internal/recipe`. The real locale list stays complete.

`patches/07-autofill-popcan-service.patch` makes `AutofillClientProviderUtils.getAndroidAutofillFrameworkAvailability` report `AVAILABLE` when the system autofill service belongs to `app.popcan.device`. Changing only the default of the "use platform autofill" setting is not enough: Chromium writes `false` into the profile on every start, so existing profiles would keep the built-in password manager. The `ThirdPartyPasswordManagersAllowed` policy check still runs first.

## 18. Popcan semver release tags, Chromium version in asset names (2026-12-18)

Supersedes no earlier decision.

Releases used the Chromium version as tag. GitHub releases are immutable once published, and a published Chromium version was skipped, so a recipe change (new patches, `args.gn`) could never ship until the next Chromium Stable. Decided by the maintainer: releases get Popcan's own tags, while APK file names and `versionName` keep the Chromium version (tag `v1.0.0` carries `chromium-160.0.8195.60-x86_64.apk`, `webview-160.0.8195.60-x86_64.apk`, `SHA256SUMS-x86_64.txt`).

- `VERSION` at the root holds the recipe line `MAJOR.MINOR`, starting at `1.0`. A recipe change that should ship again for the same Chromium bumps it by hand (`MINOR` for compatible changes).
- The release tag is `v<MAJOR>.<MINOR>.<PATCH>`. At resolve time `PATCH` is `0` when no published or draft release tagged `v<MAJOR>.<MINOR>.*` exists, otherwise the highest existing `PATCH` plus one. When a release of the same line already carries the Chromium version being built, its tag is reused: a draft keeps receiving uploads (`resume`), a published release with every expected APK skips the build (`skip`), a published release without them fails the resolve job, since it can no longer be changed. A build is skipped only in that `skip` case. Legacy tags named after a Chromium version (`160.0.8195.35`, `160.0.8195.60`) do not match the pattern and are ignored and left alone.
- A release's Chromium version is machine-readable: the name ends in `(Chromium <version>)`, the notes hold a line `Chromium: <version>`, and the asset names `chromium-<version>-<arch>.apk` / `webview-<version>-<arch>.apk` carry it too. The resolver reads all three; a release of the line naming two different Chromium versions fails the resolve job rather than being guessed.
- The selection logic is pure Go (`recipe.ParseRecipeLine`, `recipe.ParseReleases`, `recipe.PlanRelease`) behind `browserctl release-tag`. GitHub release JSON is untrusted input (SEC-2): it is read as a bounded byte slice with capped release and asset counts and has a fuzz target (`FuzzPlanRelease`, TEST-7). `scripts/resolve.sh` only fetches and pipes.
- Only `main` publishes (BROWSER-PLAN C2 items 5 and 6): `build.yml` has a boolean input `publish` (default `true`); a release is created only when `github.ref` is `refs/heads/main` and `publish` is true (scheduled runs count as true). Otherwise the release lookup is skipped, the APKs, checksums and the checksum signature are uploaded as the workflow artifact `apks-<chromium version>-<arch>`, no build provenance attestation is made, and no release is touched. `retry.yml` reruns failed `build` runs on `main` only.
- The resolve job needs `contents: write` because GitHub lists draft releases only to tokens with push access, and drafts count for `PATCH` and `resume`.

## 19. Trichrome release set forward-ported from removed upstream targets (2026-12-19)

Supersedes Decision 1.

Standalone `chrome_public_apk` and `system_webview_64_apk` each carry a full copy of the native code, so a device loads two different `libchrome.so` / `libwebviewchromium.so` images and cannot share their pages between the browser and every WebView app. Upstream public Chromium removed the Trichrome and Monochrome GN targets (commits `71dabcae1fe5`, `9c0166889bb6`, `f99f2b3d0fb1`, `8892494276bb`, `e77b1d4371d7`, `4d64b281b428`, `755ba0a3ea00`, all in 160). A full revert does not apply to 160 any more, so `patches/08-trichrome.patch` is a minimal hand-written forward port, 64-bit only:

- `trichrome_library_64_apk` (`org.chromium.trichromelibrary`, `hasCode="false"`, `<static-library>`, built with the restored `omit_dex` plumbing in `build/config/android/rules.gni`) carries `libmonochrome_64.so`, the crashpad trampoline, ICU data, V8 snapshots and the shared assets. `libmonochrome_64` is a `chrome_common_shared_library` with `//android_webview` and `monochrome_entry_point.cc`, which defines `build::IsAndroidWebView()` from the process type.
- `trichrome_chrome_64_apk` (`org.chromium.chrome`) and `trichrome_webview_64_apk` (`com.android.webview`) declare `<uses-static-library>` with the library's `versionCode` and `certDigest`, and read `NativeLibraries.java` from the library through the restored `static_library_provider`. All three share `trichrome_64_version_code`; standalone Chrome's `versionCode` scheme is not used any more.
- `args.gn` sets `trichrome_library_package = "org.chromium.trichromelibrary"` and `trichrome_certdigest` to the SHA-256 of the Popcan release certificate (`4871ef53...c334`, the certificate that signed `v1.0.0`). Both are required by `internal/recipe`, and `build.sh` must build exactly `trichrome_library_64_apk`, `trichrome_chrome_64_apk`, `trichrome_webview_64_apk` (`ValidateBuildTargets`). APKs are built, not bundles, so no bundletool step is needed.
- `scripts/package.sh` now fails without the release key: a Trichrome set signed with Chromium's debug key would not resolve its static library on a device. It checks the set with `scripts/trichrome.py` (one `versionCode`, the Chromium `versionName`, `uses-static-library` pinned to the release certificate, a library without dex) before and after signing, and checks the exact native library set per APK. The XR libraries of Decision 17 are still stripped from the Chromium APK.
- Each release carries `trichrome-library-<version>-<arch>.apk` next to `chromium-<version>-<arch>.apk` and `webview-<version>-<arch>.apk`. `recipe.ReleaseAPKs`, `PlanRelease`, `scripts/resolve.sh` (`expected_apks` is three per arch) and `stage.yml` treat a release as complete only with all three. The first Trichrome release is `v1.1.0` (`VERSION` 1.1), on the same Chromium 160.0.8195.60 as `v1.0.0`.
- `browserctl verify-upstream` now accepts patches that create files and checks those files are absent at the upstream tag; `ValidatePatchSetFiles` rejects creating a file twice, after another patch touched it, or with hunks not starting at `-0,0`.

Rollback: `v1.0.0` stays published; the device can pin it. Reverting this decision means dropping `08-trichrome.patch`, restoring the two standalone targets and the two-APK completeness rule, and bumping `VERSION`.

## 20. Trichrome dropped, standalone APKs restored (2026-12-19)

Supersedes Decision 19; Decision 1 applies again.

Decided by the maintainer before any Trichrome release was built: upstream public Chromium removed the Trichrome targets in 160, and GrapheneOS Vanadium now ships a standalone WebView instead of Trichrome. Carrying `patches/08-trichrome.patch` against every Chromium update costs more than the disk and shared-page savings it buys, which the device memory work covers in other ways. `08-trichrome.patch`, `scripts/trichrome.py` and its test are removed, the two standalone targets and the two-APK release rule are back, and `VERSION` returns to `1.0`. No `v1.1.*` release exists, so `v1.0.0` remains the current release.

## 21. Chromium is built without the signing key, signing is a job of its own (2026-12-24)

Supersedes the parts of Decision 18 on workflow artifacts and on uploading each architecture to a shared draft.

The build runs scripts and compilers from Chromium, `depot_tools` and hundreds of dependencies. Its jobs have a read-only token and no secret but the key of the compiler cache, and hand over the APKs with their checksums. The `release` job runs none of that code: it checks the checksums, strips the XR libraries, signs with the build-tools of the runner image, attests and publishes. The signing key is only in the environment of the signing step, and `scripts/package.sh` takes it out of the environment before it starts any other program. It refuses a signer other than the certificate that `device` pins.

- Only a release is signed. A run on another branch or with `publish: false` leaves the APKs as the artifact `unsigned-<chromium version>-<arch>`, with Chromium's debug signature and the XR libraries still inside. A phone with a released build does not take them as an update.
- Both architectures are published by one job, so a release is either complete or a draft. A draft of the same tag is deleted first. When only the `release` job fails, `retry.yml` runs it again with the APKs that are already built, which are kept for 7 days.
- `sccache` is downloaded by `scripts/sccache.sh` and refused unless its SHA-256 is the pinned one. A copy installed on a runner is not used.
- Only releases use the shared cache, under the prefix `release/<arch>`: other runs get no cache key and no self-hosted runner, whose disk would keep a cache between runs. They always run on `ubuntu-24.04`, whatever the `runner` input says.
- The jobs that name the signing key use the environment `release`, so the key can move from the repository's secrets to that environment without a change here.

## 22. Drawing per display (2026-12-27)

Supersedes Decision 4 where it reads one idle flag for the whole phone.

One stream of display 0 used to keep the pages of every other display drawing. `patches/03-render-fps-cap-and-idle.patch` decides per display:

- The hardware composer writes `debug.popcan.hwc.active`: the ids of the watched or boosted displays (`0,71`), `-` for none, `*` for all. A list that cannot be read means all, and so does a page whose display is unknown: a page that draws for nobody is cheaper than a frozen page in front of a person. Without the property the browser reads `debug.popcan.hwc.idle` as before, for the phone as a whole.
- The browser looks at the serial of the property at every VSync, so the next VSync after a change already counts. The other properties are read every 250 ms.
- A page nobody watches gets an `animate_only` frame every 250 ms: scripts, layout and `requestAnimationFrame` run, nothing is drawn.
- Chromium tells the frame source the display of each window, also when the window moves. The window looks again when it gets the focus, because a move between two displays of one size need not come with a new configuration or a resume. A WebView asks its own view for the display at each frame, because an app may create it with a context that knows no display. All WebViews of a process share one clock, which runs at the full rate while any display is active; each view then drops the frames it does not need. Upstream withholds `animate_only` frames from WebViews; here they get them, or a WebView nobody watches would run no `requestAnimationFrame` and no layout.
- `Page.captureScreenshot` makes its page count as watched, without the frame cap, until the picture is there and for 10 seconds at most. In a WebView it holds nothing: the view counts as watched while it is captured, and the next VSync is not skipped.
- CSS animations and transitions no longer run on the compositor, for all pages (what `--disable-threaded-animation` does). Handed to the compositor, they wait for a commit, which never comes while nobody watches, so `transitionend` never fired and dialogs that wait for it hung. Per display is not possible: the switch is read once per renderer. The price is that these animations share the main thread with the scripts of a watched page.
- View transitions (`document.startViewTransition`, `@view-transition`) wait for a drawn frame too. An `animate_only` frame ends them at once with `InvalidStateError`, as Chromium does for a hidden page: the page changes without the animation. On Android the last frame of the page before a navigation is no longer hurried.
- A source of frames slower than 4 a second is not slowed further as one that draws nothing, or such a page got one frame a second.
- Android tells an app of a move between two displays of one size through hidden methods only, and the layout after it may still see the old display (2 of 20 moves). So a window in front looks at its display twice a second, and a moved one draws within that time.

The parsing of the list lives in files of its own with unit tests, so patches may create files again (Decision 20 had removed that from `browserctl`): `verify-upstream` checks that such a file does not exist upstream.


## 23. The browser reports a 4 GB phone with eight cores (2026-12-27)

The phone runs on a server, so Chromium saw the server's memory and cores: caches and tile budgets sized for tens of gigabytes, a thread pool per core of the host, and `navigator.deviceMemory` and `navigator.hardwareConcurrency` that no phone has. `patches/08-device-class.patch` sets constants:

- Physical memory is at most 3600 MiB, what Android reports on a 4 GB phone; available memory is never more than that. A phone with less keeps its real value.
- `navigator.hardwareConcurrency` is 8. The threads the browser starts follow its real cores, at most 4.
- The limit of open Chromium windows still looks at the real memory, because agents open one per display.

The values are not settings and are not read from properties. Pictures drawn with canvas and WebGL still show that a server draws them; this decision does not hide it.

Not proven yet: how much memory and CPU it saves, and whether a heavy page gets slower with fewer threads.

## 24. A request through the browser without a page (2026-12-27)

A skill that needs one answer from a site where the owner is signed in had to open a page for it. `patches/09-devtools-fetch.patch` adds `POST /json/popcan/fetch` to the DevTools socket, which only `root` and `shell` can use. The meta-data `app.popcan.browser.FETCH` = `1` in Chromium's manifest tells the device that it is there.

In: `url`, `slot` and `allowHosts` (required), `method`, `headers`, `body` (base64, 512 KiB at most), `denyHosts`, `maxBytes` (1 MiB at most), `timeoutMs` (30 s unless given, 120 s at most). Out: `ok`, `status`, `url`, `headers`, `body` (base64) and `truncated`, or `ok: false` with `error`: `bad_request`, `no_slot`, `host_refused`, `timeout`, `too_large` or `network`. Both come with HTTP 200.

- The slot must have a profile on disk. The call never creates one and never falls back to another. A WebView has no slots and answers `no_slot`.
- Only `https`, no address literals. Hosts are checked before the request and before each redirect: `example.com` is that host, `*.example.com` its subdomains without itself, `*` any. A name that resolves to a private, loopback or link-local address is refused by the network service, as `host_refused`. Behind an explicit proxy the browser does not see the address.
- The request is sent as `fetch()` of a page of the target's own origin, so the browser itself sets `Origin`, `Referer`, `Sec-Fetch-*`, `Sec-CH-UA*`, `User-Agent` and the cookies. A caller that passes one of these, or another header a page may not set, gets `bad_request`.
- A redirect to another allowed origin starts over as a request of that origin, without the caller's headers except `Accept` and `Accept-Language`, and only for `GET` and `HEAD`. A redirect that would carry a body to another origin is `network`.
- The headers go out in the order of a page's own request, checked by a unit test.
- `Set-Cookie` is left out of the answer; the cookies go to the profile. An answer longer than `maxBytes` is cut and `truncated`; one cut by the network is `network`.
- Four requests run at once, the next ones wait within their own time limit. A caller that hangs up ends its request.

The checks of a request and of a redirect are plain functions with unit tests.

Client hints a site asks for with `Accept-CH` are not sent.

## 25. The shared profile stands in for the last used one (2026-12-27)

Amends Decision 5. One set of sign-ins now serves the whole phone, in the profile `popcan_slot_display_0`, and separate profiles are opened by name. A window, a Custom Tab or a background task that named no profile got the one used last, so after an agent's window a person could sign in inside a separate session and lose it.

`patches/04-devtools-display-and-multiprofile.patch` answers the question for the last used profile with the shared one, always. That one function decides for windows, Custom Tabs and their preloaded pages, widgets, downloads, DevTools and the profile Chromium starts with, so no separate session is loaded at a start, and `Default` is not used any more. Changing each of the dozens of callers instead would have to be repeated with every version.

- **Links of apps.** A link that names no profile and reaches the window of a separate one opens in a new window of the shared one.
- **What belongs to a window stays in its profile.** A tab or popup that moves to a window of its own takes the profile along, in the extra and in the identifier `popcan-owner/<slot>` that `device` reads. Settings opened from a window are those of its profile, or a person who clears the data of a separate session would clear the shared one. A window that Android makes anew keeps its profile.
- **A profile that cannot be opened,** because it was deleted, closes the window. It got the last used profile before.
- **Chromium's menu.** Chromium 160 can add a profile there but opens no window in it, so there is no choice of a person to respect yet. When a version opens one, its window has to name the profile.
- **Left as it is.** "New window" in the menu of a separate session opens a shared window, because nobody named a profile. The page of downloads and the settings inside a tab (large screens) show the shared profile in every window.

## 26. A profile is deleted while Chromium runs (2026-12-27)

`device` could only delete the files of a removed session when Chromium had no window, which on some phones is never. `patches/10-devtools-delete-slot.patch` adds `POST /json/popcan/delete` beside the request of Decision 24, on the same socket for `root` and `shell` only. The meta-data `app.popcan.browser.DELETE` = `1` in Chromium's manifest tells the device that it is there.

In: `{"slot": "<name>"}`. Out, with HTTP 200: `{"ok": true}`, or `{"ok": false, "error": ...}` with `bad_request` (no valid name, or the shared `display_0`), `no_slot` or `in_use` (a window, an incognito page or a request of Decision 24 uses it). Another method gets 405, an older browser answers 404.

- **A loaded profile** goes through Chromium's own `DeleteProfileHelper`. The answer comes when its cookies and storage are cleared; history, cache and the rest are wiped right after. The object stays in memory and the folder on disk until the next start, because Chromium on Android never unloads a profile.
- **A profile that is not loaded** is taken off the list and its folder deleted, and the answer comes after that. `DeleteProfileHelper` would load it first and keep it in memory until the next start.
- **The name is spent until the next start of Chromium.** A deleted profile cannot be opened again before, so a new session of the same name needs another slot. `device` does that already.
- An open window counts, also without a page: its next page would be written to a deleted profile.

A caller that hangs up does not stop the deletion. The check of the name has a unit test.

`POST /json/popcan/clear` with `{"slot", "site"?}` empties a profile instead, also the shared one and also with its windows open. Without `site` everything goes. With it, a host name without a port, what pages of the host and its subdomains stored goes on every port; the cookies of one site stay with the caller, because DevTools can already delete them. DevTools clears storage only by exact origin and knows no list of them, so `device` had to guess the hosts and missed some. Errors: `bad_request`, `no_slot`. The same meta-data stands for both.

## 27. Java asserts are off (2026-12-27)

Chromium turns them on in every build that is not official, and ours is not (`is_official_build = false`), also with `dcheck_always_on = false`. On a phone one of them ended the whole browser with every session. `enable_java_asserts = false` is part of the recipe now, and the recipe test asks for it.

## 28. Pages can be printed (2026-12-30)

Supersedes the `enable_printing = false` part of Decision 2.

Apps print by a WebView: they hand `createPrintDocumentAdapter` to Android's print service. Built without printing, WebView answers every such job with a failure, and Chromium has no Print in its share sheet and ignores `window.print()`. `enable_printing = true` is part of the recipe now, and the recipe test asks for it.

- **One argument is enough.** On Android `printing/buildflags/buildflags.gni` leaves the rest off: no print preview, no CUPS, no printing in a process of its own. Android's print service brings the paper and the file, the page is laid out by Blink and written as a PDF by Skia.
- **`enable_pdf` stays `false`.** Only print preview and Windows need PDFium. With both values as above this is what Chromium builds for Android by default, so it is the combination upstream tests.
- **Cost.** Chromium compiles 82 more objects and WebView 58, about 0.7 MB and 0.6 MB of code before the linker drops what is unused, in packages of about 300 MB and 170 MB. The time of a build does not change noticeably.
- **Licences.** The new code is Chromium's and Skia's. HarfBuzz, which cuts the fonts, zlib and the JPEG encoder were in both packages before. The lists of notices in the packages are made by the build, and `NOTICE` stays as it is.
- **Patches.** None touches printing. `06-skia-android-ndk-icu-link.patch` changes the same `skia/BUILD.gn` in another place.
- **`window.print()`** works in Chromium. In a WebView it does nothing, as upstream: the app has to print.

Checked with Chromium 160.0.8195.60: `gn gen` for both architectures, `gn check` of the printing targets, and for `x86_64` the compilation of every object that is new, of every C++ file that asks for the flag and of the Java code of both packages. Not proven before the first release: the linked libraries, their real size, and a printed page on a phone.
