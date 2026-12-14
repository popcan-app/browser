package main

import (
	"bytes"
	"context"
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
