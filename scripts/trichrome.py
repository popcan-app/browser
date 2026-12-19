import base64
import hashlib
import struct
import sys
import zipfile

ANDROID_NAME = 0x01010003
ANDROID_VERSION = 0x01010519
ANDROID_CERT_DIGEST = 0x01010548
ANDROID_VERSION_CODE = 0x0101021B
ANDROID_VERSION_NAME = 0x0101021C
ANDROID_HAS_CODE = 0x0101000C

LIBRARY_PACKAGE = "org.chromium.trichromelibrary"


def _strings(buf, off):
    count, _, flags, start, _ = struct.unpack_from("<IIIII", buf, off + 8)
    utf8 = flags & 0x100
    base = off + start
    out = []
    for i in range(count):
        p = base + struct.unpack_from("<I", buf, off + 28 + 4 * i)[0]
        if utf8:
            n = buf[p]
            p += 2 if n & 0x80 else 1
            n = buf[p]
            if n & 0x80:
                n = ((n & 0x7F) << 8) | buf[p + 1]
                p += 2
            else:
                p += 1
            out.append(buf[p : p + n].decode("utf-8"))
        else:
            n = struct.unpack_from("<H", buf, p)[0]
            p += 2
            if n & 0x8000:
                n = ((n & 0x7FFF) << 16) | struct.unpack_from("<H", buf, p)[0]
                p += 2
            out.append(buf[p : p + 2 * n].decode("utf-16-le"))
    return out


def parse_manifest(buf):
    kind, header, size = struct.unpack_from("<HHI", buf, 0)
    if kind != 0x0003 or size > len(buf):
        raise ValueError("not a binary XML document")
    strings, ids, elements = [], [], []
    off = header
    while off + 8 <= size:
        kind, header, chunk = struct.unpack_from("<HHI", buf, off)
        if chunk < 8 or off + chunk > size:
            raise ValueError("truncated chunk")
        if kind == 0x0001:
            strings = _strings(buf, off)
        elif kind == 0x0180:
            ids = list(struct.unpack_from(f"<{(chunk - header) // 4}I", buf, off + header))
        elif kind == 0x0102:
            name = struct.unpack_from("<I", buf, off + 20)[0]
            astart, asize, count = struct.unpack_from("<HHH", buf, off + 24)
            attrs = {}
            for i in range(count):
                a = off + header + astart + i * asize
                aname, raw, _, _, dtype, data = struct.unpack_from("<IIHBBI", buf, a + 4)
                key = ids[aname] if aname < len(ids) and ids[aname] else strings[aname]
                if dtype == 0x03:
                    attrs[key] = strings[data]
                elif raw != 0xFFFFFFFF:
                    attrs[key] = strings[raw]
                else:
                    attrs[key] = data
            elements.append((strings[name], attrs))
        off += chunk
    return elements


def manifest_of(apk):
    with zipfile.ZipFile(apk) as z:
        return parse_manifest(z.read("AndroidManifest.xml"))


def first(elements, tag):
    found = [a for t, a in elements if t == tag]
    if len(found) != 1:
        raise AssertionError(f"expected one <{tag}>, found {len(found)}")
    return found[0]


def cert_digest(pem_path):
    with open(pem_path, encoding="ascii") as f:
        body = "".join(line for line in f.read().splitlines() if line and not line.startswith("-----"))
    return hashlib.sha256(base64.b64decode(body)).hexdigest()


def check(chrome, webview, library, version, digest):
    lib = manifest_of(library)
    root = first(lib, "manifest")
    if root.get("package") != LIBRARY_PACKAGE:
        raise AssertionError(f"{library}: package {root.get('package')!r}")
    code = root.get(ANDROID_VERSION_CODE)
    if not isinstance(code, int) or code <= 0:
        raise AssertionError(f"{library}: versionCode {code!r}")
    static = first(lib, "static-library")
    if static.get(ANDROID_NAME) != LIBRARY_PACKAGE or static.get(ANDROID_VERSION) != code:
        raise AssertionError(f"{library}: static-library {static!r} does not match versionCode {code}")
    if first(lib, "application").get(ANDROID_HAS_CODE) not in (0, False):
        raise AssertionError(f"{library}: application must declare hasCode=false")
    with zipfile.ZipFile(library) as z:
        dex = [n for n in z.namelist() if n.endswith(".dex")]
    if dex:
        raise AssertionError(f"{library}: carries dex files {dex}")
    if root.get(ANDROID_VERSION_NAME) != version:
        raise AssertionError(f"{library}: versionName {root.get(ANDROID_VERSION_NAME)!r}, want {version}")
    for apk, package in ((chrome, "org.chromium.chrome"), (webview, "com.android.webview")):
        elements = manifest_of(apk)
        top = first(elements, "manifest")
        if top.get("package") != package:
            raise AssertionError(f"{apk}: package {top.get('package')!r}, want {package}")
        if top.get(ANDROID_VERSION_CODE) != code:
            raise AssertionError(f"{apk}: versionCode {top.get(ANDROID_VERSION_CODE)!r}, want {code}")
        if top.get(ANDROID_VERSION_NAME) != version:
            raise AssertionError(f"{apk}: versionName {top.get(ANDROID_VERSION_NAME)!r}, want {version}")
        uses = first(elements, "uses-static-library")
        want = (LIBRARY_PACKAGE, code, digest)
        got = (uses.get(ANDROID_NAME), uses.get(ANDROID_VERSION), str(uses.get(ANDROID_CERT_DIGEST, "")).replace(":", "").lower())
        if got != want:
            raise AssertionError(f"{apk}: uses-static-library {got}, want {want}")
    return code


if __name__ == "__main__":
    if len(sys.argv) != 6:
        sys.exit("usage: trichrome.py CHROME WEBVIEW LIBRARY VERSION CERT_PEM")
    d = cert_digest(sys.argv[5])
    c = check(sys.argv[1], sys.argv[2], sys.argv[3], sys.argv[4], d)
    print(f"trichrome ok: versionCode {c}, certDigest {d}")
