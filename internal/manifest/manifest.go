// Package manifest reads and edits the Pkgringfile: an INI-like list of
// apps grouped by package manager.
package manifest

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// DefaultName is the manifest file name inside the home directory.
const DefaultName = "Pkgringfile"

// Template is written when the manifest does not exist yet.
const Template = `# Pkgringfile - every user-level app, in one place.
#
#   [manager] section, one package per line,
#   managers: brew, flatpak, npm, go, cargo, composer, relget, composeget,
#   gearlever.
#   first-level apps only: dependencies are installed automatically.
#   brew casks are written cask:<name>. # starts a comment.
#   flatpak entries may pin a remote as remote:app-id.
#
#   pkgring check     what is listed here but not installed
#   pkgring install   install the manifest, or one app as manager:app
#   pkgring uninstall remove one app: manager:app
#   pkgring update    update every manager
#   pkgring discover  add apps installed but not listed here
#   pkgring clean     drop duplicates and uninstalled entries
#   pkgring installed what each manager has, and where

[brew]
# ripgrep
# cask:firefox

[flatpak]
# org.gnome.Calculator

[npm]
# typescript

[go]
# golang.org/x/tools/gopls@latest

[cargo]
# fd-find

[composer]
# laravel/installer

[relget]
# github.com/cli/cli
# sharkdp/fd@v10.2.0

[composeget]
# github.com/budhajeewa/composeapp-Memos
# github.com/budhajeewa/composeapp-Immich@v1

[gearlever]
# github.com/owner/repo:Asset-*.AppImage
# example.com/downloads/SomeApp.AppImage
`

// Kind describes what a line of the manifest is.
type Kind int

const (
	Blank Kind = iota
	Comment
	Section
	Entry
)

// Line is one physical line, kept so edits preserve comments and layout.
type Line struct {
	Kind    Kind
	Text    string // the line as written
	Value   string // for Entry lines: Text without an inline comment
	Section string // section the line belongs to
}

// Entry is a manifest item: an app line inside a section.
type Item struct {
	Section string
	Text    string
}

// File is a parsed manifest.
type File struct {
	Lines []Line
}

var (
	sectionRe       = regexp.MustCompile(`^\[([^\]]+)\]\s*$`)
	inlineCommentRe = regexp.MustCompile(`\s+#.*$`)
)

// Parse reads a manifest.
func Parse(r io.Reader) (*File, error) {
	f := &File{}
	section := ""
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		text := strings.TrimRight(sc.Text(), "\r")
		trimmed := strings.TrimSpace(text)
		switch {
		case trimmed == "":
			f.Lines = append(f.Lines, Line{Kind: Blank, Text: text, Section: section})
		case strings.HasPrefix(trimmed, "#"):
			f.Lines = append(f.Lines, Line{Kind: Comment, Text: text, Section: section})
		case sectionRe.MatchString(trimmed):
			section = sectionRe.FindStringSubmatch(trimmed)[1]
			f.Lines = append(f.Lines, Line{Kind: Section, Text: text, Section: section})
		default:
			value := strings.TrimSpace(inlineCommentRe.ReplaceAllString(text, ""))
			if value == "" {
				f.Lines = append(f.Lines, Line{Kind: Comment, Text: text, Section: section})
				continue
			}
			f.Lines = append(f.Lines, Line{Kind: Entry, Text: text, Value: value, Section: section})
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return f, nil
}

// Load parses the manifest at path.
func Load(path string) (*File, error) {
	fh, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer fh.Close()
	return Parse(fh)
}

// Ensure creates the manifest with Template if it does not exist.
// It reports whether the file was created.
func Ensure(path string) (bool, error) {
	if _, err := os.Stat(path); err == nil {
		return false, nil
	} else if !os.IsNotExist(err) {
		return false, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	if err := os.WriteFile(path, []byte(Template), 0o644); err != nil {
		return false, err
	}
	return true, nil
}

// Save writes the manifest atomically.
func (f *File) Save(path string) error {
	var b strings.Builder
	for _, l := range f.Lines {
		b.WriteString(l.Text)
		b.WriteByte('\n')
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".pkgringfile-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.WriteString(b.String()); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// Entries returns every item, in file order.
func (f *File) Entries() []Item {
	var out []Item
	for _, l := range f.Lines {
		if l.Kind == Entry && l.Section != "" {
			out = append(out, Item{Section: l.Section, Text: l.Value})
		}
	}
	return out
}

// Sections returns the section names that contain entries, in file order.
func (f *File) Sections() []string {
	var out []string
	seen := map[string]bool{}
	for _, e := range f.Entries() {
		if !seen[e.Section] {
			seen[e.Section] = true
			out = append(out, e.Section)
		}
	}
	return out
}

// EntriesFor returns the items of one section.
func (f *File) EntriesFor(section string) []string {
	var out []string
	for _, e := range f.Entries() {
		if e.Section == section {
			out = append(out, e.Text)
		}
	}
	return out
}

// Add appends an item at the end of its section, creating the section if needed.
func (f *File) Add(section, value string) {
	header := -1
	for i, l := range f.Lines {
		if l.Kind == Section && l.Section == section {
			header = i
			break
		}
	}
	if header == -1 {
		f.Lines = append(f.Lines,
			Line{Kind: Blank},
			Line{Kind: Section, Text: "[" + section + "]", Section: section},
			Line{Kind: Entry, Text: value, Value: value, Section: section},
		)
		return
	}
	end := len(f.Lines)
	for i := header + 1; i < len(f.Lines); i++ {
		if f.Lines[i].Kind == Section {
			end = i
			break
		}
	}
	insert := end
	for insert > header+1 && f.Lines[insert-1].Kind == Blank {
		insert--
	}
	f.Lines = append(f.Lines, Line{})
	copy(f.Lines[insert+1:], f.Lines[insert:])
	f.Lines[insert] = Line{Kind: Entry, Text: value, Value: value, Section: section}
}

// Set rewrites matching entry lines of one section and reports the previous
// values.
func (f *File) Set(section string, match func(Item) bool, value string) []string {
	var old []string
	for i, l := range f.Lines {
		if l.Kind != Entry || l.Section != section {
			continue
		}
		if !match(Item{Section: section, Text: l.Value}) || l.Value == value {
			continue
		}
		old = append(old, l.Value)
		f.Lines[i].Text = value
		f.Lines[i].Value = value
	}
	return old
}

// RemoveIf drops entries for which drop returns true and reports them.
func (f *File) RemoveIf(drop func(Item) bool) []Item {
	var removed []Item
	out := make([]Line, 0, len(f.Lines))
	for _, l := range f.Lines {
		if l.Kind == Entry && l.Section != "" && drop(Item{Section: l.Section, Text: l.Value}) {
			removed = append(removed, Item{Section: l.Section, Text: l.Value})
			continue
		}
		out = append(out, l)
	}
	f.Lines = out
	return removed
}

// Dedupe drops repeated items (same key), keeping the first, and reports them.
func (f *File) Dedupe(key func(Item) string) []Item {
	seen := map[string]bool{}
	return f.RemoveIf(func(e Item) bool {
		k := key(e)
		if seen[k] {
			return true
		}
		seen[k] = true
		return false
	})
}

// String renders the manifest, mostly for debugging.
func (f *File) String() string {
	var b strings.Builder
	for _, l := range f.Lines {
		fmt.Fprintln(&b, l.Text)
	}
	return b.String()
}
