// Package manifest parses dependency manifests: package.json for
// npm, go.mod for Go modules, Cargo.toml for Rust, and
// pyproject.toml for Python. Parsing refuses malformed input with
// every problem listed instead of returning a half read manifest.
package manifest

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/mekala27-45/depbrief/internal/model"
)

// Parse detects the format from the file name, falling back to the
// content shape, and parses one manifest.
func Parse(name string, data []byte) (model.Manifest, error) {
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, "package.json"):
		return parsePackageJSON(data)
	case strings.HasSuffix(lower, "go.mod"):
		return parseGoMod(data)
	case strings.HasSuffix(lower, "cargo.toml"):
		return parseCargo(data)
	case strings.HasSuffix(lower, "pyproject.toml"):
		return parsePyproject(data)
	}
	text := strings.TrimSpace(string(data))
	switch {
	case strings.HasPrefix(text, "{"):
		return parsePackageJSON(data)
	case strings.HasPrefix(text, "module "):
		return parseGoMod(data)
	case strings.Contains(text, "[package]") || strings.Contains(text, "[dependencies]"):
		return parseCargo(data)
	case strings.Contains(text, "[project]") || strings.Contains(text, "[build-system]"):
		return parsePyproject(data)
	}
	return model.Manifest{}, model.Problems{
		fmt.Sprintf("cannot tell the manifest format of %q; expected package.json, go.mod, Cargo.toml, or pyproject.toml", name),
	}
}

func finish(m model.Manifest, problems model.Problems) (model.Manifest, error) {
	seen := map[string]bool{}
	for _, dep := range m.Deps {
		if dep.Name == "" {
			problems = append(problems, "a dependency has an empty name")
			continue
		}
		if dep.Spec == "" {
			problems = append(problems, fmt.Sprintf("dependency %q has an empty version spec", dep.Name))
		}
		key := strings.ToLower(dep.Name)
		if dep.Dev {
			key += "|dev"
		}
		if seen[key] {
			problems = append(problems, fmt.Sprintf("dependency %q is listed twice", dep.Name))
		}
		seen[key] = true
	}
	if len(m.Deps) == 0 && len(problems) == 0 {
		problems = append(problems, "manifest lists no dependencies")
	}
	if len(problems) > 0 {
		return model.Manifest{}, problems
	}
	sort.Slice(m.Deps, func(i, j int) bool {
		if m.Deps[i].Name != m.Deps[j].Name {
			return m.Deps[i].Name < m.Deps[j].Name
		}
		return !m.Deps[i].Dev && m.Deps[j].Dev
	})
	return m, nil
}

func parsePackageJSON(data []byte) (model.Manifest, error) {
	var raw struct {
		Name                 string            `json:"name"`
		Dependencies         map[string]string `json:"dependencies"`
		DevDependencies      map[string]string `json:"devDependencies"`
		PeerDependencies     map[string]string `json:"peerDependencies"`
		OptionalDependencies map[string]string `json:"optionalDependencies"`
	}
	dec := json.NewDecoder(strings.NewReader(string(data)))
	if err := dec.Decode(&raw); err != nil {
		return model.Manifest{}, model.Problems{fmt.Sprintf("package.json is not valid JSON: %v", err)}
	}
	m := model.Manifest{Ecosystem: "npm", Name: raw.Name}
	add := func(deps map[string]string, dev bool, source string) {
		for name, spec := range deps {
			m.Deps = append(m.Deps, model.Dependency{
				Name: name, Spec: strings.TrimSpace(spec),
				Direct: true, Dev: dev, Source: source,
			})
		}
	}
	add(raw.Dependencies, false, "dependencies")
	add(raw.DevDependencies, true, "devDependencies")
	add(raw.PeerDependencies, false, "peerDependencies")
	add(raw.OptionalDependencies, false, "optionalDependencies")
	return finish(m, nil)
}

