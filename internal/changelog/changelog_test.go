package changelog

import (
	"testing"

	"github.com/mekala27-45/depbrief/internal/model"
	"github.com/mekala27-45/depbrief/internal/semver"
)

func TestParseStyles(t *testing.T) {
	ch, err := Parse("pkg", "# Changelog\n\n## Unreleased\n\n- Not shipped yet.\n\n## v2.0.0 (2026-01-15) [YANKED]\n\n### Security fixes\n\n- Patched the parser.\n\n## [1.9.0] - 2025-12-01\n\n### Added\n\n- New flag.\n  with a continuation line\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(ch.Releases) != 2 {
		t.Fatalf("unreleased section should be skipped, got %d releases", len(ch.Releases))
	}
	if !ch.Releases[0].Yanked || ch.Releases[0].Date != "2026-01-15" {
		t.Fatalf("yanked and date should be read: %+v", ch.Releases[0])
	}
	if ch.Releases[0].Entries[0].Category != model.Security {
		t.Fatalf("security section misread: %+v", ch.Releases[0].Entries[0])
	}
	if got := ch.Releases[1].Entries[0].Text; got != "New flag. with a continuation line" {
		t.Fatalf("continuation line not joined: %q", got)
	}
}

func TestBetweenDowngrade(t *testing.T) {
	ch, err := Parse("pkg", "## [1.3.0]\n\n- Three.\n\n## [1.2.0]\n\n- Two.\n\n## [1.1.0]\n\n- One.\n")
	if err != nil {
		t.Fatal(err)
	}
	from, _ := semver.Parse("1.3.0")
	to, _ := semver.Parse("1.1.0")
	between := Between(ch, from, to)
	if len(between) != 2 || between[0].Version != "1.3.0" || between[1].Version != "1.2.0" {
		t.Fatalf("downgrade should cross 1.3.0 and 1.2.0, got %+v", between)
	}
}

func TestNormalizeName(t *testing.T) {
	if got := NormalizeName("@Scope/Pkg_Name"); got != "scope-pkg-name" {
		t.Fatalf("NormalizeName = %q", got)
	}
}
