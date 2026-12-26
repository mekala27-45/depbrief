// Package brief compares two manifests, joins each changed
// dependency to its changelog releases, scores upgrade risk from the
// evidence, and builds the grouped summary and ordered upgrade plan.
package brief

import (
	"fmt"
	"sort"
	"strings"

	"github.com/mekala27-45/depbrief/internal/changelog"
	"github.com/mekala27-45/depbrief/internal/model"
	"github.com/mekala27-45/depbrief/internal/semver"
)

// Group titles, in plan order.
const (
	GroupSecurity = "Security fixes first"
	GroupMajor    = "Major migrations, one at a time"
	GroupUnknown  = "Unknown coverage, read before merging"
	GroupReview   = "Review carefully"
	GroupSafe     = "Safe batch"
	GroupAdded    = "Added dependencies"
	GroupRemoved  = "Removed dependencies"
)

var groupOrder = []string{
	GroupSecurity, GroupMajor, GroupUnknown, GroupReview,
	GroupSafe, GroupAdded, GroupRemoved,
}

// Compare builds the brief. Changelogs are keyed by normalized
// dependency name. A changed dependency with no changelog is not a
// refusal; it is scored as unknown coverage, which is the honest
// answer when release notes are missing.
func Compare(oldManifest, newManifest model.Manifest, notes map[string]model.Changelog) (model.Brief, error) {
	if oldManifest.Ecosystem != newManifest.Ecosystem {
		return model.Brief{}, model.Problems{
			fmt.Sprintf("manifest ecosystems differ: %s against %s; compare two manifests from the same ecosystem",
				oldManifest.Ecosystem, newManifest.Ecosystem),
		}
	}
	oldByName := index(oldManifest)
	newByName := index(newManifest)

	brief := model.Brief{
		Ecosystem: newManifest.Ecosystem,
		Counts:    map[string]int{},
	}
	names := map[string]bool{}
	for name := range oldByName {
		names[name] = true
	}
	for name := range newByName {
		names[name] = true
	}
	brief.Total = len(names)

	var upgrades []model.Upgrade
	for name := range names {
		oldDep, inOld := oldByName[name]
		newDep, inNew := newByName[name]
		switch {
		case inOld && inNew && oldDep.Spec == newDep.Spec:
			brief.Unchanged++
		case !inOld:
			brief.Added++
			upgrades = append(upgrades, assessAdded(newDep))
		case !inNew:
			brief.Removed++
			upgrades = append(upgrades, assessRemoved(oldDep))
		default:
			brief.Changed++
			upgrades = append(upgrades, assessChange(oldDep, newDep, notes))
		}
	}

	// Riskiest and most urgent first, then by name for a stable read.
	sort.Slice(upgrades, func(i, j int) bool {
		if urgencyRank(upgrades[i].Urgency) != urgencyRank(upgrades[j].Urgency) {
			return urgencyRank(upgrades[i].Urgency) > urgencyRank(upgrades[j].Urgency)
		}
		if upgrades[i].Risk != upgrades[j].Risk {
			return upgrades[i].Risk > upgrades[j].Risk
		}
		return upgrades[i].Name < upgrades[j].Name
	})
	brief.Upgrades = upgrades

	for _, up := range upgrades {
		for cat, n := range up.Counts {
			brief.Counts[cat] += n
		}
	}
	brief.Groups = group(upgrades)
	brief.Plan = plan(brief.Groups, upgrades)
	brief.Verdict = verdict(brief, upgrades)
	return brief, nil
}

func index(m model.Manifest) map[string]model.Dependency {
	out := map[string]model.Dependency{}
	for _, dep := range m.Deps {
		// A runtime entry wins over a dev entry with the same name.
		if existing, ok := out[dep.Name]; ok && !existing.Dev {
			continue
		}
		out[dep.Name] = dep
	}
	return out
}

func assessAdded(dep model.Dependency) model.Upgrade {
	up := model.Upgrade{
		Name: dep.Name, Kind: "added", To: dep.Spec, Dev: dep.Dev,
		Risk: 10, Coverage: "not needed", Group: GroupAdded,
		Notes: []string{"New dependency. Check its license, maintenance, and install scripts before merging."},
	}
	if dep.Dev {
		up.Risk = 5
	}
	up.Grade = grade(up.Risk)
	up.Urgency = "normal"
	return up
}

func assessRemoved(dep model.Dependency) model.Upgrade {
	up := model.Upgrade{
		Name: dep.Name, Kind: "removed", From: dep.Spec, Dev: dep.Dev,
		Risk: 15, Coverage: "not needed", Group: GroupRemoved,
		Notes: []string{"Removed dependency. Confirm nothing imports it at runtime, including dynamic imports."},
	}
	if dep.Dev {
		up.Risk = 8
	}
	up.Grade = grade(up.Risk)
	up.Urgency = "normal"
	return up
}