func parseGoMod(data []byte) (model.Manifest, error) {
	m := model.Manifest{Ecosystem: "go"}
	var problems model.Problems
	inRequire := false
	for i, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		indirect := strings.Contains(trimmed, "// indirect")
		if j := strings.Index(trimmed, "//"); j >= 0 {
			trimmed = strings.TrimSpace(trimmed[:j])
		}
		switch {
		case trimmed == "":
			continue
		case strings.HasPrefix(trimmed, "module "):
			m.Name = strings.TrimSpace(strings.TrimPrefix(trimmed, "module "))
		case trimmed == "require (":
			inRequire = true
		case trimmed == ")" && inRequire:
			inRequire = false
		case strings.HasPrefix(trimmed, "require "):
			fields := strings.Fields(strings.TrimPrefix(trimmed, "require "))
			if len(fields) != 2 {
				problems = append(problems, fmt.Sprintf("go.mod line %d: require needs a module path and a version", i+1))
				continue
			}
			m.Deps = append(m.Deps, model.Dependency{
				Name: fields[0], Spec: fields[1], Direct: !indirect, Source: "require",
			})
		case inRequire:
			fields := strings.Fields(trimmed)
			if len(fields) != 2 {
				problems = append(problems, fmt.Sprintf("go.mod line %d: require entry needs a module path and a version", i+1))
				continue
			}
			m.Deps = append(m.Deps, model.Dependency{
				Name: fields[0], Spec: fields[1], Direct: !indirect, Source: "require",
			})
		}
	}
	if inRequire {
		problems = append(problems, "go.mod require block is never closed")
	}
	return finish(m, problems)
}

// --- TOML subset -------------------------------------------------
//
// Cargo.toml and pyproject.toml need sections, string values, arrays
// of strings, and inline tables. That subset is parsed here with
// quote and bracket awareness; anything outside it is refused with
// the line named rather than guessed at.

type tomlDoc struct {
	sections map[string][]tomlEntry
	order    []string
}

type tomlEntry struct {
	key   string
	value string // raw value text, quotes kept
	line  int
}

func parseTOML(data []byte) (tomlDoc, model.Problems) {
	doc := tomlDoc{sections: map[string][]tomlEntry{}}
	var problems model.Problems
	section := ""
	lines := strings.Split(string(data), "\n")
	for i := 0; i < len(lines); i++ {
		line := stripTOMLComment(lines[i])
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") && !strings.Contains(trimmed, "=") {
			section = strings.TrimSpace(strings.Trim(trimmed, "[]"))
			if _, ok := doc.sections[section]; !ok {
				doc.sections[section] = nil
				doc.order = append(doc.order, section)
			}
			continue
		}
		eq := indexOutsideQuotes(trimmed, '=')
		if eq < 0 {
			problems = append(problems, fmt.Sprintf("line %d: expected a key = value pair or a [section] header", i+1))
			continue
		}
		key := strings.Trim(strings.TrimSpace(trimmed[:eq]), `"'`)
		value := strings.TrimSpace(trimmed[eq+1:])
		startLine := i + 1
		for !balanced(value) && i+1 < len(lines) {
			i++
			value += " " + strings.TrimSpace(stripTOMLComment(lines[i]))
		}
		if !balanced(value) {
			problems = append(problems, fmt.Sprintf("line %d: value for %q never closes", startLine, key))
			continue
		}
		doc.sections[section] = append(doc.sections[section], tomlEntry{key: key, value: value, line: startLine})
	}
	return doc, problems
}

func stripTOMLComment(line string) string {
	inQuote := byte(0)
	for i := 0; i < len(line); i++ {
		c := line[i]
		if inQuote != 0 {
			if c == inQuote && (i == 0 || line[i-1] != '\\') {
				inQuote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			inQuote = c
		} else if c == '#' {
			return line[:i]
		}
	}
	return line
}

func indexOutsideQuotes(s string, target byte) int {
	inQuote := byte(0)
	depth := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inQuote != 0 {
			if c == inQuote && (i == 0 || s[i-1] != '\\') {
				inQuote = 0
			}
			continue
		}
		switch c {
		case '"', '\'':
			inQuote = c
		case '[', '{':
			depth++
		case ']', '}':
			depth--
		default:
			if c == target && depth == 0 {
				return i
			}
		}
	}
	return -1
}

