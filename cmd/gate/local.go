package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/brawler2011/gate/backend/pkg/formats/gfmt"
	"github.com/brawler2011/gate/backend/pkg/formats/spec"
	"github.com/spf13/cobra"
)

const linkFile = ".gate.yaml"

var starter = map[string]string{
	"problem.yaml": `format_version: "1.0"
title: A + B
type: standard
grading: pass-fail
limits:
  time_ms: 1000
  memory_mb: 256
checker: wcmp
main_solution: main.cpp
solutions:
  main.cpp: OK
testset:
  tests:
    - input: 01.in
      answer: 01.out
      sample: true
`,
	"statements/en/legend.tex": "Compute the sum of two integers.\n",
	"statements/en/input.tex":  "Two integers $a$ and $b$, each between $1$ and $100$.\n",
	"statements/en/output.tex": "Print $a+b$.\n",
	"solutions/main.cpp": `#include <iostream>

int main() {
    int a, b;
    std::cin >> a >> b;
    std::cout << a + b << '\n';
}
`,
	"tests/01.in":  "2 3\n",
	"tests/01.out": "5\n",
}

func checkDestination(dir string, force bool) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read destination: %w", err)
	}
	if len(entries) > 0 && !force {
		return fmt.Errorf("%s is not empty, use --force to replace problem files", dir)
	}
	return nil
}

func (o *options) initProblem(cmd *cobra.Command, args []string) error {
	dir := directory(args)
	if err := checkDestination(dir, o.force); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("create problem: %w", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open problem: %w", err)
	}
	defer root.Close()
	for name, text := range starter {
		if err := root.MkdirAll(filepath.Dir(name), 0700); err != nil {
			return fmt.Errorf("create folder for %s: %w", name, err)
		}
		if o.force {
			if err := root.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("replace %s: %w", name, err)
			}
		}
		f, err := root.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
		if err != nil {
			return fmt.Errorf("create %s: %w", name, err)
		}
		_, err = f.WriteString(text)
		if err = errors.Join(err, f.Close()); err != nil {
			return fmt.Errorf("write %s: %w", name, err)
		}
	}
	fmt.Fprintln(cmd.OutOrStdout(), "Initialized", dir)
	return nil
}

type workspace struct{ fs.FS }

func ignored(name string) bool {
	switch name {
	case linkFile, ".git", ".gitignore", ".gitattributes", ".idea", ".vscode", ".DS_Store", "Thumbs.db", "desktop.ini":
		return true
	}
	return strings.HasSuffix(name, "~") || strings.HasSuffix(name, ".swp") || strings.HasSuffix(name, ".swo")
}

func (w workspace) ReadDir(name string) ([]fs.DirEntry, error) {
	entries, err := fs.ReadDir(w.FS, name)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	entries = slices.DeleteFunc(entries, func(d fs.DirEntry) bool { return ignored(d.Name()) })
	for _, e := range entries {
		if !e.IsDir() && !e.Type().IsRegular() {
			return nil, fmt.Errorf("%s: expected a regular file", filepath.Join(name, e.Name()))
		}
	}
	return entries, nil
}

func validate(fsys fs.FS) error {
	p, err := gfmt.Read(fsys)
	if err != nil {
		return err
	}
	switch {
	case strings.TrimSpace(p.Title) == "":
		return errors.New("problem.yaml: title is required")
	case !slices.Contains(spec.ProblemTypes, p.Type):
		return fmt.Errorf("problem.yaml: invalid type %q", p.Type)
	case !slices.Contains(spec.Gradings, p.Grading):
		return fmt.Errorf("problem.yaml: invalid grading %q", p.Grading)
	case p.MemoryLimitMb <= 0 || p.TimeLimitMs <= 0 && p.TimeRule == nil:
		return errors.New("problem.yaml: set positive limits.memory_mb and limits.time_ms or a time rule")
	}
	check := func(name string) error {
		if name == "" {
			return nil
		}
		info, err := fs.Stat(fsys, name)
		if err != nil || !info.Mode().IsRegular() || ignored(filepath.Base(name)) {
			return fmt.Errorf("problem.yaml: missing file %s", name)
		}
		return nil
	}
	if err := check(p.MainSolution); err != nil {
		return err
	}
	for _, s := range p.Statements {
		for section, path := range s.Sections {
			if !slices.Contains(sections, section) {
				return fmt.Errorf("%s: unknown statement section", path)
			}
		}
		if s.PDF != "" {
			if err := check(gfmt.AssetFolder + "/" + s.PDF); err != nil {
				return err
			}
		}
	}
	for g := range p.Testset.All() {
		for i, t := range g.Tests {
			if t.Input == "" && len(t.Steps) == 0 {
				return fmt.Errorf("problem.yaml: test %d in group %q needs input or generate", i+1, g.Name)
			}
			for _, name := range []string{t.Input, t.Answer, t.AnswerSolution, t.StatementInput, t.StatementOutput} {
				if err := check(name); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func validateDir(dir string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open problem: %w", err)
	}
	defer root.Close()
	return validate(workspace{root.FS()})
}

func (o *options) validate(cmd *cobra.Command, args []string) error {
	err := validateDir(directory(args))
	if o.json {
		result := struct {
			Valid bool   `json:"valid"`
			Error string `json:"error,omitempty"`
		}{Valid: err == nil}
		if err != nil {
			result.Error = err.Error()
		}
		if e := json.NewEncoder(cmd.OutOrStdout()).Encode(result); e != nil {
			return fmt.Errorf("write result: %w", e)
		}
		if err != nil {
			return errReported
		}
		return nil
	}
	if err != nil {
		return err
	}
	fmt.Fprintln(cmd.OutOrStdout(), "Valid gfmt", gfmt.FormatVersion)
	return nil
}
