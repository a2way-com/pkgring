// Package cli implements the pkgring command line.
package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/a2way-com/pkgring/internal/manager"
	"github.com/a2way-com/pkgring/internal/manifest"
)

// Version is the released version. Override it at build time with:
//
//	go build -ldflags "-X github.com/a2way-com/pkgring/internal/cli.Version=1.2.3"
var Version = "dev"

const usage = `pkgring - one manifest (~/Pkgringfile), every package manager.

  pkgring list       show the manifest
  pkgring installed  show what each manager has and where
  pkgring check      list manifest entries that are not installed
  pkgring install    install the manifest, or one app as manager:app
  pkgring uninstall  remove one app: manager:app
  pkgring update     update every manager
  pkgring discover   add installed apps to the manifest
  pkgring clean      drop duplicates and uninstalled entries
  pkgring sync       discover and clean in one go
  pkgring edit       open the manifest in $EDITOR
  pkgring version    print the version
  pkgring completions bash|zsh|fish

Flags: --json (list, installed, check), --dry-run (install, update),
       --manager=NAME (install one manager), --save (clean); other arguments
       go to the manager (install, uninstall).`

type app struct {
	out      io.Writer
	errOut   io.Writer
	path     string
	file     *manifest.File
	managers map[string]manager.Manager
}

type appJSON struct {
	Manager string `json:"manager"`
	Name    string `json:"name"`
}

type managerJSON struct {
	Name     string   `json:"name"`
	Location string   `json:"location"`
	Apps     []string `json:"apps"`
}

// Run executes one pkgring invocation and returns the exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stdout, usage)
		return 0
	}
	cmd := args[0]
	switch cmd {
	case "help", "-h", "--help":
		fmt.Fprintln(stdout, usage)
		return 0
	case "version", "-v", "--version":
		fmt.Fprintf(stdout, "pkgring %s\n", Version)
		return 0
	case "completions":
		return completions(args[1:], stdout, stderr)
	case "list", "installed", "check", "install", "uninstall", "update",
		"discover", "clean", "sync", "edit":
	default:
		fmt.Fprintln(stdout, usage)
		return 0
	}

	path := os.Getenv("PKGRINGFILE")
	if path == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			fmt.Fprintf(stderr, "pkgring: %v\n", err)
			return 1
		}
		path = filepath.Join(home, manifest.DefaultName)
	}
	created, err := manifest.Ensure(path)
	if err != nil {
		fmt.Fprintf(stderr, "pkgring: %v\n", err)
		return 1
	}
	if created {
		fmt.Fprintf(stderr, "pkgring: created %s\n", path)
	}
	if needsLock(cmd, args[1:]) {
		unlock, err := manifest.Lock(path)
		if err != nil {
			fmt.Fprintf(stderr, "pkgring: %v\n", err)
			return 1
		}
		defer unlock()
	}
	f, err := manifest.Load(path)
	if err != nil {
		fmt.Fprintf(stderr, "pkgring: %v\n", err)
		return 1
	}
	a := &app{out: stdout, errOut: stderr, path: path, file: f}

	switch cmd {
	case "list":
		return a.list(args[1:])
	case "installed":
		return a.installed(args[1:])
	case "check":
		return a.check(args[1:])
	case "install":
		return a.install(args[1:])
	case "uninstall":
		return a.uninstall(args[1:])
	case "update":
		return a.update(args[1:])
	case "discover":
		return a.discover()
	case "clean":
		return a.clean(args[1:])
	case "sync":
		return a.sync()
	case "edit":
		return a.edit()
	}
	return 0
}

// mgr returns one instance per manager name, so its installed-list cache
// is shared for the whole run.
func (a *app) mgr(name string) (manager.Manager, bool) {
	if m, ok := a.managers[name]; ok {
		return m, true
	}
	m, ok := manager.Get(name)
	if !ok {
		return nil, false
	}
	if a.managers == nil {
		a.managers = map[string]manager.Manager{}
	}
	a.managers[name] = m
	return m, true
}

// needsLock reports whether a command may write the manifest.
func needsLock(cmd string, args []string) bool {
	switch cmd {
	case "install", "uninstall", "discover", "sync", "edit":
		return true
	case "clean":
		for _, a := range args {
			if a == "--save" {
				return true
			}
		}
	}
	return false
}

