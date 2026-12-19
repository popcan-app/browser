# Questions

What only the maintainer can decide, each with a recommended answer. An answered question moves to docs/DECISIONS.md.

## 1. Release signing key in GitHub Actions secrets

Recommended: generate a dedicated PKCS#8 release key (`POPCAN_SIGNING_KEY_PK8_B64` and `POPCAN_SIGNING_CERT_PEM_B64`) as GitHub Actions repository secrets in `popcan-app/browser` rather than keeping Chromium's public debug test key, and pin its SHA-256 certificate digest in `device/build/chromium/fetch.sh`.

## 2. S3-compatible `sccache` bucket for faster Stable patch rebuilds

Recommended: configure `SCCACHE_BUCKET`, `SCCACHE_REGION`, `SCCACHE_ENDPOINT`, `SCCACHE_ACCESS_KEY`, and `SCCACHE_SECRET_KEY` on `popcan-app/browser` so patch bumps (`.X` updates within a milestone) reuse compiled object files across staged runners instead of recompiling all C++ translation units.

## 3. Upstream source for the live A1 policy-support check

The offline A4 check (`browserctl check-policies`, Decision 16) runs against a committed JSON fixture. The live "still Android-supported in version N" check (`//go:build network`, `make network`) needs a real upstream metadata source, consumed as the `{"policy_definitions":[{"name","supported_on":[{"platform","since_version","until_version"}],"future_on":[...]}]}` shape `ParsePolicyMetadata` already parses. It reads `POPCAN_POLICY_METADATA_URL` and skips when unset, so no source is hard-coded until this is decided.

Recommended: derive the JSON at a pinned Chromium release tag from the policy templates in `components/policy/resources/templates/policy_definitions/**/<Name>.yaml` (the per-policy `supported_on` / `future_on` blocks), published as one aggregate JSON — equivalently the generated `chrome_policy_list`. Pin the tag the way `verify-upstream` pins the Chromium tag (default `160.0.8195.35`, overridable) so the check tracks the milestone actually built, and point `POPCAN_POLICY_METADATA_URL` at that aggregate rather than fetching 19 YAML files individually. Avoid the public chromeenterprise.google policy list page: it is HTML, not pinned to a tag, and not a Chromium-repo artifact.

## 4. Keep maintaining the Trichrome forward-port patch

`patches/08-trichrome.patch` (Decision 19) re-adds GN targets upstream deleted on purpose, so each Chromium milestone may need it rebased by hand, and a milestone where it cannot be rebased in time would hold back the Stable bump.

Recommended: keep Trichrome while the device ships both the browser and WebView and the shared library saves memory there; when a milestone breaks the patch, ship that milestone with the standalone targets of Decision 1 under a new `VERSION` line rather than delaying the security update, and rebase the patch afterwards.
