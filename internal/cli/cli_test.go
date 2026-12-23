package cli

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeBin puts an executable script first in PATH.
func fakeBin(t *testing.T, name, body string) string {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, name+".log")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> '" + log + "'\n" + body
	if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	return log
}

func fakeNpm(t *testing.T) string {
	return fakeBin(t, "npm", `case "$1" in
  ls)        echo '+-- typescript@5.4.2' ;;
  root)      echo /fake/node_modules ;;
  install)   echo "npm install $*" ;;
  uninstall) echo "npm uninstall $*" ;;
  update)    echo "npm update $*" ;;
esac
`)
}

func fakeComposer(t *testing.T) string {
	return fakeBin(t, "composer", `case "$1 $2" in
  "global require") echo "composer require $*" ;;
  "global remove")  echo "composer remove $*" ;;
  "global show")    echo "eecli/cowsay v1.0.2" ;;
  "global config")  echo /fake/composer/vendor/bin ;;
esac
`)
}

const gearleverInstalled = `{"schema_version":1,"installed":[{"name":"Super Productivity","path":"/apps/super-productivity.appimage","current_version":"1.0","manager":"GithubUpdater","embedded_source":true}]}`

func fakeGearlever(t *testing.T, installed string) string {
	return fakeGearleverWithUpdates(t, installed, `{"schema_version":1,"updates":[]}`)
}

func fakeGearleverWithUpdates(t *testing.T, installed, updates string) string {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	return fakeBin(t, "flatpak", `case "$*" in
  "info it.mijorus.gearlever") exit 0 ;;
  "run it.mijorus.gearlever --list-installed --json") cat <<'JSON'
`+installed+`
JSON
  ;;
  "run it.mijorus.gearlever --list-updates --json") cat <<'JSON'
`+updates+`
JSON
  ;;
  *) : ;;
esac
`)
}

