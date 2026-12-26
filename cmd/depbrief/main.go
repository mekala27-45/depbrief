// Command depbrief compares two dependency manifests, joins each
// changed dependency to its changelog releases, and prints a grouped
// upgrade brief with risk scores and an ordered plan.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mekala27-45/depbrief/internal/brief"
	"github.com/mekala27-45/depbrief/internal/changelog"
	"github.com/mekala27-45/depbrief/internal/eval"
	"github.com/mekala27-45/depbrief/internal/export"
	"github.com/mekala27-45/depbrief/internal/manifest"
	"github.com/mekala27-45/depbrief/internal/model"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "demo":
		err = runDemo()
	case "eval":
		err = runEval()
	case "analyze":
		err = runAnalyze(os.Args[2:])
	case "-h", "--help", "help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", os.Args[1])
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		if _, refused := err.(model.Problems); refused {
			os.Exit(2)
		}
		os.Exit(1)
	}
}

func usage() {
	fmt.Print(`depbrief: dependency changelog summariser with upgrade risk planning

Usage:
  depbrief demo
  depbrief eval
  depbrief analyze --old <manifest> --new <manifest> [--notes <dir>] [--format md|html|json] [--out <file>] [--strict]

Manifests: package.json, go.mod, Cargo.toml, pyproject.toml.
The notes directory holds one Markdown changelog per dependency,
named after the dependency, for example react.md or scope-name.md
for a scoped npm package.

Exit codes: 0 success, 1 evaluation failure or strict risk gate,
2 refused input with every problem listed.
`)
}

func runDemo() error {
	briefResult, err := eval.SampleBrief()
	if err != nil {
		return err
	}
	fmt.Print(export.Markdown(briefResult))
	return nil
}

func runEval() error {
	results := eval.Run()
	failed := 0
	for _, result := range results {
		status := "pass"
		if !result.Pass {
			status = "FAIL"
			failed++
		}
		fmt.Printf("%s  %s (%s)\n", status, result.Name, result.Detail)
	}
	fmt.Printf("\n%d of %d gates passed\n", len(results)-failed, len(results))
	if failed > 0 {
		return fmt.Errorf("evaluation failed: %d gates", failed)
	}
	return nil
}

func runAnalyze(args []string) error {
	fs := flag.NewFlagSet("analyze", flag.ContinueOnError)
	oldPath := fs.String("old", "", "manifest before the update")
	newPath := fs.String("new", "", "manifest after the update")
	notesDir := fs.String("notes", "", "directory of per dependency Markdown changelogs")
	format := fs.String("format", "md", "output format: md, html, or json")
	outPath := fs.String("out", "", "write the brief to this file instead of stdout")
	strict := fs.Bool("strict", false, "exit 1 when any upgrade risk is high or critical")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *oldPath == "" || *newPath == "" {
		return model.Problems{"analyze needs --old and --new manifest paths"}
	}
	oldManifest, err := readManifest(*oldPath)
	if err != nil {
		return err
	}
	newManifest, err := readManifest(*newPath)
	if err != nil {
		return err
	}
	notes := map[string]model.Changelog{}
	if *notesDir != "" {
		notes, err = readNotes(*notesDir)
		if err != nil {
			return err
		}
	}
	briefResult, err := brief.Compare(oldManifest, newManifest, notes)
	if err != nil {
		return err
	}
	var rendered string
	switch strings.ToLower(*format) {
	case "md", "markdown":
		rendered = export.Markdown(briefResult)
	case "html":
		rendered = export.HTML(briefResult)
	case "json":
		rendered, err = export.JSON(briefResult)
		if err != nil {
			return err
		}
	default:
		return model.Problems{fmt.Sprintf("unknown format %q; use md, html, or json", *format)}
	}
	if *outPath != "" {
		if err := os.WriteFile(*outPath, []byte(rendered), 0o644); err != nil {
			return err
		}
		fmt.Printf("wrote %s\n", *outPath)
	} else {
		fmt.Print(rendered)
	}
	if *strict {
		for _, up := range briefResult.Upgrades {
			if up.Risk >= 45 {
				return fmt.Errorf("strict gate: %s risk %d (%s)", up.Name, up.Risk, up.Grade)
			}
		}
	}
	return nil
}

func readManifest(path string) (model.Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return model.Manifest{}, err
	}
	return manifest.Parse(filepath.Base(path), data)
}

func readNotes(dir string) (map[string]model.Changelog, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	notes := map[string]model.Changelog{}
	var problems model.Problems
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".md") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, err
		}
		name := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		ch, err := changelog.Parse(name, string(data))
		if err != nil {
			if probs, ok := err.(model.Problems); ok {
				for _, problem := range probs {
					problems = append(problems, entry.Name()+": "+problem)
				}
				continue
			}
			return nil, err
		}
		notes[changelog.NormalizeName(name)] = ch
	}
	if len(problems) > 0 {
		return nil, problems
	}
	return notes, nil
}
