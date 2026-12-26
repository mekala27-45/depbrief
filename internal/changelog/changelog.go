// Package changelog parses Markdown changelogs and release notes in
// the Keep a Changelog shape and the looser heading styles used on
// release pages. Entries are classified as breaking, security,
// deprecated, removed, added, changed, fixed, performance, or other,
// using the section heading first and strong inline signals second.
package changelog

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/mekala27-45/depbrief/internal/model"
	"github.com/mekala27-45/depbrief/internal/semver"
)

var (
	versionInHeading = regexp.MustCompile(`\[?v?(\d+\.\d+(?:\.\d+)?(?:-[0-9A-Za-z.-]+)?)\]?`)
	dateInHeading    = regexp.MustCompile(`(\d{4}-\d{2}-\d{2})`)
	cvePattern       = regexp.MustCompile(`(?i)\bCVE-\d{4}-\d+\b`)
)

// Parse reads one changelog. Duplicate versions and version headings
// that do not parse are refused with every problem listed. An
// Unreleased section is skipped because it has not shipped.
func Parse(name, text string) (model.Changelog, error) {
	ch := model.Changelog{Name: name}
	var problems model.Problems
	seen := map[string]bool{}
	var current *model.Release
	section := model.Other
	skipping := false

	flush := func() {
		if current != nil {
			ch.Releases = append(ch.Releases, *current)
			current = nil
		}
	}

	for i, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "#") {
			level := len(line) - len(strings.TrimLeft(line, "#"))
			heading := strings.TrimSpace(strings.TrimLeft(line, "#"))
			lower := strings.ToLower(heading)
			if strings.Contains(lower, "unreleased") {
				flush()
				skipping = true
				continue
			}
			if match := versionInHeading.FindStringSubmatch(heading); match != nil && level <= 3 && looksLikeReleaseHeading(heading, match[1]) {
				flush()
				skipping = false
				version, err := semver.Parse(match[1])
				if err != nil {
					problems = append(problems, fmt.Sprintf("line %d: release heading %q does not hold a valid version", i+1, heading))
					continue
				}
				key := version.String()
				if seen[key] {
					problems = append(problems, fmt.Sprintf("line %d: version %s appears twice in the changelog", i+1, key))
					continue
				}
				seen[key] = true
				date := ""
				if d := dateInHeading.FindStringSubmatch(heading); d != nil {
					date = d[1]
				}
				current = &model.Release{
					Version: key,
					Date:    date,
					Yanked:  strings.Contains(lower, "yanked"),
				}
				section = model.Other
				continue
			}
			if current != nil && level >= 2 {
				if cat, ok := sectionCategory(lower); ok {
					section = cat
					continue
				}
			}
			continue
		}
		if skipping || current == nil || line == "" {
			continue
		}
		if isBullet(line) {
			text := cleanBullet(line)
			if text == "" {
				continue
			}
			current.Entries = append(current.Entries, model.Entry{
				Category: classify(section, text),
				Text:     text,
				Version:  current.Version,
			})
			continue
		}
		// A plain line under a release either continues the last
		// bullet or stands as its own entry when it carries a strong
		// signal such as a CVE id.
		if len(current.Entries) > 0 && (strings.HasPrefix(raw, " ") || strings.HasPrefix(raw, "\t")) {
			last := &current.Entries[len(current.Entries)-1]
			last.Text += " " + line
			last.Category = classify(section, last.Text)
		} else if cat, strong := strongSignal(line); strong {
			current.Entries = append(current.Entries, model.Entry{
				Category: cat, Text: line, Version: current.Version,
			})
		}
	}
	flush()
	if len(problems) > 0 {
		return model.Changelog{}, problems
	}
	if len(ch.Releases) == 0 {
		return model.Changelog{}, model.Problems{
			fmt.Sprintf("changelog for %q holds no versioned releases", name),
		}
	}
	sort.Slice(ch.Releases, func(i, j int) bool {
		a, _ := semver.Parse(ch.Releases[i].Version)
		b, _ := semver.Parse(ch.Releases[j].Version)
		return semver.Compare(a, b) > 0
	})
	return ch, nil
}

