//go:build darwin

package browser

import (
	"path/filepath"
	"strings"
)

func appBundlePath(execPath string) string {
	dir := filepath.Clean(execPath)
	for {
		if strings.HasSuffix(strings.ToLower(dir), ".app") {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}
