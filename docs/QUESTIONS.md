# Questions

What only the maintainer can decide, each with a recommended answer. An answered question moves to docs/DECISIONS.md.

## 1. Release signing key in GitHub Actions secrets

Recommended: generate a dedicated PKCS#8 release key (`POPCAN_SIGNING_KEY_PK8_B64` and `POPCAN_SIGNING_CERT_PEM_B64`) as GitHub Actions repository secrets in `popcan-app/browser` rather than keeping Chromium's public debug test key, and pin its SHA-256 certificate digest in `device/build/chromium/fetch.sh`.

## 2. S3-compatible `sccache` bucket for faster Stable patch rebuilds

Recommended: configure `SCCACHE_BUCKET`, `SCCACHE_REGION`, `SCCACHE_ENDPOINT`, `SCCACHE_ACCESS_KEY`, and `SCCACHE_SECRET_KEY` on `popcan-app/browser` so patch bumps (`.X` updates within a milestone) reuse compiled object files across staged runners instead of recompiling all C++ translation units.
