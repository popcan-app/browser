package main

import (
	"bytes"
	"context"
	"path/filepath"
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
}
