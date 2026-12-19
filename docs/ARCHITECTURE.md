# Architecture

`popcan-app/browser` consists of three layers:

1. **Build and Patch Pipeline (`scripts/`, `patches/`)**
   - `scripts/resolve.sh` queries ChromiumDash for the newest Android `Stable` release for `x86_64` and `arm64` and, when the run publishes, pipes the repository's GitHub releases into `browserctl release-tag` to pick the release tag. It prints `GITHUB_OUTPUT` lines: `builds` (the matrix JSON), `version` (Chromium), `expected_apks`, `tag` and `action` (`create`, `resume`, `skip`, or `artifact` with an empty `tag` when the run does not publish).
   - Releases are tagged `v<MAJOR>.<MINOR>.<PATCH>` (Decision 18): `VERSION` holds the recipe line `MAJOR.MINOR`, `PATCH` is chosen per Chromium version, and the APKs inside keep the Chromium version in their names. Only `main` publishes; other runs (or `publish: false`) upload the APKs as a workflow artifact. `build.yml` passes `tag` and `publish` through `chain.yml` to every `stage.yml` run.
   - `scripts/fetch.sh` checks out the exact upstream release tag shallowly via `depot_tools`, runs `gclient sync` and `runhooks`, and calls `scripts/apply-patches.sh`.
   - `patches/01-*.patch` through `patches/08-*.patch` customize upstream Chromium while keeping TLS/HTTP2/JS API compatibility intact; `08-trichrome.patch` forward-ports the 64-bit Trichrome targets (`trichrome_library_64_apk`, `trichrome_chrome_64_apk`, `trichrome_webview_64_apk`, Decision 19).
   - `scripts/build.sh` writes `args.gn` with the verified feature diet and invokes `autoninja` under stage timeouts (`chain.yml` / `stage.yml`).
   - `scripts/package.sh` requires the Popcan release key, checks the Trichrome set with `scripts/trichrome.py` (packages, one shared `versionCode`, `uses-static-library` pinned to the release certificate, a code-free library) before and after signing, stores native libraries uncompressed (`ZIP_STORED`), checks the exact native library set and ABI of each APK, signs, and emits `SHA256SUMS`.

2. **Go Verification Tooling (`internal/recipe`, `cmd/browserctl`)**
   - `internal/recipe` is pure (no I/O, no `os.Getenv`, no `time.Now`): it parses and validates untrusted ChromiumDash JSON, GitHub release JSON, `args.gn` files, and unified diff patches under strict byte caps (`MaxMetadataBytes`, `MaxReleasesBytes`, `MaxArgsGNBytes`, `MaxPatchBytes`).
   - `cmd/browserctl` wires filesystem checks (`check-recipe`: `args.gn`, the `build.sh` target list, and patches), release tag selection (`release-tag`), and optional upstream tag verification (`verify-upstream`) against `chromium.googlesource.com`.

3. **Device Contract (`popcan-app/device`)**
   - `device` downloads from release tag `v<MAJOR>.<MINOR>.<PATCH>` and consumes `trichrome-library-<version>-<arch>.apk` (`org.chromium.trichromelibrary`, installed first), `chromium-<version>-<arch>.apk` (`org.chromium.chrome`) and `webview-<version>-<arch>.apk` (`com.android.webview`), signals idle compositor state via `debug.popcan.hwc.idle`, passes per-window `app.popcan.browser.SLOT` extras, and reads `displayId`, `slot`, and `app.popcan.webview.SHELL_DEVTOOLS` metadata via `popcan-web`.
