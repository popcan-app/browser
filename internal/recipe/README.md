# recipe

Pure parsers and invariant checks for ChromiumDash release metadata (`ResolveLatestStable`), Chromium `args.gn` build configuration (`ValidateArgsGN`), and unified diff patch files (`ValidatePatchSet`).

## Guarantees

- Performs no I/O, clock reads, or environment lookups; operates solely on caller-supplied byte slices with bounded sizes (`MaxMetadataBytes`, `MaxArgsGNBytes`, `MaxPatchBytes`, `MaxPatchFiles`).
- Rejects non-Stable channels, invalid version formats, unknown or duplicate target architectures, path traversal (`..`, absolute paths, backslashes, NUL bytes) in patches, malformed unified diff headers/hunks, and any relaxation of Popcan's web-compatibility or resource-diet invariants.
- Output slices of `ResolveLatestStable` and `ExtractArgsGN` are deterministic for identical inputs.
