# Agent guide

Read [docs/RULES.md](docs/RULES.md) first: the rules of every popcan-app repository, synced from formula. Then [docs/PLAN.md](docs/PLAN.md) and [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md). [docs/DECISIONS.md](docs/DECISIONS.md) records what was decided and why; [docs/QUESTIONS.md](docs/QUESTIONS.md) lists what the maintainer still has to decide, each with a recommended answer.

`popcan-app/browser` builds patched latest-Stable Chromium and Android System WebView APKs for 64-bit Android (`x86_64` and `arm64`) used by `popcan-app/device`. It builds from official Chromium release tags with Popcan patches and an `args.gn` diet that lowers CPU, RAM, and disk usage while preserving web compatibility. It never embeds secrets, Google proprietary services, or legacy external build references.

Status: repository structure, recipe checker (`browserctl`), build scripts, hardened workflows, and Chromium 160 patches are initialized and verified against upstream tag `160.0.8195.60`. Releases are a Trichrome set (Chromium, WebView, Trichrome library) since `v1.1.0`; the set has not yet been booted on a device by this repository. Run `make check` before considering a change done.

## Layout

- `cmd/browserctl`: CLI composition root checking recipe invariants locally (`check-recipe`), A1 policy names against policy metadata (`check-policies`), picking the release tag (`release-tag`), and patches against upstream Chromium tags (`verify-upstream`)
- `internal/recipe`: pure parsers and validators for ChromiumDash metadata, GitHub release metadata, `args.gn`, and unified diff patches
- `VERSION`: the recipe line `MAJOR.MINOR` of release tags `v<MAJOR>.<MINOR>.<PATCH>` (docs/DECISIONS.md 18); bump it by hand to re-ship a recipe change for an already released Chromium version
- `patches/`: ordered Chromium source patches (`01-*.patch` .. `08-*.patch`; `08-trichrome.patch` restores the Trichrome targets upstream removed) applied on top of clean upstream release tags
- `scripts/`: Android Chromium fetch, patch, build, package, and signing scripts (`trichrome.py` checks the release set's manifests, tested by `trichrome_test.py` in `make check`); `check-cla.sh`, `check-fast.sh`, `fuzz.sh`, and `siblings-refs.sh` are synced from formula
- `docs/`: repository documents (`RULES.md`, `PLAN.md`, `ARCHITECTURE.md`, `DECISIONS.md`, `QUESTIONS.md`)

Go module `github.com/popcan-app/browser`.

## Commands

- `make check`: the gate (golangci-lint, go vet, go test -race, linux cross-vet, binary build, recipe validation, shell syntax, `formula check`)
- `make check-fast`: the quick loop over what changed
- `make fmt`: format this repository only
- `make fuzz`, `make network`: fuzzing and upstream Chromium tag `git apply --check` verification

## Rules for this repository

- Untrusted input (SEC-2): ChromiumDash release metadata JSON, GitHub release JSON, `args.gn` files, unified diff patch files, and Chromium policy metadata JSON parsed by `internal/recipe` are treated as untrusted byte slices with bounded readers and fuzz targets (`FuzzResolveLatestStable`, `FuzzPlanRelease`, `FuzzValidateArgsGN`, `FuzzValidatePatchSet`, `FuzzParsePolicyMetadata`).
- Releases are tagged `v<MAJOR>.<MINOR>.<PATCH>`, never with a Chromium version; asset names keep the Chromium version. Only `main` publishes.
- Patches in `patches/` must apply cleanly (`git apply --check`) against the pinned upstream Chromium tag without hunk fuzz or path traversal.
- Web-compatibility and size invariants checked by `internal/recipe` (`default_min_sdk_version = 36`, `enable_dav1d_decoder = true`, `proprietary_codecs = true`, `exclude_unwind_tables = true`, `enable_libaom = false`, `enable_pdf = false`, `enable_printing = false`, `enable_vr = false`, `safe_browsing_mode = 2`) may not be relaxed without recording a superseding decision in `docs/DECISIONS.md`.
