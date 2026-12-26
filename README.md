# depbrief

Dependency changelog summariser in Go with upgrade risk planning.
Standard library only, no network calls, no keys.

Live demo: https://mekala27-45.github.io/depbrief/

A dependency update pull request usually shows version numbers and
little else. The reviewer still has to answer three questions: what
actually changed upstream, which steps can break the build, and in
what order should the updates land. depbrief answers them from
evidence. It compares the manifest before and after the update,
joins every changed dependency to the changelog releases crossed
between the old and new versions, classifies each entry as
breaking, security, deprecated, removed, added, changed, fixed, or
performance, scores the risk of each step, and returns a grouped
summary with an ordered upgrade plan.

## What it reads

Manifests, detected by file name with a content fallback:

- `package.json` for npm, including dev, peer, and optional groups
- `go.mod` for Go modules, including indirect markers
- `Cargo.toml` for Rust, including inline tables, path and git
  dependencies, dev and build groups, and target specific tables
- `pyproject.toml` for Python, including project dependencies,
  optional groups, build requirements, and Poetry style tables

Changelogs are Markdown files, one per dependency, in the Keep a
Changelog shape or the looser heading styles used on release pages.
Section headings classify entries, and strong inline signals win
over the heading, so a breaking note or a CVE id buried under a
Changed heading still counts as breaking or security. Unreleased
sections are skipped and yanked releases are flagged.

## How risk is scored

Each changed dependency gets a risk score from 0 to 100 built from
the size of the version step, breaking, removed, and deprecated
entries crossed, prerelease targets, and changelog coverage. A
minor step before 1.0 scores like the breaking risk it is. A step
with no changelog coverage scores as unknown rather than safe,
because missing release notes are a reason to read more, not less.
Dev dependencies are discounted. Security entries set urgency to
urgent without inflating risk, since a security patch is usually
small and should land first.

The grouped summary sorts every change into one bucket: security
fixes first, major migrations one at a time, unknown coverage,
review carefully, safe batch, added, and removed. The upgrade plan
follows that order, names the breaking entries inline as a
migration checklist, and gives a verification step per group.

## Usage

```sh
go run ./cmd/depbrief demo
go run ./cmd/depbrief eval
go run ./cmd/depbrief analyze \
  --old examples/package-old.json \
  --new examples/package-new.json \
  --notes examples/notes
```

The notes directory holds one Markdown changelog per dependency,
named after the dependency, for example `react.md`, or
`scope-name.md` for a scoped npm package. Output formats are
Markdown for a pull request description, escaped HTML with no
scripts, and JSON for other systems. `--out` writes to a file.
`--strict` exits 1 when any upgrade risk is high or critical, which
makes the brief usable as a pipeline gate.

Exit codes: 0 success, 1 evaluation failure or strict gate,
2 refused input with every problem listed. Malformed manifests,
duplicate dependencies, duplicate changelog versions, empty
changelogs, and ecosystem mismatches are refused instead of half
summarized.

## Sample result

The demo compares a small npm project taking six changes. lodash
moves one patch with a CVE fix and lands first. react crosses a
major version with two breaking entries and scores 86 of 100,
critical. axios and vite are documented minor steps and batch
together. date-fns is added, moment is removed, and left-pad is
unchanged. The verdict line reads: 6 dependency changes, 1
security fix to land first, 2 breaking changes needing migration
work.

## Verification

```sh
go vet ./...
go test ./...
go test -race ./...
go run ./cmd/depbrief eval
```

The evaluation runs 18 labeled gates: version ordering with
prereleases, bump classification, base versions from range specs,
exact parses of all four manifest formats, changelog classification
with inline signal overrides, releases crossed between versions,
the grouped summary and plan order on the sample, unknown coverage
handling, pre 1.0 minor risk, downgrade and spec change naming,
refusals, and export escaping.

## Limits

- Version steps are judged from the base version named in each
  spec. A range such as `^1.4.0` can resolve higher on install, so
  pair the brief with the lockfile diff for the exact resolved set.
- The TOML reader covers the subset manifests use: sections,
  strings, string arrays, and inline tables. Exotic TOML is refused
  with the line named rather than guessed at.
- Changelog coverage is full when the target version is documented.
  Undocumented intermediate releases cannot be detected from the
  changelog alone.
- Entry classification reads headings and strong inline signals. A
  breaking change described in plain prose with no marker will read
  as its section category.

## Roadmap

- Lockfile readers for exact resolved versions and transitive steps.
- Requirements files and Gemfile support.
- A watch mode that re-runs the brief when a manifest changes.
- Per dependency allowlists for known safe major migrations.

## License

MIT. See [LICENSE](LICENSE).
