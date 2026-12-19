package main

import (
	"context"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/popcan-app/browser/internal/recipe"
)

const (
	defaultChromiumTag          = "160.0.8195.60"
	maxUpstreamFile             = 8 << 20
	defaultPolicyAndroidVersion = 160
)

var upstreamBase = "https://chromium.googlesource.com/chromium/src"

var validTagPattern = regexp.MustCompile(`^[0-9]{1,4}\.[0-9]{1,4}\.[0-9]{1,5}\.[0-9]{1,4}$`)

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "browserctl:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out io.Writer) error {
	return runWithInput(ctx, args, os.Stdin, out)
}

func runWithInput(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: browserctl <check-recipe|check-policies|release-tag|verify-upstream> [flags] [repo]")
	}
	switch args[0] {
	case "release-tag":
		fs := flag.NewFlagSet("release-tag", flag.ContinueOnError)
		versionFile := fs.String("version-file", "VERSION", "path to the recipe line file (MAJOR.MINOR)")
		chromium := fs.String("chromium", "", "Chromium version being built")
		arches := fs.String("arches", "x86_64,arm64", "comma-separated architectures the release must carry")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		plan, err := releaseTag(*versionFile, *chromium, *arches, in)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "tag=%s\naction=%s\n", plan.Tag, plan.Action)
		return nil
	case "check-policies":
		fs := flag.NewFlagSet("check-policies", flag.ContinueOnError)
		metaPath := fs.String("metadata", "", "path to a Chromium policy-metadata JSON file")
		version := fs.Int("version", defaultPolicyAndroidVersion, "Chromium milestone to check Android support for")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *metaPath == "" {
			return errors.New("check-policies requires --metadata <path>")
		}
		if *version <= 0 {
			return fmt.Errorf("invalid version %d", *version)
		}
		unsupported, err := checkPolicies(*metaPath, *version)
		if err != nil {
			return err
		}
		if len(unsupported) > 0 {
			for _, r := range unsupported {
				fmt.Fprintf(out, "unsupported: %s (%s)\n", r.Name, r.Detail)
			}
			return fmt.Errorf("%d of %d A1 policies not Android-supported at v%d", len(unsupported), len(recipe.A1PolicyNames), *version)
		}
		fmt.Fprintf(out, "policies ok (%d A1 policies Android-supported at v%d)\n", len(recipe.A1PolicyNames), *version)
		return nil
	case "check-recipe":
		root := "."
		if len(args) > 1 {
			root = args[1]
		}
		files, err := checkRecipe(root)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "recipe ok (%d upstream files patched)\n", len(files))
		return nil
	case "verify-upstream":
		fs := flag.NewFlagSet("verify-upstream", flag.ContinueOnError)
		tag := fs.String("tag", defaultChromiumTag, "Chromium release tag")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if !validTagPattern.MatchString(*tag) {
			return fmt.Errorf("invalid tag %q", *tag)
		}
		root := "."
		if fs.NArg() > 0 {
			root = fs.Arg(0)
		}
		files, err := verifyUpstream(ctx, root, *tag, &http.Client{Timeout: 30 * time.Second})
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "upstream %s: applied %d files cleanly\n", *tag, len(files))
		return nil
	default:
		return fmt.Errorf("unknown subcommand %q", args[0])
	}
}

func releaseTag(versionFile, chromium, arches string, in io.Reader) (recipe.ReleasePlan, error) {
	lineData, err := readBounded(versionFile, recipe.MaxRecipeLineBytes)
	if err != nil {
		return recipe.ReleasePlan{}, err
	}
	line, err := recipe.ParseRecipeLine(lineData)
	if err != nil {
		return recipe.ReleasePlan{}, fmt.Errorf("%s: %w", versionFile, err)
	}
	data, err := io.ReadAll(io.LimitReader(in, int64(recipe.MaxReleasesBytes)+1))
	if err != nil {
		return recipe.ReleasePlan{}, fmt.Errorf("read releases: %w", err)
	}
	releases, err := recipe.ParseReleases(data)
	if err != nil {
		return recipe.ReleasePlan{}, err
	}
	return recipe.PlanRelease(line, chromium, strings.Split(arches, ","), releases)
}

func readBounded(path string, limit int) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return data, nil
}

