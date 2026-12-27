# Architecture

`popcan-app/browser` consists of three layers:

1. **Build and Patch Pipeline (`scripts/`, `patches/`)**
   - `scripts/resolve.sh` queries ChromiumDash for the newest Android `Stable` release for `x86_64` and `arm64` and, when the run publishes, pipes the repository's GitHub releases into `browserctl release-tag` to pick the release tag. It prints `GITHUB_OUTPUT` lines: `builds` (the matrix JSON), `version` (Chromium), `tag` and `action` (`create`, `resume`, `skip`, or `artifact` with an empty `tag` when the run does not publish).
   - Releases are tagged `v<MAJOR>.<MINOR>.<PATCH>` (Decision 18): `VERSION` holds the recipe line `MAJOR.MINOR`, `PATCH` is chosen per Chromium version, and the APKs inside keep the Chromium version in their names. Only `main` publishes; the APKs of other runs (or `publish: false`) stay a workflow artifact without a release signature.
   - `scripts/fetch.sh` checks out the exact upstream release tag shallowly via `depot_tools`, runs `gclient sync` and `runhooks`, and calls `scripts/apply-patches.sh`.
   - `patches/NN-*.patch`, applied in order, customize upstream Chromium while keeping TLS/HTTP2/JS API compatibility intact.
   - `scripts/build.sh` writes `args.gn` with the verified feature diet and invokes `autoninja` under stage timeouts (`chain.yml` / `stage.yml`).
   - `scripts/collect.sh` copies the APKs and their checksums (`UNSIGNED-<arch>.txt`) out of the checkout; `scripts/sccache.sh` installs the pinned compiler cache.
   - `scripts/package.sh` checks those checksums, strips the XR libraries, verifies native libraries are uncompressed (`ZIP_STORED`), checks ABI and package names, signs, refuses any other signer, and emits `SHA256SUMS`. It refuses to run without the signing secrets.
   - `scripts/publish.sh` deletes an unfinished draft of the tag, uploads everything to a new draft and publishes it.
   - `build.yml` runs these in separate jobs (Decision 21): `resolve` picks the tag, `key` stops a release when the signing key is not set, `build` compiles through `chain.yml` and `stage.yml` with a read-only token, `release` signs, attests and publishes.

2. **Go Verification Tooling (`internal/recipe`, `cmd/browserctl`)**
   - `internal/recipe` is pure (no I/O, no `os.Getenv`, no `time.Now`): it parses and validates untrusted ChromiumDash JSON, GitHub release JSON, `args.gn` files, and unified diff patches under strict byte caps (`MaxMetadataBytes`, `MaxReleasesBytes`, `MaxArgsGNBytes`, `MaxPatchBytes`).
   - `cmd/browserctl` wires filesystem checks (`check-recipe`), release tag selection (`release-tag`), and optional upstream tag verification (`verify-upstream`) against `chromium.googlesource.com`.

3. **Device Contract (`popcan-app/device`)**
   - `device` downloads from release tag `v<MAJOR>.<MINOR>.<PATCH>` and consumes `chromium-<version>-<arch>.apk` (`org.chromium.chrome`) and `webview-<version>-<arch>.apk` (`com.android.webview`), names the displays that are watched in `debug.popcan.hwc.active` (Decision 22), passes per-window `app.popcan.browser.SLOT` extras, and reads `displayId`, `slot`, and `app.popcan.webview.SHELL_DEVTOOLS` metadata via `popcan-web`. A Chromium whose manifest has `app.popcan.browser.FETCH` = `1` also answers `POST /json/popcan/fetch` (Decision 24). One with `app.popcan.browser.DELETE` = `1` answers `POST /json/popcan/delete` (Decision 26).
