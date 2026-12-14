package manager

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode"
)

// Cargo is crates installed with `cargo install`.
type Cargo struct{ installed listCache }

func (*Cargo) Name() string { return "cargo" }
func (*Cargo) Bin() string  { return "cargo" }

func cargoBin() string {
	home := os.Getenv("CARGO_HOME")
	if home == "" {
		userHome, _ := os.UserHomeDir()
		home = filepath.Join(userHome, ".cargo")
	}
	return filepath.Join(home, "bin")
}

func (*Cargo) Location() string             { return cargoBin() }
func (*Cargo) Normalize(item string) string { return item }
func (*Cargo) Line(name string) string      { return name }

func (c *Cargo) Installed() ([]string, error) {
	return c.installed.get(func() ([]string, error) {
		out, err := output("cargo", "install", "--list")
		if err != nil {
			return nil, err
		}
		var names []string
		for _, l := range lines(out) {
			f := strings.Fields(l)
			if len(f) >= 2 && strings.HasPrefix(f[1], "v") && len(f[1]) > 1 && unicode.IsDigit(rune(f[1][1])) {
				names = append(names, f[0])
			}
		}
		return names, nil
	})
}

func (*Cargo) Install(item string, extra ...string) error {
	return run("cargo", cmdArgs([]string{"install"}, extra, item)...)
}

func (*Cargo) Uninstall(item string, extra ...string) error {
	return run("cargo", cmdArgs([]string{"uninstall"}, extra, item)...)
}

func (*Cargo) Update(items []string) error {
	if _, err := exec.LookPath("cargo-install-update"); err == nil {
		return run("cargo", "install-update", "-a")
	}
	for _, item := range items {
		if err := run("cargo", "install", "--force", item); err != nil {
			return err
		}
	}
	return nil
}
