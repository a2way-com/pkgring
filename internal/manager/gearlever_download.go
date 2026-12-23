package manager

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// appSource is a manifest entry split into a base URL and an optional asset
// glob, e.g. https://github.com/owner/repo:Asset-*.AppImage.
type appSource struct {
	base string
	glob string
}

// parseSource splits a manifest source. A bare app name is not a source.
// Sources are written without a scheme; https is assumed.
func parseSource(item string) (appSource, error) {
	s := strings.TrimSpace(item)
	if strings.Contains(s, "://") {
		return appSource{}, fmt.Errorf("%q: write the source without a scheme", item)
	}
	host, _, _ := strings.Cut(s, "/")
	if !strings.Contains(s, "/") || !strings.Contains(host, ".") {
		return appSource{}, fmt.Errorf("%q has no update source", item)
	}
	s = "https://" + s
	if i := strings.LastIndex(s, ":"); i > strings.Index(s, "://")+2 {
		glob := s[i+1:]
		if !strings.Contains(glob, "/") && (strings.ContainsAny(glob, "*?[") || strings.HasSuffix(glob, ".AppImage")) {
			return appSource{base: s[:i], glob: glob}, nil
		}
	}
	return appSource{base: s}, nil
}

// downloadClient is shared by the GitHub lookup and the file download.
var downloadClient = &http.Client{Timeout: 15 * time.Minute}

// resolveDownload turns a source into the URL of the AppImage itself.
func resolveDownload(src appSource) (string, error) {
	u := src.base
	if src.glob != "" {
		var err error
		u, err = resolveGithubAsset(src.base, src.glob)
		if err != nil {
			return "", err
		}
	} else if base, err := url.Parse(src.base); err == nil && base.Host == "github.com" &&
		len(strings.Split(strings.Trim(base.Path, "/"), "/")) == 2 {
		return "", fmt.Errorf("%s: add an asset glob, e.g. :Asset-*.AppImage", src.base)
	}
	return resolveZsync(u)
}

type githubAsset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
}

type githubRelease struct {
	Assets []githubAsset `json:"assets"`
}

// resolveGithubAsset finds the latest release asset matching a glob.
func resolveGithubAsset(base, glob string) (string, error) {
	u, err := url.Parse(base)
	if err != nil {
		return "", err
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if u.Host != "github.com" || len(parts) != 2 {
		return "", fmt.Errorf("%s: an asset glob needs a github.com/owner/repo source", base)
	}
	api := "https://api.github.com/repos/" + parts[0] + "/" + parts[1] + "/releases/latest"
	req, err := http.NewRequest(http.MethodGet, api, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "pkgring")
	resp, err := downloadClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return "", fmt.Errorf("%s: %s %s", api, resp.Status, strings.TrimSpace(string(body)))
	}
	var release githubRelease
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		return "", err
	}
	asset, ok := matchAsset(release.Assets, glob, runtime.GOARCH)
	if !ok {
		return "", fmt.Errorf("no asset matching %q in %s", glob, api)
	}
	return asset.URL, nil
}

func matchAssets(assets []githubAsset, glob string) []githubAsset {
	var out []githubAsset
	for _, a := range assets {
		if ok, _ := path.Match(glob, a.Name); ok {
			out = append(out, a)
		}
	}
	return out
}

func findAsset(assets []githubAsset, name string) (githubAsset, bool) {
	for _, a := range assets {
		if a.Name == name {
			return a, true
		}
	}
	return githubAsset{}, false
}

var (
	x86Name = regexp.MustCompile(`(?i)(x86[_-]?64|amd64|x64)`)
	armName = regexp.MustCompile(`(?i)(aarch64|arm64|armv7l)`)
)

// matchAsset picks one release asset for this machine. AppImage releases
// often ship several architectures, and the embedded glob may name a .zsync.
func matchAsset(assets []githubAsset, glob, goarch string) (githubAsset, bool) {
	candidates := matchAssets(assets, glob)
	if len(candidates) == 0 && !strings.HasSuffix(glob, ".zsync") {
		candidates = matchAssets(assets, glob+".zsync")
	}
	var files []githubAsset
	seen := map[string]bool{}
	for _, c := range candidates {
		if name := strings.TrimSuffix(c.Name, ".zsync"); name != c.Name {
			if real, ok := findAsset(assets, name); ok {
				c = real
			}
		}
		if !seen[c.Name] {
			seen[c.Name] = true
			files = append(files, c)
		}
	}
	if len(files) == 0 {
		return githubAsset{}, false
	}
	return pickArch(files, goarch), true
}

func pickArch(assets []githubAsset, goarch string) githubAsset {
	if len(assets) == 1 {
		return assets[0]
	}
	var want, other *regexp.Regexp
	switch goarch {
	case "amd64":
		want, other = x86Name, armName
	case "arm64":
		want, other = armName, x86Name
	}
	if want != nil {
		for _, a := range assets {
			if want.MatchString(a.Name) {
				return a
			}
		}
		for _, a := range assets {
			if !other.MatchString(a.Name) {
				return a
			}
		}
	}
	return assets[0]
}

// resolveZsync follows a .zsync control file to the file it describes.
func resolveZsync(u string) (string, error) {
	if !strings.HasSuffix(strings.ToLower(u), ".zsync") {
		return u, nil
	}
	resp, err := downloadClient.Get(u)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("%s: %s", u, resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return "", err
	}
	header := string(body)
	if i := strings.Index(header, "\n\n"); i >= 0 {
		header = header[:i]
	}
	for _, line := range strings.Split(header, "\n") {
		value, ok := strings.CutPrefix(strings.TrimSpace(line), "URL:")
		if !ok {
			continue
		}
		base, err := url.Parse(u)
		if err != nil {
			return "", err
		}
		ref, err := url.Parse(strings.TrimSpace(value))
		if err != nil {
			return "", err
		}
		return base.ResolveReference(ref).String(), nil
	}
	return strings.TrimSuffix(u, ".zsync"), nil
}

// downloadAppImage fetches a URL into a temporary executable file. The file
// lives under the user's cache directory, not /tmp: Gear Lever runs in a
// Flatpak sandbox with a private /tmp and cannot see a host /tmp path.
func downloadAppImage(u string) (string, error) {
	resp, err := downloadClient.Get(u)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("%s: %s", u, resp.Status)
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	dir = filepath.Join(dir, "pkgring")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, "*.AppImage")
	if err != nil {
		return "", err
	}
	name := f.Name()
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		os.Remove(name)
		return "", err
	}
	if err := f.Chmod(0o755); err != nil {
		f.Close()
		os.Remove(name)
		return "", err
	}
	if err := f.Close(); err != nil {
		os.Remove(name)
		return "", err
	}
	return name, nil
}
