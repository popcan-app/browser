package recipe

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	MaxMetadataBytes = 4 << 20
	MaxArgsGNBytes   = 256 << 10
	MaxPatchBytes    = 2 << 20
	MaxPatchFiles    = 64
)

type BuildMatrixEntry struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	Milestone int    `json:"milestone"`
	Arch      string `json:"arch"`
}

type dashRelease struct {
	Channel   string `json:"channel"`
	Version   string `json:"version"`
	Milestone int    `json:"milestone"`
	Hashes    struct {
		Chromium string `json:"chromium"`
	} `json:"hashes"`
}

type PatchFile struct {
	Name    string
	Content []byte
}

var (
	versionPattern = regexp.MustCompile(`^[0-9]{1,4}\.[0-9]{1,4}\.[0-9]{1,5}\.[0-9]{1,4}$`)
	commitPattern  = regexp.MustCompile(`^[0-9a-f]{40}$`)
	hunkPattern    = regexp.MustCompile(`^@@ -([0-9]+)(?:,([0-9]+))? \+([0-9]+)(?:,([0-9]+))? @@`)
)

var requiredArgsGN = [][2]string{
	{"target_os", `"android"`},
	{"is_debug", "false"},
	{"is_component_build", "false"},
	{"dcheck_always_on", "false"},
	{"symbol_level", "0"},
	{"blink_symbol_level", "0"},
	{"v8_symbol_level", "0"},
	{"exclude_unwind_tables", "true"},
	{"optimize_for_size", "true"},
	{"default_min_sdk_version", "36"},
	{"proprietary_codecs", "true"},
	{"ffmpeg_branding", `"Chrome"`},
	{"enable_hevc_parser_and_hw_decoder", "true"},
	{"enable_dav1d_decoder", "true"},
	{"enable_libaom", "false"},
	{"media_use_openh264", "false"},
	{"rtc_use_h264", "false"},
	{"enable_printing", "false"},
	{"enable_pdf", "false"},
	{"enable_vr", "false"},
	{"enable_arcore", "false"},
	{"enable_openxr", "false"},
	{"enable_cardboard", "false"},
	{"enable_remoting", "false"},
	{"safe_browsing_mode", "0"},
}

func ResolveLatestStable(data []byte, arches []string) ([]BuildMatrixEntry, error) {
	if len(data) == 0 || len(data) > MaxMetadataBytes {
		return nil, fmt.Errorf("releases json size must be between 1 and %d bytes", MaxMetadataBytes)
	}
	if len(arches) == 0 {
		return nil, errors.New("at least one arch is required")
	}
	cleanArches := make([]string, 0, len(arches))
	seenArch := map[string]bool{}
	for _, a := range arches {
		switch a {
		case "x86_64", "arm64":
		default:
			return nil, fmt.Errorf("unsupported arch %q", a)
		}
		if seenArch[a] {
			return nil, fmt.Errorf("duplicate arch %q", a)
		}
		seenArch[a] = true
		cleanArches = append(cleanArches, a)
	}

	var rows []dashRelease
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, fmt.Errorf("decode releases json: %w", err)
	}

	var best *dashRelease
	var bestParts [4]int
	for i := range rows {
		r := &rows[i]
		if r.Channel != "Stable" {
			continue
		}
		parts, ok := parseVersion(r.Version)
		if !ok || r.Milestone <= 0 || !commitPattern.MatchString(r.Hashes.Chromium) {
			continue
		}
		if best == nil || compareVersion(parts, bestParts) > 0 {
			best = r
			bestParts = parts
		}
	}
	if best == nil {
		return nil, errors.New("no valid Android Stable release found")
	}

	out := make([]BuildMatrixEntry, 0, len(cleanArches))
	for _, a := range cleanArches {
		out = append(out, BuildMatrixEntry{
			Version:   best.Version,
			Commit:    best.Hashes.Chromium,
			Milestone: best.Milestone,
			Arch:      a,
		})
	}
	return out, nil
}

func ExtractArgsGN(buildScript []byte) ([]byte, error) {
	if len(buildScript) == 0 || len(buildScript) > MaxArgsGNBytes {
		return nil, fmt.Errorf("build script size must be between 1 and %d bytes", MaxArgsGNBytes)
	}
	const startMarker = "cat >\"$out/args.gn\" <<EOF\n"
	_, rest, ok := bytes.Cut(buildScript, []byte(startMarker))
	if !ok {
		return nil, errors.New("args.gn heredoc missing from build script")
	}
	args, _, closed := bytes.Cut(rest, []byte("\nEOF\n"))
	if closed {
		return args, nil
	}
	if before, isSuffix := bytes.CutSuffix(rest, []byte("\nEOF")); isSuffix {
		return before, nil
	}
	return nil, errors.New("args.gn heredoc unterminated")
}

func ValidateArgsGN(args []byte) error {
	if len(args) == 0 || len(args) > MaxArgsGNBytes {
		return fmt.Errorf("args.gn size must be between 1 and %d bytes", MaxArgsGNBytes)
	}
	if bytes.ContainsRune(args, 0) {
		return errors.New("args.gn contains NUL byte")
	}
	parsed := map[string]string{}
	for raw := range strings.SplitSeq(string(args), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			return fmt.Errorf("malformed args.gn line %q", line)
		}
		key := strings.TrimSpace(k)
		val := strings.TrimSpace(v)
		if key == "" || val == "" {
			return fmt.Errorf("empty key or value in args.gn line %q", line)
		}
		if _, dup := parsed[key]; dup {
			return fmt.Errorf("duplicate args.gn key %q", key)
		}
		parsed[key] = val
	}
	for _, req := range requiredArgsGN {
		got, ok := parsed[req[0]]
		if !ok {
			return fmt.Errorf("missing required args.gn setting %s = %s", req[0], req[1])
		}
		if got != req[1] {
			return fmt.Errorf("args.gn %s = %s, want %s", req[0], got, req[1])
		}
	}
	return nil
}

