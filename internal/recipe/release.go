package recipe

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	MaxRecipeLineBytes = 64
	MaxReleasesBytes   = 32 << 20
	MaxReleases        = 4096
	MaxReleaseAssets   = 1000
	MaxReleasePatch    = 99999
)

type RecipeLine struct {
	Major int
	Minor int
}

func (l RecipeLine) String() string {
	return fmt.Sprintf("%d.%d", l.Major, l.Minor)
}

type Release struct {
	Tag      string
	Draft    bool
	Chromium []string
	Assets   []string
}

type ReleaseAction string

const (
	ActionCreate ReleaseAction = "create"
	ActionResume ReleaseAction = "resume"
	ActionSkip   ReleaseAction = "skip"
)

type ReleasePlan struct {
	Tag    string
	Action ReleaseAction
}

var (
	ErrReleaseIncomplete = errors.New("release is published and immutable without every expected APK")
	ErrReleaseAmbiguous  = errors.New("release names more than one Chromium version")
)

var (
	recipeLinePattern  = regexp.MustCompile(`^(0|[1-9][0-9]{0,3})\.(0|[1-9][0-9]{0,3})$`)
	releaseTagPattern  = regexp.MustCompile(`^v(0|[1-9][0-9]{0,3})\.(0|[1-9][0-9]{0,3})\.(0|[1-9][0-9]{0,4})$`)
	releaseNamePattern = regexp.MustCompile(`\(Chromium ([0-9]{1,4}\.[0-9]{1,4}\.[0-9]{1,5}\.[0-9]{1,4})\)$`)
	releaseNotePattern = regexp.MustCompile(`(?m)^Chromium: ([0-9]{1,4}\.[0-9]{1,4}\.[0-9]{1,5}\.[0-9]{1,4})\r?$`)
	releaseAssetRegexp = regexp.MustCompile(`^(?:chromium|webview|trichrome-library)-([0-9]{1,4}\.[0-9]{1,4}\.[0-9]{1,5}\.[0-9]{1,4})-(?:x86_64|arm64)\.apk$`)
)

func ParseRecipeLine(data []byte) (RecipeLine, error) {
	if len(data) == 0 || len(data) > MaxRecipeLineBytes {
		return RecipeLine{}, fmt.Errorf("recipe line size must be between 1 and %d bytes", MaxRecipeLineBytes)
	}
	m := recipeLinePattern.FindStringSubmatch(strings.TrimSpace(string(data)))
	if m == nil {
		return RecipeLine{}, errors.New("recipe line must be MAJOR.MINOR")
	}
	major, _ := strconv.Atoi(m[1])
	minor, _ := strconv.Atoi(m[2])
	return RecipeLine{Major: major, Minor: minor}, nil
}

func ReleaseTag(line RecipeLine, patch int) string {
	return fmt.Sprintf("v%d.%d.%d", line.Major, line.Minor, patch)
}

type apiRelease struct {
	TagName string `json:"tag_name"`
	Name    string `json:"name"`
	Body    string `json:"body"`
	Draft   bool   `json:"draft"`
	Assets  []struct {
		Name string `json:"name"`
	} `json:"assets"`
}

func ParseReleases(data []byte) ([]Release, error) {
	if len(data) == 0 || len(data) > MaxReleasesBytes {
		return nil, fmt.Errorf("releases json size must be between 1 and %d bytes", MaxReleasesBytes)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	var out []Release
	pages := 0
	for {
		var page []apiRelease
		err := dec.Decode(&page)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("decode releases json: %w", err)
		}
		pages++
		if len(out)+len(page) > MaxReleases {
			return nil, fmt.Errorf("more than %d releases", MaxReleases)
		}
		for i := range page {
			r, err := convertRelease(&page[i])
			if err != nil {
				return nil, err
			}
			out = append(out, r)
		}
	}
	if pages == 0 {
		return nil, errors.New("releases json holds no array")
	}
	return out, nil
}