func assessChange(oldDep, newDep model.Dependency, notes map[string]model.Changelog) model.Upgrade {
	up := model.Upgrade{
		Name: newDep.Name, Kind: "upgraded",
		From: oldDep.Spec, To: newDep.Spec, Dev: newDep.Dev,
		Counts: map[string]int{},
	}
	from, fromOK := semver.BaseVersion(oldDep.Spec)
	to, toOK := semver.BaseVersion(newDep.Spec)
	if !fromOK || !toOK {
		up.Bump = "unknown"
		up.Coverage = "none"
		up.Risk = 45
		up.Notes = append(up.Notes, "Version spec names no readable version, so the size of the step cannot be judged from the manifest.")
		return finishUpgrade(up)
	}
	up.Bump = semver.Bump(from, to)
	if up.Bump == "downgrade" {
		up.Kind = "downgraded"
		up.Notes = append(up.Notes, "Downgrade. Confirm it is deliberate and note which fix or feature is being given up.")
	}
	if up.Bump == "none" {
		up.Kind = "spec-changed"
		up.Notes = append(up.Notes, "Same base version with a different requirement range. The resolved version may still move on the next install.")
	}

	ch, hasNotes := notes[changelog.NormalizeName(newDep.Name)]
	releases := []model.Release{}
	if hasNotes {
		releases = changelog.Between(ch, from, to)
	}
	for _, release := range releases {
		up.Releases = append(up.Releases, release.Version)
		if release.Yanked {
			up.Notes = append(up.Notes, fmt.Sprintf("Release %s was yanked. Do not land on it.", release.Version))
		}
		for _, entry := range release.Entries {
			up.Counts[string(entry.Category)]++
			label := fmt.Sprintf("%s: %s", entry.Version, entry.Text)
			switch entry.Category {
			case model.Breaking:
				up.Breaking = append(up.Breaking, label)
			case model.Security:
				up.Security = append(up.Security, label)
			case model.Deprecated, model.Removed:
				up.Deprecated = append(up.Deprecated, label)
			}
		}
	}

	switch {
	case up.Bump == "none":
		up.Coverage = "not needed"
	case !hasNotes || len(releases) == 0:
		up.Coverage = "none"
		up.Notes = append(up.Notes, "No changelog releases cover this step. Read the upstream release notes before merging.")
	case changelog.Has(ch, to):
		up.Coverage = "full"
	default:
		up.Coverage = "partial"
		up.Notes = append(up.Notes, fmt.Sprintf("Changelog stops short of %s, so the last part of the step is undocumented here.", to.String()))
	}

	up.Risk = risk(up, from, to, len(releases))
	return finishUpgrade(up)
}

func risk(up model.Upgrade, from, to semver.Version, releaseCount int) int {
	score := 0
	switch up.Bump {
	case "major":
		score += 50
	case "minor":
		score += 20
		if from.Major == 0 {
			// Before 1.0 a minor step may break the interface.
			score += 20
		}
	case "patch":
		score += 5
	case "prerelease":
		score += 15
	case "downgrade":
		score += 35
	case "none":
		score += 5
	}
	if to.Pre != "" && from.Pre == "" {
		score += 15
	}
	score += min(36, 12*up.Counts[string(model.Breaking)])
	score += min(20, 10*up.Counts[string(model.Removed)])
	score += min(18, 6*up.Counts[string(model.Deprecated)])
	if up.Counts[string(model.Security)] > 0 {
		score += 5
	}
	switch up.Coverage {
	case "none":
		score += 25
	case "partial":
		score += 12
	}
	if releaseCount > 3 {
		score += min(10, 2*(releaseCount-3))
	}
	if up.Dev {
		score = score * 3 / 5
	}
	if score > 100 {
		score = 100
	}
	return score
}

func finishUpgrade(up model.Upgrade) model.Upgrade {
	up.Grade = grade(up.Risk)
	switch {
	case len(up.Security) > 0:
		up.Urgency = "urgent"
	case up.Bump == "major" || len(up.Breaking) > 0:
		up.Urgency = "high"
	case up.Dev:
		up.Urgency = "low"
	default:
		up.Urgency = "normal"
	}
	up.Group = assignGroup(up)
	return up
}

func assignGroup(up model.Upgrade) string {
	switch {
	case len(up.Security) > 0:
		return GroupSecurity
	case up.Bump == "major" || len(up.Breaking) > 0:
		return GroupMajor
	case up.Coverage == "none":
		return GroupUnknown
	case up.Risk >= 25 || up.Coverage == "partial" || up.Kind == "downgraded":
		return GroupReview
	default:
		return GroupSafe
	}
}

