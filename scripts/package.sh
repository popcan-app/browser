#!/usr/bin/env bash
set -euo pipefail

version=${1:?version}
arch=${2:?arch}
dest=${3:?dest}
root=${CHROMIUM_ROOT:-$PWD/chromium}
apks=$root/src/out/$arch/apks
here=$(cd "$(dirname "$0")" && pwd)

case $arch in
  x86_64) abi=x86_64 ;;
  arm64) abi=arm64-v8a ;;
  *) echo "unknown arch $arch" >&2; exit 2 ;;
esac

[[ -n ${POPCAN_SIGNING_KEY_PK8_B64:-} && -n ${POPCAN_SIGNING_CERT_PEM_B64:-} ]] || {
  echo "Trichrome APKs need the release key: uses-static-library pins its certificate digest" >&2
  exit 1
}

chrome=$dest/chromium-$version-$arch.apk
webview=$dest/webview-$version-$arch.apk
library=$dest/trichrome-library-$version-$arch.apk

rm -rf "$dest" && mkdir -p "$dest"
cp "$apks/TrichromeChrome64.apk" "$chrome"
cp "$apks/TrichromeWebView64.apk" "$webview"
cp "$apks/TrichromeLibrary64.apk" "$library"

if ! command -v java >/dev/null && [[ -x $root/src/third_party/jdk/current/bin/java ]]; then
  export PATH="$root/src/third_party/jdk/current/bin:$PATH"
fi

apksigner=$(find "$root/src/third_party/android_sdk" -name apksigner -type f 2>/dev/null | head -1 || true)
zipalign=$(find "$root/src/third_party/android_sdk" -name zipalign -type f 2>/dev/null | head -1 || true)
[[ -n $apksigner && -n $zipalign ]] || { echo "apksigner/zipalign missing for release signing" >&2; exit 1; }

sigdir=$(mktemp -d)
trap 'rm -rf "$sigdir"' EXIT
printf '%s' "$POPCAN_SIGNING_KEY_PK8_B64" | base64 -d >"$sigdir/key.pk8"
printf '%s' "$POPCAN_SIGNING_CERT_PEM_B64" | base64 -d >"$sigdir/cert.pem"

python3 -I "$here/trichrome.py" "$chrome" "$webview" "$library" "$version" "$sigdir/cert.pem"

python3 -I - "$abi" "$chrome" "$webview" "$library" <<'PY'
import os, sys, zipfile
abi, chrome = sys.argv[1], sys.argv[2]
keep = {"libchromium_android_linker.so"}
drop = {"libimpress_api_jni.so", "libandroidx.xr.arcore.openxr.so", "libandroidx.xr.runtime.openxr.so", "libarcore_sdk_c.so", "libarcore_sdk_jni.so"}
with zipfile.ZipFile(chrome) as src:
    libs = {i.filename.rsplit("/", 1)[1] for i in src.infolist() if i.filename.startswith(f"lib/{abi}/")}
assert not libs - keep - drop, f"{chrome}: unknown native libraries {sorted(libs - keep - drop)}"
assert drop <= libs, f"{chrome}: expected XR libraries missing {sorted(drop - libs)}"
assert keep <= libs, f"{chrome}: required libraries missing {sorted(keep - libs)}"
for apk in sys.argv[2:]:
    tmp = apk + ".rewritten"
    with zipfile.ZipFile(apk) as src, zipfile.ZipFile(tmp, "w") as out:
        for i in src.infolist():
            name = i.filename
            if apk == chrome and name.startswith(f"lib/{abi}/") and name.rsplit("/", 1)[1] in drop:
                continue
            kind = zipfile.ZIP_STORED if name.startswith("lib/") else i.compress_type
            out.writestr(i, src.read(i), compress_type=kind)
    os.replace(tmp, apk)
PY

for f in "$chrome" "$webview" "$library"; do
  "$zipalign" -p -f 4 "$f" "$f.aligned"
  mv "$f.aligned" "$f"
  "$apksigner" sign --v2-signing-enabled true --v3-signing-enabled true --key "$sigdir/key.pk8" --cert "$sigdir/cert.pem" "$f"
  "$apksigner" verify --print-certs "$f" >/dev/null
done

python3 -I - "$abi" "$chrome" "$webview" "$library" <<'PY'
import sys, zipfile
abi = sys.argv[1]
want = {
    sys.argv[2]: {"libchromium_android_linker.so"},
    sys.argv[3]: {"libplaceholder.so"},
    sys.argv[4]: {"libmonochrome_64.so", "libcrashpad_handler_trampoline.so"},
}
for apk, names in want.items():
    libs = [i for i in zipfile.ZipFile(apk).infolist() if i.filename.startswith("lib/")]
    got = {i.filename.rsplit("/", 1)[1] for i in libs}
    assert got == names, f"{apk}: native libraries {sorted(got)}, want {sorted(names)}"
    for i in libs:
        assert i.filename.split("/")[1] == abi, f"{apk}: unexpected abi in {i.filename}"
        assert i.compress_type == zipfile.ZIP_STORED, f"{apk}: {i.filename} must be uncompressed"
PY

python3 -I "$here/trichrome.py" "$chrome" "$webview" "$library" "$version" "$sigdir/cert.pem"

(
  cd "$dest"
  sha256sum "chromium-$version-$arch.apk" "webview-$version-$arch.apk" "trichrome-library-$version-$arch.apk" >"SHA256SUMS-$arch.txt"
)
ls -l "$dest"