func convertRelease(a *apiRelease) (Release, error) {
	if len(a.Assets) > MaxReleaseAssets {
		return Release{}, fmt.Errorf("release has more than %d assets", MaxReleaseAssets)
	}
	r := Release{Tag: a.TagName, Draft: a.Draft, Assets: make([]string, 0, len(a.Assets))}
	var found []string
	if m := releaseNamePattern.FindStringSubmatch(a.Name); m != nil {
		found = append(found, m[1])
	}
	for _, m := range releaseNotePattern.FindAllStringSubmatch(a.Body, 8) {
		found = append(found, m[1])
	}
	for _, as := range a.Assets {
		r.Assets = append(r.Assets, as.Name)
		if m := releaseAssetRegexp.FindStringSubmatch(as.Name); m != nil {
			found = append(found, m[1])
		}
	}
	slices.Sort(found)
	r.Chromium = slices.Compact(found)
	return r, nil
}

func PlanRelease(line RecipeLine, chromium string, arches []string, releases []Release) (ReleasePlan, error) {
	if !versionPattern.MatchString(chromium) {
		return ReleasePlan{}, errors.New("invalid Chromium version")
	}
	cleanArches, err := checkArches(arches)
	if err != nil {
		return ReleasePlan{}, err
	}
	maxPatch := -1
	published, draft := -1, -1
	for i := range releases {
		r := &releases[i]
		patch, ok := releasePatch(line, r.Tag)
		if !ok {
			continue
		}
		maxPatch = max(maxPatch, patch)
		if !slices.Contains(r.Chromium, chromium) {
			continue
		}
		if len(r.Chromium) > 1 {
			return ReleasePlan{}, fmt.Errorf("%s: %w", r.Tag, ErrReleaseAmbiguous)
		}
		if r.Draft {
			draft = max(draft, patch)
		} else {
			published = max(published, patch)
		}
	}
	if published >= 0 {
		tag := ReleaseTag(line, published)
		if !releaseComplete(releases, tag, chromium, cleanArches) {
			return ReleasePlan{}, fmt.Errorf("%s: %w", tag, ErrReleaseIncomplete)
		}
		return ReleasePlan{Tag: tag, Action: ActionSkip}, nil
	}
	if draft >= 0 {
		return ReleasePlan{Tag: ReleaseTag(line, draft), Action: ActionResume}, nil
	}
	if maxPatch >= MaxReleasePatch {
		return ReleasePlan{}, fmt.Errorf("recipe line %s has no patch number left", line)
	}
	return ReleasePlan{Tag: ReleaseTag(line, maxPatch+1), Action: ActionCreate}, nil
}

func releasePatch(line RecipeLine, tag string) (int, bool) {
	m := releaseTagPattern.FindStringSubmatch(tag)
	if m == nil || m[1] != strconv.Itoa(line.Major) || m[2] != strconv.Itoa(line.Minor) {
		return 0, false
	}
	patch, err := strconv.Atoi(m[3])
	return patch, err == nil
}

// ReleaseAPKs lists the APK assets a release carries for one Chromium version
// and architecture.
func ReleaseAPKs(chromium, arch string) []string {
	out := make([]string, 0, len(releaseAPKKinds))
	for _, kind := range releaseAPKKinds {
		out = append(out, kind+"-"+chromium+"-"+arch+".apk")
	}
	return out
}

var releaseAPKKinds = []string{"chromium", "webview", "trichrome-library"}

func releaseComplete(releases []Release, tag, chromium string, arches []string) bool {
	for i := range releases {
		r := &releases[i]
		if r.Tag != tag || r.Draft {
			continue
		}
		complete := true
		for _, a := range arches {
			for _, name := range ReleaseAPKs(chromium, a) {
				if !slices.Contains(r.Assets, name) {
					complete = false
				}
			}
		}
		if complete {
			return true
		}
	}
	return false
}

func checkArches(arches []string) ([]string, error) {
	if len(arches) == 0 {
		return nil, errors.New("at least one arch is required")
	}
	out := make([]string, 0, len(arches))
	for _, a := range arches {
		switch a {
		case "x86_64", "arm64":
		default:
			return nil, fmt.Errorf("unsupported arch %q", a)
		}
		if slices.Contains(out, a) {
			return nil, fmt.Errorf("duplicate arch %q", a)
		}
		out = append(out, a)
	}
	return out, nil
}
