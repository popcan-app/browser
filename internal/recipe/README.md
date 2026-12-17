# recipe

Pure parsers and invariant checks for ChromiumDash release metadata (`ResolveLatestStable`), Chromium `args.gn` build configuration (`ValidateArgsGN`), unified diff patch files (`ValidatePatchSet`), and Chromium policy metadata (`ParsePolicyMetadata`, `CheckAndroidPolicySupport`). `A1PolicyNames` is the committed set of policy names the device delivers as `org.chromium.chrome` application restrictions (BROWSER-PLAN section A1 plus the two D4 password-manager policies).

## Guarantees

- Performs no I/O, clock reads, or environment lookups; operates solely on caller-supplied byte slices with bounded sizes (`MaxMetadataBytes`, `MaxArgsGNBytes`, `MaxPatchBytes`, `MaxPatchFiles`, `MaxPolicyMetadataBytes`) and capped counts (`MaxPolicies`, `MaxPlatformEntries`, `MaxPolicyNameLen`).
- Rejects non-Stable channels, invalid version formats, unknown or duplicate target architectures, path traversal (`..`, absolute paths, backslashes, NUL bytes) in patches, malformed unified diff headers/hunks, malformed or duplicate policy metadata, and any relaxation of Popcan's web-compatibility or resource-diet invariants.
- `CheckAndroidPolicySupport` is deterministic: it reports one result per name in input order, and treats a policy listed for Android only under `future_on` as not yet supported.
- Output slices of `ResolveLatestStable` and `ExtractArgsGN` are deterministic for identical inputs.
