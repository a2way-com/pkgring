package manager

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// fakeRelget puts a script named relget first in PATH and returns its log.
func fakeRelget(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "relget.log")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> '" + log + "'\n" + body
	if err := os.WriteFile(filepath.Join(dir, "relget"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	return log
}

func TestRelgetNormalize(t *testing.T) {
	g := &Relget{}
	cases := map[string]string{
		"cli/cli":                    "cli/cli",
		"cli/cli@v2.0.0":             "cli/cli",
		"github.com/cli/cli":         "github.com/cli/cli",
		"https://github.com/cli/cli": "github.com/cli/cli",
		"gitlab.com/group/tool@v1":   "gitlab.com/group/tool",
	}
	for in, want := range cases {
		if got := g.Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
	if got := g.Line("github.com/cli/cli"); got != "github.com/cli/cli" {
		t.Errorf("Line = %q", got)
	}
}

func TestRelgetInstalled(t *testing.T) {
	fakeRelget(t, `if [ "$1 $2" = "list --json" ]; then
cat <<'JSON'
[
 {"host":"github.com","project":"cli/cli","tag":"v2.0.0"},
 {"host":"github.com","project":"cli/cli","tag":"v1.0.0"},
 {"host":"gitlab.com","project":"o/r","tag":"v1"},
 {"host":"github.com","project":"single/tool","tag":"v5","requested":"v5"}
]
JSON
fi
`)
	g := &Relget{}
	names, err := g.Installed()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"github.com/cli/cli", "gitlab.com/o/r", "github.com/single/tool@v5"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("Installed = %v, want %v", names, want)
	}
	has, err := Has(g, "github.com/cli/cli@v2.0.0")
	if err != nil || !has {
		t.Fatalf("Has = %v, %v", has, err)
	}
	if has, _ := Has(g, "github.com/single/tool@v5"); !has {
		t.Fatal("pinned entry should match")
	}
	if line, ok := g.DesiredLine("github.com/single/tool"); !ok || line != "github.com/single/tool@v5" {
		t.Fatalf("DesiredLine = %q, %v", line, ok)
	}
	if _, ok := g.DesiredLine("github.com/cli/cli"); ok {
		t.Fatal("ambiguous project should decline")
	}
	if has, _ := Has(g, "someone/else"); has {
		t.Fatal("unexpected match")
	}
}

func TestRelgetInstallForwards(t *testing.T) {
	log := fakeRelget(t, "")
	g := &Relget{}
	if err := g.Install("cli/cli", "--asset", "linux"); err != nil {
		t.Fatal(err)
	}
	if err := g.Uninstall("cli/cli"); err != nil {
		t.Fatal(err)
	}
	if err := g.Update([]string{"cli/cli"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"install cli/cli --asset linux",
		"remove cli/cli",
		"update cli/cli",
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("log missing %q:\n%s", want, data)
		}
	}
}