func balanced(s string) bool {
	inQuote := byte(0)
	depth := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inQuote != 0 {
			if c == inQuote && (i == 0 || s[i-1] != '\\') {
				inQuote = 0
			}
			continue
		}
		switch c {
		case '"', '\'':
			inQuote = c
		case '[', '{':
			depth++
		case ']', '}':
			depth--
		}
	}
	return depth <= 0 && inQuote == 0
}

// tomlString unquotes a TOML string value.
func tomlString(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
		return value[1 : len(value)-1], true
	}
	return "", false
}

// tomlStringArray parses an array of strings.
func tomlStringArray(value string) ([]string, bool) {
	value = strings.TrimSpace(value)
	if !strings.HasPrefix(value, "[") || !strings.HasSuffix(value, "]") {
		return nil, false
	}
	inner := strings.TrimSpace(value[1 : len(value)-1])
	if inner == "" {
		return nil, true
	}
	var out []string
	for _, part := range splitTopLevel(inner) {
		s, ok := tomlString(part)
		if !ok {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}

// tomlInlineTable parses { version = "1.0", features = ["x"] } into
// raw values by key.
func tomlInlineTable(value string) (map[string]string, bool) {
	value = strings.TrimSpace(value)
	if !strings.HasPrefix(value, "{") || !strings.HasSuffix(value, "}") {
		return nil, false
	}
	inner := strings.TrimSpace(value[1 : len(value)-1])
	out := map[string]string{}
	if inner == "" {
		return out, true
	}
	for _, part := range splitTopLevel(inner) {
		eq := indexOutsideQuotes(part, '=')
		if eq < 0 {
			return nil, false
		}
		key := strings.Trim(strings.TrimSpace(part[:eq]), `"'`)
		out[key] = strings.TrimSpace(part[eq+1:])
	}
	return out, true
}

func splitTopLevel(s string) []string {
	var parts []string
	inQuote := byte(0)
	depth := 0
	start := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inQuote != 0 {
			if c == inQuote && (i == 0 || s[i-1] != '\\') {
				inQuote = 0
			}
			continue
		}
		switch c {
		case '"', '\'':
			inQuote = c
		case '[', '{':
			depth++
		case ']', '}':
			depth--
		case ',':
			if depth == 0 {
				parts = append(parts, strings.TrimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	if tail := strings.TrimSpace(s[start:]); tail != "" {
		parts = append(parts, tail)
	}
	return parts
}

func parseCargo(data []byte) (model.Manifest, error) {
	doc, problems := parseTOML(data)
	m := model.Manifest{Ecosystem: "cargo"}
	for _, entry := range doc.sections["package"] {
		if entry.key == "name" {
			if s, ok := tomlString(entry.value); ok {
				m.Name = s
			}
		}
	}
	sections := []struct {
		name string
		dev  bool
	}{
		{"dependencies", false},
		{"dev-dependencies", true},
		{"build-dependencies", true},
	}
	for _, sec := range sections {
		for _, entry := range doc.sections[sec.name] {
			spec, problem := cargoSpec(entry)
			if problem != "" {
				problems = append(problems, problem)
				continue
			}
			m.Deps = append(m.Deps, model.Dependency{
				Name: entry.key, Spec: spec, Direct: true, Dev: sec.dev, Source: sec.name,
			})
		}
	}
	// Target specific dependency tables, for example
	// [target.'cfg(unix)'.dependencies].
	for _, section := range doc.order {
		if !strings.HasPrefix(section, "target.") || !strings.HasSuffix(section, ".dependencies") {
			continue
		}
		for _, entry := range doc.sections[section] {
			spec, problem := cargoSpec(entry)
			if problem != "" {
				problems = append(problems, problem)
				continue
			}
			m.Deps = append(m.Deps, model.Dependency{
				Name: entry.key, Spec: spec, Direct: true, Source: section,
			})
		}
	}
	return finish(m, problems)
}

func cargoSpec(entry tomlEntry) (string, string) {
	if s, ok := tomlString(entry.value); ok {
		return s, ""
	}
	table, ok := tomlInlineTable(entry.value)
	if !ok {
		return "", fmt.Sprintf("line %d: dependency %q is neither a version string nor an inline table", entry.line, entry.key)
	}
	if raw, ok := table["version"]; ok {
		if s, ok := tomlString(raw); ok {
			return s, ""
		}
		return "", fmt.Sprintf("line %d: dependency %q has a non string version", entry.line, entry.key)
	}
	if raw, ok := table["path"]; ok {
		if s, ok := tomlString(raw); ok {
			return "path:" + s, ""
		}
	}
	if raw, ok := table["git"]; ok {
		if s, ok := tomlString(raw); ok {
			return "git:" + s, ""
		}
	}
	if _, ok := table["workspace"]; ok {
		return "workspace", ""
	}
	return "", fmt.Sprintf("line %d: dependency %q names no version, path, or git source", entry.line, entry.key)
}

func parsePyproject(data []byte) (model.Manifest, error) {
	doc, problems := parseTOML(data)
	m := model.Manifest{Ecosystem: "python"}
	for _, entry := range doc.sections["project"] {
		if entry.key == "name" {
			if s, ok := tomlString(entry.value); ok {
				m.Name = s
			}
		}
		if entry.key == "dependencies" {
			deps, probs := pep508List(entry, false, "project.dependencies")
			m.Deps = append(m.Deps, deps...)
			problems = append(problems, probs...)
		}
	}
	for _, entry := range doc.sections["project.optional-dependencies"] {
		deps, probs := pep508List(entry, true, "optional:"+entry.key)
		m.Deps = append(m.Deps, deps...)
		problems = append(problems, probs...)
	}
	for _, entry := range doc.sections["build-system"] {
		if entry.key == "requires" {
			deps, probs := pep508List(entry, true, "build-system.requires")
			m.Deps = append(m.Deps, deps...)
			problems = append(problems, probs...)
		}
	}
	// Poetry style tables keep one dependency per key.
	for _, sec := range []struct {
		name string
		dev  bool
	}{
		{"tool.poetry.dependencies", false},
		{"tool.poetry.group.dev.dependencies", true},
	} {
		for _, entry := range doc.sections[sec.name] {
			if strings.EqualFold(entry.key, "python") {
				continue
			}
			spec, problem := cargoSpec(entry)
			if problem != "" {
				problems = append(problems, problem)
				continue
			}
			m.Deps = append(m.Deps, model.Dependency{
				Name: entry.key, Spec: spec, Direct: true, Dev: sec.dev, Source: sec.name,
			})
		}
	}
	return finish(m, problems)
}

func pep508List(entry tomlEntry, dev bool, source string) ([]model.Dependency, model.Problems) {
	items, ok := tomlStringArray(entry.value)
	if !ok {
		return nil, model.Problems{fmt.Sprintf("line %d: %s must be an array of requirement strings", entry.line, source)}
	}
	var deps []model.Dependency
	var problems model.Problems
	for _, item := range items {
		name, spec, ok := splitPEP508(item)
		if !ok {
			problems = append(problems, fmt.Sprintf("line %d: requirement %q has no readable package name", entry.line, item))
			continue
		}
		deps = append(deps, model.Dependency{
			Name: name, Spec: spec, Direct: true, Dev: dev, Source: source,
		})
	}
	return deps, problems
}

// splitPEP508 splits "requests[security]>=2.31,<3 ; python_version>='3.9'"
// into the package name and the version spec. Markers after the
// semicolon do not change which versions are allowed, so they are
// dropped from the spec.
func splitPEP508(item string) (string, string, bool) {
	s := strings.TrimSpace(item)
	if i := strings.Index(s, ";"); i >= 0 {
		s = strings.TrimSpace(s[:i])
	}
	i := 0
	for i < len(s) {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' {
			i++
			continue
		}
		break
	}
	if i == 0 {
		return "", "", false
	}
	name := s[:i]
	rest := strings.TrimSpace(s[i:])
	if strings.HasPrefix(rest, "[") {
		if j := strings.Index(rest, "]"); j >= 0 {
			rest = strings.TrimSpace(rest[j+1:])
		}
	}
	if rest == "" {
		rest = "*"
	}
	// Direct references name a URL instead of a version.
	rest = strings.TrimPrefix(rest, "@")
	return name, strings.TrimSpace(rest), true
}
