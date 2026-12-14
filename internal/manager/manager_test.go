package manager

import (
	"reflect"
	"testing"
)

func TestStripVersion(t *testing.T) {
	cases := map[string]string{
		"typescript@5.4.2":                "typescript",
		"@types/node@20.0.0":              "@types/node",
		"@types/node":                     "@types/node",
		"gopls@latest":                    "gopls",
		"golang.org/x/tools/gopls@latest": "golang.org/x/tools/gopls",
		"fd-find":                         "fd-find",
	}
	for in, want := range cases {
		if got := stripVersion(in); got != want {
			t.Errorf("stripVersion(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestBrewNormalize(t *testing.T) {
	b := &Brew{}
	if got := b.Normalize("cask:firefox"); got != "firefox" {
		t.Fatalf("got %q", got)
	}
	if got := b.Normalize("ripgrep"); got != "ripgrep" {
		t.Fatalf("got %q", got)
	}
}

func TestFlatpakNormalize(t *testing.T) {
	f := &Flatpak{}
	cases := map[string]string{
		"org.gnome.Calculator":         "org.gnome.Calculator",
		"flathub:org.gnome.Calculator": "org.gnome.Calculator",
		"fedora:org.gnome.Calculator":  "org.gnome.Calculator",
	}
	for in, want := range cases {
		if got := f.Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestIsRemoteItem(t *testing.T) {
	cases := map[string]bool{
		"flathub:org.gnome.Calculator":     true,
		"org.gnome.Calculator":             false,
		"https://example.com/a.flatpakref": false,
		"./local.flatpak":                  false,
	}
	for in, want := range cases {
		if got := isRemoteItem(in); got != want {
			t.Errorf("isRemoteItem(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestParseNpmLS(t *testing.T) {
	ascii := "/home/u/.npm-global/lib\n+-- typescript@5.4.2\n`-- @types/node@20.0.0\n"
	want := []string{"typescript", "@types/node"}
	if got := parseNpmLS(ascii); !reflect.DeepEqual(got, want) {
		t.Fatalf("ascii: got %v, want %v", got, want)
	}
	box := "/home/u/lib\n├── typescript@5.4.2\n└── @types/node@20.0.0\n"
	if got := parseNpmLS(box); !reflect.DeepEqual(got, want) {
		t.Fatalf("box: got %v, want %v", got, want)
	}
}

func TestModulePath(t *testing.T) {
	out := "/home/u/go/bin/gopls: go1.27\n\tpath\tgolang.org/x/tools/gopls\n\tmod\tgolang.org/x/tools\tv0.12.0\th1:abc=\n"
	if got := modulePath(out); got != "golang.org/x/tools/gopls" {
		t.Fatalf("got %q", got)
	}
	if got := modulePath("not a go binary"); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestSkippable(t *testing.T) {
	if !Skippable("./local.flatpakref") || !Skippable("app.flatpak") {
		t.Fatal("flatpak bundles should be skippable")
	}
	if Skippable("org.gnome.Calculator") {
		t.Fatal("app id should not be skippable")
	}
}
