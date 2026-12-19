// Command problem-bank selects importable source directories from a local corpus.
package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/brawler2011/gate/backend/pkg/formats"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: problem-bank CORPUS_ROOT")
	}
	root := os.Args[1]
	out := json.NewEncoder(os.Stdout)
	count := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		switch d.Name() {
		case "problem.xml", "problem.yaml", "problem.json", "problem.properties":
		default:
			return nil
		}
		dir := filepath.Dir(path)
		p, e := formats.Read(dir)
		if e != nil || len(p.Statements) == 0 || p.MainSolution == "" || strings.TrimSpace(p.Title) == "" {
			return nil
		}
		tests := 0
		for g := range p.Testset.All() {
			tests += len(g.Tests)
		}
		if tests == 0 {
			return nil
		}
		langs := []string{}
		for _, s := range p.Statements {
			if s.TeX != "" || s.HTML != "" || s.Markdown != "" || len(s.Sections) > 0 || len(s.Fragments) > 0 {
				langs = append(langs, s.Language)
			}
		}
		if len(langs) == 0 {
			return nil
		}
		rel, e := filepath.Rel(root, dir)
		if e != nil {
			return e
		}
		count++
		if e = out.Encode(map[string]any{"path": rel, "title": p.Title, "languages": langs, "tags": p.Tags, "tests": tests, "solution": p.MainSolution}); e != nil {
			return e
		}
		return filepath.SkipDir
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Fprintf(os.Stderr, "%d candidates with text, tests and a main solution\n", count)
}
