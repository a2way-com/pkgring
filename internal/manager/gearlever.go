package manager

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Gearlever manages AppImages integrated by Gear Lever, itself a Flatpak
// app. A manifest entry is an AppImage update source, the identity Gear Lever
// uses; an app without a source is tracked by name.
type Gearlever struct {
	installed    listCache
	rowsCache    rowCache[gearleverApp]
	updatesCache rowCache[gearleverApp]
	sources      map[string]string
	config       map[string]map[string]string
}

type gearleverApp struct {
	Name           string `json:"name"`
	Path           string `json:"path"`
	CurrentVersion string `json:"current_version"`
	Manager        string `json:"manager"`
	Embedded       bool   `json:"embedded_source"`
}

type gearleverList struct {
	Installed []gearleverApp `json:"installed"`
	Updates   []gearleverApp `json:"updates"`
}

func (*Gearlever) Name() string { return "gearlever" }
func (*Gearlever) Bin() string  { return "flatpak" }

// Available looks for the Gear Lever Flatpak, not just the flatpak binary.
func (*Gearlever) Available() bool {
	if _, err := exec.LookPath("flatpak"); err != nil {
		return false
	}
	return exec.Command("flatpak", "info", gearleverAppID).Run() == nil
}

// gearlever runs the Gear Lever CLI. Gear Lever only reads the option from
// the first argument, so callers pass it first.
func gearlever(args ...string) error {
	return run("flatpak", append([]string{"run", gearleverAppID}, args...)...)
}

func gearleverOutput(args ...string) (string, error) {
	return output("flatpak", append([]string{"run", gearleverAppID}, args...)...)
}

func (g *Gearlever) rows() ([]gearleverApp, error) {
	return g.rowsCache.get(func() ([]gearleverApp, error) {
		out, err := gearleverOutput("--list-installed", "--json")
		if err != nil {
			return nil, err
		}
		var list gearleverList
		if err := json.Unmarshal([]byte(out), &list); err != nil {
			return nil, err
		}
		return list.Installed, nil
	})
}

// updates lists the integrated apps Gear Lever has an update for.
func (g *Gearlever) updates() ([]gearleverApp, error) {
	return g.updatesCache.get(func() ([]gearleverApp, error) {
		out, err := gearleverOutput("--list-updates", "--json")
		if err != nil {
			return nil, err
		}
		var list gearleverList
		if err := json.Unmarshal([]byte(out), &list); err != nil {
			return nil, err
		}
		return list.Updates, nil
	})
}

// conf reads Gear Lever's ini config once.
func (g *Gearlever) conf() map[string]map[string]string {
	if g.config != nil {
		return g.config
	}
	g.config = map[string]map[string]string{}
	if path := gearleverConfigPath(); path != "" {
		f, err := os.Open(path)
		if err == nil {
			g.config, _ = iniSections(f)
			f.Close()
		}
	}
	return g.config
}

// configSource is the update source stored for an app. handled reports
// whether a custom source is configured at all: if it is, the embedded one
// must not be used instead.
func (g *Gearlever) configSource(path string) (source string, handled bool) {
	sec := g.conf()["app."+md5Hex(path)+".update_manager"]
	switch sec["manager"] {
	case "":
		return "", false
	case "GithubUpdater":
		repo, glob := sec["repo"], sec["repo_filename"]
		if repo != "" && glob != "" {
			return "https://github.com/" + repo + ":" + strings.TrimSuffix(glob, ".zsync"), true
		}
	case "StaticFileUpdater":
		if u := sec["url"]; u != "" {
			return strings.TrimSuffix(u, ".zsync"), true
		}
	}
	return "", true
}

// sourceOf is the identity of an integrated app: its configured source, else
// the source embedded in the AppImage, else empty.
func (g *Gearlever) sourceOf(app gearleverApp) string {
	if s, ok := g.sources[app.Path]; ok {
		return s
	}
	s, custom := g.configSource(app.Path)
	if !custom {
		s = parseUpdInfo(updInfo(app.Path))
	}
	if g.sources == nil {
		g.sources = map[string]string{}
	}
	g.sources[app.Path] = s
	return s
}

