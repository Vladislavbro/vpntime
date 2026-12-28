//go:build windows

package browser

import (
	"os"
	"path/filepath"
	"sort"
)

func Detect() []Browser {
	pf := os.Getenv("ProgramFiles")
	pf86 := os.Getenv("ProgramFiles(x86)")
	local := os.Getenv("LOCALAPPDATA")

	type entry struct {
		id    string
		name  string
		paths []string
	}

	join := func(base string, elems ...string) string {
		if base == "" {
			return ""
		}
		parts := append([]string{base}, elems...)
		return filepath.Join(parts...)
	}

	operaPaths := []string{
		join(local, "Programs", "Opera", "opera.exe"),
		join(pf, "Opera", "opera.exe"),
	}
	if local != "" {
		if matches, err := filepath.Glob(filepath.Join(local, "Programs", "Opera", "*", "opera.exe")); err == nil && len(matches) > 0 {
			sort.Strings(matches)
			operaPaths = append(operaPaths, matches[len(matches)-1])
		}
	}

	candidates := []entry{
		{
			id:   "chrome",
			name: "Chrome",
			paths: []string{
				join(pf, "Google", "Chrome", "Application", "chrome.exe"),
				join(pf86, "Google", "Chrome", "Application", "chrome.exe"),
				join(local, "Google", "Chrome", "Application", "chrome.exe"),
			},
		},
		{
			id:   "yandex",
			name: "Yandex",
			paths: []string{
				join(local, "Yandex", "YandexBrowser", "Application", "browser.exe"),
				join(pf, "Yandex", "YandexBrowser", "Application", "browser.exe"),
				join(pf86, "Yandex", "YandexBrowser", "Application", "browser.exe"),
			},
		},
		{
			id:   "edge",
			name: "Edge",
			paths: []string{
				join(pf86, "Microsoft", "Edge", "Application", "msedge.exe"),
				join(pf, "Microsoft", "Edge", "Application", "msedge.exe"),
			},
		},
		{
			id:   "brave",
			name: "Brave",
			paths: []string{
				join(pf, "BraveSoftware", "Brave-Browser", "Application", "brave.exe"),
				join(pf86, "BraveSoftware", "Brave-Browser", "Application", "brave.exe"),
				join(local, "BraveSoftware", "Brave-Browser", "Application", "brave.exe"),
			},
		},
		{
			id:   "vivaldi",
			name: "Vivaldi",
			paths: []string{
				join(local, "Vivaldi", "Application", "vivaldi.exe"),
				join(pf, "Vivaldi", "Application", "vivaldi.exe"),
			},
		},
		{
			id:    "opera",
			name:  "Opera",
			paths: operaPaths,
		},
	}

	var result []Browser
	for _, c := range candidates {
		for _, p := range c.paths {
			if p != "" && fileExists(p) {
				result = append(result, Browser{
					ID:   c.id,
					Name: c.name,
					Path: p,
				})
				break
			}
		}
	}
	return result
}
