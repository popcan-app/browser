package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const releaseCert = "4871ef537b081d9d6eae6aec353d7eac91df3a75c8485b3a3b6ffa49ce06c334"

var (
	jobHeader = regexp.MustCompile(`(?m)^  ([a-z0-9-]+):$`)
	chromeLib = []string{
		"libchrome.so", "libchromium_android_linker.so", "libcrashpad_handler_trampoline.so",
		"libimpress_api_jni.so", "libandroidx.xr.arcore.openxr.so", "libandroidx.xr.runtime.openxr.so", "libarcore_sdk_c.so", "libarcore_sdk_jni.so",
	}
)

func workflowJobs(t *testing.T, name string) map[string]string {
	t.Helper()
	src, err := os.ReadFile(filepath.Join("../../.github/workflows", name))
	if err != nil {
		t.Fatal(err)
	}
	_, body, ok := strings.Cut(string(src), "\njobs:\n")
	if !ok {
		t.Fatalf("%s has no jobs", name)
	}
	jobs := make(map[string]string)
	at := jobHeader.FindAllStringSubmatchIndex(body, -1)
	for i, m := range at {
		end := len(body)
		if i+1 < len(at) {
			end = at[i+1][0]
		}
		jobs[body[m[2]:m[3]]] = body[m[1]:end]
	}
	return jobs
}

func TestTheChromiumBuildSeesOnlyTheCacheKey(t *testing.T) {
	t.Parallel()
	secret := regexp.MustCompile(`secrets\.(\w+)`)
	building := map[string]string{"build.yml build": workflowJobs(t, "build.yml")["build"], "stage.yml build": workflowJobs(t, "stage.yml")["build"]}
	for name, job := range workflowJobs(t, "chain.yml") {
		building["chain.yml "+name] = job
	}
	if len(building) != 14 {
		t.Errorf("%d building jobs, want 14", len(building))
	}
	for name, job := range building {
		if job == "" {
			t.Errorf("%s is missing", name)
		}
		for _, banned := range []string{"secrets: inherit", "github.token", ": write", "environment:", "actions/cache"} {
			if strings.Contains(job, banned) {
				t.Errorf("%s has %q", name, banned)
			}
		}
		for _, m := range secret.FindAllStringSubmatch(job, -1) {
			if !strings.HasPrefix(m[1], "SCCACHE_") {
				t.Errorf("%s names the secret %s", name, m[1])
			}
		}
	}
	for line := range strings.Lines(building["build.yml build"]) {
		if strings.Contains(line, "secrets.") && !strings.Contains(line, "needs.resolve.outputs.publish == 'true' && secrets.") {
			t.Errorf("a build that is not released gets the cache: %s", line)
		}
	}
	release := workflowJobs(t, "build.yml")["release"]
	if !strings.Contains(release, "environment: release") || !strings.Contains(release, "scripts/package.sh") {
		t.Error("the release job does not sign in the release environment")
	}
}

