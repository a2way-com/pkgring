package manager

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Golang is `go install`ed binaries in GOBIN/GOPATH/bin.
type Golang struct{ installed listCache }

func (*Golang) Name() string { return "go" }
func (*Golang) Bin() string  { return "go" }

func goBin() string {
	if out, err := output("go", "env", "GOBIN"); err == nil {
		if dir := strings.TrimSpace(out); dir != "" {
			return dir
		}
	}
	out, _ := output("go", "env", "GOPATH")
	return filepath.Join(strings.TrimSpace(out), "bin")
}

func (*Golang) Location() string { return goBin() }

func (*Golang) Normalize(item string) string { return stripVersion(item) }
func (*Golang) Line(name string) string      { return name + "@latest" }

func (g *Golang) Installed() ([]string, error) {
	return g.installed.get(g.load)
}

func (*Golang) load() ([]string, error) {
	dir := goBin()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		out, err := exec.Command("go", "version", "-m", filepath.Join(dir, e.Name())).Output()
		if err != nil {
			continue
		}
		if p := modulePath(string(out)); p != "" {
			names = append(names, p)
		}
	}
	return names, nil
}

func modulePath(out string) string {
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		if len(f) >= 2 && f[0] == "path" {
			return f[1]
		}
	}
	return ""
}

func (*Golang) Install(item string, extra ...string) error {
	target := item
	if !strings.Contains(item, "@") {
		target += "@latest"
	}
	return run("go", cmdArgs([]string{"install"}, extra, target)...)
}

func (*Golang) Uninstall(item string, _ ...string) error {
	pkg := stripVersion(item)
	bin := filepath.Join(goBin(), filepath.Base(pkg))
	if err := os.Remove(bin); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (*Golang) Update(items []string) error {
	for _, item := range items {
		target := item
		if !strings.Contains(item, "@") {
			target += "@latest"
		}
		if err := run("go", "install", target); err != nil {
			return err
		}
	}
	return nil
}
