package manifest

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const sample = `# top comment
[brew]
ripgrep
cask:firefox # browser

[npm]
typescript
typescript

[flatpak]
org.gnome.Calculator
`

func mustParse(t *testing.T, s string) *File {
	t.Helper()
	f, err := Parse(strings.NewReader(s))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return f
}

func TestEntries(t *testing.T) {
	f := mustParse(t, sample)
	got := f.Entries()
	want := []Item{
		{Section: "brew", Text: "ripgrep"},
		{Section: "brew", Text: "cask:firefox"},
		{Section: "npm", Text: "typescript"},
		{Section: "npm", Text: "typescript"},
		{Section: "flatpak", Text: "org.gnome.Calculator"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Entries() = %#v, want %#v", got, want)
	}
	if secs := f.Sections(); !reflect.DeepEqual(secs, []string{"brew", "npm", "flatpak"}) {
		t.Fatalf("Sections() = %v", secs)
	}
}

func TestAddExistingSection(t *testing.T) {
	f := mustParse(t, "[brew]\nripgrep\n\n[npm]\ntypescript\n")
	f.Add("brew", "jq")
	want := "[brew]\nripgrep\njq\n\n[npm]\ntypescript\n"
	if got := f.String(); got != want {
		t.Fatalf("got:\n%q\nwant:\n%q", got, want)
	}
}

func TestAddNewSection(t *testing.T) {
	f := mustParse(t, "[brew]\nripgrep\n")
	f.Add("npm", "typescript")
	got := f.EntriesFor("npm")
	if !reflect.DeepEqual(got, []string{"typescript"}) {
		t.Fatalf("EntriesFor(npm) = %v", got)
	}
}

func TestRemoveIfKeepsComments(t *testing.T) {
	f := mustParse(t, sample)
	removed := f.RemoveIf(func(e Item) bool { return e.Section == "npm" })
	if len(removed) != 2 {
		t.Fatalf("removed %d, want 2", len(removed))
	}
	if got := f.EntriesFor("npm"); len(got) != 0 {
		t.Fatalf("npm still has %v", got)
	}
	for _, keep := range []string{"# top comment", "cask:firefox # browser"} {
		if !strings.Contains(f.String(), keep) {
			t.Fatalf("lost %q", keep)
		}
	}
}

func TestDedupe(t *testing.T) {
	f := mustParse(t, sample)
	removed := f.Dedupe(func(e Item) string { return e.Section + ":" + e.Text })
	if len(removed) != 1 || removed[0].Text != "typescript" {
		t.Fatalf("removed = %#v", removed)
	}
	if got := f.EntriesFor("npm"); !reflect.DeepEqual(got, []string{"typescript"}) {
		t.Fatalf("npm = %v", got)
	}
}

func TestSaveRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Pkgringfile")
	f := mustParse(t, sample)
	if err := f.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	g, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !reflect.DeepEqual(f.Entries(), g.Entries()) {
		t.Fatalf("entries changed: %v vs %v", f.Entries(), g.Entries())
	}
	if !strings.Contains(g.String(), "cask:firefox # browser") {
		t.Fatal("inline comment lost")
	}
}

func TestEnsure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "Pkgringfile")
	created, err := Ensure(path)
	if err != nil || !created {
		t.Fatalf("Ensure = %v, %v", created, err)
	}
	created, err = Ensure(path)
	if err != nil || created {
		t.Fatalf("second Ensure = %v, %v", created, err)
	}
	f, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(f.Entries()) != 0 {
		t.Fatalf("template should have no entries, got %v", f.Entries())
	}
}

func TestLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Pkgringfile")
	unlock, err := Lock(path)
	if err != nil {
		t.Fatalf("Lock: %v", err)
	}
	if _, err := Lock(path); err == nil {
		t.Fatal("second lock should fail while held")
	}
	unlock()
	unlock2, err := Lock(path)
	if err != nil {
		t.Fatalf("Lock after unlock: %v", err)
	}
	unlock2()
}

func TestSet(t *testing.T) {
	f := mustParse(t, sample)
	old := f.Set("npm", func(e Item) bool { return e.Text == "typescript" }, "typescript@5")
	if len(old) != 2 {
		t.Fatalf("old = %v", old)
	}
	got := f.EntriesFor("npm")
	want := []string{"typescript@5", "typescript@5"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("npm = %v, want %v", got, want)
	}
	if old := f.Set("brew", func(e Item) bool { return e.Text == "nope" }, "x"); len(old) != 0 {
		t.Fatalf("unexpected rewrite: %v", old)
	}
	if !strings.Contains(f.String(), "# top comment") {
		t.Fatal("comment lost")
	}
}
