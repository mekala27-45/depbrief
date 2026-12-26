// Package model holds the shared types for depbrief. A brief compares
// two dependency manifests, joins each changed dependency to the
// changelog releases between the old and new versions, and turns that
// evidence into a grouped summary with an ordered upgrade plan.
package model

// Dependency is one entry from a manifest. Spec is the raw version
// requirement as written, for example ^1.4.0 or >=2.0,<3.0.
type Dependency struct {
	Name   string `json:"name"`
	Spec   string `json:"spec"`
	Direct bool   `json:"direct"`
	Dev    bool   `json:"dev"`
	Source string `json:"source"`
}

// Manifest is a parsed dependency manifest.
type Manifest struct {
	Ecosystem string       `json:"ecosystem"`
	Name      string       `json:"name"`
	Deps      []Dependency `json:"dependencies"`
}

// Category classifies one changelog entry.
type Category string

const (
	Breaking    Category = "breaking"
	Security    Category = "security"
	Deprecated  Category = "deprecated"
	Removed     Category = "removed"
	Added       Category = "added"
	Changed     Category = "changed"
	Fixed       Category = "fixed"
	Performance Category = "performance"
	Other       Category = "other"
)

// Entry is one bullet from a changelog release.
type Entry struct {
	Category Category `json:"category"`
	Text     string   `json:"text"`
	Version  string   `json:"version"`
}

// Release is one version section of a changelog.
type Release struct {
	Version string  `json:"version"`
	Date    string  `json:"date,omitempty"`
	Yanked  bool    `json:"yanked,omitempty"`
	Entries []Entry `json:"entries"`
}

// Changelog is a parsed changelog or release notes file for one
// dependency, releases sorted newest first.
type Changelog struct {
	Name     string    `json:"name"`
	Releases []Release `json:"releases"`
}

// Upgrade is the assessed change for one dependency.
type Upgrade struct {
	Name       string         `json:"name"`
	Kind       string         `json:"kind"` // added, removed, upgraded, downgraded, spec-changed
	From       string         `json:"from,omitempty"`
	To         string         `json:"to,omitempty"`
	Bump       string         `json:"bump,omitempty"` // major, minor, patch, prerelease, none
	Dev        bool           `json:"dev,omitempty"`
	Risk       int            `json:"risk"`
	Grade      string         `json:"grade"`   // low, moderate, high, critical
	Urgency    string         `json:"urgency"` // urgent, high, normal, low
	Coverage   string         `json:"coverage"`
	Group      string         `json:"group"`
	Releases   []string       `json:"releases,omitempty"`
	Counts     map[string]int `json:"counts,omitempty"`
	Breaking   []string       `json:"breaking,omitempty"`
	Security   []string       `json:"security,omitempty"`
	Deprecated []string       `json:"deprecated,omitempty"`
	Notes      []string       `json:"notes,omitempty"`
}

// Group is one bucket of the grouped summary.
type Group struct {
	Title string   `json:"title"`
	Deps  []string `json:"dependencies"`
}

// PlanStep is one ordered step of the upgrade plan.
type PlanStep struct {
	Order  int      `json:"order"`
	Title  string   `json:"title"`
	Deps   []string `json:"dependencies"`
	Action string   `json:"action"`
	Verify string   `json:"verify"`
}

// Brief is the full comparison result.
type Brief struct {
	Ecosystem string         `json:"ecosystem"`
	Total     int            `json:"total"`
	Unchanged int            `json:"unchanged"`
	Changed   int            `json:"changed"`
	Added     int            `json:"added"`
	Removed   int            `json:"removed"`
	Verdict   string         `json:"verdict"`
	Counts    map[string]int `json:"entry_counts"`
	Upgrades  []Upgrade      `json:"upgrades"`
	Groups    []Group        `json:"groups"`
	Plan      []PlanStep     `json:"plan"`
}

// Problems is a refusal listing every problem found in the input.
type Problems []string

func (p Problems) Error() string {
	s := "refused input:"
	for _, problem := range p {
		s += "\n- " + problem
	}
	return s
}
