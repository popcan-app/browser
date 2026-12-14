package recipe

import (
	"slices"
	"strings"
	"testing"
)

func TestResolveLatestStable(t *testing.T) {
	raw := []byte(`[
		{"channel":"Beta","version":"161.0.8200.1","milestone":161,"hashes":{"chromium":"1111111111111111111111111111111111111111"}},
		{"channel":"Stable","version":"159.0.8154.80","milestone":159,"hashes":{"chromium":"2222222222222222222222222222222222222222"}},
		{"channel":"Stable","version":"160.0.8195.35","milestone":160,"hashes":{"chromium":"a0dd112bd0c97c7a7e6a330c33856bd93c33c089"}}
	]`)
	got, err := ResolveLatestStable(raw, []string{"x86_64", "arm64"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Version != "160.0.8195.35" || got[1].Arch != "arm64" {
		t.Fatalf("unexpected resolve result: %+v", got)
	}

	if _, err := ResolveLatestStable([]byte(`[{"channel":"Beta","version":"161.0.0.1","milestone":161,"hashes":{"chromium":"a0dd112bd0c97c7a7e6a330c33856bd93c33c089"}}]`), []string{"arm64"}); err == nil {
		t.Fatal("expected error when no Stable release exists")
	}
	if _, err := ResolveLatestStable(raw, []string{"riscv64"}); err == nil {
		t.Fatal("expected error on unsupported arch")
	}
}

func TestExtractAndValidateArgsGN(t *testing.T) {
	script := []byte(`#!/usr/bin/env bash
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
safe_browsing_mode = 0
EOF
`)
	args, err := ExtractArgsGN(script)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateArgsGN(args); err != nil {
		t.Fatal(err)
	}

	bad := strings.Replace(string(args), "enable_dav1d_decoder = true", "enable_dav1d_decoder = false", 1)
	if err := ValidateArgsGN([]byte(bad)); err == nil {
		t.Fatal("expected ValidateArgsGN to reject disabled dav1d decoder")
	}
}

func TestValidatePatchSet(t *testing.T) {
	good := PatchFile{
		Name: "01-good.patch",
		Content: []byte(`diff --git a/net/x.cc b/net/x.cc
--- a/net/x.cc
+++ b/net/x.cc
@@ -1,2 +1,3 @@
 int a = 1;
+int b = 2;
 int c = 3;
`),
	}
	paths, err := ValidatePatchSet([]PatchFile{good})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(paths, []string{"net/x.cc"}) {
		t.Fatalf("unexpected paths: %v", paths)
	}

	traversal := PatchFile{
		Name: "02-bad.patch",
		Content: []byte(`diff --git a/../etc/passwd b/../etc/passwd
--- a/../etc/passwd
+++ b/../etc/passwd
@@ -1 +1 @@
-a
+b
`),
	}
	if _, err := ValidatePatchSet([]PatchFile{traversal}); err == nil {
		t.Fatal("expected traversal patch to fail")
	}
}

func FuzzResolveLatestStable(f *testing.F) {
	f.Add([]byte(`[{"channel":"Stable","version":"160.0.8195.35","milestone":160,"hashes":{"chromium":"a0dd112bd0c97c7a7e6a330c33856bd93c33c089"}}]`))
	f.Add([]byte(`[]`))
	f.Fuzz(func(_ *testing.T, data []byte) {
		_, _ = ResolveLatestStable(data, []string{"x86_64", "arm64"})
	})
}

func FuzzValidateArgsGN(f *testing.F) {
	f.Add([]byte("target_os = \"android\"\n"))
	f.Add([]byte("# comment\nbadline"))
	f.Fuzz(func(_ *testing.T, data []byte) {
		_ = ValidateArgsGN(data)
	})
}

func FuzzValidatePatchSet(f *testing.F) {
	f.Add([]byte("--- a/x\n+++ b/x\n@@ -1 +1 @@\n-a\n+b\n"))
	f.Fuzz(func(_ *testing.T, data []byte) {
		_, _ = ValidatePatchSet([]PatchFile{{Name: "fuzz.patch", Content: data}})
	})
}
