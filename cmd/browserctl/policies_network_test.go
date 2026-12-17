//go:build network

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/popcan-app/browser/internal/recipe"
)

// TestAndroidPolicySupportLive checks the committed A1 policy names against a live
// Chromium policy-metadata source. The exact source is an open maintainer decision
// (docs/QUESTIONS.md): set POPCAN_POLICY_METADATA_URL to the JSON endpoint. It runs
// only under `make network`, never in the offline gate (TEST-3).
func TestAndroidPolicySupportLive(t *testing.T) {
	src := os.Getenv("POPCAN_POLICY_METADATA_URL")
	if src == "" {
		t.Skip("set POPCAN_POLICY_METADATA_URL to the policy-metadata source (docs/QUESTIONS.md)")
	}
	version := defaultPolicyAndroidVersion
	if v := os.Getenv("POPCAN_POLICY_VERSION"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			t.Fatalf("invalid POPCAN_POLICY_VERSION %q", v)
		}
		version = n
	}
	data, err := fetchPolicyMetadata(context.Background(), src, &http.Client{Timeout: 30 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	meta, err := recipe.ParsePolicyMetadata(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range recipe.CheckAndroidPolicySupport(meta, recipe.A1PolicyNames, version) {
		if !r.Supported {
			t.Errorf("policy %s not Android-supported at v%d: %s", r.Name, version, r.Detail)
		}
	}
}

func fetchPolicyMetadata(ctx context.Context, rawURL string, client *http.Client) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, int64(recipe.MaxPolicyMetadataBytes)+1))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch policy metadata: HTTP %d", resp.StatusCode)
	}
	if len(body) > recipe.MaxPolicyMetadataBytes {
		return nil, errors.New("policy metadata exceeds size limit")
	}
	return body, nil
}