func looksLikeReleaseHeading(heading, version string) bool {
	// Section words alone are not releases, and a heading that is
	// only a category name never carries a version.
	lower := strings.ToLower(heading)
	for _, word := range []string{"breaking", "security", "deprecated", "removed", "added", "fixed", "changed"} {
		if lower == word || lower == word+" changes" {
			return false
		}
	}
	return strings.Contains(heading, version)
}

func sectionCategory(lower string) (model.Category, bool) {
	switch {
	case strings.Contains(lower, "breaking"):
		return model.Breaking, true
	case strings.Contains(lower, "security") || strings.Contains(lower, "vulnerab"):
		return model.Security, true
	case strings.Contains(lower, "deprecat"):
		return model.Deprecated, true
	case strings.Contains(lower, "removed") || strings.Contains(lower, "removal"):
		return model.Removed, true
	case strings.Contains(lower, "added") || strings.Contains(lower, "feature") || strings.Contains(lower, "new"):
		return model.Added, true
	case strings.Contains(lower, "fixed") || strings.Contains(lower, "bug"):
		return model.Fixed, true
	case strings.Contains(lower, "performance") || strings.Contains(lower, "perf"):
		return model.Performance, true
	case strings.Contains(lower, "changed") || strings.Contains(lower, "improvement") || strings.Contains(lower, "enhancement"):
		return model.Changed, true
	}
	return model.Other, false
}

func isBullet(line string) bool {
	return strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "* ") ||
		strings.HasPrefix(line, "+ ") || line == "-" || line == "*"
}

func cleanBullet(line string) string {
	text := strings.TrimSpace(line[1:])
	// Drop a leading checkbox from release checklists.
	text = strings.TrimPrefix(text, "[ ] ")
	text = strings.TrimPrefix(text, "[x] ")
	return strings.TrimSpace(text)
}

// classify keeps the section category unless the entry itself carries
// a stronger signal. A breaking or security note buried under a
// Changed heading still counts as breaking or security.
func classify(section model.Category, text string) model.Category {
	if cat, strong := strongSignal(text); strong {
		if rank(cat) > rank(section) {
			return cat
		}
		return section
	}
	return section
}

func rank(cat model.Category) int {
	switch cat {
	case model.Breaking:
		return 5
	case model.Security:
		return 4
	case model.Removed:
		return 3
	case model.Deprecated:
		return 2
	default:
		return 1
	}
}

func strongSignal(text string) (model.Category, bool) {
	upper := strings.ToUpper(text)
	trimmed := strings.TrimLeft(upper, "*_> ")
	switch {
	case strings.HasPrefix(trimmed, "BREAKING") || strings.Contains(upper, "**BREAKING"):
		return model.Breaking, true
	case cvePattern.MatchString(text) || strings.HasPrefix(trimmed, "SECURITY"):
		return model.Security, true
	case strings.HasPrefix(trimmed, "DEPRECATED") || strings.Contains(upper, "**DEPRECATED"):
		return model.Deprecated, true
	case strings.HasPrefix(trimmed, "REMOVED") || strings.Contains(upper, "**REMOVED"):
		return model.Removed, true
	}
	return model.Other, false
}

// Between returns the releases crossed moving from one version to
// another: strictly above the lower version and up to and including
// the higher one, newest first. It works for downgrades too, where
// the crossed releases are the ones being given up.
func Between(ch model.Changelog, from, to semver.Version) []model.Release {
	lo, hi := from, to
	if semver.Compare(from, to) > 0 {
		lo, hi = to, from
	}
	var out []model.Release
	for _, release := range ch.Releases {
		v, err := semver.Parse(release.Version)
		if err != nil {
			continue
		}
		if semver.Compare(v, lo) > 0 && semver.Compare(v, hi) <= 0 {
			out = append(out, release)
		}
	}
	return out
}

// Has reports whether the changelog documents an exact version.
func Has(ch model.Changelog, version semver.Version) bool {
	for _, release := range ch.Releases {
		v, err := semver.Parse(release.Version)
		if err == nil && semver.Compare(v, version) == 0 {
			return true
		}
	}
	return false
}

// NormalizeName folds a dependency name to the file name form used
// for changelog lookup: lower case, scope slash and underscores
// become dashes.
func NormalizeName(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = strings.TrimPrefix(s, "@")
	s = strings.ReplaceAll(s, "/", "-")
	s = strings.ReplaceAll(s, "_", "-")
	s = strings.ReplaceAll(s, ".", "-")
	return s
}
