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
	const want = "components/safe_browsing/core/browser/web_ui/web_ui_info_singleton.h"
	if !slices.Contains(files, want) {
		t.Fatalf("patched files %v missing %q", files, want)
	}
}