func scriptCommand(t *testing.T, dir, name string, env []string, args ...string) (string, error) {
	t.Helper()
	path, err := filepath.Abs(filepath.Join("../../scripts", name))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "bash", append([]string{path}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func write(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func writeAPK(t *testing.T, path string, libs ...string) {
	t.Helper()
	var raw bytes.Buffer
	archive := zip.NewWriter(&raw)
	for _, lib := range libs {
		w, err := archive.CreateHeader(&zip.FileHeader{Name: "lib/arm64-v8a/" + lib, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(lib)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	write(t, path, raw.String(), 0o600)
}

type signing struct {
	dir string
	env []string
}

func newSigning(t *testing.T, cert string) signing {
	t.Helper()
	dir := t.TempDir()
	tools := filepath.Join(dir, "sdk/build-tools/36.0.0")
	guard := "#!/bin/sh\n[ -z \"${POPCAN_SIGNING_KEY_PK8_B64:-}\" ] || { echo leaked >&2; exit 9; }\n"
	write(t, filepath.Join(tools, "zipalign"), guard+"cp \"$4\" \"$5\"\n", 0o755)
	write(t, filepath.Join(tools, "apksigner"), guard+"echo \"$1\" >>\""+dir+"/calls\"\n[ \"$1\" != verify ] || echo 'Signer #1 certificate SHA-256 digest: "+cert+"'\n", 0o755)
	write(t, filepath.Join(tools, "aapt2"), guard+"case \"$3\" in\n*chromium-*) echo org.chromium.chrome ;;\n*) echo com.android.webview ;;\nesac\n", 0o755)
	s := signing{dir: dir, env: []string{
		"ANDROID_HOME=" + filepath.Join(dir, "sdk"),
		"POPCAN_SIGNING_KEY_PK8_B64=" + base64.StdEncoding.EncodeToString([]byte("key")),
		"POPCAN_SIGNING_CERT_PEM_B64=" + base64.StdEncoding.EncodeToString([]byte("cert")),
	}}
	writeAPK(t, s.apk("chromium"), chromeLib...)
	writeAPK(t, s.apk("webview"), "libwebviewchromium.so")
	s.sums(t, "chromium", "webview")
	return s
}

func (s signing) apk(name string) string {
	return filepath.Join(s.dir, "unsigned", name+"-160.0.8195.60-arm64.apk")
}

func (s signing) sums(t *testing.T, names ...string) {
	t.Helper()
	var sums strings.Builder
	for _, name := range names {
		data, err := os.ReadFile(s.apk(name))
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256(data), filepath.Base(s.apk(name)))
	}
	write(t, filepath.Join(s.dir, "unsigned/UNSIGNED-arm64.txt"), sums.String(), 0o600)
}

func (s signing) run(t *testing.T) (string, error) {
	t.Helper()
	return scriptCommand(t, s.dir, "package.sh", s.env, "160.0.8195.60", "arm64", "unsigned", "dist")
}

func TestPackageSignsWhatWasHandedOver(t *testing.T) {
	t.Parallel()
	s := newSigning(t, releaseCert)
	if out, err := s.run(t); err != nil {
		t.Fatal(out, err)
	}
	r, err := zip.OpenReader(filepath.Join(s.dir, "dist/chromium-160.0.8195.60-arm64.apk"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if len(r.File) != 3 {
		t.Errorf("%d libraries left, want 3", len(r.File))
	}
	sums, err := os.ReadFile(filepath.Join(s.dir, "dist/SHA256SUMS-arm64.txt"))
	if err != nil || strings.Count(string(sums), "\n") != 2 {
		t.Errorf("%q, %v", sums, err)
	}
}

func TestPackageRefusesBeforeSigning(t *testing.T) {
	t.Parallel()
	for name, spoil := range map[string]func(*signing){
		"a changed file":            func(s *signing) { writeAPK(t, s.apk("webview"), "libother.so") },
		"a file without a checksum": func(s *signing) { s.sums(t, "chromium") },
		"an unknown library": func(s *signing) {
			writeAPK(t, s.apk("chromium"), append([]string{"libother.so"}, chromeLib...)...)
			s.sums(t, "chromium", "webview")
		},
		"no key": func(s *signing) { s.env = s.env[:1] },
	} {
		s := newSigning(t, releaseCert)
		spoil(&s)
		out, err := s.run(t)
		calls, _ := os.ReadFile(filepath.Join(s.dir, "calls"))
		if err == nil || len(calls) != 0 {
			t.Errorf("%s: %s, %v", name, out, err)
		}
	}
}

func TestPackageRefusesAnotherSigner(t *testing.T) {
	t.Parallel()
	s := newSigning(t, strings.Repeat("0", 64))
	if out, err := s.run(t); err == nil || !strings.Contains(out, "not the Popcan release certificate") {
		t.Errorf("%s, %v", out, err)
	}
	if files, _ := filepath.Glob(filepath.Join(s.dir, "dist/*")); len(files) != 0 {
		t.Errorf("left %v", files)
	}
}

func TestCollectHandsOverBothPackages(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	apks := filepath.Join(dir, "chromium/src/out/arm64/apks")
	write(t, filepath.Join(apks, "ChromePublic.apk"), "chromium", 0o600)
	write(t, filepath.Join(apks, "SystemWebViewShell.apk"), "shell", 0o600)
	if out, err := scriptCommand(t, dir, "collect.sh", nil, "1", "arm64", "unsigned"); err == nil {
		t.Errorf("a missing package was accepted: %s", out)
	}
	write(t, filepath.Join(apks, "SystemWebView64.apk"), "webview", 0o600)
	if out, err := scriptCommand(t, dir, "collect.sh", nil, "1", "arm64", "unsigned"); err != nil {
		t.Fatal(out, err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "unsigned/UNSIGNED-arm64.txt"))
	want := fmt.Sprintf("%x  chromium-1-arm64.apk\n%x  webview-1-arm64.apk\n", sha256.Sum256([]byte("chromium")), sha256.Sum256([]byte("webview")))
	if err != nil || string(got) != want {
		t.Errorf("%q, %v", got, err)
	}
}

func TestPublishReplacesADraftAndKeepsTheNewestLatest(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "releases.json"), `[
		{"id": 1, "tag_name": "v1.0.9", "draft": true},
		{"id": 2, "tag_name": "v1.0.10", "draft": true},
		{"id": 3, "tag_name": "v1.0.9", "draft": false},
		{"id": 4, "tag_name": "160.0.8195.60", "draft": false}
	]`, 0o600)
	write(t, filepath.Join(dir, "dist/a.apk"), "a", 0o600)
	write(t, filepath.Join(dir, "bin/gh"), "#!/bin/sh\ncase \"$*\" in\n*--paginate*) cat \""+dir+"/releases.json\" ;;\n*) for last; do :; done; echo \"$1 $2 $3 $last\" >>\""+dir+"/calls\" ;;\nesac\n", 0o755)
	env := []string{"GH_REPO=popcan-app/browser", "GITHUB_SHA=new", "PATH=" + filepath.Join(dir, "bin") + ":" + os.Getenv("PATH")}
	for _, tag := range []string{"v1.0.10", "v1.0.8"} {
		if out, err := scriptCommand(t, dir, "publish.sh", env, "160.0.8195.70", tag, "dist", "notes.md"); err != nil {
			t.Fatal(out, err)
		}
	}
	if out, err := scriptCommand(t, dir, "publish.sh", env, "160.0.8195.70", "160.0.8195.70", "dist", "notes.md"); err == nil {
		t.Errorf("a Chromium version was accepted as a tag: %s", out)
	}
	if out, err := scriptCommand(t, dir, "publish.sh", env, "160.0.8195.70", "v1.0.9", "dist", "notes.md"); err == nil {
		t.Errorf("a published tag was published again: %s", out)
	}
	got, err := os.ReadFile(filepath.Join(dir, "calls"))
	want := `api -X DELETE repos/popcan-app/browser/releases/2
release create v1.0.10 dist/a.apk
release edit v1.0.10 --latest=true
release create v1.0.8 dist/a.apk
release edit v1.0.8 --latest=false
`
	if err != nil || string(got) != want {
		t.Errorf("%s, %v", got, err)
	}
}

func TestSccacheRefusesAnotherFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "bin/curl"), "#!/bin/sh\nfor a; do [ \"$prev\" != -o ] || echo other >\"$a\"; prev=$a; done\n", 0o755)
	out, err := scriptCommand(t, dir, "sccache.sh", []string{"PATH=" + filepath.Join(dir, "bin") + ":" + os.Getenv("PATH")}, "tools")
	if err == nil || !strings.Contains(out, "FAILED") {
		t.Errorf("%s, %v", out, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "tools")); err == nil {
		t.Error("something was unpacked")
	}
}