func (g *Gearlever) Installed() ([]string, error) {
	return g.installed.get(func() ([]string, error) {
		rows, err := g.rows()
		if err != nil {
			return nil, err
		}
		seen := map[string]bool{}
		var ids []string
		for _, r := range rows {
			id := g.sourceOf(r)
			if id == "" {
				id = r.Name
			}
			if id != "" && !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
		return ids, nil
	})
}

func (g *Gearlever) Has(item string) (bool, error) {
	want := normalizeID(item)
	rows, err := g.rows()
	if err != nil {
		return false, err
	}
	for _, r := range rows {
		if normalizeID(r.Name) == want {
			return true, nil
		}
		if src := g.sourceOf(r); src != "" && normalizeID(src) == want {
			return true, nil
		}
	}
	return false, nil
}

// Normalize maps an entry to Gear Lever's identity: the source when the app
// has one, otherwise its name. A name that resolves to an installed app with
// a source maps to that source, so discover can upgrade old entries.
func (g *Gearlever) Normalize(item string) string {
	want := normalizeID(item)
	rows, err := g.rows()
	if err != nil {
		return want
	}
	for _, r := range rows {
		src := g.sourceOf(r)
		if src != "" && normalizeID(src) == want {
			return want
		}
		if normalizeID(r.Name) == want {
			if src != "" {
				return normalizeID(src)
			}
			return want
		}
	}
	return want
}

// Line writes the manifest form: https is the default scheme, so it is
// omitted, matching relget and composeget entries.
func (*Gearlever) Line(name string) string {
	return strings.TrimPrefix(name, "https://")
}

// DesiredLine rewrites a bare app name to its source when discover sees one.
func (*Gearlever) DesiredLine(installed string) (string, bool) {
	if !strings.Contains(installed, "://") {
		return installed, false
	}
	return strings.TrimPrefix(installed, "https://"), true
}

// Location is the folder or folders holding the integrated AppImages.
func (g *Gearlever) Location() string {
	rows, err := g.rows()
	if err != nil {
		return ""
	}
	seen := map[string]bool{}
	var dirs []string
	for _, r := range rows {
		dir := filepath.Dir(r.Path)
		if !seen[dir] {
			seen[dir] = true
			dirs = append(dirs, dir)
		}
	}
	return strings.Join(dirs, ", ")
}

func (g *Gearlever) Describe() ([]string, error) {
	rows, err := g.rows()
	if err != nil {
		return nil, err
	}
	var out []string
	for _, r := range rows {
		version := r.CurrentVersion
		if version == "" {
			version = "?"
		}
		updater := r.Manager
		if updater == "" {
			updater = "no updater"
		} else if r.Embedded {
			updater += "|embedded"
		}
		out = append(out, fmt.Sprintf("%s [%s] [%s] %s", r.Name, version, updater, r.Path))
	}
	return out, nil
}

// Install downloads an entry's AppImage and hands it to Gear Lever, which
// owns integration. It only works for entries that carry a source; a bare
// app name is reported as skipped. An integrated copy is replaced only when
// Gear Lever reports an update for it: Gear Lever's CLI never sets
// updating_from, so --replace alone would not replace anything, and the old
// copy has to be removed first.
func (g *Gearlever) Install(item string, extra ...string) error {
	src, err := parseSource(item)
	if err != nil {
		return &SkippedError{Reason: err.Error()}
	}
	paths, err := g.paths(item)
	if err != nil {
		return err
	}
	if len(paths) > 0 {
		updates, err := g.updates()
		if err != nil {
			return err
		}
		pending := map[string]bool{}
		for _, u := range updates {
			pending[u.Path] = true
		}
		found := false
		for _, p := range paths {
			if pending[p] {
				found = true
				break
			}
		}
		if !found {
			return nil
		}
	}
	url, err := resolveDownload(src)
	if err != nil {
		return err
	}
	file, err := downloadAppImage(url)
	if err != nil {
		return err
	}
	defer os.Remove(file)
	for _, p := range paths {
		if err := gearlever("--remove", p, "--yes"); err != nil {
			return err
		}
	}
	return gearlever(append([]string{"--integrate", file, "--yes", "--replace"}, extra...)...)
}

func (g *Gearlever) Uninstall(item string, extra ...string) error {
	paths, err := g.paths(item)
	if err != nil {
		return err
	}
	if len(paths) == 0 {
		return fmt.Errorf("%s is not integrated", item)
	}
	for _, p := range paths {
		if err := gearlever(append([]string{"--remove", p, "--yes"}, extra...)...); err != nil {
			return err
		}
	}
	return nil
}

// paths resolves an entry (source or name) to the integrated AppImage files.
func (g *Gearlever) paths(item string) ([]string, error) {
	want := normalizeID(item)
	rows, err := g.rows()
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var paths []string
	for _, r := range rows {
		src := g.sourceOf(r)
		if normalizeID(r.Name) != want && (src == "" || normalizeID(src) != want) {
			continue
		}
		if !seen[r.Path] {
			seen[r.Path] = true
			paths = append(paths, r.Path)
		}
	}
	return paths, nil
}

// Update lets Gear Lever update every integrated AppImage.
func (*Gearlever) Update([]string) error {
	return gearlever("--update", "--all", "--yes")
}
