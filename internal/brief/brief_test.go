package brief

import (
	"strings"
	"testing"

	"github.com/mekala27-45/depbrief/internal/changelog"
	"github.com/mekala27-45/depbrief/internal/model"
)

func manifest(deps ...model.Dependency) model.Manifest {
	return model.Manifest{Ecosystem: "npm", Deps: deps}
}

func dep(name, spec string) model.Dependency {
	return model.Dependency{Name: name, Spec: spec, Direct: true}
}

func notes(t *testing.T, name, text string) map[string]model.Changelog {
	t.Helper()
	ch, err := changelog.Parse(name, text)
	if err != nil {
		t.Fatal(err)
	}
	return map[string]model.Changelog{changelog.NormalizeName(name): ch}
}

func TestNoChanges(t *testing.T) {
	b, err := Compare(manifest(dep("a", "^1.0.0")), manifest(dep("a", "^1.0.0")), nil)
	if err != nil {
		t.Fatal(err)
	}
	if b.Unchanged != 1 || len(b.Upgrades) != 0 || !strings.Contains(b.Verdict, "No dependency changes") {
		t.Fatalf("unexpected brief: %+v", b)
	}
}

func TestPartialCoverage(t *testing.T) {
	b, err := Compare(
		manifest(dep("a", "^1.0.0")),
		manifest(dep("a", "^1.2.0")),
		notes(t, "a", "## [1.1.0]\n\n### Added\n\n- Something.\n"),
	)
	if err != nil {
		t.Fatal(err)
	}
	if b.Upgrades[0].Coverage != "partial" {
		t.Fatalf("coverage = %q, want partial", b.Upgrades[0].Coverage)
	}
}

func TestPrereleaseTargetRaisesRisk(t *testing.T) {
	stable, err := Compare(manifest(dep("a", "1.0.0")), manifest(dep("a", "1.1.0")),
		notes(t, "a", "## [1.1.0]\n\n### Added\n\n- Something.\n"))
	if err != nil {
		t.Fatal(err)
	}
	pre, err := Compare(manifest(dep("a", "1.0.0")), manifest(dep("a", "1.1.0-beta.1")),
		notes(t, "a", "## [1.1.0-beta.1]\n\n### Added\n\n- Something.\n"))
	if err != nil {
		t.Fatal(err)
	}
	if pre.Upgrades[0].Risk <= stable.Upgrades[0].Risk {
		t.Fatalf("prerelease risk %d should exceed stable %d", pre.Upgrades[0].Risk, stable.Upgrades[0].Risk)
	}
}

func TestDevDependencyDiscounted(t *testing.T) {
	oldDev := dep("a", "^1.0.0")
	oldDev.Dev = true
	newDev := dep("a", "^2.0.0")
	newDev.Dev = true
	devBrief, err := Compare(manifest(oldDev), manifest(newDev), nil)
	if err != nil {
		t.Fatal(err)
	}
	prodBrief, err := Compare(manifest(dep("a", "^1.0.0")), manifest(dep("a", "^2.0.0")), nil)
	if err != nil {
		t.Fatal(err)
	}
	if devBrief.Upgrades[0].Risk >= prodBrief.Upgrades[0].Risk {
		t.Fatalf("dev risk %d should be below prod risk %d",
			devBrief.Upgrades[0].Risk, prodBrief.Upgrades[0].Risk)
	}
}