// extractFlag removes one flag from args.
func extractFlag(args []string, flag string) ([]string, bool) {
	rest := make([]string, 0, len(args))
	found := false
	for _, a := range args {
		if a == flag {
			found = true
			continue
		}
		rest = append(rest, a)
	}
	return rest, found
}

// extractValueFlag removes --flag=value or --flag value from args.
func extractValueFlag(args []string, flag string) ([]string, string, bool) {
	rest := make([]string, 0, len(args))
	value := ""
	found := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == flag {
			found = true
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				value = args[i+1]
				i++
			}
			continue
		}
		if v, ok := strings.CutPrefix(arg, flag+"="); ok {
			found = true
			value = v
			continue
		}
		rest = append(rest, arg)
	}
	return rest, value, found
}

func entriesJSON(entries []manifest.Item) []appJSON {
	out := make([]appJSON, 0, len(entries))
	for _, e := range entries {
		out = append(out, appJSON{Manager: e.Section, Name: e.Text})
	}
	return out
}

func (a *app) printJSON(v any) int {
	enc := json.NewEncoder(a.out)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		a.warn("json", err)
		return 1
	}
	return 0
}

func (a *app) list(args []string) int {
	_, asJSON := extractFlag(args, "--json")
	entries := a.file.Entries()
	if asJSON {
		return a.printJSON(struct {
			Apps []appJSON `json:"apps"`
		}{entriesJSON(entries)})
	}
	for _, e := range entries {
		fmt.Fprintf(a.out, "%-9s %s\n", e.Section, e.Text)
	}
	return 0
}

func (a *app) installed(args []string) int {
	_, asJSON := extractFlag(args, "--json")
	managers := make([]managerJSON, 0, 6)
	for _, m := range manager.All() {
		if !manager.Available(m) {
			continue
		}
		location := m.Location()
		var apps []string
		if d, ok := m.(manager.Describer); ok {
			items, err := d.Describe()
			if err != nil {
				a.warn(m.Name(), err)
				continue
			}
			apps = items
		} else {
			names, err := m.Installed()
			if err != nil {
				a.warn(m.Name(), err)
				continue
			}
			apps = names
		}
		if apps == nil {
			apps = []string{}
		}
		managers = append(managers, managerJSON{Name: m.Name(), Location: location, Apps: apps})
		if asJSON {
			continue
		}
		fmt.Fprintf(a.out, "[%s] %s\n", m.Name(), location)
		for _, app := range apps {
			fmt.Fprintf(a.out, "  %s\n", app)
		}
	}
	if asJSON {
		return a.printJSON(struct {
			Managers []managerJSON `json:"managers"`
		}{managers})
	}
	return 0
}

func (a *app) check(args []string) int {
	_, asJSON := extractFlag(args, "--json")
	missing := []appJSON{}
	for _, e := range a.file.Entries() {
		if manager.Skippable(e.Text) {
			continue
		}
		m, ok := a.mgr(e.Section)
		if !ok {
			continue
		}
		has := false
		if manager.Available(m) {
			var err error
			has, err = manager.Has(m, e.Text)
			if err != nil {
				a.warn(e.Section+" "+e.Text, err)
			}
		}
		if !has {
			missing = append(missing, appJSON{Manager: e.Section, Name: e.Text})
			if !asJSON {
				fmt.Fprintf(a.out, "missing  %-9s %s\n", e.Section, e.Text)
			}
		}
	}
	if asJSON {
		code := 0
		if len(missing) > 0 {
			code = 1
		}
		if rc := a.printJSON(struct {
			Missing []appJSON `json:"missing"`
			OK      bool      `json:"ok"`
		}{missing, len(missing) == 0}); rc != 0 {
			return rc
		}
		return code
	}
	if len(missing) == 0 {
		fmt.Fprintf(a.out, "everything in %s is installed\n", a.path)
		return 0
	}
	return 1
}

