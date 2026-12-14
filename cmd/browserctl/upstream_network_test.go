//go:build network

package main

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestVerifyUpstreamTag160(t *testing.T) {
	root := filepath.Join("..", "..")
	var out bytes.Buffer
	if err := run(context.Background(), []string{"verify-upstream", "--tag", "160.0.8195.35", root}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "applied") {
		t.Fatalf("unexpected output: %q", out.String())
	}
}
