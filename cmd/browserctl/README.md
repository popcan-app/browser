# browserctl

Composition root validating `popcan-app/browser` recipe invariants offline (`check-recipe`), checking the committed A1 policy names against a policy-metadata JSON file (`check-policies --metadata <file> --version N`), and verifying clean `git apply --check` of `patches/*.patch` against an upstream Chromium release tag (`verify-upstream`).

`check-policies` reports any A1 policy name not Android-supported at the given Chromium milestone (default 160) and exits non-zero if one is missing, removed, or Android-listed only under `future_on`. The live check against an upstream metadata source sits in a `//go:build network` test run by `make network` (TEST-3); the source URL is an open maintainer decision (docs/QUESTIONS.md), read from `POPCAN_POLICY_METADATA_URL`.
