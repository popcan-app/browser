package recipe

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestParseRecipeLine(t *testing.T) {
	tests := []struct {
		in   string
		want RecipeLine
		ok   bool
	}{
		{"1.0\n", RecipeLine{1, 0}, true},
		{" 2.13 ", RecipeLine{2, 13}, true},
		{"0.0", RecipeLine{0, 0}, true},
		{"1", RecipeLine{}, false},
		{"1.0.0", RecipeLine{}, false},
		{"v1.0", RecipeLine{}, false},
		{"01.0", RecipeLine{}, false},
		{"1.-1", RecipeLine{}, false},
		{"99999.0", RecipeLine{}, false},
		{"", RecipeLine{}, false},
		{strings.Repeat(" ", MaxRecipeLineBytes) + "1.0", RecipeLine{}, false},
	}
	for _, tt := range tests {
		got, err := ParseRecipeLine([]byte(tt.in))
		if (err == nil) != tt.ok || got != tt.want {
			t.Errorf("ParseRecipeLine(%q) = %v, %v; want %v ok=%v", tt.in, got, err, tt.want, tt.ok)
		}
	}
}

func TestParseReleases(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "releases.json"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseReleases(data)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{
		"160.0.8195.60": {"160.0.8195.60"},
		"160.0.8195.35": {"160.0.8195.35"},
		"v1.0.0":        {"160.0.8195.60"},
		"v1.0.1":        {"160.0.8195.70"},
		"v1.1.0":        nil,
	}
	if len(got) != len(want) {
		t.Fatalf("got %d releases, want %d", len(got), len(want))
	}
	for _, r := range got {
		if !slices.Equal(r.Chromium, want[r.Tag]) {
			t.Errorf("%s: chromium %v, want %v", r.Tag, r.Chromium, want[r.Tag])
		}
	}

	paged, err := ParseReleases([]byte(`[{"tag_name":"v1.0.0","name":"Popcan Chromium and WebView v1.0.0 (Chromium 160.0.8195.60)"}]
[{"tag_name":"v1.0.1","body":"x\nChromium: 160.0.8195.70\r\ny"}]`))
	if err != nil {
		t.Fatal(err)
	}
	if len(paged) != 2 || !slices.Equal(paged[1].Chromium, []string{"160.0.8195.70"}) {
		t.Fatalf("paged parse: %+v", paged)
	}

	for name, in := range map[string]string{
		"empty":      ``,
		"blank":      ` `,
		"object":     `{}`,
		"truncated":  `[{"tag_name":"v1.0.0"`,
		"wrong type": `[{"tag_name":1}]`,
		"trailing":   `[] x`,
	} {
		if _, err := ParseReleases([]byte(in)); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}

	many := "[" + strings.Repeat(`{},`, MaxReleases) + "{}]"
	if _, err := ParseReleases([]byte(many)); err == nil {
		t.Error("expected error above MaxReleases")
	}
	assets := `[{"assets":[` + strings.Repeat(`{"name":"a"},`, MaxReleaseAssets) + `{"name":"a"}]}]`
	if _, err := ParseReleases([]byte(assets)); err == nil {
		t.Error("expected error above MaxReleaseAssets")
	}
}

