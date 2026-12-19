# browserctl

Composition root validating `popcan-app/browser` recipe invariants offline (`check-recipe`), picking the release tag (`release-tag`), checking the committed A1 policy names against a policy-metadata JSON file (`check-policies --metadata <file> --version N`), and verifying clean `git apply --check` of `patches/*.patch` against an upstream Chromium release tag (`verify-upstream`, default `160.0.8195.60`). `verify-upstream` downloads every file the patches modify and checks that every file they create is absent upstream (HTTP 404) before applying them in order.

`check-policies` reports any A1 policy name not Android-supported at the given Chromium milestone (default 160) and exits non-zero if one is missing, removed, or Android-listed only under `future_on`. The live check against an upstream metadata source sits in a `//go:build network` test run by `make network` (TEST-3); the source URL is an open maintainer decision (docs/QUESTIONS.md), read from `POPCAN_POLICY_METADATA_URL`.

`release-tag --version-file VERSION --chromium <version> [--arches x86_64,arm64] < releases.json` reads GitHub release JSON (one or more arrays, as `gh api --paginate repos/<owner>/<repo>/releases` prints) from stdin and prints exactly two `GITHUB_OUTPUT` lines:

```text
tag=v1.0.0
action=create
```

`action` is `create` (new release), `resume` (draft of that tag already carries the Chromium version; keep uploading) or `skip` (published with the Chromium, WebView and Trichrome library APK of every arch). It exits non-zero when the matching release is published without the expected APKs or names two Chromium versions, and on malformed input.
