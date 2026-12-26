# Architecture

depbrief is a pipeline of small packages with one direction of
data flow. Nothing reaches the network; every input is a file the
caller supplies, which keeps the brief reproducible in a pipeline
and reviewable in a pull request.

## Packages

- `internal/model` holds the shared types: manifests, changelog
  releases and entries, assessed upgrades, groups, plan steps, and
  the refusal type that lists every input problem at once.
- `internal/semver` parses and compares semantic versions,
  including prerelease ordering, and extracts the base version from
  the range syntax used by npm, Cargo, Go modules, and Python
  packaging. Path and git specs report no version instead of
  inventing one.
- `internal/manifest` parses package.json, go.mod, Cargo.toml, and
  pyproject.toml. The TOML reader is a deliberate subset: sections,
  strings, string arrays, and inline tables, with quote and bracket
  awareness. Input outside the subset is refused with the line
  named.
- `internal/changelog` parses Markdown changelogs and release
  notes. Section headings classify entries, strong inline signals
  such as a breaking marker or a CVE id override the heading, and
  unreleased sections never count as shipped changes.
- `internal/brief` compares two manifests, joins each changed
  dependency to the releases crossed between its old and new base
  versions, scores risk, assigns each change to one summary group,
  and builds the ordered upgrade plan.
- `internal/export` renders Markdown, escaped HTML with no
  scripts, and JSON from the same brief.
- `internal/sample` holds the worked example behind the demo
  command and the live demo page.
- `internal/eval` runs labeled gates over the whole pipeline.
- `cmd/depbrief` is the command line surface: demo, eval, and
  analyze with format, output file, and strict gate options.

## Decisions

Risk and urgency are separate axes. A security patch is low risk
and urgent; a major migration is high risk and scheduled. Folding
them into one number would either bury the security fix or inflate
its risk, so the score measures breakage exposure while urgency
drives plan order.

Missing changelog coverage is scored, not refused. Real update
pull requests often arrive without notes, and the brief is most
useful exactly then: the undocumented step is grouped as unknown
coverage with a plan step that says to fetch the notes before
merging. Refusal is reserved for input that cannot be read
honestly, such as a malformed manifest or a duplicated release.

Groups are exclusive and assigned by priority: security, then
major or breaking, then unknown coverage, then review, then safe.
One bucket per dependency keeps the plan a sequence of branches a
person can actually land, instead of overlapping advice.

The version step is judged from the base version in each spec.
That is the number a reviewer sees in the manifest diff. Exact
resolved versions live in lockfiles, which are ecosystem specific
and large; reading them is roadmap work, and the limit is stated
in the README rather than hidden.

## Failure handling

Parsers collect every problem they find and refuse with the full
list, so one run surfaces all fixes instead of one at a time.
Exports escape every input value in HTML. The strict gate turns
high risk into a nonzero exit for pipelines while still printing
the full brief, so the gate never hides its own evidence.
