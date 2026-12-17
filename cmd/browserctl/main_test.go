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
