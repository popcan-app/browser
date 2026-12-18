package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestCheckRecipe(t *testing.T) {
	root := filepath.Join("..", "..")
	var out bytes.Buffer
	if err := run(context.Background(), []string{"check-recipe", root}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "recipe ok") {
		t.Fatalf("unexpected output: %q", out.String())
	}

	files, err := checkRecipe(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"android_webview/browser/aw_devtools_server.cc",
		"components/network_session_configurator/browser/network_session_configurator.cc",
		"components/viz/service/frame_sinks/external_begin_frame_source_android.cc",
		"chrome/browser/profiles/profile_manager_android.cc",
		"net/android/java/src/org/chromium/net/X509Util.java",
		"skia/BUILD.gn",
	} {
		if !slices.Contains(files, want) {
			t.Fatalf("patched files %v missing %q", files, want)
		}
	}
}

func TestCheckPolicies(t *testing.T) {
	fixture := filepath.Join("..", "..", "internal", "recipe", "testdata", "policy_metadata.json")
	var out bytes.Buffer
	if err := run(context.Background(), []string{"check-policies", "--metadata", fixture}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "policies ok") {
		t.Fatalf("unexpected output: %q", out.String())
	}

	bad := filepath.Join(t.TempDir(), "meta.json")
	if err := os.WriteFile(bad, []byte(`{"policy_definitions":[{"name":"BrowserSignin","future_on":[{"platform":"android"}]}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var out2 bytes.Buffer
	if err := run(context.Background(), []string{"check-policies", "--metadata", bad}, &out2); err == nil {
		t.Fatal("expected error when an A1 policy is unsupported on Android")
	}
	if !strings.Contains(out2.String(), "unsupported: BrowserSignin") {
		t.Fatalf("expected unsupported report, got: %q", out2.String())
	}
}

func TestReleaseTag(t *testing.T) {
	dir := t.TempDir()
	versionFile := filepath.Join(dir, "VERSION")
	if err := os.WriteFile(versionFile, []byte("1.0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fixture, err := os.ReadFile(filepath.Join("..", "..", "internal", "recipe", "testdata", "releases.json"))
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		chromium string
		arches   string
		want     string
		fails    bool
	}{
		{"160.0.8195.60", "x86_64,arm64", "tag=v1.0.0\naction=skip\n", false},
		{"160.0.8195.70", "x86_64,arm64", "tag=v1.0.1\naction=resume\n", false},
		{"160.0.8195.80", "x86_64,arm64", "tag=v1.0.2\naction=create\n", false},
		{"160.0.8195.80", "x86_64,", "", true},
		{"latest", "x86_64,arm64", "", true},
	}
	for _, tt := range tests {
		var out bytes.Buffer
		err := runWithInput(context.Background(), []string{"release-tag", "--version-file", versionFile, "--chromium", tt.chromium, "--arches", tt.arches}, bytes.NewReader(fixture), &out)
		if tt.fails {
			if err == nil {
				t.Errorf("%s %s: expected error", tt.chromium, tt.arches)
			}
			continue
		}
		if err != nil || out.String() != tt.want {
			t.Errorf("%s: got %q, %v; want %q", tt.chromium, out.String(), err, tt.want)
		}
	}

	var out bytes.Buffer
	if err := runWithInput(context.Background(), []string{"release-tag", "--version-file", filepath.Join("..", "..", "VERSION"), "--chromium", "160.0.8195.60"}, strings.NewReader("[]"), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.String(), "tag=v") || !strings.HasSuffix(out.String(), ".0\naction=create\n") {
		t.Fatalf("repository VERSION: got %q", out.String())
	}

	bad := filepath.Join(dir, "BAD")
	if err := os.WriteFile(bad, []byte("1.0.0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := runWithInput(context.Background(), []string{"release-tag", "--version-file", bad, "--chromium", "160.0.8195.60"}, strings.NewReader("[]"), &out); err == nil {
		t.Fatal("expected error on malformed VERSION")
	}
}
