// Package eval runs labeled gates over the whole pipeline: version
// math, all four manifest formats, changelog classification, the
// grouped summary and plan order on the sample, and refusals.
package eval

import (
	"fmt"
	"strings"

	"github.com/mekala27-45/depbrief/internal/brief"
	"github.com/mekala27-45/depbrief/internal/changelog"
	"github.com/mekala27-45/depbrief/internal/export"
	"github.com/mekala27-45/depbrief/internal/manifest"
	"github.com/mekala27-45/depbrief/internal/model"
	"github.com/mekala27-45/depbrief/internal/sample"
	"github.com/mekala27-45/depbrief/internal/semver"
)

// Result is one gate outcome.
type Result struct {
	Name   string
	Pass   bool
	Detail string
}

// Run executes every gate and returns the results in order.
func Run() []Result {
	var results []Result
	add := func(name string, pass bool, detail string) {
		results = append(results, Result{Name: name, Pass: pass, Detail: detail})
	}

	// Version math.
	v := func(s string) semver.Version {
		parsed, err := semver.Parse(s)
		if err != nil {
			panic(err)
		}
		return parsed
	}
	add("semver ordering with prereleases",
		semver.Compare(v("1.0.0-alpha"), v("1.0.0")) < 0 &&
			semver.Compare(v("1.0.0-alpha.1"), v("1.0.0-alpha.beta")) < 0 &&
			semver.Compare(v("2.1.1"), v("2.1.0")) > 0 &&
			semver.Compare(v("v1.2"), v("1.2.0")) == 0,
		"alpha < release, numeric prerelease below text, v prefix and short forms equal")
	add("bump classification",
		semver.Bump(v("1.2.3"), v("2.0.0")) == "major" &&
			semver.Bump(v("1.2.3"), v("1.3.0")) == "minor" &&
			semver.Bump(v("1.2.3"), v("1.2.4")) == "patch" &&
			semver.Bump(v("1.2.3"), v("1.2.3")) == "none" &&
			semver.Bump(v("1.2.3"), v("1.2.2")) == "downgrade",
		"major, minor, patch, none, downgrade exact")
	base, ok := semver.BaseVersion("^1.4.0")
	base2, ok2 := semver.BaseVersion(">=2.31,<3")
	_, ok3 := semver.BaseVersion("path:../local")
	add("base version from range specs",
		ok && base.String() == "1.4.0" && ok2 && base2.String() == "2.31.0" && !ok3,
		"caret and compound ranges resolve, path specs name no version")

	// Manifest formats.
	npm, err := manifest.Parse("package.json", []byte(sample.OldPackageJSON))
	add("package.json parse exact",
		err == nil && npm.Ecosystem == "npm" && len(npm.Deps) == 6 && depSpec(npm, "react") == "^18.2.0" && depDev(npm, "vite"),
		"6 dependencies, dev flag on vite")
	gomod, err := manifest.Parse("go.mod", []byte("module example.com/app\n\ngo 1.27\n\nrequire github.com/pkg/errors v0.9.1\n\nrequire (\n\tgithub.com/spf13/cobra v1.8.0\n\tgolang.org/x/sys v0.20.0 // indirect\n)\n"))
	add("go.mod parse exact",
		err == nil && gomod.Name == "example.com/app" && len(gomod.Deps) == 3 && depSpec(gomod, "github.com/spf13/cobra") == "v1.8.0" && !depDirect(gomod, "golang.org/x/sys"),
		"single and block requires, indirect flag read")
	cargo, err := manifest.Parse("Cargo.toml", []byte("[package]\nname = \"app\"\n\n[dependencies]\nserde = { version = \"1.0\", features = [\"derive\"] }\ntokio = \"1.38\"\nlocal = { path = \"../local\" }\n\n[dev-dependencies]\ncriterion = \"0.5\"\n"))
	add("Cargo.toml parse exact",
		err == nil && cargo.Name == "app" && len(cargo.Deps) == 4 && depSpec(cargo, "serde") == "1.0" && depSpec(cargo, "local") == "path:../local" && depDev(cargo, "criterion"),
		"string, inline table, and path dependencies")
	py, err := manifest.Parse("pyproject.toml", []byte("[project]\nname = \"app\"\ndependencies = [\n  \"requests[security]>=2.31,<3\",\n  \"flask==3.0.0 ; python_version >= '3.9'\",\n]\n\n[project.optional-dependencies]\ntest = [\"pytest>=8\"]\n"))
	add("pyproject.toml parse exact",
		err == nil && py.Name == "app" && len(py.Deps) == 3 && depSpec(py, "requests") == ">=2.31,<3" && depSpec(py, "flask") == "==3.0.0" && depDev(py, "pytest"),
		"extras and markers stripped, optional group marked dev")

	// Changelog parsing and classification.
	react, err := changelog.Parse("react", sample.Notes["react"])
	counts := map[model.Category]int{}
	if err == nil {
		for _, release := range react.Releases {
			for _, entry := range release.Entries {
				counts[entry.Category]++
			}
		}
	}
	add("changelog classification exact",
		err == nil && len(react.Releases) == 2 && counts[model.Breaking] == 2 &&
			counts[model.Deprecated] == 2 && counts[model.Added] == 1,
		fmt.Sprintf("2 releases, breaking 2, deprecated 2, added 1; got %v", counts))
	between := changelog.Between(react, v("18.2.0"), v("19.0.0"))
	add("releases between versions exact",
		len(between) == 2 && between[0].Version == "19.0.0" && between[1].Version == "18.3.0",
		"crossed releases newest first, lower bound excluded")
	buried, err := changelog.Parse("x", "## [2.0.0]\n\n### Changed\n\n- **BREAKING**: dropped Node 14 support.\n- Fixed a crash (CVE-2024-1234).\n")
	add("strong inline signals beat section heading",
		err == nil && len(buried.Releases[0].Entries) == 2 &&
			buried.Releases[0].Entries[0].Category == model.Breaking &&
			buried.Releases[0].Entries[1].Category == model.Security,
		"breaking and CVE entries under Changed still classify correctly")

	// Sample brief: grouped summary, plan order, risk ordering.
	sampleBrief, err := SampleBrief()
	groups := map[string][]string{}
	byName := map[string]model.Upgrade{}
	if err == nil {
		for _, g := range sampleBrief.Groups {
			groups[g.Title] = g.Deps
		}
		for _, up := range sampleBrief.Upgrades {
			byName[up.Name] = up
		}
	}
	add("sample grouped summary exact",
		err == nil &&
			join(groups[brief.GroupSecurity]) == "lodash" &&
			join(groups[brief.GroupMajor]) == "react" &&
			join(groups[brief.GroupSafe]) == "axios,vite" &&
			join(groups[brief.GroupAdded]) == "date-fns" &&
			join(groups[brief.GroupRemoved]) == "moment" &&
			sampleBrief.Unchanged == 1,
		fmt.Sprintf("groups %v", groups))
	add("sample plan order and urgency",
		err == nil && len(sampleBrief.Plan) >= 4 &&
			sampleBrief.Plan[0].Title == brief.GroupSecurity &&
			sampleBrief.Plan[1].Title == brief.GroupMajor &&
			byName["lodash"].Urgency == "urgent" &&
			byName["react"].Risk > byName["axios"].Risk,
		"security first, major second, react risk above axios")
	add("sample coverage full where notes exist",
		err == nil && byName["react"].Coverage == "full" && byName["lodash"].Coverage == "full" &&
			len(byName["react"].Breaking) == 2 && len(byName["lodash"].Security) == 1,
		"breaking and security entries carried into the brief")

	// Unknown coverage and 0.x risk.
	oldM := model.Manifest{Ecosystem: "npm", Deps: []model.Dependency{
		{Name: "mystery", Spec: "^1.0.0", Direct: true},
		{Name: "young", Spec: "^0.4.0", Direct: true},
		{Name: "steady", Spec: "^1.4.0", Direct: true},
	}}
	newM := model.Manifest{Ecosystem: "npm", Deps: []model.Dependency{
		{Name: "mystery", Spec: "^1.1.0", Direct: true},
		{Name: "young", Spec: "^0.5.0", Direct: true},
		{Name: "steady", Spec: "^1.5.0", Direct: true},
	}}
	youngNotes, _ := changelog.Parse("young", "## [0.5.0]\n\n### Added\n\n- New option.\n")
	steadyNotes, _ := changelog.Parse("steady", "## [1.5.0]\n\n### Added\n\n- New option.\n")
	mixed, err := brief.Compare(oldM, newM, map[string]model.Changelog{
		"young": youngNotes, "steady": steadyNotes,
	})
	mixedByName := map[string]model.Upgrade{}
	if err == nil {
		for _, up := range mixed.Upgrades {
			mixedByName[up.Name] = up
		}
	}
	add("missing changelog is unknown coverage, not silence",
		err == nil && mixedByName["mystery"].Coverage == "none" &&
			mixedByName["mystery"].Group == brief.GroupUnknown,
		"undocumented upgrade lands in the unknown group")
	add("pre 1.0 minor step outranks documented minor step",
		err == nil && mixedByName["young"].Risk > mixedByName["steady"].Risk,
		fmt.Sprintf("young risk %d, steady risk %d", mixedByName["young"].Risk, mixedByName["steady"].Risk))

	// Downgrade and spec change.
	down, err := brief.Compare(
		model.Manifest{Ecosystem: "go", Deps: []model.Dependency{{Name: "a", Spec: "v1.3.0", Direct: true}, {Name: "b", Spec: "^1.2.0", Direct: true}}},
		model.Manifest{Ecosystem: "go", Deps: []model.Dependency{{Name: "a", Spec: "v1.2.0", Direct: true}, {Name: "b", Spec: "~1.2.0", Direct: true}}},
		nil,
	)
	downByName := map[string]model.Upgrade{}
	if err == nil {
		for _, up := range down.Upgrades {
			downByName[up.Name] = up
		}
	}
	add("downgrade and spec change named",
		err == nil && downByName["a"].Kind == "downgraded" && downByName["b"].Kind == "spec-changed",
		"kinds exact")

	// Refusals.
	_, errBadJSON := manifest.Parse("package.json", []byte("{not json"))
	_, errDup := manifest.Parse("Cargo.toml", []byte("[dependencies]\nserde = \"1.0\"\nserde = \"1.0\"\n"))
	_, errEmpty := manifest.Parse("package.json", []byte(`{"name":"x"}`))
	_, errDupRelease := changelog.Parse("x", "## [1.0.0]\n\n- One.\n\n## [1.0.0]\n\n- Two.\n")
	_, errNoReleases := changelog.Parse("x", "# Changelog\n\nNothing versioned yet.\n")
	_, errEcosystem := brief.Compare(
		model.Manifest{Ecosystem: "npm", Deps: []model.Dependency{{Name: "a", Spec: "1.0.0"}}},
		model.Manifest{Ecosystem: "cargo", Deps: []model.Dependency{{Name: "a", Spec: "1.0.0"}}},
		nil,
	)
	add("invalid input refused with problems listed",
		errBadJSON != nil && errDup != nil && errEmpty != nil &&
			errDupRelease != nil && errNoReleases != nil && errEcosystem != nil,
		"bad JSON, duplicate dependency, empty manifest, duplicate release, empty changelog, ecosystem mismatch")

	// Export safety.
	evil, err := brief.Compare(
		model.Manifest{Ecosystem: "npm", Deps: []model.Dependency{{Name: "<script>alert(1)</script>", Spec: "1.0.0", Direct: true}}},
		model.Manifest{Ecosystem: "npm", Deps: []model.Dependency{{Name: "<script>alert(1)</script>", Spec: "2.0.0", Direct: true}}},
		nil,
	)
	htmlOut := ""
	mdOut := ""
	if err == nil {
		htmlOut = export.HTML(evil)
		mdOut = export.Markdown(sampleBrief)
	}
	add("exports escape input and carry the plan",
		err == nil && !strings.Contains(htmlOut, "<script>alert") &&
			strings.Contains(htmlOut, "&lt;script&gt;") &&
			strings.Contains(mdOut, "## Upgrade plan") &&
			strings.Contains(mdOut, "Security fixes first"),
		"HTML escaped with no live script tag, Markdown carries grouped plan")

	return results
}