// writeGearleverConfig points HOME at a temp dir with a Gear Lever config
// for one integrated AppImage.
func writeGearleverConfig(t *testing.T, appPath, repo, glob string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	dir := filepath.Join(home, ".var", "app", "it.mijorus.gearlever", "config")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	sum := md5.Sum([]byte(appPath))
	content := "[app." + hex.EncodeToString(sum[:]) + ".update_manager]\n" +
		"manager = GithubUpdater\nrepo = " + repo + "\nrepo_filename = " + glob + "\n"
	if err := os.WriteFile(filepath.Join(dir, "gearlever.conf"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeManifest(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "Pkgringfile")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PKGRINGFILE", path)
	return path
}

func run(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := Run(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestCheckInstalled(t *testing.T) {
	fakeNpm(t)
	writeManifest(t, "[npm]\ntypescript\n")
	code, out, errOut := run(t, "check")
	if code != 0 {
		t.Fatalf("check = %d, out=%q err=%q", code, out, errOut)
	}
	if !strings.Contains(out, "everything") {
		t.Fatalf("out = %q", out)
	}
}

func TestCheckMissing(t *testing.T) {
	fakeNpm(t)
	writeManifest(t, "[npm]\nleft-pad\n")
	code, out, _ := run(t, "check")
	if code != 1 {
		t.Fatalf("check = %d", code)
	}
	if !strings.Contains(out, "missing") || !strings.Contains(out, "left-pad") {
		t.Fatalf("out = %q", out)
	}
}

func TestInstallOneRecords(t *testing.T) {
	fakeNpm(t)
	path := writeManifest(t, "")
	code, out, errOut := run(t, "install", "npm:cowsay")
	if code != 0 {
		t.Fatalf("install = %d, out=%q err=%q", code, out, errOut)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "cowsay") {
		t.Fatalf("manifest = %q", data)
	}
	// Installing again must not duplicate the entry.
	if code, _, _ := run(t, "install", "npm:cowsay"); code != 0 {
		t.Fatal("second install failed")
	}
	data, _ = os.ReadFile(path)
	if strings.Count(string(data), "cowsay") != 1 {
		t.Fatalf("duplicated: %q", data)
	}
}

func TestUninstallRemoves(t *testing.T) {
	fakeNpm(t)
	path := writeManifest(t, "[npm]\ntypescript\ntypescript\nleft-pad\n")
	code, out, errOut := run(t, "uninstall", "npm:typescript")
	if code != 0 {
		t.Fatalf("uninstall = %d, out=%q err=%q", code, out, errOut)
	}
	data, _ := os.ReadFile(path)
	if strings.Contains(string(data), "typescript") || !strings.Contains(string(data), "left-pad") {
		t.Fatalf("manifest = %q", data)
	}
}

func TestClean(t *testing.T) {
	fakeNpm(t)
	path := writeManifest(t, "[npm]\ntypescript\ntypescript\nleft-pad\n")
	if code, _, _ := run(t, "clean"); code != 0 {
		t.Fatal("clean failed")
	}
	data, _ := os.ReadFile(path)
	if strings.Count(string(data), "typescript") != 2 { // dry run: unchanged
		t.Fatalf("dry run changed the file: %q", data)
	}
	if code, _, _ := run(t, "clean", "--save"); code != 0 {
		t.Fatal("clean --save failed")
	}
	data, _ = os.ReadFile(path)
	if strings.Count(string(data), "typescript") != 1 || strings.Contains(string(data), "left-pad") {
		t.Fatalf("manifest = %q", data)
	}
}

func TestInstallAllSkipsUnavailable(t *testing.T) {
	log := fakeNpm(t)
	// Keep only the fakes on PATH: real managers (brew on macOS runners)
	// would otherwise be available and install instead of being skipped.
	t.Setenv("PATH", filepath.Dir(log))
	writeManifest(t, "[npm]\ntypescript\n[brew]\njq\n")
	code, out, errOut := run(t, "install")
	if code != 0 {
		t.Fatalf("install = %d, out=%q err=%q", code, out, errOut)
	}
	if !strings.Contains(errOut, "skipping brew") {
		t.Fatalf("errOut = %q", errOut)
	}
}

func TestBadSpec(t *testing.T) {
	fakeNpm(t)
	writeManifest(t, "")
	for _, spec := range []string{"bogus:x", "npm", "npm:"} {
		if code, _, _ := run(t, "install", spec); code != 1 {
			t.Fatalf("install %q = %d, want 1", spec, code)
		}
	}
}

func TestInstallForwardsExtraArgs(t *testing.T) {
	log := fakeNpm(t)
	path := writeManifest(t, "")
	code, out, errOut := run(t, "install", "npm:cowsay", "--force")
	if code != 0 {
		t.Fatalf("install = %d, out=%q err=%q", code, out, errOut)
	}
	logged, _ := os.ReadFile(log)
	if !strings.Contains(string(logged), "--force") {
		t.Fatalf("extra argument not forwarded: %q", logged)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "cowsay") {
		t.Fatalf("manifest = %q", data)
	}
}

func TestComposerRequiresVendorName(t *testing.T) {
	fakeComposer(t)
	writeManifest(t, "")
	code, out, errOut := run(t, "install", "composer:cowsay")
	if code != 1 {
		t.Fatalf("install = %d, want 1", code)
	}
	if !strings.Contains(errOut, "vendor/package") {
		t.Fatalf("errOut = %q", errOut)
	}
	if strings.Contains(out, "composer require") {
		t.Fatalf("composer ran anyway: %q", out)
	}
}

func TestComposerForwardsExtraArgs(t *testing.T) {
	log := fakeComposer(t)
	path := writeManifest(t, "")
	code, out, errOut := run(t, "install", "composer:eecli/cowsay", "-W")
	if code != 0 {
		t.Fatalf("install = %d, out=%q err=%q", code, out, errOut)
	}
	logged, _ := os.ReadFile(log)
	if !strings.Contains(string(logged), "-W") {
		t.Fatalf("extra argument not forwarded: %q", logged)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "eecli/cowsay") {
		t.Fatalf("manifest = %q", data)
	}
}

func TestVersion(t *testing.T) {
	code, out, _ := run(t, "version")
	if code != 0 || !strings.Contains(out, "pkgring") {
		t.Fatalf("version = %d, %q", code, out)
	}
}

func TestCompletions(t *testing.T) {
	for shell, want := range map[string]string{"bash": "_pkgring", "zsh": "#compdef pkgring", "fish": "complete -c pkgring"} {
		code, out, errOut := run(t, "completions", shell)
		if code != 0 || !strings.Contains(out, want) {
			t.Fatalf("completions %s = %d, %q, %q", shell, code, out, errOut)
		}
	}
	if code, _, _ := run(t, "completions", "tcsh"); code != 1 {
		t.Fatal("unknown shell should fail")
	}
}

func TestListJSON(t *testing.T) {
	writeManifest(t, "[npm]\ntypescript\n\n[brew]\nripgrep\n")
	code, out, _ := run(t, "list", "--json")
	if code != 0 {
		t.Fatalf("list --json = %d", code)
	}
	var got struct {
		Apps []struct {
			Manager string `json:"manager"`
			Name    string `json:"name"`
		} `json:"apps"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("json: %v (%q)", err, out)
	}
	if len(got.Apps) != 2 || got.Apps[0].Manager != "npm" || got.Apps[1].Name != "ripgrep" {
		t.Fatalf("apps = %#v", got.Apps)
	}
}

func TestCheckJSON(t *testing.T) {
	fakeNpm(t)
	writeManifest(t, "[npm]\ntypescript\nleft-pad\n")
	code, out, _ := run(t, "check", "--json")
	if code != 1 {
		t.Fatalf("check --json = %d", code)
	}
	var got struct {
		Missing []struct {
			Manager string `json:"manager"`
			Name    string `json:"name"`
		} `json:"missing"`
		OK bool `json:"ok"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("json: %v (%q)", err, out)
	}
	if got.OK || len(got.Missing) != 1 || got.Missing[0].Name != "left-pad" {
		t.Fatalf("got %#v", got)
	}
}

func TestInstallDryRun(t *testing.T) {
	log := fakeNpm(t)
	path := writeManifest(t, "")
	code, out, errOut := run(t, "install", "npm:cowsay", "--dry-run")
	if code != 0 {
		t.Fatalf("install --dry-run = %d, out=%q err=%q", code, out, errOut)
	}
	if _, err := os.Stat(log); !os.IsNotExist(err) {
		t.Fatalf("manager ran during dry run (log %v)", err)
	}
	data, _ := os.ReadFile(path)
	if strings.Contains(string(data), "cowsay") {
		t.Fatalf("dry run recorded the app: %q", data)
	}
}

func TestSync(t *testing.T) {
	fakeNpm(t)
	path := writeManifest(t, "[npm]\ntypescript\ntypescript\nleft-pad\n")
	if code, out, errOut := run(t, "sync"); code != 0 {
		t.Fatalf("sync = %d, out=%q err=%q", code, out, errOut)
	}
	data, _ := os.ReadFile(path)
	if strings.Count(string(data), "typescript") != 1 || strings.Contains(string(data), "left-pad") {
		t.Fatalf("manifest = %q", data)
	}
}

func TestEdit(t *testing.T) {
	fakeBin(t, "myeditor", `printf '\n[brew]\njq\n' >> "$1"`)
	t.Setenv("VISUAL", "myeditor")
	path := writeManifest(t, "[npm]\ntypescript\n")
	if code, out, errOut := run(t, "edit"); code != 0 {
		t.Fatalf("edit = %d, out=%q err=%q", code, out, errOut)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "jq") {
		t.Fatalf("manifest = %q", data)
	}
}

func TestDiscoverUpdatesPin(t *testing.T) {
	dir := t.TempDir()
	script := `#!/bin/sh
if [ "$1 $2" = "list --json" ]; then
cat <<'JSON'
[{"host":"github.com","project":"o/r","tag":"v2","requested":"v2"}]
JSON
fi
`
	if err := os.WriteFile(filepath.Join(dir, "relget"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	path := filepath.Join(t.TempDir(), "Pkgringfile")
	if err := os.WriteFile(path, []byte("[relget]\ngithub.com/o/r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PKGRINGFILE", path)
	code, out, errOut := run(t, "discover")
	if code != 0 {
		t.Fatalf("discover = %d, out=%q err=%q", code, out, errOut)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "github.com/o/r@v2") {
		t.Fatalf("manifest = %q", data)
	}
	if !strings.Contains(out, "updated relget") {
		t.Fatalf("out = %q", out)
	}
}

func TestDiscoverAddsComposeget(t *testing.T) {
	dir := t.TempDir()
	script := `#!/bin/sh
if [ "$1 $2" = "list --json" ]; then
cat <<'JSON'
[{"name":"Memos","origin":"github.com/o/composeapp-Memos","ref":"main"}]
JSON
fi
`
	if err := os.WriteFile(filepath.Join(dir, "composeget"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	path := filepath.Join(t.TempDir(), "Pkgringfile")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PKGRINGFILE", path)
	code, out, errOut := run(t, "discover")
	if code != 0 {
		t.Fatalf("discover = %d, out=%q err=%q", code, out, errOut)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "[composeget]") || !strings.Contains(string(data), "github.com/o/composeapp-Memos") {
		t.Fatalf("manifest = %q", data)
	}
	if !strings.Contains(out, "added composeget") {
		t.Fatalf("out = %q", out)
	}
}

func TestGearleverDiscoverWritesSource(t *testing.T) {
	fakeGearlever(t, gearleverInstalled)
	writeGearleverConfig(t, "/apps/super-productivity.appimage", "johannesjo/super-productivity", "Super-Productivity-*.AppImage")
	path := writeManifest(t, "[gearlever]\nSuper Productivity\n")
	code, out, errOut := run(t, "discover")
	if code != 0 {
		t.Fatalf("discover = %d, out=%q err=%q", code, out, errOut)
	}
	data, _ := os.ReadFile(path)
	want := "github.com/johannesjo/super-productivity:Super-Productivity-*.AppImage"
	if !strings.Contains(string(data), want) {
		t.Fatalf("manifest = %q, want %q", data, want)
	}
	if strings.Contains(string(data), "https://"+want) {
		t.Fatalf("scheme kept: %q", data)
	}
	if strings.Contains(string(data), "\nSuper Productivity\n") {
		t.Fatalf("bare name kept: %q", data)
	}
}

func TestGearleverCheck(t *testing.T) {
	fakeGearlever(t, gearleverInstalled)
	writeGearleverConfig(t, "/apps/super-productivity.appimage", "johannesjo/super-productivity", "Super-Productivity-*.AppImage")
	writeManifest(t, "[gearlever]\ngithub.com/johannesjo/super-productivity:Super-Productivity-*.AppImage\n")
	code, out, errOut := run(t, "check")
	if code != 0 {
		t.Fatalf("check = %d, out=%q err=%q", code, out, errOut)
	}
}

func TestGearleverUninstall(t *testing.T) {
	log := fakeGearlever(t, gearleverInstalled)
	writeGearleverConfig(t, "/apps/super-productivity.appimage", "johannesjo/super-productivity", "Super-Productivity-*.AppImage")
	// A different asset glob must still resolve to the same app.
	path := writeManifest(t, "[gearlever]\ngithub.com/johannesjo/super-productivity:Super-*.AppImage\n")
	code, out, errOut := run(t, "uninstall", "gearlever:github.com/johannesjo/super-productivity:Super-*.AppImage")
	if code != 0 {
		t.Fatalf("uninstall = %d, out=%q err=%q", code, out, errOut)
	}
	logged, _ := os.ReadFile(log)
	if !strings.Contains(string(logged), "--remove /apps/super-productivity.appimage --yes") {
		t.Fatalf("log = %q", logged)
	}
	data, _ := os.ReadFile(path)
	if strings.Contains(string(data), "super-productivity") {
		t.Fatalf("manifest = %q", data)
	}
}

func TestGearleverUpdate(t *testing.T) {
	log := fakeGearlever(t, gearleverInstalled)
	writeManifest(t, "[gearlever]\nSomeApp\n")
	code, out, errOut := run(t, "update")
	if code != 0 {
		t.Fatalf("update = %d, out=%q err=%q", code, out, errOut)
	}
	logged, _ := os.ReadFile(log)
	if !strings.Contains(string(logged), "--update --all --yes") {
		t.Fatalf("log = %q", logged)
	}
}

func TestGearleverInstallSkipsWithReason(t *testing.T) {
	fakeGearlever(t, `{"schema_version":1,"installed":[]}`)
	writeManifest(t, "")
	code, out, _ := run(t, "install", "gearlever:https://github.com/o/r:App.AppImage")
	if code != 0 {
		t.Fatalf("install = %d", code)
	}
	if !strings.Contains(out, "without a scheme") {
		t.Fatalf("out = %q", out)
	}
}

func TestGearleverDiscoverFallsBackToName(t *testing.T) {
	fakeGearlever(t, gearleverInstalled)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	path := writeManifest(t, "")
	code, out, errOut := run(t, "discover")
	if code != 0 {
		t.Fatalf("discover = %d, out=%q err=%q", code, out, errOut)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "[gearlever]") || !strings.Contains(string(data), "Super Productivity") {
		t.Fatalf("manifest = %q", data)
	}
}

func TestInstallManagerFilter(t *testing.T) {
	npmLog := fakeNpm(t)
	composerLog := fakeComposer(t)
	writeManifest(t, "[npm]\ntypescript\n[composer]\nlaravel/installer\n")
	code, out, errOut := run(t, "install", "--manager=npm")
	if code != 0 {
		t.Fatalf("install = %d, out=%q err=%q", code, out, errOut)
	}
	logged, _ := os.ReadFile(npmLog)
	if !strings.Contains(string(logged), "install -g typescript") {
		t.Fatalf("npm log = %q", logged)
	}
	if _, err := os.Stat(composerLog); !os.IsNotExist(err) {
		t.Fatalf("composer ran: %v", err)
	}
}

func TestInstallManagerSpaceForm(t *testing.T) {
	fakeNpm(t)
	writeManifest(t, "[npm]\ntypescript\n")
	code, out, errOut := run(t, "install", "--manager", "npm")
	if code != 0 {
		t.Fatalf("install = %d, out=%q err=%q", code, out, errOut)
	}
}

func TestInstallManagerErrors(t *testing.T) {
	fakeNpm(t)
	writeManifest(t, "[npm]\ntypescript\n")
	for _, args := range [][]string{
		{"install", "--manager"},
		{"install", "--manager=bogus"},
		{"install", "--manager=npm", "npm:cowsay"},
	} {
		if code, _, _ := run(t, args...); code != 1 {
			t.Fatalf("%v = %d, want 1", args, code)
		}
	}
}

func TestInstallUnknownFlag(t *testing.T) {
	log := fakeNpm(t)
	writeManifest(t, "")
	code, _, errOut := run(t, "install", "--manger=npm")
	if code != 1 {
		t.Fatalf("install = %d, want 1", code)
	}
	if !strings.Contains(errOut, "unknown flag") || !strings.Contains(errOut, "--manager=NAME") {
		t.Fatalf("errOut = %q", errOut)
	}
	if _, err := os.Stat(log); !os.IsNotExist(err) {
		t.Fatalf("npm ran: %v", err)
	}
}
