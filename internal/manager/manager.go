// Package manager adapts each supported package manager to one interface.
package manager

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
)

// SkippedError reports an item a manager cannot handle, with a reason the
// CLI can show. The CLI skips it without failing the run.
type SkippedError struct {
	Reason string
}

func (e *SkippedError) Error() string { return "skipped: " + e.Reason }

// Manager is one package manager.
type Manager interface {
	Name() string
	Bin() string
	Location() string
	Install(item string, extra ...string) error
	Uninstall(item string, extra ...string) error
	Update(items []string) error
	Installed() ([]string, error)
	// Normalize maps a manifest item to the name Installed reports.
	Normalize(item string) string
	// Line maps an installed name to the manifest line that records it.
	Line(name string) string
}

// Validator can reject a manifest item before the manager runs.
type Validator interface {
	Validate(item string) error
}

// HasChecker can override the default installed check (flatpak does).
type HasChecker interface {
	Has(item string) (bool, error)
}

// LineUpdater can report the manifest line that matches installed state,
// for managers whose entries carry pins.
type LineUpdater interface {
	DesiredLine(installed string) (string, bool)
}

// Describer can list installed apps with more detail than Installed.
type Describer interface {
	Describe() ([]string, error)
}

// AvailableChecker can override the default PATH check, for a manager that
// is itself packaged by another tool (Gear Lever is a Flatpak app).
type AvailableChecker interface {
	Available() bool
}

// All returns every supported manager.
func All() []Manager {
	return []Manager{
		&Brew{},
		&Flatpak{},
		&Npm{},
		&Golang{},
		&Cargo{},
		&Composer{},
		&Relget{},
		&Composeget{},
		&Gearlever{},
	}
}

// Get finds a manager by its section name.
func Get(name string) (Manager, bool) {
	for _, m := range All() {
		if m.Name() == name {
			return m, true
		}
	}
	return nil, false
}

// Available reports whether the manager's binary is on PATH, unless the
// manager knows a better check.
func Available(m Manager) bool {
	if a, ok := m.(AvailableChecker); ok {
		return a.Available()
	}
	_, err := exec.LookPath(m.Bin())
	return err == nil
}

// Has reports whether a manifest item is installed.
func Has(m Manager, item string) (bool, error) {
	if h, ok := m.(HasChecker); ok {
		return h.Has(item)
	}
	names, err := m.Installed()
	if err != nil {
		return false, err
	}
	return slices.Contains(names, m.Normalize(item)), nil
}

// Skippable reports items that cannot be matched to an installed app,
// such as local flatpak bundles.
func Skippable(item string) bool {
	return strings.HasSuffix(item, ".flatpak") || strings.HasSuffix(item, ".flatpakref")
}

// listCache memoizes an Installed list for one manager instance.
type listCache struct {
	once  sync.Once
	names []string
	err   error
}

func (c *listCache) get(load func() ([]string, error)) ([]string, error) {
	c.once.Do(func() { c.names, c.err = load() })
	return c.names, c.err
}

// rowCache memoizes parsed manager output for one manager instance.
type rowCache[T any] struct {
	once sync.Once
	rows []T
	err  error
}

func (c *rowCache[T]) get(load func() ([]T, error)) ([]T, error) {
	c.once.Do(func() { c.rows, c.err = load() })
	return c.rows, c.err
}

// run executes a command attached to the terminal.
func run(bin string, args ...string) error {
	cmd := exec.Command(bin, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// output executes a command and returns its stdout.
func output(bin string, args ...string) (string, error) {
	out, err := exec.Command(bin, args...).Output()
	return string(out), err
}

// lines splits command output into non-empty trimmed lines.
func lines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// cmdArgs builds prefix..., extra..., last.
func cmdArgs(prefix, extra []string, last string) []string {
	out := make([]string, 0, len(prefix)+len(extra)+1)
	out = append(out, prefix...)
	out = append(out, extra...)
	if last != "" {
		out = append(out, last)
	}
	return out
}

// stripVersion removes a trailing @version, keeping a leading @scope intact.
func stripVersion(s string) string {
	if i := strings.LastIndex(s, "@"); i > 0 {
		return s[:i]
	}
	return s
}