// SampleBrief builds the brief for the embedded sample.
func SampleBrief() (model.Brief, error) {
	oldManifest, err := manifest.Parse("package.json", []byte(sample.OldPackageJSON))
	if err != nil {
		return model.Brief{}, err
	}
	newManifest, err := manifest.Parse("package.json", []byte(sample.NewPackageJSON))
	if err != nil {
		return model.Brief{}, err
	}
	notes := map[string]model.Changelog{}
	for name, text := range sample.Notes {
		ch, err := changelog.Parse(name, text)
		if err != nil {
			return model.Brief{}, err
		}
		notes[changelog.NormalizeName(name)] = ch
	}
	return brief.Compare(oldManifest, newManifest, notes)
}

func depSpec(m model.Manifest, name string) string {
	for _, dep := range m.Deps {
		if dep.Name == name {
			return dep.Spec
		}
	}
	return ""
}

func depDev(m model.Manifest, name string) bool {
	for _, dep := range m.Deps {
		if dep.Name == name {
			return dep.Dev
		}
	}
	return false
}

func depDirect(m model.Manifest, name string) bool {
	for _, dep := range m.Deps {
		if dep.Name == name {
			return dep.Direct
		}
	}
	return false
}

func join(names []string) string {
	return strings.Join(names, ",")
}