func (a *app) install(args []string) int {
	args, dry := extractFlag(args, "--dry-run")
	args, only, filtered := extractValueFlag(args, "--manager")
	if filtered {
		if only == "" {
			fmt.Fprintln(a.errOut, "pkgring: --manager needs a name")
			return 1
		}
		if len(args) > 0 {
			fmt.Fprintln(a.errOut, "pkgring: use --manager or manager:app, not both")
			return 1
		}
		m, ok := a.mgr(only)
		if !ok {
			fmt.Fprintf(a.errOut, "pkgring: unknown manager %q\n", only)
			return 1
		}
		if !manager.Available(m) {
			fmt.Fprintf(a.errOut, "pkgring: %s is not installed here\n", only)
			return 1
		}
		if a.installSection(only, dry) {
			return 1
		}
		return 0
	}
	if len(args) > 0 {
		if strings.HasPrefix(args[0], "-") {
			fmt.Fprintf(a.errOut, "pkgring: unknown flag %q (install flags: --dry-run, --manager=NAME)\n", args[0])
			return 1
		}
		return a.installOne(args, dry)
	}
	failed := false
	for _, section := range a.file.Sections() {
		if a.installSection(section, dry) {
			failed = true
		}
	}
	if failed {
		return 1
	}
	return 0
}

// installSection installs one manager's entries and reports whether any failed.
func (a *app) installSection(section string, dry bool) bool {
	m, ok := a.mgr(section)
	if !ok {
		return false
	}
	if !manager.Available(m) {
		fmt.Fprintf(a.errOut, "pkgring: skipping %s (manager not installed)\n", section)
		return false
	}
	failed := false
	for _, item := range a.file.EntriesFor(section) {
		fmt.Fprintf(a.out, "==> %s: %s\n", section, item)
		if dry {
			continue
		}
		if err := m.Install(item); err != nil {
			var skip *manager.SkippedError
			if errors.As(err, &skip) {
				fmt.Fprintf(a.out, "skipped %s: %s (%s)\n", section, item, skip.Reason)
				continue
			}
			a.warn(section+" "+item, err)
			failed = true
		}
	}
	return failed
}

func (a *app) installOne(args []string, dry bool) int {
	m, item, ok := a.parseSpec(args[0])
	if !ok {
		return 1
	}
	if !manager.Available(m) {
		fmt.Fprintf(a.errOut, "pkgring: %s is not installed here\n", m.Name())
		return 1
	}
	if err := a.validate(m, item); err != nil {
		a.warn(m.Name()+" "+item, err)
		return 1
	}
	fmt.Fprintf(a.out, "==> %s: %s\n", m.Name(), item)
	if dry {
		return 0
	}
	if err := m.Install(item, args[1:]...); err != nil {
		var skip *manager.SkippedError
		if errors.As(err, &skip) {
			fmt.Fprintf(a.out, "skipped %s: %s (%s)\n", m.Name(), item, skip.Reason)
			return 0
		}
		a.warn(m.Name()+" "+item, err)
		return 1
	}
	if a.tracked(m, item) {
		return 0
	}
	a.file.Add(m.Name(), item)
	if err := a.file.Save(a.path); err != nil {
		a.warn(a.path, err)
		return 1
	}
	fmt.Fprintf(a.out, "added %s: %s\n", m.Name(), item)
	return 0
}

func (a *app) uninstall(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(a.errOut, "pkgring: use manager:app, e.g. brew:jq")
		return 1
	}
	m, item, ok := a.parseSpec(args[0])
	if !ok {
		return 1
	}
	if !manager.Available(m) {
		fmt.Fprintf(a.errOut, "pkgring: %s is not installed here\n", m.Name())
		return 1
	}
	if err := a.validate(m, item); err != nil {
		a.warn(m.Name()+" "+item, err)
		return 1
	}
	fmt.Fprintf(a.out, "==> %s: %s\n", m.Name(), item)
	if err := m.Uninstall(item, args[1:]...); err != nil {
		a.warn(m.Name()+" "+item, err)
		return 1
	}
	want := m.Normalize(item)
	removed := a.file.RemoveIf(func(e manifest.Item) bool {
		return e.Section == m.Name() && m.Normalize(e.Text) == want
	})
	if len(removed) == 0 {
		return 0
	}
	if err := a.file.Save(a.path); err != nil {
		a.warn(a.path, err)
		return 1
	}
	for _, r := range removed {
		fmt.Fprintf(a.out, "removed %s: %s\n", r.Section, r.Text)
	}
	return 0
}