func checkPolicies(metaPath string, version int) ([]recipe.PolicySupport, error) {
	f, err := os.Open(metaPath)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", metaPath, err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, int64(recipe.MaxPolicyMetadataBytes)+1))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", metaPath, err)
	}
	meta, err := recipe.ParsePolicyMetadata(data)
	if err != nil {
		return nil, err
	}
	var unsupported []recipe.PolicySupport
	for _, r := range recipe.CheckAndroidPolicySupport(meta, recipe.A1PolicyNames, version) {
		if !r.Supported {
			unsupported = append(unsupported, r)
		}
	}
	return unsupported, nil
}

func checkRecipe(root string) ([]string, error) {
	buildPath := filepath.Join(root, "scripts", "build.sh")
	buildData, err := os.ReadFile(buildPath)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", buildPath, err)
	}
	argsGN, err := recipe.ExtractArgsGN(buildData)
	if err != nil {
		return nil, err
	}
	if err := recipe.ValidateArgsGN(argsGN); err != nil {
		return nil, err
	}
	targets, err := recipe.ExtractBuildTargets(buildData)
	if err != nil {
		return nil, err
	}
	if err := recipe.ValidateBuildTargets(targets); err != nil {
		return nil, err
	}
	patches, err := loadPatches(root)
	if err != nil {
		return nil, err
	}
	return recipe.ValidatePatchSet(patches)
}

func loadPatches(root string) ([]recipe.PatchFile, error) {
	matches, err := filepath.Glob(filepath.Join(root, "patches", "*.patch"))
	if err != nil {
		return nil, err
	}
	slices.Sort(matches)
	out := make([]recipe.PatchFile, 0, len(matches))
	for _, m := range matches {
		b, err := os.ReadFile(m)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", m, err)
		}
		out = append(out, recipe.PatchFile{Name: filepath.Base(m), Content: b})
	}
	return out, nil
}

func verifyUpstream(ctx context.Context, root, tag string, client *http.Client) ([]string, error) {
	if _, err := checkRecipe(root); err != nil {
		return nil, err
	}
	patches, err := loadPatches(root)
	if err != nil {
		return nil, err
	}
	files, created, err := recipe.ValidatePatchSetFiles(patches)
	if err != nil {
		return nil, err
	}
	for _, rel := range created {
		status, err := upstreamStatus(ctx, client, tag, rel)
		if err != nil {
			return nil, err
		}
		if status != http.StatusNotFound {
			return nil, fmt.Errorf("%s is created by a patch but upstream %s answers HTTP %d for it", rel, tag, status)
		}
	}
	stage, err := os.MkdirTemp("", "browserctl-upstream-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(stage)

	for _, rel := range files {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, upstreamURL(tag, rel), nil)
		if err != nil {
			return nil, err
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("fetch %s: %w", rel, err)
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxUpstreamFile+1))
		closeErr := resp.Body.Close()
		if readErr != nil {
			return nil, readErr
		}
		if closeErr != nil {
			return nil, closeErr
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("fetch %s: HTTP %d", rel, resp.StatusCode)
		}
		if len(body) > maxUpstreamFile {
			return nil, fmt.Errorf("%s exceeds %d bytes", rel, maxUpstreamFile)
		}
		decoded, err := base64.StdEncoding.DecodeString(string(body))
		if err != nil {
			return nil, fmt.Errorf("decode %s: %w", rel, err)
		}
		dst := filepath.Join(stage, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(dst, decoded, 0o644); err != nil {
			return nil, err
		}
	}

	if out, err := exec.CommandContext(ctx, "git", "-C", stage, "init", "-q").CombinedOutput(); err != nil {
		return nil, fmt.Errorf("git init: %w: %s", err, out)
	}
	for _, p := range patches {
		patchFile := filepath.Join(stage, p.Name)
		if err := os.WriteFile(patchFile, p.Content, 0o600); err != nil {
			return nil, err
		}
		if out, err := exec.CommandContext(ctx, "git", "-C", stage, "apply", "--check", patchFile).CombinedOutput(); err != nil {
			return nil, fmt.Errorf("%s check: %w: %s", p.Name, err, out)
		}
		if out, err := exec.CommandContext(ctx, "git", "-C", stage, "apply", patchFile).CombinedOutput(); err != nil {
			return nil, fmt.Errorf("%s apply: %w: %s", p.Name, err, out)
		}
	}
	return files, nil
}

func upstreamURL(tag, rel string) string {
	return fmt.Sprintf("%s/+/refs/tags/%s/%s?format=TEXT", upstreamBase, tag, rel)
}

func upstreamStatus(ctx context.Context, client *http.Client, tag, rel string) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, upstreamURL(tag, rel), nil)
	if err != nil {
		return 0, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("probe %s: %w", rel, err)
	}
	return resp.StatusCode, resp.Body.Close()
}