func grade(risk int) string {
	switch {
	case risk >= 70:
		return "critical"
	case risk >= 45:
		return "high"
	case risk >= 20:
		return "moderate"
	default:
		return "low"
	}
}

func urgencyRank(urgency string) int {
	switch urgency {
	case "urgent":
		return 3
	case "high":
		return 2
	case "normal":
		return 1
	default:
		return 0
	}
}

func group(upgrades []model.Upgrade) []model.Group {
	byTitle := map[string][]string{}
	for _, up := range upgrades {
		byTitle[up.Group] = append(byTitle[up.Group], up.Name)
	}
	var groups []model.Group
	for _, title := range groupOrder {
		if deps := byTitle[title]; len(deps) > 0 {
			sort.Strings(deps)
			groups = append(groups, model.Group{Title: title, Deps: deps})
		}
	}
	return groups
}

func plan(groups []model.Group, upgrades []model.Upgrade) []model.PlanStep {
	byName := map[string]model.Upgrade{}
	for _, up := range upgrades {
		byName[up.Name] = up
	}
	actions := map[string][2]string{
		GroupSecurity: {
			"Land these first, on their own branch. Read each security entry and confirm the fixed version is the one being taken.",
			"Run the full test suite and confirm the vulnerable version is gone from the lockfile.",
		},
		GroupMajor: {
			"Take one dependency per branch. Work through its breaking entries as a migration checklist before updating call sites.",
			"Run the full test suite plus a manual pass over the features that touch this dependency.",
		},
		GroupUnknown: {
			"Fetch the upstream release notes for the crossed versions and re-run the brief with them included.",
			"Do not merge until coverage is full or the missing notes have been read by a person.",
		},
		GroupReview: {
			"Read the deprecated and removed entries, then update in a small batch separated from the safe batch.",
			"Run the full test suite and check for new deprecation warnings in the logs.",
		},
		GroupSafe: {
			"Batch these together in one update. Patch and documented minor steps with no breaking entries.",
			"Run the full test suite once for the batch.",
		},
		GroupAdded: {
			"Confirm each new dependency is needed, licensed for the project, and actively maintained.",
			"Check the lockfile diff for unexpected transitive additions.",
		},
		GroupRemoved: {
			"Search the codebase and build scripts for remaining imports before removing.",
			"Run the full test suite and a clean install from scratch.",
		},
	}
	var steps []model.PlanStep
	for _, g := range groups {
		action := actions[g.Title]
		step := model.PlanStep{
			Order:  len(steps) + 1,
			Title:  g.Title,
			Deps:   g.Deps,
			Action: action[0],
			Verify: action[1],
		}
		// Name the breaking entries inline for major migrations so
		// the plan reads as a checklist, not a pointer elsewhere.
		if g.Title == GroupMajor {
			var checks []string
			for _, name := range g.Deps {
				for _, entry := range byName[name].Breaking {
					checks = append(checks, name+" "+entry)
				}
			}
			if len(checks) > 0 {
				step.Action += " Breaking entries: " + strings.Join(checks, "; ") + "."
			}
		}
		steps = append(steps, step)
	}
	return steps
}

func verdict(brief model.Brief, upgrades []model.Upgrade) string {
	if len(upgrades) == 0 {
		return "No dependency changes. Nothing to review."
	}
	security := brief.Counts[string(model.Security)]
	breaking := brief.Counts[string(model.Breaking)]
	unknown := 0
	for _, up := range upgrades {
		if up.Coverage == "none" && up.Kind != "added" && up.Kind != "removed" {
			unknown++
		}
	}
	var parts []string
	if security > 0 {
		parts = append(parts, fmt.Sprintf("%d security %s to land first", security, plural(security, "fix", "fixes")))
	}
	if breaking > 0 {
		parts = append(parts, fmt.Sprintf("%d breaking %s needing migration work", breaking, plural(breaking, "change", "changes")))
	}
	if unknown > 0 {
		parts = append(parts, fmt.Sprintf("%d %s without changelog coverage", unknown, plural(unknown, "upgrade", "upgrades")))
	}
	if len(parts) == 0 {
		return fmt.Sprintf("%d dependency %s, all documented with no breaking or security entries. Follow the plan order and batch the safe group.",
			len(upgrades), plural(len(upgrades), "change", "changes"))
	}
	return fmt.Sprintf("%d dependency %s: %s. Follow the plan order.",
		len(upgrades), plural(len(upgrades), "change", "changes"), strings.Join(parts, ", "))
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
