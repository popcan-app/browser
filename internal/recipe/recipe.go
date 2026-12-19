package recipe

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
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

	MaxPolicyMetadataBytes = 16 << 20
	MaxPolicies            = 8192
	MaxPolicyNameLen       = 128
	MaxPlatformEntries     = 64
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
	versionPattern    = regexp.MustCompile(`^[0-9]{1,4}\.[0-9]{1,4}\.[0-9]{1,5}\.[0-9]{1,4}$`)
	commitPattern     = regexp.MustCompile(`^[0-9a-f]{40}$`)
	hunkPattern       = regexp.MustCompile(`^@@ -([0-9]+)(?:,([0-9]+))? \+([0-9]+)(?:,([0-9]+))? @@`)
	policyNamePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,127}$`)
)

// A1PolicyNames is the committed set of Chromium policy names Popcan delivers as
// application restrictions for user 0 and clone profiles (BROWSER-PLAN section A1,
// plus the two D4 password-manager policies). The order matches the plan so that
// reports are deterministic (MOD-14). The browser repository carries no policy
// values; those live in the device image. This list exists only so a per-release
// check can catch a policy name that upstream Chromium drops for Android.
var A1PolicyNames = []string{
	"GenAiDefaultSettings",
	"GeminiSettings",
	"AIModeSettings",
	"GenAILocalFoundationalModelSettings",
	"GeminiActOnWebSettings",
	"SearchContentSharingSettings",
	"EditBookmarksEnabled",
	"BrowserSignin",
	"TranslateEnabled",
	"SearchSuggestEnabled",
	"ContextualSearchEnabled",
	"NTPContentSuggestionsEnabled",
	"ShoppingListEnabled",
	"ListenToThisPageEnabled",
	"DnsOverHttpsMode",
	"MetricsReportingEnabled",
	"UrlKeyedAnonymizedDataCollectionEnabled",
	"ThirdPartyPasswordManagersAllowed",
	"PasswordManagerEnabled",
}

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
	{"enable_pseudolocales", "false"},
	{"safe_browsing_mode", "2"},
	{"trichrome_library_package", `"` + TrichromeLibraryPackage + `"`},
	{"trichrome_certdigest", `"` + PopcanCertDigest + `"`},
}

const (
	// TrichromeLibraryPackage is the package of the static shared library the
	// Trichrome Chromium and WebView APKs load their native code from.
	TrichromeLibraryPackage = "org.chromium.trichromelibrary"
	// PopcanCertDigest is the SHA-256 digest of the release signing
	// certificate; uses-static-library pins it at gn gen time.
	PopcanCertDigest = "4871ef537b081d9d6eae6aec353d7eac91df3a75c8485b3a3b6ffa49ce06c334"
)

// BuildTargets are the Ninja targets scripts/build.sh must build, in order.
var BuildTargets = []string{"trichrome_library_64_apk", "trichrome_chrome_64_apk", "trichrome_webview_64_apk"}

func ResolveLatestStable(data []byte, arches []string) ([]BuildMatrixEntry, error) {
	if len(data) == 0 || len(data) > MaxMetadataBytes {
		return nil, fmt.Errorf("releases json size must be between 1 and %d bytes", MaxMetadataBytes)
	}
	cleanArches, err := checkArches(arches)
	if err != nil {
		return nil, err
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

func ExtractBuildTargets(buildScript []byte) ([]string, error) {
	if len(buildScript) == 0 || len(buildScript) > MaxArgsGNBytes {
		return nil, fmt.Errorf("build script size must be between 1 and %d bytes", MaxArgsGNBytes)
	}
	var found []string
	seen := false
	for raw := range strings.SplitSeq(string(buildScript), "\n") {
		line := strings.TrimSpace(raw)
		body, ok := strings.CutPrefix(line, "targets=(")
		if !ok {
			continue
		}
		if seen {
			return nil, errors.New("build script assigns targets more than once")
		}
		seen = true
		list, closed := strings.CutSuffix(body, ")")
		if !closed {
			return nil, errors.New("build script targets list is not closed on its line")
		}
		found = strings.Fields(list)
	}
	if !seen {
		return nil, errors.New("build script has no targets=(...) line")
	}
	return found, nil
}

func ValidateBuildTargets(targets []string) error {
	if !slices.Equal(targets, BuildTargets) {
		return fmt.Errorf("build targets %q, want %q", targets, BuildTargets)
	}
	return nil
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
	upstream, _, err := ValidatePatchSetFiles(patches)
	return upstream, err
}

// ValidatePatchSetFiles returns the sorted upstream files the patches modify
// and the sorted files they create.
func ValidatePatchSetFiles(patches []PatchFile) ([]string, []string, error) {
	if len(patches) == 0 {
		return nil, nil, errors.New("patch set is empty")
	}
	if len(patches) > MaxPatchFiles {
		return nil, nil, fmt.Errorf("too many patch files: %d", len(patches))
	}
	seenFiles := map[string]bool{}
	created := map[string]bool{}
	var paths []string
	for _, p := range patches {
		if len(p.Content) == 0 || len(p.Content) > MaxPatchBytes {
			return nil, nil, fmt.Errorf("%s: size must be between 1 and %d bytes", p.Name, MaxPatchBytes)
		}
		if bytes.ContainsRune(p.Content, 0) {
			return nil, nil, fmt.Errorf("%s: contains NUL byte", p.Name)
		}
		touched, err := parseUnifiedDiff(p.Name, p.Content)
		if err != nil {
			return nil, nil, err
		}
		for _, tp := range touched {
			switch {
			case tp.created && (created[tp.path] || seenFiles[tp.path]):
				return nil, nil, fmt.Errorf("%s: creates %q, which an earlier patch already touches", p.Name, tp.path)
			case tp.created:
				created[tp.path] = true
			case !created[tp.path] && !seenFiles[tp.path]:
				seenFiles[tp.path] = true
				paths = append(paths, tp.path)
			}
		}
	}
	slices.Sort(paths)
	newFiles := slices.Sorted(maps.Keys(created))
	return paths, newFiles, nil
}

// policyVersion is a Chromium milestone in policy metadata. Upstream encodes it as
// a JSON number, a decimal string, or an empty string / null meaning "open" (0).
type policyVersion int

func (v *policyVersion) UnmarshalJSON(b []byte) error {
	s := strings.Trim(strings.TrimSpace(string(b)), `"`)
	if s == "" || s == "null" {
		*v = 0
		return nil
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return fmt.Errorf("invalid policy version %q", s)
	}
	if n < 0 {
		return fmt.Errorf("negative policy version %d", n)
	}
	*v = policyVersion(n)
	return nil
}

