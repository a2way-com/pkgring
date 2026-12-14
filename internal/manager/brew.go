package manager

import (
	"slices"
	"strings"
)

// Brew is Homebrew (formulae and casks).
type Brew struct{ installed listCache }

func (*Brew) Name() string { return "brew" }
func (*Brew) Bin() string  { return "brew" }

func (*Brew) Location() string {
	out, err := output("brew", "--prefix")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

func (*Brew) Normalize(item string) string {
	return strings.TrimPrefix(item, "cask:")
}

func (*Brew) Line(name string) string {
	casks, err := output("brew", "list", "--cask")
	if err == nil && slices.Contains(lines(casks), name) {
		return "cask:" + name
	}
	return name
}

func (b *Brew) Installed() ([]string, error) {
	return b.installed.get(func() ([]string, error) {
		out, err := output("brew", "leaves", "--installed-on-request")
		if err != nil {
			out, err = output("brew", "leaves")
		}
		if err != nil {
			return nil, err
		}
		names := lines(out)
		if casks, err := output("brew", "list", "--cask"); err == nil {
			names = append(names, lines(casks)...)
		}
		return names, nil
	})
}

func (*Brew) Install(item string, extra ...string) error {
	if name, ok := strings.CutPrefix(item, "cask:"); ok {
		return run("brew", cmdArgs([]string{"install", "--cask"}, extra, name)...)
	}
	return run("brew", cmdArgs([]string{"install"}, extra, item)...)
}

func (*Brew) Uninstall(item string, extra ...string) error {
	if name, ok := strings.CutPrefix(item, "cask:"); ok {
		return run("brew", cmdArgs([]string{"uninstall", "--cask"}, extra, name)...)
	}
	return run("brew", cmdArgs([]string{"uninstall"}, extra, item)...)
}

func (*Brew) Update([]string) error {
	if err := run("brew", "update"); err != nil {
		return err
	}
	return run("brew", "upgrade")
}
