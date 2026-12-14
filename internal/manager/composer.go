package manager

import (
	"fmt"
	"strings"
)

// Composer is the global Composer project.
type Composer struct{ installed listCache }

func (*Composer) Name() string { return "composer" }
func (*Composer) Bin() string  { return "composer" }

func (*Composer) Location() string {
	out, err := output("composer", "global", "config", "bin-dir", "--absolute")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

func (*Composer) Normalize(item string) string { return item }
func (*Composer) Line(name string) string      { return name }

func (c *Composer) Installed() ([]string, error) {
	return c.installed.get(func() ([]string, error) {
		out, err := output("composer", "global", "show", "--direct")
		if err != nil {
			return nil, err
		}
		var names []string
		for _, l := range lines(out) {
			f := strings.Fields(l)
			if len(f) < 2 || !strings.Contains(f[0], "/") {
				continue
			}
			v := strings.TrimPrefix(f[1], "v")
			if v != "" && v[0] >= '0' && v[0] <= '9' {
				names = append(names, f[0])
			}
		}
		return names, nil
	})
}

func (*Composer) Install(item string, extra ...string) error {
	return run("composer", cmdArgs([]string{"global", "require"}, extra, item)...)
}

func (*Composer) Uninstall(item string, extra ...string) error {
	return run("composer", cmdArgs([]string{"global", "remove"}, extra, item)...)
}

// Validate keeps Composer from prompting for a package when the name is
// not a vendor/package pair.
func (*Composer) Validate(item string) error {
	if !strings.Contains(item, "/") {
		return fmt.Errorf("composer expects vendor/package, e.g. composer:laravel/installer")
	}
	return nil
}

func (*Composer) Update([]string) error {
	return run("composer", "global", "update", "--no-interaction")
}
