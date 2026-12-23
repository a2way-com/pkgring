package manager

import (
	"bufio"
	"crypto/md5"
	"debug/elf"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Gear Lever identifies an integrated AppImage by its update source: a
// custom source stored in its config, or the update information embedded in
// the AppImage. pkgring uses the same source as the manifest identity, and
// falls back to the app name when there is none.

const gearleverAppID = "it.mijorus.gearlever"

// md5Hex keys Gear Lever's per-app config sections, which are named after
// the md5 of the AppImage path.
func md5Hex(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

// normalizeID is the comparison form of an identity: the scheme and a zsync
// suffix do not matter. For GitHub sources the asset glob is an asset
// selector, not part of the app identity, so it is dropped too: the manifest
// and the AppImage may name the same app with different globs.
func normalizeID(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "https://")
	s = strings.TrimPrefix(s, "http://")
	s = strings.TrimSuffix(s, ".zsync")
	if strings.HasPrefix(s, "github.com/") {
		if i := strings.Index(s, ":"); i > 0 {
			s = s[:i]
		}
	}
	return s
}

// parseUpdInfo turns an AppImage .upd_info value into a manifest source.
// See https://github.com/AppImage/AppImageSpec.
func parseUpdInfo(s string) string {
	s = strings.TrimSpace(strings.TrimRight(s, "\x00"))
	switch {
	case strings.HasPrefix(s, "gh-releases-zsync|"):
		// gh-releases-zsync|owner|repo|latest|Asset-*.AppImage.zsync
		parts := strings.Split(s, "|")
		if len(parts) >= 5 && parts[1] != "" && parts[2] != "" && parts[4] != "" {
			return "https://github.com/" + parts[1] + "/" + parts[2] + ":" + strings.TrimSuffix(parts[4], ".zsync")
		}
	case strings.HasPrefix(s, "zsync|"):
		return strings.TrimSuffix(strings.TrimPrefix(s, "zsync|"), ".zsync")
	case strings.HasPrefix(s, "http://"), strings.HasPrefix(s, "https://"):
		return strings.TrimSuffix(s, ".zsync")
	}
	return ""
}

// updInfo reads the .upd_info section embedded in an AppImage.
func updInfo(path string) string {
	f, err := elf.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	sec := f.Section(".upd_info")
	if sec == nil {
		return ""
	}
	data, err := sec.Data()
	if err != nil {
		return ""
	}
	return string(data)
}

// iniSections parses a ConfigParser-style file into section -> key -> value.
func iniSections(r io.Reader) (map[string]map[string]string, error) {
	out := map[string]map[string]string{}
	section := ""
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = line[1 : len(line)-1]
			if out[section] == nil {
				out[section] = map[string]string{}
			}
			continue
		}
		if section == "" {
			continue
		}
		if i := strings.IndexAny(line, "=:"); i > 0 {
			key := strings.ToLower(strings.TrimSpace(line[:i]))
			out[section][key] = strings.TrimSpace(line[i+1:])
		}
	}
	return out, sc.Err()
}

// gearleverConfigPath finds Gear Lever's config: the Flatpak sandbox copy
// first (pkgring drives the Flatpak CLI), then a native install's.
func gearleverConfigPath() string {
	home, _ := os.UserHomeDir()
	var paths []string
	if home != "" {
		paths = append(paths, filepath.Join(home, ".var", "app", gearleverAppID, "config", "gearlever.conf"))
	}
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		paths = append(paths, filepath.Join(dir, "gearlever.conf"))
	} else if home != "" {
		paths = append(paths, filepath.Join(home, ".config", "gearlever.conf"))
	}
	for _, p := range paths {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}