// PolicyPlatform is one platform support range of a policy.
type PolicyPlatform struct {
	Platform     string        `json:"platform"`
	SinceVersion policyVersion `json:"since_version"`
	UntilVersion policyVersion `json:"until_version"`
}

// PolicyEntry is one Chromium policy's support metadata. Fields beyond these
// (caption, description, schema, ...) are ignored.
type PolicyEntry struct {
	Name        string           `json:"name"`
	SupportedOn []PolicyPlatform `json:"supported_on"`
	FutureOn    []PolicyPlatform `json:"future_on"`
}

type policyMetadataDoc struct {
	PolicyDefinitions []PolicyEntry `json:"policy_definitions"`
}

// PolicySupport is the result of checking one policy name for Android support.
type PolicySupport struct {
	Name      string
	Supported bool
	Detail    string
}

// ParsePolicyMetadata decodes untrusted Chromium policy metadata (SEC-2) into a
// name-keyed map. Input is a bounded byte slice; counts and name lengths are
// capped; duplicate names are rejected. It never panics on malformed input.
func ParsePolicyMetadata(data []byte) (map[string]PolicyEntry, error) {
	if len(data) == 0 || len(data) > MaxPolicyMetadataBytes {
		return nil, fmt.Errorf("policy metadata size must be between 1 and %d bytes", MaxPolicyMetadataBytes)
	}
	if bytes.ContainsRune(data, 0) {
		return nil, errors.New("policy metadata contains NUL byte")
	}
	var doc policyMetadataDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("decode policy metadata: %w", err)
	}
	if len(doc.PolicyDefinitions) > MaxPolicies {
		return nil, fmt.Errorf("too many policies: %d", len(doc.PolicyDefinitions))
	}
	out := make(map[string]PolicyEntry, len(doc.PolicyDefinitions))
	for _, p := range doc.PolicyDefinitions {
		if !policyNamePattern.MatchString(p.Name) {
			return nil, fmt.Errorf("invalid policy name (length %d)", len(p.Name))
		}
		if len(p.SupportedOn) > MaxPlatformEntries || len(p.FutureOn) > MaxPlatformEntries {
			return nil, fmt.Errorf("policy %q has too many platform entries", p.Name)
		}
		if _, dup := out[p.Name]; dup {
			return nil, fmt.Errorf("duplicate policy %q", p.Name)
		}
		out[p.Name] = p
	}
	return out, nil
}

