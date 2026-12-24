#!/usr/bin/env bash
# Signs the APKs that collect.sh handed over and refuses any signer but the pinned certificate.
#   scripts/package.sh <version> <arch> <directory of unsigned APKs> <output directory>
set -euo pipefail
export LC_ALL=C

version=${1:?version}
arch=${2:?arch}
unsigned=${3:?directory of unsigned APKs}
dest=${4:?output directory}
cert_sha256=4871ef537b081d9d6eae6aec353d7eac91df3a75c8485b3a3b6ffa49ce06c334
key=${POPCAN_SIGNING_KEY_PK8_B64:-}
cert=${POPCAN_SIGNING_CERT_PEM_B64:-}
unset POPCAN_SIGNING_KEY_PK8_B64 POPCAN_SIGNING_CERT_PEM_B64

case $arch in
  x86_64) abi=x86_64 ;;
  arm64) abi=arm64-v8a ;;
  *) echo "package: unknown arch $arch" >&2; exit 2 ;;
esac
if [[ -z $key || -z $cert ]]; then
  echo "package: POPCAN_SIGNING_KEY_PK8_B64 and POPCAN_SIGNING_CERT_PEM_B64 must be set: unsigned packages are never released" >&2
  exit 1
fi

chromium=chromium-$version-$arch.apk
webview=webview-$version-$arch.apk
[[ $(awk '{ print $2 }' "$unsigned/UNSIGNED-$arch.txt") == "$chromium"$'\n'"$webview" ]] || { echo "package: UNSIGNED-$arch.txt does not list exactly $chromium and $webview" >&2; exit 1; }
(cd "$unsigned" && sha256sum --check --strict "UNSIGNED-$arch.txt")

tools=$(find "${ANDROID_HOME:?}/build-tools" -name apksigner -type f | sort -V | tail -1)
[[ -n $tools ]] || { echo "package: no build-tools under $ANDROID_HOME" >&2; exit 1; }
tools=$(dirname "$tools")

umask 077
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
python3 -I - "$unsigned/$chromium" "$work/stripped.apk" "$abi" <<'PY'
import sys, zipfile
apk, stripped, abi = sys.argv[1:4]
keep = {"libchrome.so", "libchromium_android_linker.so", "libcrashpad_handler_trampoline.so"}
drop = {"libimpress_api_jni.so", "libandroidx.xr.arcore.openxr.so", "libandroidx.xr.runtime.openxr.so", "libarcore_sdk_c.so", "libarcore_sdk_jni.so"}
src = zipfile.ZipFile(apk)
libs = {i.filename.rsplit("/", 1)[1] for i in src.infolist() if i.filename.startswith(f"lib/{abi}/")}
if libs - keep - drop:
    sys.exit(f"{apk}: unknown native libraries {sorted(libs - keep - drop)}")
if drop - libs:
    sys.exit(f"{apk}: expected XR libraries missing {sorted(drop - libs)}")
if keep - libs:
    sys.exit(f"{apk}: required libraries missing {sorted(keep - libs)}")
with zipfile.ZipFile(stripped, "w") as out:
    for i in src.infolist():
        if i.filename.startswith(f"lib/{abi}/") and i.filename.rsplit("/", 1)[1] in drop:
            continue
        out.writestr(i, src.read(i), compress_type=i.compress_type)
PY
"$tools/zipalign" -p -f 4 "$work/stripped.apk" "$work/$chromium"
"$tools/zipalign" -p -f 4 "$unsigned/$webview" "$work/$webview"

for spec in "$chromium org.chromium.chrome" "$webview com.android.webview"; do
  read -r f package <<<"$spec"
  python3 -I - "$work/$f" "$abi" <<'PY'
import sys, zipfile
apk, abi = sys.argv[1], sys.argv[2]
libs = [i for i in zipfile.ZipFile(apk).infolist() if i.filename.startswith("lib/") and i.filename.endswith(".so")]
if not libs:
    sys.exit(f"{apk}: no native libraries")
for i in libs:
    if i.filename.split("/")[1] != abi:
        sys.exit(f"{apk}: unexpected abi in {i.filename}")
    if i.compress_type != zipfile.ZIP_STORED:
        sys.exit(f"{apk}: {i.filename} must be uncompressed")
PY
  found=$("$tools/aapt2" dump packagename "$work/$f")
  [[ $found == "$package" ]] || { echo "package: $f is $found, not $package" >&2; exit 1; }
done

mkdir "$work/key"
printf '%s' "$key" | base64 -d >"$work/key/key.pk8"
printf '%s' "$cert" | base64 -d >"$work/key/cert.pem"
for f in "$chromium" "$webview"; do
  "$tools/apksigner" sign --v2-signing-enabled true --v3-signing-enabled true --v4-signing-enabled false \
    --key "$work/key/key.pk8" --cert "$work/key/cert.pem" "$work/$f"
done
rm -r "$work/key"

umask 022
mkdir -p "$dest"
for f in "$chromium" "$webview"; do
  signers=$("$tools/apksigner" verify --print-certs "$work/$f")
  found=$(sed -n 's/^.*certificate SHA-256 digest: //p' <<<"$signers" | sort -u)
  [[ $found == "$cert_sha256" ]] || { echo "package: the signer of $f is ${found:-unknown}, not the Popcan release certificate" >&2; exit 1; }
  install -m 0644 "$work/$f" "$dest/$f"
done
cd "$dest"
sha256sum "$chromium" "$webview" >"SHA256SUMS-$arch.txt"
