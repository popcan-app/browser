#!/usr/bin/env bash
set -euo pipefail

version=${1:?version}
arch=${2:?arch}
dest=${3:?dest}
root=${CHROMIUM_ROOT:-$PWD/chromium}
apks=$root/src/out/$arch/apks

case $arch in
  x86_64) abi=x86_64 ;;
  arm64) abi=arm64-v8a ;;
  *) echo "unknown arch $arch" >&2; exit 2 ;;
esac

rm -rf "$dest" && mkdir -p "$dest"
cp "$apks/ChromePublic.apk" "$dest/chromium-$version-$arch.apk"
webview=$(find "$apks" -maxdepth 1 \( -name 'SystemWebView64.apk' -o -name 'SystemWebView*.apk' \) ! -name '*Shell*' | sort | head -1)
[[ -n $webview ]] || { echo "SystemWebView APK not found in $apks" >&2; exit 1; }
cp "$webview" "$dest/webview-$version-$arch.apk"

if ! command -v java >/dev/null && [[ -x $root/src/third_party/jdk/current/bin/java ]]; then
  export PATH="$root/src/third_party/jdk/current/bin:$PATH"
fi

apksigner=$(find "$root/src/third_party/android_sdk" -name apksigner -type f 2>/dev/null | head -1 || true)
zipalign=$(find "$root/src/third_party/android_sdk" -name zipalign -type f 2>/dev/null | head -1 || true)

if [[ -n ${POPCAN_SIGNING_KEY_PK8_B64:-} && -n ${POPCAN_SIGNING_CERT_PEM_B64:-} ]]; then
  [[ -n $apksigner && -n $zipalign ]] || { echo "apksigner/zipalign missing for release signing" >&2; exit 1; }
  sigdir=$(mktemp -d)
  trap 'rm -rf "$sigdir"' EXIT
  printf '%s' "$POPCAN_SIGNING_KEY_PK8_B64" | base64 -d >"$sigdir/key.pk8"
  printf '%s' "$POPCAN_SIGNING_CERT_PEM_B64" | base64 -d >"$sigdir/cert.pem"
  python3 - "$dest/chromium-$version-$arch.apk" "$abi" <<'PY'
import os, sys, zipfile
apk, abi = sys.argv[1], sys.argv[2]
keep = {"libchrome.so", "libchromium_android_linker.so", "libcrashpad_handler_trampoline.so"}
drop = {"libimpress_api_jni.so", "libandroidx.xr.arcore.openxr.so", "libandroidx.xr.runtime.openxr.so", "libarcore_sdk_c.so", "libarcore_sdk_jni.so"}
src = zipfile.ZipFile(apk)
libs = {i.filename.rsplit("/", 1)[1] for i in src.infolist() if i.filename.startswith(f"lib/{abi}/")}
assert not libs - keep - drop, f"{apk}: unknown native libraries {sorted(libs - keep - drop)}"
assert drop <= libs, f"{apk}: expected XR libraries missing {sorted(drop - libs)}"
assert keep <= libs, f"{apk}: required libraries missing {sorted(keep - libs)}"
tmp = apk + ".stripped"
with zipfile.ZipFile(tmp, "w") as out:
    for i in src.infolist():
        if i.filename.startswith(f"lib/{abi}/") and i.filename.rsplit("/", 1)[1] in drop:
            continue
        out.writestr(i, src.read(i), compress_type=i.compress_type)
src.close()
os.replace(tmp, apk)
PY
  for f in "$dest/chromium-$version-$arch.apk" "$dest/webview-$version-$arch.apk"; do
    "$zipalign" -p -f 4 "$f" "$f.aligned"
    mv "$f.aligned" "$f"
    "$apksigner" sign --v2-signing-enabled true --v3-signing-enabled true --key "$sigdir/key.pk8" --cert "$sigdir/cert.pem" "$f"
  done
fi

for spec in "chromium org.chromium.chrome" "webview com.android.webview"; do
  set -- $spec
  f="$dest/$1-$version-$arch.apk"
  if [[ -n $apksigner ]]; then
    "$apksigner" verify --print-certs "$f" >/dev/null
  fi
  python3 - "$f" "$abi" <<'PY'
import sys, zipfile
apk, abi = sys.argv[1], sys.argv[2]
libs = [i for i in zipfile.ZipFile(apk).infolist() if i.filename.startswith("lib/") and i.filename.endswith(".so")]
assert libs, f"{apk}: no native libraries"
for i in libs:
    assert i.filename.split("/")[1] == abi, f"{apk}: unexpected abi in {i.filename}"
    assert i.compress_type == zipfile.ZIP_STORED, f"{apk}: {i.filename} must be uncompressed"
PY
done

(
  cd "$dest"
  sha256sum "chromium-$version-$arch.apk" "webview-$version-$arch.apk" >"SHA256SUMS-$arch.txt"
)
ls -l "$dest"