func (a *app) update(args []string) int {
	_, dry := extractFlag(args, "--dry-run")
	for _, section := range a.file.Sections() {
		m, ok := a.mgr(section)
		if !ok || !manager.Available(m) {
			continue
		}
		fmt.Fprintf(a.out, "==> %s\n", section)
		if dry {
			continue
		}
		if err := m.Update(a.file.EntriesFor(section)); err != nil {
			a.warn(section+" update", err)
		}
	}
	return 0
}

func (a *app) discover() int {
	changed := false
	for _, m := range manager.All() {
		if !manager.Available(m) {
			continue
		}
		names, err := m.Installed()
		if err != nil {
			a.warn(m.Name(), err)
			continue
		}
		for _, name := range names {
			if u, ok := m.(manager.LineUpdater); ok {
				if want, ok := u.DesiredLine(name); ok {
					old := a.file.Set(m.Name(), func(e manifest.Item) bool {
						return m.Normalize(e.Text) == m.Normalize(name) && e.Text != want
					}, want)
					for _, o := range old {
						fmt.Fprintf(a.out, "updated %s: %s -> %s\n", m.Name(), o, want)
						changed = true
					}
					if len(old) > 0 {
						continue
					}
				}
			}
			if a.tracked(m, name) {
				continue
			}
			line := m.Line(name)
			a.file.Add(m.Name(), line)
			fmt.Fprintf(a.out, "added %s: %s\n", m.Name(), line)
			changed = true
		}
	}
	if changed {
		if err := a.file.Save(a.path); err != nil {
			a.warn(a.path, err)
			return 1
		}
	}
	return 0
}

// sync reconciles the manifest with this machine: it adds installed apps
// that are missing and drops entries that are gone.
func (a *app) sync() int {
	if code := a.discover(); code != 0 {
		return code
	}
	return a.clean([]string{"--save"})
}

func (a *app) clean(args []string) int {
	_, save := extractFlag(args, "--save")
	seen := map[string]bool{}
	a.file.RemoveIf(func(e manifest.Item) bool {
		if manager.Skippable(e.Text) {
			return false
		}
		m, ok := a.mgr(e.Section)
		if !ok {
			return false
		}
		key := e.Section + ":" + m.Normalize(e.Text)
		if seen[key] {
			fmt.Fprintf(a.out, "duplicate  %-9s %s\n", e.Section, e.Text)
			return true
		}
		seen[key] = true
		if !manager.Available(m) {
			return false
		}
		has, err := manager.Has(m, e.Text)
		if err != nil {
			a.warn(e.Section+" "+e.Text, err)
			return false
		}
		if !has {
			fmt.Fprintf(a.out, "missing    %-9s %s\n", e.Section, e.Text)
			return true
		}
		return false
	})
	if !save {
		fmt.Fprintln(a.out, "(dry run: pkgring clean --save to apply)")
		return 0
	}
	if err := a.file.Save(a.path); err != nil {
		a.warn(a.path, err)
		return 1
	}
	fmt.Fprintf(a.out, "cleaned %s\n", a.path)
	return 0
}

func (a *app) edit() int {
	editor := os.Getenv("VISUAL")
	if editor == "" {
		editor = os.Getenv("EDITOR")
	}
	if editor == "" {
		fmt.Fprintln(a.errOut, "pkgring: set $EDITOR or $VISUAL")
		return 1
	}
	fields := strings.Fields(editor)
	cmd := exec.Command(fields[0], append(fields[1:], a.path)...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		a.warn("editor", err)
		return 1
	}
	return 0
}

func (a *app) parseSpec(spec string) (manager.Manager, string, bool) {
	name, item, found := strings.Cut(spec, ":")
	m, ok := a.mgr(name)
	if !ok || !found || item == "" {
		fmt.Fprintf(a.errOut, "pkgring: use manager:app, e.g. brew:jq (got %s)\n", spec)
		return nil, "", false
	}
	return m, item, true
}

func (a *app) tracked(m manager.Manager, item string) bool {
	want := m.Normalize(item)
	for _, e := range a.file.EntriesFor(m.Name()) {
		if m.Normalize(e) == want {
			return true
		}
	}
	return false
}

func (a *app) validate(m manager.Manager, item string) error {
	if v, ok := m.(manager.Validator); ok {
		return v.Validate(item)
	}
	return nil
}

func (a *app) warn(what string, err error) {
	fmt.Fprintf(a.errOut, "pkgring: %s: %v\n", what, err)
}
