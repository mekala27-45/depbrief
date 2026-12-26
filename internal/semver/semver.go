// Package semver parses and compares semantic versions and extracts
// the base version from the range syntax used by npm, Cargo, Go
// modules, and Python packaging.
package semver

import (
	"fmt"
	"strconv"
	"strings"
)

// Version is a parsed semantic version.
type Version struct {
	Major int
	Minor int
	Patch int
	Pre   string
	Raw   string
}

func (v Version) String() string {
	s := fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
	if v.Pre != "" {
		s += "-" + v.Pre
	}
	return s
}

// Parse accepts an optional v prefix and one to three numeric parts,
// so 1, 1.2, and v1.2.3 all parse. Build metadata after + is dropped
// for comparison, per the semantic versioning rules.
func Parse(raw string) (Version, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "v")
	s = strings.TrimPrefix(s, "V")
	if s == "" {
		return Version{}, fmt.Errorf("empty version")
	}
	if i := strings.Index(s, "+"); i >= 0 {
		s = s[:i]
	}
	pre := ""
	if i := strings.Index(s, "-"); i >= 0 {
		pre = s[i+1:]
		s = s[:i]
		if pre == "" {
			return Version{}, fmt.Errorf("version %q has an empty prerelease part", raw)
		}
	}
	parts := strings.Split(s, ".")
	if len(parts) > 3 {
		return Version{}, fmt.Errorf("version %q has more than three numeric parts", raw)
	}
	nums := [3]int{}
	for i, part := range parts {
		if part == "" {
			return Version{}, fmt.Errorf("version %q has an empty numeric part", raw)
		}
		for _, r := range part {
			if r < '0' || r > '9' {
				return Version{}, fmt.Errorf("version %q has a non numeric part %q", raw, part)
			}
		}
		n, err := strconv.Atoi(part)
		if err != nil {
			return Version{}, fmt.Errorf("version %q: %v", raw, err)
		}
		nums[i] = n
	}
	return Version{Major: nums[0], Minor: nums[1], Patch: nums[2], Pre: pre, Raw: raw}, nil
}

// Compare returns -1, 0, or 1. A release outranks its prereleases.
func Compare(a, b Version) int {
	if a.Major != b.Major {
		return cmpInt(a.Major, b.Major)
	}
	if a.Minor != b.Minor {
		return cmpInt(a.Minor, b.Minor)
	}
	if a.Patch != b.Patch {
		return cmpInt(a.Patch, b.Patch)
	}
	if a.Pre == b.Pre {
		return 0
	}
	if a.Pre == "" {
		return 1
	}
	if b.Pre == "" {
		return -1
	}
	ap := strings.Split(a.Pre, ".")
	bp := strings.Split(b.Pre, ".")
	for i := 0; i < len(ap) && i < len(bp); i++ {
		an, aErr := strconv.Atoi(ap[i])
		bn, bErr := strconv.Atoi(bp[i])
		switch {
		case aErr == nil && bErr == nil:
			if an != bn {
				return cmpInt(an, bn)
			}
		case aErr == nil:
			return -1 // numeric identifiers rank below text ones
		case bErr == nil:
			return 1
		default:
			if ap[i] != bp[i] {
				if ap[i] < bp[i] {
					return -1
				}
				return 1
			}
		}
	}
	return cmpInt(len(ap), len(bp))
}

func cmpInt(a, b int) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

// Bump names the step from one version to another: major, minor,
// patch, prerelease, none, or downgrade.
func Bump(from, to Version) string {
	switch c := Compare(from, to); {
	case c == 0:
		return "none"
	case c > 0:
		return "downgrade"
	case from.Major != to.Major:
		return "major"
	case from.Minor != to.Minor:
		return "minor"
	case from.Patch != to.Patch:
		return "patch"
	default:
		return "prerelease"
	}
}

// BaseVersion extracts the lowest named version from a requirement
// spec such as ^1.4.0, ~1.4, >=2.0,<3.0, ==1.4.0, 1.4.x, or a plain
// pin. The second result is false when the spec names no version at
// all, for example a path or git dependency.
func BaseVersion(spec string) (Version, bool) {
	s := strings.TrimSpace(spec)
	// Take the first clause of a compound requirement.
	for _, sep := range []string{",", "||", " "} {
		if i := strings.Index(s, sep); i > 0 {
			s = s[:i]
		}
	}
	s = strings.TrimSpace(s)
	for _, prefix := range []string{"^", "~", ">=", "<=", "!=", "==", "~=", ">", "<", "="} {
		s = strings.TrimPrefix(s, prefix)
	}
	s = strings.TrimSpace(s)
	// Wildcards: 1.4.x, 1.*, *
	s = strings.ReplaceAll(s, ".x", ".0")
	s = strings.ReplaceAll(s, ".X", ".0")
	s = strings.ReplaceAll(s, ".*", ".0")
	if s == "*" || s == "x" || s == "latest" || s == "" {
		return Version{}, false
	}
	v, err := Parse(s)
	if err != nil {
		return Version{}, false
	}
	return v, true
}

// IsPinned reports whether a spec names exactly one version.
func IsPinned(spec string) bool {
	s := strings.TrimSpace(spec)
	if strings.ContainsAny(s, "^~><,*|") {
		return false
	}
	s = strings.TrimPrefix(s, "==")
	s = strings.TrimPrefix(s, "=")
	_, err := Parse(strings.TrimSpace(s))
	return err == nil && strings.Count(s, ".") >= 2
}
