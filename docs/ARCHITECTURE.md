# Architecture

`popcan-app/browser` consists of three layers:

1. **Build and Patch Pipeline (`scripts/`, `patches/`)**
   - `scripts/resolve.sh` queries ChromiumDash for the newest Android `Stable` release for `x86_64` and `arm64`.
   - `scripts/fetch.sh` checks out the exact upstream release tag shallowly via `depot_tools`, runs `gclient sync` and `runhooks`, and calls `scripts/apply-patches.sh`.
   - `patches/01-*.patch` through `patches/11-*.patch` customize upstream Chromium while keeping TLS/HTTP2/JS API compatibility intact.
   - `scripts/build.sh` writes `args.gn` with the verified feature diet and invokes `autoninja` under stage timeouts (`chain.yml` / `stage.yml`).
   - `scripts/package.sh` verifies native libraries are uncompressed (`ZIP_STORED`), checks ABI/package names, optionally signs with Popcan release keys, and emits `SHA256SUMS`.

2. **Go Verification Tooling (`internal/recipe`, `cmd/browserctl`)**
   - `internal/recipe` is pure (no I/O, no `os.Getenv`, no `time.Now`): it parses and validates untrusted ChromiumDash JSON, `args.gn` files, and unified diff patches under strict byte caps (`MaxMetadataBytes`, `MaxArgsGNBytes`, `MaxPatchBytes`).
   - `cmd/browserctl` wires filesystem checks (`check-recipe`) and optional upstream tag verification (`verify-upstream`) against `chromium.googlesource.com`.

3. **Device Contract (`popcan-app/device`)**
   - `device` consumes `chromium-<version>-<arch>.apk` (`org.chromium.chrome`) and `webview-<version>-<arch>.apk` (`com.android.webview`), signals idle compositor state via `debug.popcan.hwc.idle`, passes per-window `app.popcan.browser.SLOT` extras, and reads `displayId`, `slot`, and `app.popcan.webview.SHELL_DEVTOOLS` metadata via `popcan-web`.
