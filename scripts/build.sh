#!/usr/bin/env bash
set -euo pipefail

arch=${1:?arch}
limit=${2:-0}
root=${CHROMIUM_ROOT:-$PWD/chromium}
export PATH="$root/depot_tools:$PATH" DEPOT_TOOLS_UPDATE=0

case $arch in
  x86_64) cpu=x64 ;;
  arm64) cpu=arm64 ;;
  *) echo "unknown arch $arch" >&2; exit 2 ;;
esac

cd "$root/src"
out=out/$arch

if [[ ! -f $out/build.ninja ]]; then
  mkdir -p "$out"
  cat >"$out/args.gn" <<EOF
target_os = "android"
target_cpu = "$cpu"
is_debug = false
is_component_build = false
is_official_build = false
dcheck_always_on = false
symbol_level = 0
blink_symbol_level = 0
v8_symbol_level = 0
exclude_unwind_tables = true
optimize_for_size = true
default_min_sdk_version = 36
treat_warnings_as_errors = false
use_remoteexec = false
android_static_analysis = "off"
proprietary_codecs = true
ffmpeg_branding = "Chrome"
enable_hevc_parser_and_hw_decoder = true
enable_dav1d_decoder = true
enable_libaom = false
media_use_openh264 = false
rtc_use_h264 = false
enable_printing = false
enable_pdf = false
enable_vr = false
enable_arcore = false
enable_openxr = false
enable_cardboard = false
enable_remoting = false
enable_pseudolocales = false
safe_browsing_mode = 2
trichrome_library_package = "org.chromium.trichromelibrary"
trichrome_certdigest = "4871ef537b081d9d6eae6aec353d7eac91df3a75c8485b3a3b6ffa49ce06c334"
EOF
  if [[ -n ${SCCACHE_BUCKET:-}${SCCACHE_DIR:-} ]] && command -v sccache >/dev/null; then
    echo 'cc_wrapper = "sccache"' >>"$out/args.gn"
  fi
  gn gen "$out"
  [[ -f .popcan-ready ]] && cp .popcan-ready "$out/.popcan-ready"
elif [[ -f .popcan-ready ]] && { [[ ! -f $out/.popcan-ready ]] || ! cmp -s .popcan-ready "$out/.popcan-ready"; }; then
  while IFS= read -r f; do
    [[ -n $f && -e $f ]] && touch -c "$f"
  done < <(git diff --name-only)
  gn gen "$out"
  cp .popcan-ready "$out/.popcan-ready"
fi

targets=(trichrome_library_64_apk trichrome_chrome_64_apk trichrome_webview_64_apk)
if ((limit > 0)); then
  timeout --signal=INT --kill-after=10m "$limit" autoninja -C "$out" "${targets[@]}"
else
  autoninja -C "$out" "${targets[@]}"
fi
