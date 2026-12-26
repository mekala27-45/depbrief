// Package export renders a brief as Markdown, escaped HTML with no
// scripts, or JSON.
package export

import (
	"encoding/json"
	"fmt"
	"html"
	"sort"
	"strings"

	"github.com/mekala27-45/depbrief/internal/model"
)

// JSON renders the brief as indented JSON.
func JSON(brief model.Brief) (string, error) {
	data, err := json.MarshalIndent(brief, "", "  ")
	if err != nil {
		return "", err
	}
	return string(data) + "\n", nil
}

// Markdown renders the brief for a pull request description or a
// release checklist.
func Markdown(brief model.Brief) string {
	var b strings.Builder
	b.WriteString("# Dependency upgrade brief\n\n")
	fmt.Fprintf(&b, "%s\n\n", brief.Verdict)
	fmt.Fprintf(&b, "Ecosystem: %s. %d dependencies tracked, %d unchanged, %d changed, %d added, %d removed.\n\n",
		brief.Ecosystem, brief.Total, brief.Unchanged, brief.Changed, brief.Added, brief.Removed)
	if len(brief.Counts) > 0 {
		b.WriteString("Changelog entries crossed: " + countsLine(brief.Counts) + ".\n\n")
	}
	b.WriteString("## Grouped summary\n\n")
	for _, g := range brief.Groups {
		fmt.Fprintf(&b, "- **%s**: %s\n", g.Title, strings.Join(g.Deps, ", "))
	}
	b.WriteString("\n## Changes\n\n")
	for _, up := range brief.Upgrades {
		fmt.Fprintf(&b, "### %s\n\n", up.Name)
		fmt.Fprintf(&b, "%s", changeLine(up))
		fmt.Fprintf(&b, " Risk %d of 100 (%s), urgency %s, changelog coverage %s.\n\n",
			up.Risk, up.Grade, up.Urgency, up.Coverage)
		writeEntries(&b, "Security", up.Security)
		writeEntries(&b, "Breaking", up.Breaking)
		writeEntries(&b, "Deprecated and removed", up.Deprecated)
		for _, note := range up.Notes {
			fmt.Fprintf(&b, "- Note: %s\n", note)
		}
		if len(up.Security)+len(up.Breaking)+len(up.Deprecated)+len(up.Notes) > 0 {
			b.WriteString("\n")
		}
	}
	b.WriteString("## Upgrade plan\n\n")
	for _, step := range brief.Plan {
		fmt.Fprintf(&b, "%d. **%s** (%s)\n   %s\n   Verify: %s\n",
			step.Order, step.Title, strings.Join(step.Deps, ", "), step.Action, step.Verify)
	}
	return b.String()
}

func writeEntries(b *strings.Builder, title string, entries []string) {
	if len(entries) == 0 {
		return
	}
	fmt.Fprintf(b, "%s:\n\n", title)
	for _, entry := range entries {
		fmt.Fprintf(b, "- %s\n", entry)
	}
	b.WriteString("\n")
}

func changeLine(up model.Upgrade) string {
	switch up.Kind {
	case "added":
		return fmt.Sprintf("Added at %s.", up.To)
	case "removed":
		return fmt.Sprintf("Removed, was %s.", up.From)
	default:
		line := fmt.Sprintf("%s to %s (%s step", up.From, up.To, up.Bump)
		if len(up.Releases) > 0 {
			line += ", releases " + strings.Join(up.Releases, ", ")
		}
		return line + ")."
	}
}

func countsLine(counts map[string]int) string {
	order := []string{"breaking", "security", "deprecated", "removed", "added", "changed", "fixed", "performance", "other"}
	var parts []string
	for _, cat := range order {
		if n := counts[cat]; n > 0 {
			parts = append(parts, fmt.Sprintf("%s %d", cat, n))
		}
	}
	return strings.Join(parts, ", ")
}

// HTML renders the brief as a standalone page. Every value from the
// input is escaped, and the page carries no scripts.
func HTML(brief model.Brief) string {
	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	b.WriteString("<title>Dependency upgrade brief</title>\n<style>\n")
	b.WriteString("body{font-family:system-ui,sans-serif;margin:2rem auto;max-width:56rem;padding:0 1rem;line-height:1.55;color:#17202b}" +
		"table{border-collapse:collapse;width:100%}th,td{border:1px solid #c9d2dd;padding:.45rem .6rem;text-align:left}" +
		".critical{color:#b00020;font-weight:700}.high{color:#b35400;font-weight:700}" +
		".moderate{color:#8a6d00}.low{color:#1c6b3a}code{background:#eef2f7;padding:.1rem .3rem;border-radius:.25rem}\n")
	b.WriteString("</style>\n</head>\n<body>\n")
	b.WriteString("<h1>Dependency upgrade brief</h1>\n")
	fmt.Fprintf(&b, "<p>%s</p>\n", html.EscapeString(brief.Verdict))
	fmt.Fprintf(&b, "<p>Ecosystem: %s. %d tracked, %d unchanged, %d changed, %d added, %d removed.</p>\n",
		html.EscapeString(brief.Ecosystem), brief.Total, brief.Unchanged, brief.Changed, brief.Added, brief.Removed)
	b.WriteString("<h2>Grouped summary</h2>\n<ul>\n")
	for _, g := range brief.Groups {
		fmt.Fprintf(&b, "<li><strong>%s</strong>: %s</li>\n",
			html.EscapeString(g.Title), html.EscapeString(strings.Join(g.Deps, ", ")))
	}
	b.WriteString("</ul>\n<h2>Changes</h2>\n<table>\n<thead><tr><th>Dependency</th><th>Change</th><th>Risk</th><th>Urgency</th><th>Coverage</th></tr></thead>\n<tbody>\n")
	for _, up := range brief.Upgrades {
		fmt.Fprintf(&b, "<tr><td><code>%s</code></td><td>%s</td><td class=\"%s\">%d (%s)</td><td>%s</td><td>%s</td></tr>\n",
			html.EscapeString(up.Name), html.EscapeString(changeLine(up)),
			html.EscapeString(up.Grade), up.Risk, html.EscapeString(up.Grade),
			html.EscapeString(up.Urgency), html.EscapeString(up.Coverage))
	}
	b.WriteString("</tbody>\n</table>\n")
	for _, up := range brief.Upgrades {
		entries := append(append(append([]string{}, up.Security...), up.Breaking...), up.Deprecated...)
		if len(entries) == 0 && len(up.Notes) == 0 {
			continue
		}
		fmt.Fprintf(&b, "<h3>%s</h3>\n<ul>\n", html.EscapeString(up.Name))
		for _, entry := range entries {
			fmt.Fprintf(&b, "<li>%s</li>\n", html.EscapeString(entry))
		}
		for _, note := range up.Notes {
			fmt.Fprintf(&b, "<li>Note: %s</li>\n", html.EscapeString(note))
		}
		b.WriteString("</ul>\n")
	}
	b.WriteString("<h2>Upgrade plan</h2>\n<ol>\n")
	for _, step := range brief.Plan {
		fmt.Fprintf(&b, "<li><strong>%s</strong> (%s)<br>%s<br>Verify: %s</li>\n",
			html.EscapeString(step.Title), html.EscapeString(strings.Join(step.Deps, ", ")),
			html.EscapeString(step.Action), html.EscapeString(step.Verify))
	}
	b.WriteString("</ol>\n</body>\n</html>\n")
	return b.String()
}

// SortedCountKeys is a small helper for callers that render counts.
func SortedCountKeys(counts map[string]int) []string {
	keys := make([]string, 0, len(counts))
	for key := range counts {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
