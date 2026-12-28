package updater

import (
	"fmt"
	"strconv"
	"strings"
)

// ParseSemver parses "v1.2.3" or "1.2.3" (rejecting pre-releases like "-beta.1").
func ParseSemver(raw string) (major, minor, patch int, ok bool) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "v")
	s = strings.TrimPrefix(s, "V")
	if s == "" || strings.ContainsAny(s, "-+") {
		return 0, 0, 0, false
	}
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return 0, 0, 0, false
	}
	vals := make([]int, 3)
	for i, p := range parts {
		if p == "" {
			return 0, 0, 0, false
		}
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return 0, 0, 0, false
		}
		vals[i] = n
	}
	return vals[0], vals[1], vals[2], true
}

// NormalizeTag returns canonical "vX.Y.Z" or "" if invalid.
func NormalizeTag(raw string) string {
	maj, min, pat, ok := ParseSemver(raw)
	if !ok {
		return ""
	}
	return fmt.Sprintf("v%d.%d.%d", maj, min, pat)
}

// IsNewer reports whether candidate is strictly greater than current.
// Non-semver versions (such as "dev") always return false.
func IsNewer(candidate, current string) bool {
	cMaj, cMin, cPat, ok1 := ParseSemver(candidate)
	curMaj, curMin, curPat, ok2 := ParseSemver(current)
	if !ok1 || !ok2 {
		return false
	}
	if cMaj != curMaj {
		return cMaj > curMaj
	}
	if cMin != curMin {
		return cMin > curMin
	}
	return cPat > curPat
}