func ValidatePatchSet(patches []PatchFile) ([]string, error) {
	if len(patches) == 0 {
		return nil, errors.New("patch set is empty")
	}
	if len(patches) > MaxPatchFiles {
		return nil, fmt.Errorf("too many patch files: %d", len(patches))
	}
	seenFiles := map[string]bool{}
	var paths []string
	for _, p := range patches {
		if len(p.Content) == 0 || len(p.Content) > MaxPatchBytes {
			return nil, fmt.Errorf("%s: size must be between 1 and %d bytes", p.Name, MaxPatchBytes)
		}
		if bytes.ContainsRune(p.Content, 0) {
			return nil, fmt.Errorf("%s: contains NUL byte", p.Name)
		}
		touched, err := parseUnifiedDiff(p.Name, p.Content)
		if err != nil {
			return nil, err
		}
		for _, tp := range touched {
			if !seenFiles[tp] {
				seenFiles[tp] = true
				paths = append(paths, tp)
			}
		}
	}
	slices.Sort(paths)
	return paths, nil
}

func parseUnifiedDiff(name string, content []byte) ([]string, error) {
	lines := strings.Split(string(content), "\n")
	var touched []string
	inHunk := false
	oldRem, newRem := 0, 0
	var oldHeaderPath string

	finishHunk := func() error {
		if inHunk && (oldRem != 0 || newRem != 0) {
			return fmt.Errorf("%s: incomplete hunk (remaining old=%d new=%d)", name, oldRem, newRem)
		}
		inHunk = false
		return nil
	}

	for _, line := range lines {
		switch {
		case strings.HasPrefix(line, "diff --git "):
			if err := finishHunk(); err != nil {
				return nil, err
			}
			oldHeaderPath = ""
		case strings.HasPrefix(line, "--- "):
			if err := finishHunk(); err != nil {
				return nil, err
			}
			oldHeaderPath = strings.TrimPrefix(line, "--- ")
		case strings.HasPrefix(line, "+++ "):
			if err := finishHunk(); err != nil {
				return nil, err
			}
			newHeader := strings.TrimPrefix(line, "+++ ")
			p, err := cleanDiffPath(name, oldHeaderPath, newHeader)
			if err != nil {
				return nil, err
			}
			touched = append(touched, p)
		case strings.HasPrefix(line, "@@ "):
			if err := finishHunk(); err != nil {
				return nil, err
			}
			if len(touched) == 0 {
				return nil, fmt.Errorf("%s: hunk before file header", name)
			}
			m := hunkPattern.FindStringSubmatch(line)
			if m == nil {
				return nil, fmt.Errorf("%s: invalid hunk header %q", name, line)
			}
			oldRem = parseHunkCount(m[2])
			newRem = parseHunkCount(m[4])
			inHunk = true
		case inHunk:
			switch {
			case line == `\ No newline at end of file`:
			case strings.HasPrefix(line, "+"):
				newRem--
			case strings.HasPrefix(line, "-"):
				oldRem--
			case strings.HasPrefix(line, " "):
				oldRem--
				newRem--
			case line == "":
				if oldRem > 0 && newRem > 0 {
					oldRem--
					newRem--
				} else {
					if err := finishHunk(); err != nil {
						return nil, err
					}
				}
			default:
				return nil, fmt.Errorf("%s: unexpected line inside hunk %q", name, line)
			}
			if oldRem < 0 || newRem < 0 {
				return nil, fmt.Errorf("%s: hunk line count mismatch", name)
			}
		}
	}
	if err := finishHunk(); err != nil {
		return nil, err
	}
	if len(touched) == 0 {
		return nil, fmt.Errorf("%s: contains no unified diff file headers", name)
	}
	return touched, nil
}

func cleanDiffPath(patchName, oldHeader, newHeader string) (string, error) {
	if !strings.HasPrefix(oldHeader, "a/") || !strings.HasPrefix(newHeader, "b/") {
		return "", fmt.Errorf("%s: file headers must modify existing a/ -> b/ files (%q, %q)", patchName, oldHeader, newHeader)
	}
	aRel := strings.TrimPrefix(oldHeader, "a/")
	bRel := strings.TrimPrefix(newHeader, "b/")
	if aRel != bRel {
		return "", fmt.Errorf("%s: renamed path %q -> %q is not allowed", patchName, aRel, bRel)
	}
	if !cleanRelPath(bRel) {
		return "", fmt.Errorf("%s: unsafe relative path %q", patchName, bRel)
	}
	return bRel, nil
}

func cleanRelPath(p string) bool {
	if p == "" || strings.ContainsAny(p, "\\\x00") || strings.HasPrefix(p, "/") {
		return false
	}
	if path.Clean(p) != p {
		return false
	}
	return p != "." && p != ".." && !strings.HasPrefix(p, "../")
}

func parseHunkCount(raw string) int {
	if raw == "" {
		return 1
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		return -1
	}
	return n
}

func parseVersion(v string) ([4]int, bool) {
	var out [4]int
	if !versionPattern.MatchString(v) {
		return out, false
	}
	parts := strings.Split(v, ".")
	for i := range 4 {
		n, err := strconv.Atoi(parts[i])
		if err != nil {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

func compareVersion(a, b [4]int) int {
	for i := range 4 {
		if a[i] != b[i] {
			if a[i] < b[i] {
				return -1
			}
			return 1
		}
	}
	return 0
}
