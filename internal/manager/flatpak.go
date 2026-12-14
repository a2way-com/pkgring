package manager

import (
	"slices"
	"strings"
)

// Flatpak is Flatpak applications across remotes and installations.
type Flatpak struct {
	installed listCache
	pairsList listCache
}

func (*Flatpak) Name() string { return "flatpak" }
func (*Flatpak) Bin() string  { return "flatpak" }

func (*Flatpak) Location() string {
	out, err := output("flatpak", "--installations")
	if err != nil {
		return ""
	}
	return strings.Join(lines(out), ", ")
}

// Normalize drops a pinned remote: fedora:org.example.App -> org.example.App.
func (*Flatpak) Normalize(item string) string {
	if i := strings.LastIndex(item, ":"); i >= 0 {
		return item[i+1:]
	}
	return item
}

// isRemoteItem reports "remote:app-id" (not a URL or a file path).
func isRemoteItem(item string) bool {
	return strings.Contains(item, ":") && !strings.Contains(item, "/")
}

func (f *Flatpak) pairs() ([]string, error) {
	return f.pairsList.get(func() ([]string, error) {
		out, err := output("flatpak", "list", "--app", "--columns=application,origin")
		if err != nil {
			return nil, err
		}
		var pairs []string
		for _, l := range lines(out) {
			app, origin, ok := strings.Cut(l, "\t")
			if ok {
				pairs = append(pairs, origin+":"+app)
			}
		}
		return pairs, nil
	})
}

// Has verifies the origin when the item pins a remote.
func (f *Flatpak) Has(item string) (bool, error) {
	if isRemoteItem(item) {
		pairs, err := f.pairs()
		if err != nil {
			return false, err
		}
		return slices.Contains(pairs, item), nil
	}
	names, err := f.Installed()
	if err != nil {
		return false, err
	}
	return slices.Contains(names, item), nil
}

func (*Flatpak) Line(name string) string {
	out, err := output("flatpak", "list", "--app", "--columns=application,origin")
	if err != nil {
		return name
	}
	for _, l := range lines(out) {
		app, origin, ok := strings.Cut(l, "\t")
		if ok && app == name && origin != "flathub" {
			return origin + ":" + name
		}
	}
	return name
}

func (f *Flatpak) Installed() ([]string, error) {
	return f.installed.get(func() ([]string, error) {
		out, err := output("flatpak", "list", "--app", "--columns=application")
		if err != nil {
			return nil, err
		}
		return lines(out), nil
	})
}

// Describe lists apps with origin and installation, for `pkgring installed`.
func (*Flatpak) Describe() ([]string, error) {
	out, err := output("flatpak", "list", "--app", "--columns=application,origin,installation")
	if err != nil {
		return nil, err
	}
	return lines(out), nil
}

func (*Flatpak) Install(item string, extra ...string) error {
	if isRemoteItem(item) {
		remote, app, _ := strings.Cut(item, ":")
		args := []string{"install", "-y"}
		args = append(args, extra...)
		args = append(args, remote, app)
		return run("flatpak", args...)
	}
	return run("flatpak", cmdArgs([]string{"install", "-y"}, extra, item)...)
}

func (f *Flatpak) Uninstall(item string, extra ...string) error {
	return run("flatpak", cmdArgs([]string{"uninstall", "-y"}, extra, f.Normalize(item))...)
}

func (*Flatpak) Update([]string) error {
	return run("flatpak", "update", "-y")
}
