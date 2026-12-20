package manager

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// fakeComposeget puts a script named composeget first in PATH and returns its log.
func fakeComposeget(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "composeget.log")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> '" + log + "'\n" + body
	if err := os.WriteFile(filepath.Join(dir, "composeget"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	return log
}

func TestComposegetNormalize(t *testing.T) {
	c := &Composeget{}
	cases := map[string]string{
		"github.com/o/r":                "github.com/o/r",
		"github.com/o/r@v1":             "github.com/o/r",
		"https://github.com/o/r":        "github.com/o/r",
		"https://github.com/o/r.git@v1": "github.com/o/r",
		"https://github.com/o/r/":       "github.com/o/r",
		"gitlab.com/group/tool@feature": "gitlab.com/group/tool",
		"gitlab.com/group/tool":         "gitlab.com/group/tool",
	}
	for in, want := range cases {
		if got := c.Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
	if got := c.Line("github.com/o/r"); got != "github.com/o/r" {
		t.Errorf("Line = %q", got)
	}
}

func TestComposegetInstalled(t *testing.T) {
	fakeComposeget(t, `if [ "$1 $2" = "list --json" ]; then
cat <<'JSON'
[
 {"name":"Memos","origin":"github.com/budhajeewa/composeapp-Memos","ref":"main"},
 {"name":"Memos-copy","origin":"github.com/budhajeewa/composeapp-Memos","ref":"v1"},
 {"name":"Handmade"},
 {"name":"Tools","origin":"gitlab.com/group/tools","ref":"dev"}
]
JSON
fi
`)
	c := &Composeget{}
	names, err := c.Installed()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"github.com/budhajeewa/composeapp-Memos", "Handmade", "gitlab.com/group/tools"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("Installed = %v, want %v", names, want)
	}
	for _, item := range []string{
		"github.com/budhajeewa/composeapp-Memos@v2",
		"https://github.com/budhajeewa/composeapp-Memos.git@v1",
		"Memos",
		"memos",
		"Handmade",
	} {
		if has, err := Has(c, item); err != nil || !has {
			t.Errorf("Has(%q) = %v, %v", item, has, err)
		}
	}
	if has, _ := Has(c, "someone/else"); has {
		t.Fatal("unexpected match")
	}
}

func TestComposegetInstallForwards(t *testing.T) {
	log := fakeComposeget(t, "")
	c := &Composeget{}
	if err := c.Install("github.com/o/r", "--ssh"); err != nil {
		t.Fatal(err)
	}
	if err := c.Uninstall("github.com/o/r", "--yes"); err != nil {
		t.Fatal(err)
	}
	if err := c.Update([]string{"github.com/o/r", "Memos"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"install github.com/o/r --ssh",
		"uninstall github.com/o/r --yes",
		"update github.com/o/r Memos",
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("log missing %q:\n%s", want, data)
		}
	}
}
