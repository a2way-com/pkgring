package manager

import "strings"

// Npm is the global npm prefix.
type Npm struct{ installed listCache }

func (*Npm) Name() string { return "npm" }
func (*Npm) Bin() string  { return "npm" }

func (*Npm) Location() string {
	out, err := output("npm", "root", "-g")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

func (*Npm) Normalize(item string) string { return stripVersion(item) }
func (*Npm) Line(name string) string      { return name }

func (n *Npm) Installed() ([]string, error) {
	return n.installed.get(func() ([]string, error) {
		out, err := output("npm", "ls", "-g", "--depth=0")
		if err != nil && strings.TrimSpace(out) == "" {
			// npm exits non-zero when the global tree is empty or its prefix
			// directory does not exist yet; that just means nothing is installed.
			return nil, nil
		}
		return parseNpmLS(out), nil
	})
}

// parseNpmLS reads the `npm ls -g --depth=0` tree, ASCII or box drawing.
func parseNpmLS(out string) []string {
	var names []string
	for _, l := range lines(out) {
		for _, sep := range []string{"-- ", "── "} {
			if i := strings.Index(l, sep); i >= 0 {
				name := strings.TrimSpace(l[i+len(sep):])
				if name != "" {
					names = append(names, stripVersion(name))
				}
				break
			}
		}
	}
	return names
}

func (*Npm) Install(item string, extra ...string) error {
	return run("npm", cmdArgs([]string{"install", "-g"}, extra, item)...)
}

func (*Npm) Uninstall(item string, extra ...string) error {
	return run("npm", cmdArgs([]string{"uninstall", "-g"}, extra, item)...)
}
func (*Npm) Update([]string) error { return run("npm", "update", "-g") }