// CheckAndroidPolicySupport reports, for each name in order, whether the policy is
// supported on Android at the given Chromium milestone. A policy listed for Android
// only under future_on is reported as not yet supported (MOD-14, deterministic).
func CheckAndroidPolicySupport(meta map[string]PolicyEntry, names []string, version int) []PolicySupport {
	out := make([]PolicySupport, 0, len(names))
	for _, name := range names {
		out = append(out, androidPolicySupport(meta, name, version))
	}
	return out
}

func androidPolicySupport(meta map[string]PolicyEntry, name string, version int) PolicySupport {
	entry, ok := meta[name]
	if !ok {
		return PolicySupport{Name: name, Detail: "absent from policy metadata"}
	}
	sawAndroid := false
	for _, p := range entry.SupportedOn {
		if p.Platform != "android" {
			continue
		}
		sawAndroid = true
		since, until := int(p.SinceVersion), int(p.UntilVersion)
		if version >= since && (until == 0 || version <= until) {
			return PolicySupport{Name: name, Supported: true, Detail: "supported on android"}
		}
	}
	if sawAndroid {
		return PolicySupport{Name: name, Detail: fmt.Sprintf("android support does not cover v%d", version)}
	}
	for _, p := range entry.FutureOn {
		if p.Platform == "android" {
			return PolicySupport{Name: name, Detail: "android listed only in future_on"}
		}
	}
	return PolicySupport{Name: name, Detail: "not supported on android"}
}

type touchedFile struct {
	path    string
	created bool
}

func parseUnifiedDiff(name string, content []byte) ([]touchedFile, error) {
	lines := strings.Split(string(content), "\n")
	var touched []touchedFile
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
			p, created, err := cleanDiffPath(name, oldHeaderPath, newHeader)
			if err != nil {
				return nil, err
			}
			if created && slices.ContainsFunc(touched, func(t touchedFile) bool { return t.path == p }) {
				return nil, fmt.Errorf("%s: creates %q twice", name, p)
			}
			touched = append(touched, touchedFile{path: p, created: created})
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
			if touched[len(touched)-1].created && (m[1] != "0" || oldRem != 0) {
				return nil, fmt.Errorf("%s: hunk of a created file must start at -0,0", name)
			}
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

func cleanDiffPath(patchName, oldHeader, newHeader string) (string, bool, error) {
	created := oldHeader == "/dev/null"
	if (!created && !strings.HasPrefix(oldHeader, "a/")) || !strings.HasPrefix(newHeader, "b/") {
		return "", false, fmt.Errorf("%s: file headers must modify a/ -> b/ or create /dev/null -> b/ files (%q, %q)", patchName, oldHeader, newHeader)
	}
	bRel := strings.TrimPrefix(newHeader, "b/")
	if aRel := strings.TrimPrefix(oldHeader, "a/"); !created && aRel != bRel {
		return "", false, fmt.Errorf("%s: renamed path %q -> %q is not allowed", patchName, aRel, bRel)
	}
	if !cleanRelPath(bRel) {
		return "", false, fmt.Errorf("%s: unsafe relative path %q", patchName, bRel)
	}
	return bRel, created, nil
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
