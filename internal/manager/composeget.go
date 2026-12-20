package manager

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// Composeget manages Compose Apps through the composeget CLI, which clones
// apps from code forges and drives their compose lifecycle. The app folders
// are its state, and each checkout's git origin identifies it.
type Composeget struct {
	installed listCache
	rowsCache rowCache[composegetRow]
}

type composegetRow struct {
	Name   string `json:"name"`
	Origin string `json:"origin"`
}

func (*Composeget) Name() string { return "composeget" }
func (*Composeget) Bin() string  { return "composeget" }

// Location is the apps folder composeget scans.
func (*Composeget) Location() string {
	if dir := os.Getenv("COMPOSEGET_APPS_DIR"); dir != "" {
		return dir
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Apps")
}

// Normalize maps an item to host/project, the identity of a checkout's
// origin, dropping a URL prefix, a @ref pin and a .git suffix.
func (*Composeget) Normalize(item string) string {
	item = strings.TrimPrefix(item, "https://")
	item = strings.TrimPrefix(item, "http://")
	item = strings.TrimRight(item, "/")
	if i := strings.LastIndex(item, "@"); i > strings.LastIndex(item, "/") {
		item = item[:i]
	}
	return strings.TrimSuffix(item, ".git")
}

func (*Composeget) Line(name string) string { return name }

func (c *Composeget) rows() ([]composegetRow, error) {
	return c.rowsCache.get(func() ([]composegetRow, error) {
		out, err := output("composeget", "list", "--json")
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(out) == "" {
			return nil, nil
		}
		var rows []composegetRow
		if err := json.Unmarshal([]byte(out), &rows); err != nil {
			return nil, err
		}
		return rows, nil
	})
}

// Has matches the item against an app's origin or folder name, since
// composeget accepts either as an app identity.
func (c *Composeget) Has(item string) (bool, error) {
	want := c.Normalize(item)
	rows, err := c.rows()
	if err != nil {
		return false, err
	}
	for _, r := range rows {
		if strings.EqualFold(r.Origin, want) || strings.EqualFold(r.Name, want) {
			return true, nil
		}
	}
	return false, nil
}

func (c *Composeget) Installed() ([]string, error) {
	return c.installed.get(func() ([]string, error) {
		rows, err := c.rows()
		if err != nil {
			return nil, err
		}
		seen := map[string]bool{}
		var names []string
		for _, r := range rows {
			name := r.Origin
			if name == "" {
				name = r.Name // a hand-made app has no forge identity
			}
			if !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
		return names, nil
	})
}

func (*Composeget) Install(item string, extra ...string) error {
	return run("composeget", append([]string{"install", item}, extra...)...)
}

func (*Composeget) Uninstall(item string, extra ...string) error {
	return run("composeget", append([]string{"uninstall", item}, extra...)...)
}

func (*Composeget) Update(items []string) error {
	return run("composeget", append([]string{"update"}, items...)...)
}
