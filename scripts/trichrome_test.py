import base64
import hashlib
import importlib.util
import pathlib
import struct
import tempfile
import unittest
import zipfile

spec = importlib.util.spec_from_file_location("trichrome", pathlib.Path(__file__).with_name("trichrome.py"))
trichrome = importlib.util.module_from_spec(spec)
spec.loader.exec_module(trichrome)

DIGEST = "4871ef537b081d9d6eae6aec353d7eac91df3a75c8485b3a3b6ffa49ce06c334"
RESOURCE_IDS = [
    trichrome.ANDROID_NAME,
    trichrome.ANDROID_VERSION,
    trichrome.ANDROID_CERT_DIGEST,
    trichrome.ANDROID_VERSION_CODE,
    trichrome.ANDROID_VERSION_NAME,
    trichrome.ANDROID_HAS_CODE,
]
RESOURCE_NAMES = ["name", "version", "certDigest", "versionCode", "versionName", "hasCode"]


def axml(elements):
    pool = list(RESOURCE_NAMES)

    def index(s):
        if s not in pool:
            pool.append(s)
        return pool.index(s)

    chunks = []
    for tag, attrs in elements:
        name = index(tag)
        body = b""
        for key, value in attrs:
            key_index = RESOURCE_NAMES.index(key) if key in RESOURCE_NAMES else index(key)
            if isinstance(value, str):
                v = index(value)
                body += struct.pack("<IIIHBBI", 0xFFFFFFFF, key_index, v, 8, 0, 0x03, v)
            elif isinstance(value, bool):
                body += struct.pack("<IIIHBBI", 0xFFFFFFFF, key_index, 0xFFFFFFFF, 8, 0, 0x12, 0xFFFFFFFF if value else 0)
            else:
                body += struct.pack("<IIIHBBI", 0xFFFFFFFF, key_index, 0xFFFFFFFF, 8, 0, 0x10, value)
        ext = struct.pack("<IIHHHHHH", 0xFFFFFFFF, name, 20, 20, len(attrs), 0, 0, 0)
        chunks.append(struct.pack("<HHIII", 0x0102, 16, 16 + len(ext) + len(body), 1, 0xFFFFFFFF) + ext + body)
    data = b""
    offsets = []
    for s in pool:
        offsets.append(len(data))
        data += struct.pack("<H", len(s)) + s.encode("utf-16-le") + b"\0\0"
    data += b"\0" * (-len(data) % 4)
    start = 28 + 4 * len(pool)
    strings = struct.pack("<HHIIIIII", 0x0001, 28, start + len(data), len(pool), 0, 0, start, 0)
    strings += struct.pack(f"<{len(pool)}I", *offsets) + data
    ids = struct.pack("<HHI", 0x0180, 8, 8 + 4 * len(RESOURCE_IDS)) + struct.pack(f"<{len(RESOURCE_IDS)}I", *RESOURCE_IDS)
    body = strings + ids + b"".join(chunks)
    return struct.pack("<HHI", 0x0003, 8, 8 + len(body)) + body


def library(code=819506000, version="160.0.8195.60", has_code=False, static_version=None):
    return [
        ("manifest", [("package", trichrome.LIBRARY_PACKAGE), ("versionCode", code), ("versionName", version)]),
        ("application", [("hasCode", has_code)]),
        ("static-library", [("name", trichrome.LIBRARY_PACKAGE), ("version", static_version or code)]),
    ]


def consumer(package, code=819506000, version="160.0.8195.60", digest=DIGEST, library_name=trichrome.LIBRARY_PACKAGE):
    return [
        ("manifest", [("package", package), ("versionCode", code), ("versionName", version)]),
        ("application", []),
        ("uses-static-library", [("name", library_name), ("version", code), ("certDigest", digest)]),
    ]


class TrichromeCheckTest(unittest.TestCase):
    def setUp(self):
        self.dir = tempfile.TemporaryDirectory()
        self.addCleanup(self.dir.cleanup)

    def apk(self, name, elements, extra=()):
        path = pathlib.Path(self.dir.name, name)
        with zipfile.ZipFile(path, "w") as z:
            z.writestr("AndroidManifest.xml", elements if isinstance(elements, bytes) else axml(elements))
            for entry in extra:
                z.writestr(entry, b"x")
        return str(path)

    def run_check(self, lib=None, chrome=None, webview=None, lib_extra=()):
        return trichrome.check(
            self.apk("chrome.apk", chrome or consumer("org.chromium.chrome")),
            self.apk("webview.apk", webview or consumer("com.android.webview")),
            self.apk("library.apk", library() if lib is None else lib, lib_extra),
            "160.0.8195.60",
            DIGEST,
        )

    def test_matching_set_passes(self):
        self.assertEqual(self.run_check(), 819506000)

    def test_colon_separated_digest_passes(self):
        colons = ":".join(DIGEST[i : i + 2] for i in range(0, 64, 2)).upper()
        self.assertEqual(self.run_check(chrome=consumer("org.chromium.chrome", digest=colons)), 819506000)

    def test_rejects(self):
        cases = {
            "debug certificate": dict(webview=consumer("com.android.webview", digest="32a2fc74d731105859e5a85df16d95f102d85b22099b8064c5d8915c61dad1e0")),
            "version code skew": dict(chrome=consumer("org.chromium.chrome", code=819506001)),
            "version name skew": dict(webview=consumer("com.android.webview", version="160.0.8195.35")),
            "wrong package": dict(chrome=consumer("org.chromium.chrome.beta")),
            "wrong library": dict(chrome=consumer("org.chromium.chrome", library_name="com.example.library")),
            "library with code": dict(lib=library(has_code=True)),
            "library with dex": dict(lib_extra=["classes.dex"]),
            "static version mismatch": dict(lib=library(static_version=1)),
            "library version name": dict(lib=library(version="1.0")),
            "two uses-static-library": dict(webview=consumer("com.android.webview") + consumer("com.android.webview")[2:]),
        }
        for name, kwargs in cases.items():
            with self.subTest(name), self.assertRaises(AssertionError):
                self.run_check(**kwargs)

    def test_malformed_manifest_fails(self):
        good = axml(library())
        for name, data in {
            "empty": b"",
            "not xml": b"PK\x03\x04" + b"\0" * 32,
            "truncated": good[: len(good) // 2],
            "oversized chunk": good[:8] + struct.pack("<HHI", 0x0001, 28, 1 << 30) + good[16:],
        }.items():
            with self.subTest(name), self.assertRaises((ValueError, struct.error, IndexError, UnicodeDecodeError, AssertionError)):
                self.run_check(lib=data)

    def test_cert_digest_reads_pem(self):
        der = b"\x30\x03\x02\x01\x01"



        path = pathlib.Path(self.dir.name, "cert.pem")
        path.write_text("-----BEGIN CERTIFICATE-----\n" + base64.b64encode(der).decode() + "\n-----END CERTIFICATE-----\n")
        self.assertEqual(trichrome.cert_digest(str(path)), hashlib.sha256(der).hexdigest())


if __name__ == "__main__":
    unittest.main()
