package recipe

import (
	"os"
	"path/filepath"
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
enable_pseudolocales = false
safe_browsing_mode = 2
trichrome_library_package = "org.chromium.trichromelibrary"
trichrome_certdigest = "4871ef537b081d9d6eae6aec353d7eac91df3a75c8485b3a3b6ffa49ce06c334"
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

	noPseudo := strings.Replace(string(args), "enable_pseudolocales = false\n", "", 1)
	if err := ValidateArgsGN([]byte(noPseudo)); err == nil {
		t.Fatal("expected ValidateArgsGN to require enable_pseudolocales = false")
	}

	debugKey := strings.Replace(string(args), PopcanCertDigest, "32a2fc74d731105859e5a85df16d95f102d85b22099b8064c5d8915c61dad1e0", 1)
	if err := ValidateArgsGN([]byte(debugKey)); err == nil {
		t.Fatal("expected ValidateArgsGN to reject a certdigest other than the release key")
	}
	noLibrary := strings.Replace(string(args), "trichrome_library_package = \"org.chromium.trichromelibrary\"\n", "", 1)
	if err := ValidateArgsGN([]byte(noLibrary)); err == nil {
		t.Fatal("expected ValidateArgsGN to require the Trichrome library package")
	}
}

func TestExtractBuildTargets(t *testing.T) {
	tests := []struct {
		name   string
		script string
		valid  bool
		fails  bool
	}{
		{"trichrome", "x=1\ntargets=(trichrome_library_64_apk trichrome_chrome_64_apk trichrome_webview_64_apk)\n", true, false},
		{"standalone", "targets=(chrome_public_apk system_webview_64_apk)\n", false, false},
		{"missing library", "targets=(trichrome_chrome_64_apk trichrome_webview_64_apk)\n", false, false},
		{"reordered", "targets=(trichrome_chrome_64_apk trichrome_library_64_apk trichrome_webview_64_apk)\n", false, false},
		{"extra", "targets=(trichrome_library_64_apk trichrome_chrome_64_apk trichrome_webview_64_apk chrome_public_apk)\n", false, false},
		{"none", "echo hi\n", false, true},
		{"twice", "targets=(a)\ntargets=(b)\n", false, true},
		{"unclosed", "targets=(a\nb)\n", false, true},
		{"empty", "", false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ExtractBuildTargets([]byte(tt.script))
			if tt.fails {
				if err == nil {
					t.Fatalf("expected error, got %v", got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := ValidateBuildTargets(got); (err == nil) != tt.valid {
				t.Fatalf("ValidateBuildTargets(%v) = %v, want valid=%v", got, err, tt.valid)
			}
		})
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

func TestValidatePatchSetCreatedFiles(t *testing.T) {
	create := func(name, path string) PatchFile {
		return PatchFile{Name: name, Content: []byte("diff --git a/" + path + " b/" + path + "\nnew file mode 100644\nindex 0000000..1111111\n--- /dev/null\n+++ b/" + path + "\n@@ -0,0 +1,2 @@\n+a\n+b\n")}
	}
	modify := func(name, path string) PatchFile {
		return PatchFile{Name: name, Content: []byte("--- a/" + path + "\n+++ b/" + path + "\n@@ -1 +1 @@\n-a\n+b\n")}
	}
	upstream, created, err := ValidatePatchSetFiles([]PatchFile{modify("01.patch", "net/x.cc"), create("02.patch", "chrome/new.gni"), modify("03.patch", "chrome/new.gni")})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(upstream, []string{"net/x.cc"}) || !slices.Equal(created, []string{"chrome/new.gni"}) {
		t.Fatalf("upstream %v, created %v", upstream, created)
	}

	rejects := map[string][]PatchFile{
		"create twice":          {create("01.patch", "a.gni"), create("02.patch", "a.gni")},
		"create existing":       {modify("01.patch", "a.gni"), create("02.patch", "a.gni")},
		"create traversal":      {create("01.patch", "../a.gni")},
		"create absolute":       {create("01.patch", "/etc/a")},
		"delete":                {{Name: "01.patch", Content: []byte("--- a/x\n+++ /dev/null\n@@ -1 +0,0 @@\n-a\n")}},
		"create from non-null":  {{Name: "01.patch", Content: []byte("--- /dev/zero\n+++ b/x\n@@ -0,0 +1 @@\n+a\n")}},
		"create count mismatch": {{Name: "01.patch", Content: []byte("--- /dev/null\n+++ b/x\n@@ -0,0 +1,3 @@\n+a\n")}},
		"create with old lines": {{Name: "01.patch", Content: []byte("--- /dev/null\n+++ b/x\n@@ -1 +1 @@\n-a\n+a\n")}},
		"create twice in one":   {{Name: "01.patch", Content: []byte("--- /dev/null\n+++ b/x\n@@ -0,0 +1 @@\n+a\n--- /dev/null\n+++ b/x\n@@ -0,0 +1 @@\n+a\n")}},
	}
	for name, set := range rejects {
		if _, _, err := ValidatePatchSetFiles(set); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestParsePolicyMetadataFixture(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "policy_metadata.json"))
	if err != nil {
		t.Fatal(err)
	}
	meta, err := ParsePolicyMetadata(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range A1PolicyNames {
		if _, ok := meta[name]; !ok {
			t.Fatalf("fixture missing A1 policy %q", name)
		}
	}
}

func TestParsePolicyMetadataRejects(t *testing.T) {
	tests := []struct {
		name string
		data []byte
	}{
		{"empty", []byte("")},
		{"nul", []byte("{\"policy_definitions\":[{\"name\":\"A\x00B\"}]}")},
		{"bad json", []byte(`{"policy_definitions": [`)},
		{"empty name", []byte(`{"policy_definitions":[{"name":""}]}`)},
		{"bad name", []byte(`{"policy_definitions":[{"name":"has space"}]}`)},
		{"duplicate", []byte(`{"policy_definitions":[{"name":"Dup"},{"name":"Dup"}]}`)},
		{"negative since", []byte(`{"policy_definitions":[{"name":"P","supported_on":[{"platform":"android","since_version":-3}]}]}`)},
		{"bad version string", []byte(`{"policy_definitions":[{"name":"P","supported_on":[{"platform":"android","since_version":"soon"}]}]}`)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParsePolicyMetadata(tc.data); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}

func TestParsePolicyMetadataTooManyPlatforms(t *testing.T) {
	var b strings.Builder
	b.WriteString(`{"policy_definitions":[{"name":"P","supported_on":[`)
	for i := range MaxPlatformEntries + 1 {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(`{"platform":"android","since_version":1}`)
	}
	b.WriteString(`]}]}`)
	if _, err := ParsePolicyMetadata([]byte(b.String())); err == nil {
		t.Fatal("expected error for oversized platform list")
	}
}

func TestCheckAndroidPolicySupport(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "policy_metadata.json"))
	if err != nil {
		t.Fatal(err)
	}
	meta, err := ParsePolicyMetadata(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range CheckAndroidPolicySupport(meta, A1PolicyNames, 160) {
		if !r.Supported {
			t.Fatalf("A1 policy %q unsupported at v160: %s", r.Name, r.Detail)
		}
	}

	cases := []struct {
		name    string
		meta    map[string]PolicyEntry
		version int
		want    bool
	}{
		{"missing", map[string]PolicyEntry{}, 160, false},
		{"future_on only", map[string]PolicyEntry{"P": {Name: "P", FutureOn: []PolicyPlatform{{Platform: "android"}}}}, 160, false},
		{"desktop only", map[string]PolicyEntry{"P": {Name: "P", SupportedOn: []PolicyPlatform{{Platform: "chrome.win", SinceVersion: 8}}}}, 160, false},
		{"since after", map[string]PolicyEntry{"P": {Name: "P", SupportedOn: []PolicyPlatform{{Platform: "android", SinceVersion: 170}}}}, 160, false},
		{"removed", map[string]PolicyEntry{"P": {Name: "P", SupportedOn: []PolicyPlatform{{Platform: "android", SinceVersion: 70, UntilVersion: 150}}}}, 160, false},
		{"open range", map[string]PolicyEntry{"P": {Name: "P", SupportedOn: []PolicyPlatform{{Platform: "android", SinceVersion: 70}}}}, 160, true},
		{"within range", map[string]PolicyEntry{"P": {Name: "P", SupportedOn: []PolicyPlatform{{Platform: "android", SinceVersion: 70, UntilVersion: 180}}}}, 160, true},
		{"since equals", map[string]PolicyEntry{"P": {Name: "P", SupportedOn: []PolicyPlatform{{Platform: "android", SinceVersion: 160}}}}, 160, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := CheckAndroidPolicySupport(tc.meta, []string{"P"}, tc.version)
			if len(got) != 1 || got[0].Supported != tc.want {
				t.Fatalf("got %+v, want supported=%v", got, tc.want)
			}
		})
	}
}

func FuzzParsePolicyMetadata(f *testing.F) {
	f.Add([]byte(`{"policy_definitions":[{"name":"BrowserSignin","supported_on":[{"platform":"android","since_version":65,"until_version":""}]}]}`))
	f.Add([]byte(`{"policy_definitions":[{"name":"P","future_on":[{"platform":"android"}]}]}`))
	f.Add([]byte(`{}`))
	f.Fuzz(func(_ *testing.T, data []byte) {
		meta, err := ParsePolicyMetadata(data)
		if err == nil {
			_ = CheckAndroidPolicySupport(meta, A1PolicyNames, 160)
		}
	})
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

func FuzzExtractBuildTargets(f *testing.F) {
	f.Add([]byte("targets=(trichrome_library_64_apk trichrome_chrome_64_apk trichrome_webview_64_apk)\n"))
	f.Add([]byte("targets=(\n"))
	f.Fuzz(func(_ *testing.T, data []byte) {
		if targets, err := ExtractBuildTargets(data); err == nil {
			_ = ValidateBuildTargets(targets)
		}
	})
}

func FuzzValidatePatchSet(f *testing.F) {
	f.Add([]byte("--- a/x\n+++ b/x\n@@ -1 +1 @@\n-a\n+b\n"))
	f.Add([]byte("--- /dev/null\n+++ b/x\n@@ -0,0 +1 @@\n+a\n"))
	f.Fuzz(func(_ *testing.T, data []byte) {
		_, _ = ValidatePatchSet([]PatchFile{{Name: "fuzz.patch", Content: data}})
	})
}