func TestPlanRelease(t *testing.T) {
	const v60, v70, v80 = "160.0.8195.60", "160.0.8195.70", "160.0.8195.80"
	both := []string{"x86_64", "arm64"}
	full := func(v string) []string {
		return append(append(ReleaseAPKs(v, "x86_64"), "SHA256SUMS-x86_64.txt"), ReleaseAPKs(v, "arm64")...)
	}
	rel := func(tag string, draft bool, v string, assets []string) Release {
		var c []string
		if v != "" {
			c = []string{v}
		}
		return Release{Tag: tag, Draft: draft, Chromium: c, Assets: assets}
	}
	line := RecipeLine{1, 0}
	tests := []struct {
		name     string
		line     RecipeLine
		chromium string
		arches   []string
		releases []Release
		want     ReleasePlan
		err      error
	}{
		{"first release", line, v60, both, nil, ReleasePlan{"v1.0.0", ActionCreate}, nil},
		{"legacy tags ignored", line, v60, both, []Release{rel(v60, false, v60, full(v60)), rel("160.0.8195.35", false, "160.0.8195.35", nil)}, ReleasePlan{"v1.0.0", ActionCreate}, nil},
		{"published same chromium skips", line, v60, both, []Release{rel("v1.0.0", false, v60, full(v60))}, ReleasePlan{"v1.0.0", ActionSkip}, nil},
		{"published subset of arches skips", line, v60, []string{"arm64"}, []Release{rel("v1.0.0", false, v60, full(v60)[4:])}, ReleasePlan{"v1.0.0", ActionSkip}, nil},
		{"published without arch fails", line, v60, both, []Release{rel("v1.0.0", false, v60, full(v60)[:4])}, ReleasePlan{}, ErrReleaseIncomplete},
		{"published without trichrome library fails", line, v60, both, []Release{rel("v1.0.0", false, v60, []string{"chromium-" + v60 + "-x86_64.apk", "webview-" + v60 + "-x86_64.apk", "chromium-" + v60 + "-arm64.apk", "webview-" + v60 + "-arm64.apk"})}, ReleasePlan{}, ErrReleaseIncomplete},
		{"draft same chromium resumes", line, v60, both, []Release{rel("v1.0.0", true, v60, nil)}, ReleasePlan{"v1.0.0", ActionResume}, nil},
		{"new chromium bumps patch", line, v70, both, []Release{rel("v1.0.0", false, v60, full(v60))}, ReleasePlan{"v1.0.1", ActionCreate}, nil},
		{"abandoned draft still counts", line, v80, both, []Release{rel("v1.0.0", false, v60, full(v60)), rel("v1.0.1", true, v70, nil)}, ReleasePlan{"v1.0.2", ActionCreate}, nil},
		{"published beats draft", line, v60, both, []Release{rel("v1.0.0", false, v60, full(v60)), rel("v1.0.3", true, v60, nil)}, ReleasePlan{"v1.0.0", ActionSkip}, nil},
		{"highest draft resumes", line, v60, both, []Release{rel("v1.0.0", true, v60, nil), rel("v1.0.2", true, v60, nil)}, ReleasePlan{"v1.0.2", ActionResume}, nil},
		{"new line restarts patch", RecipeLine{1, 1}, v60, both, []Release{rel("v1.0.0", false, v60, full(v60)), rel("v1.0.7", false, v70, full(v70))}, ReleasePlan{"v1.1.0", ActionCreate}, nil},
		{"other line ignored", line, v60, both, []Release{rel("v1.1.4", false, v60, full(v60)), rel("v2.0.9", true, v60, nil)}, ReleasePlan{"v1.0.0", ActionCreate}, nil},
		{"unknown chromium counts for patch", line, v60, both, []Release{rel("v1.0.5", true, "", nil)}, ReleasePlan{"v1.0.6", ActionCreate}, nil},
		{"malformed tags ignored", line, v60, both, []Release{rel("v1.0.01", false, v70, nil), rel("v1.0.1-rc", false, v70, nil), rel("1.0.4", false, v70, nil), rel("v1.0.999999", false, v70, nil)}, ReleasePlan{"v1.0.0", ActionCreate}, nil},
		{"ambiguous release fails", line, v60, both, []Release{{Tag: "v1.0.0", Chromium: []string{v60, v70}}}, ReleasePlan{}, ErrReleaseAmbiguous},
		{"ambiguous release of another chromium only counts", line, v80, both, []Release{{Tag: "v1.0.0", Chromium: []string{v60, v70}}}, ReleasePlan{"v1.0.1", ActionCreate}, nil},
	}
	for _, tt := range tests {
		got, err := PlanRelease(tt.line, tt.chromium, tt.arches, tt.releases)
		if tt.err != nil {
			if !errors.Is(err, tt.err) {
				t.Errorf("%s: err %v, want %v", tt.name, err, tt.err)
			}
			continue
		}
		if err != nil || got != tt.want {
			t.Errorf("%s: got %+v, %v; want %+v", tt.name, got, err, tt.want)
		}
	}

	if _, err := PlanRelease(line, "160.0.8195", both, nil); err == nil {
		t.Error("expected error on invalid Chromium version")
	}
	if _, err := PlanRelease(line, v60, []string{"riscv64"}, nil); err == nil {
		t.Error("expected error on unsupported arch")
	}
	if _, err := PlanRelease(line, v60, nil, nil); err == nil {
		t.Error("expected error without arches")
	}
	if _, err := PlanRelease(line, v60, both, []Release{rel("v1.0.99999", false, v70, nil)}); err == nil {
		t.Error("expected error when patch numbers run out")
	}
}

func TestReleaseAPKs(t *testing.T) {
	want := []string{"chromium-160.0.8195.60-arm64.apk", "webview-160.0.8195.60-arm64.apk", "trichrome-library-160.0.8195.60-arm64.apk"}
	if got := ReleaseAPKs("160.0.8195.60", "arm64"); !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	r, err := ParseReleases([]byte(`[{"tag_name":"v1.1.0","assets":[{"name":"trichrome-library-160.0.8195.60-x86_64.apk"}]}]`))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r[0].Chromium, []string{"160.0.8195.60"}) {
		t.Fatalf("library asset version not read: %v", r[0].Chromium)
	}
}

func FuzzPlanRelease(f *testing.F) {
	f.Add([]byte(`[{"tag_name":"v1.0.0","name":"Popcan Chromium and WebView v1.0.0 (Chromium 160.0.8195.60)","body":"Chromium: 160.0.8195.60","draft":false,"assets":[{"name":"chromium-160.0.8195.60-x86_64.apk"}]}]`), "160.0.8195.60")
	f.Add([]byte(`[{"tag_name":"v1.0.3","draft":true}][{"tag_name":"160.0.8195.35"}]`), "160.0.8195.70")
	f.Add([]byte(`[]`), "1.2.3.4")
	f.Fuzz(func(t *testing.T, data []byte, chromium string) {
		releases, err := ParseReleases(data)
		if err != nil {
			return
		}
		plan, err := PlanRelease(RecipeLine{1, 0}, chromium, []string{"x86_64", "arm64"}, releases)
		if err != nil {
			return
		}
		if !releaseTagPattern.MatchString(plan.Tag) || !strings.HasPrefix(plan.Tag, "v1.0.") {
			t.Fatalf("plan tag %q outside recipe line", plan.Tag)
		}
		switch plan.Action {
		case ActionCreate, ActionResume, ActionSkip:
		default:
			t.Fatalf("unknown action %q", plan.Action)
		}
	})
}
