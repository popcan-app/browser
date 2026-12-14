#!/usr/bin/env bash
set -euo pipefail

version=${1:?version}
root=${CHROMIUM_ROOT:-$PWD/chromium}
recipe_dir=${RECIPE_DIR:-$PWD/recipe}
[[ -d $recipe_dir/patches ]] || recipe_dir=$PWD

retry() {
  local n
  for n in 1 2 3 4 5; do
    "$@" && return
    echo "attempt $n of $* failed, retrying" >&2
    sleep $((n * 30))
  done
  "$@"
}

mkdir -p "$root"
cd "$root"
patch_hash=$(cat "$recipe_dir"/patches/*.patch | sha256sum | cut -d' ' -f1)
ready_stamp="$version:$patch_hash"
if [[ -f src/.popcan-ready && -f src/.popcan-patched && $(cat src/.popcan-ready) == "$ready_stamp" ]] \
  && git -C src rev-parse -q --verify "refs/tags/$version" >/dev/null 2>&1; then
  echo "reusing patched chromium $version checkout"
  exit 0
fi
rm -f src/.popcan-patched src/.popcan-ready
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

if [[ ! -d src/.git ]]; then
  git init -q src
  git -C src remote add origin https://chromium.googlesource.com/chromium/src.git
fi
retry git -C src fetch -q --depth 1 origin "refs/tags/$version:refs/tags/$version"
git -C src -c advice.detachedHead=false checkout -q --force "refs/tags/$version"

if [[ ! -d depot_tools ]]; then
  retry git clone --depth 1 https://chromium.googlesource.com/chromium/tools/depot_tools.git
fi

export PATH="$root/depot_tools:$PATH" DEPOT_TOOLS_UPDATE=0
export GIT_CONFIG_COUNT=1 \
  GIT_CONFIG_KEY_0=url.https://github.com/google/perfetto.git.insteadOf \
  GIT_CONFIG_VALUE_0=https://chromium.googlesource.com/external/github.com/google/perfetto.git

[[ -x depot_tools/ensure_bootstrap ]] && "$root/depot_tools/ensure_bootstrap"

cat >.gclient <<'EOF'
solutions = [{
  "name": "src",
  "url": "https://chromium.googlesource.com/chromium/src.git",
  "managed": False,
  "custom_deps": {"src/third_party/clang-format/script": None},
  "custom_vars": {"checkout_pgo_profiles": False, "checkout_traffic_annotation_tools": False},
}]
target_os = ["android"]
EOF

retry gclient sync --nohooks --no-history --shallow -D --force --jobs 16 \
  --revision "src@$(git -C src rev-parse HEAD)"

if [[ ${CI:-} == true ]]; then
  ./src/build/install-build-deps.sh --android --no-prompt --no-chromeos-fonts \
    || ./src/build/install-build-deps.sh --android --no-prompt --no-chromeos-fonts --unsupported \
    || {
      retry sudo apt-get update -qq
      retry sudo apt-get install -y -qq gperf bison flex patch perl zip unzip xz-utils lsb-release
    }
fi

retry gclient runhooks
rm -f src/third_party/llvm-build/Release+Asserts/lib/libstdc++.so*
for a in amd64 i386; do python3 src/build/linux/sysroot_scripts/install-sysroot.py --arch=$a; done

CHROMIUM_ROOT="$root" bash "$recipe_dir/scripts/apply-patches.sh" "$recipe_dir"
printf '%s\n' "$ready_stamp" >src/.popcan-ready
