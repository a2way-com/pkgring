package manager

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseUpdInfo(t *testing.T) {
	cases := map[string]string{
		"gh-releases-zsync|owner|repo|latest|Asset-*.AppImage.zsync": "https://github.com/owner/repo:Asset-*.AppImage",
		"zsync|https://example.com/App.AppImage.zsync":               "https://example.com/App.AppImage",
		"https://example.com/App.AppImage.zsync":                     "https://example.com/App.AppImage",
		"bintray-zsync|owner|repo|file":                              "",
	}
	for in, want := range cases {
		if got := parseUpdInfo(in); got != want {
			t.Errorf("parseUpdInfo(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseSource(t *testing.T) {
	src, err := parseSource("github.com/o/r:Asset-*.AppImage")
	if err != nil || src.base != "https://github.com/o/r" || src.glob != "Asset-*.AppImage" {
		t.Fatalf("glob source: got %#v, %v", src, err)
	}
	src, err = parseSource("example.com/downloads/SomeApp.AppImage")
	if err != nil || src.glob != "" || src.base != "https://example.com/downloads/SomeApp.AppImage" {
		t.Fatalf("plain source: got %#v, %v", src, err)
	}
	if _, err := parseSource("https://github.com/o/r:Asset-*.AppImage"); err == nil {
		t.Fatal("https:// should be rejected")
	}
	if _, err := parseSource("http://example.com/App.AppImage"); err == nil {
		t.Fatal("http:// should be rejected")
	}
	if _, err := parseSource("Super Productivity"); err == nil {
		t.Fatal("a bare app name is not a source")
	}
	if _, err := parseSource("Foo/Bar"); err == nil {
		t.Fatal("a name with a slash is not a source")
	}
	if src, _ := parseSource("example.com:8443/App.AppImage"); src.glob != "" {
		t.Fatalf("port parsed as glob: %#v", src)
	}
}

func TestMatchAsset(t *testing.T) {
	assets := []githubAsset{
		{Name: "App-1.0-x86_64.AppImage", URL: "x86"},
		{Name: "App-1.0-aarch64.AppImage", URL: "arm"},
		{Name: "notes.txt", URL: "txt"},
	}
	if a, ok := matchAsset(assets, "App-*.AppImage", "amd64"); !ok || a.URL != "x86" {
		t.Fatalf("amd64: %#v %v", a, ok)
	}
	if a, ok := matchAsset(assets, "App-*.AppImage", "arm64"); !ok || a.URL != "arm" {
		t.Fatalf("arm64: %#v %v", a, ok)
	}
	if _, ok := matchAsset(assets, "missing-*.AppImage", "amd64"); ok {
		t.Fatal("unexpected match")
	}
}

func TestIniSections(t *testing.T) {
	conf, err := iniSections(strings.NewReader("[app.abc.update_manager]\nmanager = GithubUpdater\nrepo = o/r\nrepo_filename = App-*.AppImage\n"))
	if err != nil {
		t.Fatal(err)
	}
	sec := conf["app.abc.update_manager"]
	if sec["manager"] != "GithubUpdater" || sec["repo"] != "o/r" || sec["repo_filename"] != "App-*.AppImage" {
		t.Fatalf("section = %#v", sec)
	}
}

func TestNormalizeID(t *testing.T) {
	a := normalizeID("https://github.com/o/r:App-*.AppImage.zsync")
	b := normalizeID("github.com/o/r:App-*-x86_64.AppImage")
	if a != b {
		t.Fatalf("%q != %q", a, b)
	}
	if a == normalizeID("https://github.com/o/other:App-*.AppImage") {
		t.Fatal("different repos must not match")
	}
	if normalizeID("https://example.com/App.AppImage") != normalizeID("http://example.com/App.AppImage.zsync") {
		t.Fatal("direct urls should match without scheme or zsync")
	}
}

func TestConfigSource(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	dir := filepath.Join(home, ".var", "app", gearleverAppID, "config")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := "[app." + md5Hex("/apps/App.AppImage") + ".update_manager]\n" +
		"manager = GithubUpdater\nrepo = o/r\nrepo_filename = App-*.AppImage\n"
	if err := os.WriteFile(filepath.Join(dir, "gearlever.conf"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	g := &Gearlever{}
	got, handled := g.configSource("/apps/App.AppImage")
	if !handled || got != "https://github.com/o/r:App-*.AppImage" {
		t.Fatalf("got %q, %v", got, handled)
	}
}

// fakeFlatpak puts a flatpak script on PATH that answers Gear Lever's list
// commands and logs every call.
func fakeFlatpak(t *testing.T, installed, updates string) string {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "flatpak.log")
	script := `#!/bin/sh
printf '%s\n' "$*" >> '` + log + `'
case "$*" in
  "info it.mijorus.gearlever") exit 0 ;;
  "run it.mijorus.gearlever --list-installed --json") cat <<'JSON'
` + installed + `
JSON
  ;;
  "run it.mijorus.gearlever --list-updates --json") cat <<'JSON'
` + updates + `
JSON
  ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "flatpak"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	return log
}

func writeGearleverConf(t *testing.T, appPath, source string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	dir := filepath.Join(home, ".var", "app", gearleverAppID, "config")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := "[app." + md5Hex(appPath) + ".update_manager]\nmanager = StaticFileUpdater\nurl = " + source + "\n"
	if err := os.WriteFile(filepath.Join(dir, "gearlever.conf"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// tlsSource serves h over TLS and points the download client at it, returning
// a scheme-less source prefix (the only form the manifest accepts).
func tlsSource(t *testing.T, h http.HandlerFunc) (string, func()) {
	t.Helper()
	srv := httptest.NewTLSServer(h)
	old := downloadClient
	downloadClient = srv.Client()
	return strings.TrimPrefix(srv.URL, "https://"), func() {
		downloadClient = old
		srv.Close()
	}
}

func TestGearleverInstallDownloads(t *testing.T) {
	source, done := tlsSource(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("appimage"))
	})
	defer done()
	log := fakeFlatpak(t, `{"schema_version":1,"installed":[]}`, `{"schema_version":1,"updates":[]}`)
	if err := (&Gearlever{}).Install(source + "/SomeApp.AppImage"); err != nil {
		t.Fatal(err)
	}
	logged, _ := os.ReadFile(log)
	if !strings.Contains(string(logged), "--integrate") || !strings.Contains(string(logged), "--replace") {
		t.Fatalf("log = %q", logged)
	}
}

func TestGearleverInstallReplaces(t *testing.T) {
	source, done := tlsSource(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("appimage"))
	})
	defer done()
	const appPath = "/apps/super-productivity.appimage"
	log := fakeFlatpak(t,
		`{"schema_version":1,"installed":[{"name":"Super Productivity","path":"`+appPath+`"}]}`,
		`{"schema_version":1,"updates":[{"name":"Super Productivity","path":"`+appPath+`"}]}`)
	writeGearleverConf(t, appPath, source+"/SomeApp.AppImage")
	if err := (&Gearlever{}).Install(source + "/SomeApp.AppImage"); err != nil {
		t.Fatal(err)
	}
	logged, _ := os.ReadFile(log)
	if !strings.Contains(string(logged), "--remove "+appPath+" --yes") {
		t.Fatalf("no remove: %q", logged)
	}
	if !strings.Contains(string(logged), "--integrate") {
		t.Fatalf("no integrate: %q", logged)
	}
}

func TestGearleverInstallSkipsCurrent(t *testing.T) {
	source, done := tlsSource(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "should not download", http.StatusInternalServerError)
	})
	defer done()
	const appPath = "/apps/super-productivity.appimage"
	log := fakeFlatpak(t,
		`{"schema_version":1,"installed":[{"name":"Super Productivity","path":"`+appPath+`"}]}`,
		`{"schema_version":1,"updates":[]}`)
	writeGearleverConf(t, appPath, source+"/SomeApp.AppImage")
	if err := (&Gearlever{}).Install(source + "/SomeApp.AppImage"); err != nil {
		t.Fatal(err)
	}
	logged, _ := os.ReadFile(log)
	if strings.Contains(string(logged), "--remove") || strings.Contains(string(logged), "--integrate") {
		t.Fatalf("replaced without an update: %q", logged)
	}
}
