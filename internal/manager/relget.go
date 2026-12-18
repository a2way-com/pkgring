package manager

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Relget installs Relget release artifacts through the relget CLI,
// so relget owns asset matching, extraction and its own state.
type Relget struct {
	installed listCache
	rowsCache rowCache
}

type rowCache struct {
	once sync.Once
	rows []relgetRow
	err  error
}

func (c *rowCache) get(load func() ([]relgetRow, error)) ([]relgetRow, error) {
	c.once.Do(func() { c.rows, c.err = load() })
	return c.rows, c.err
}

func (*Relget) Name() string { return "relget" }
func (*Relget) Bin() string  { return "relget" }

func (*Relget) Location() string {
	if dir := os.Getenv("RELGET_BIN_DIR"); dir != "" {
		return dir
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "bin")
}

// Normalize maps an item to host/project, the identity relget records.
// The host is required, exactly as relget parses specs.
func (*Relget) Normalize(item string) string {
	item = strings.TrimPrefix(item, "https://")
	item = strings.TrimPrefix(item, "http://")
	if i := strings.LastIndex(item, "@"); i > strings.LastIndex(item, "/") {
		item = item[:i]
	}
	return item
}

func (*Relget) Line(name string) string { return name }

type relgetRow struct {
	Host      string `json:"host"`
	Project   string `json:"project"`
	Requested string `json:"requested"`
	Tag       string `json:"tag"`
}

func (g *Relget) rows() ([]relgetRow, error) {
	return g.rowsCache.get(func() ([]relgetRow, error) {
		out, err := output("relget", "list", "--json")
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(out) == "" {
			return nil, nil
		}
		var rows []relgetRow
		if err := json.Unmarshal([]byte(out), &rows); err != nil {
			return nil, err
		}
		return rows, nil
	})
}

// DesiredLine reports the manifest line matching the installed state.
// It declines when the project has several installed tags, since the
// manifest cannot represent which one is meant.
func (g *Relget) DesiredLine(installed string) (string, bool) {
	rows, err := g.rows()
	if err != nil {
		return "", false
	}
	base := g.Normalize(installed)
	count := 0
	requested := ""
	for _, r := range rows {
		if r.Host+"/"+r.Project == base {
			count++
			requested = r.Requested
		}
	}
	if count != 1 {
		return "", false
	}
	if requested == "" {
		return base, true
	}
	return base + "@" + requested, true
}

// Has compares app identity, ignoring a recorded pin.
func (g *Relget) Has(item string) (bool, error) {
	want := g.Normalize(item)
	names, err := g.Installed()
	if err != nil {
		return false, err
	}
	for _, n := range names {
		if g.Normalize(n) == want {
			return true, nil
		}
	}
	return false, nil
}

func (g *Relget) Installed() ([]string, error) {
	return g.installed.get(func() ([]string, error) {
		rows, err := g.rows()
		if err != nil {
			return nil, err
		}
		count := map[string]int{}
		for _, r := range rows {
			count[r.Host+"/"+r.Project]++
		}
		seen := map[string]bool{}
		var names []string
		for _, r := range rows {
			base := r.Host + "/" + r.Project
			name := base
			// Keep an explicit pin only when the project has one installed tag.
			if count[base] == 1 && r.Requested != "" {
				name = base + "@" + r.Requested
			}
			if !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
		return names, nil
	})
}

func (*Relget) Install(item string, extra ...string) error {
	return run("relget", append([]string{"install", item}, extra...)...)
}

func (*Relget) Uninstall(item string, extra ...string) error {
	return run("relget", append([]string{"remove", item}, extra...)...)
}

func (*Relget) Update(items []string) error {
	for _, item := range items {
		if err := run("relget", "update", item); err != nil {
			return err
		}
	}
	return nil
}
