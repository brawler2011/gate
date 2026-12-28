package icpc

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/brawler2011/gate/backend/pkg/formats/spec"
	"github.com/brawler2011/gate/backend/pkg/logging"
	"github.com/brawler2011/gate/backend/pkg/sandbox"
)

// includeLanguages are the include/ folders whose files Gate can link; Python 2 is never supported.
var includeLanguages = map[string]bool{"c": true, "cpp": true, "csharp": true, "java": true, "python3": true, "rust": true}

// graders reads include/<language>/, compiled with every submission of that language, and takes the solution name from the one C++ header.
// A language Gate cannot link, or whose files clash with another language's, is left out.
func graders(fsys fs.FS) ([]spec.File, string, error) {
	languages, err := fs.ReadDir(fsys, "include")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", fmt.Errorf("read include: %w", err)
	}
	// C++ goes first: its header names the solution, and other languages must not displace its files.
	first := func(e fs.DirEntry) int {
		if e.Name() == "cpp" {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(languages, func(a, b fs.DirEntry) int { return cmp.Compare(first(a), first(b)) })
	var result []spec.File
	contents := map[string][]byte{}
	solution := ""
	for _, language := range languages {
		if strings.HasPrefix(language.Name(), ".") {
			continue
		}
		dir := path.Join("include", language.Name())
		files, err := languageGraders(fsys, dir, language.Name())
		if err != nil {
			return nil, "", err
		}
		if files == nil {
			logging.Component("icpc_import").Warn("import leaves out graders Gate cannot link", "dir", dir)
			continue
		}
		data := make([][]byte, len(files))
		clash := false
		for i, f := range files {
			if data[i], err = spec.ReadFile(fsys, f.Path); err != nil {
				return nil, "", err
			}
			if other, ok := contents[f.Name]; ok && !bytes.Equal(other, data[i]) {
				clash = true
			}
		}
		if clash {
			logging.Component("icpc_import").Warn("import leaves out graders that clash with another language's", "dir", dir)
			continue
		}
		var headers []string
		for i, f := range files {
			if _, ok := contents[f.Name]; !ok {
				contents[f.Name] = data[i]
				result = append(result, f)
			}
			if spec.IsHeaderFile(f.Name) {
				headers = append(headers, spec.Stem(f.Name))
			}
		}
		if language.Name() == "cpp" && len(headers) == 1 && sandbox.ValidSolutionName(headers[0]) {
			solution = headers[0]
		}
	}
	slices.SortFunc(result, func(a, b spec.File) int { return strings.Compare(a.Name, b.Name) })
	return result, solution, nil
}

// languageGraders is nil for a language Gate cannot link, including files in subfolders, such as Java packages.
func languageGraders(fsys fs.FS, dir, language string) ([]spec.File, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", dir, err)
	}
	if !includeLanguages[language] {
		return nil, nil
	}
	result := []spec.File{}
	for _, e := range entries {
		switch {
		case strings.HasPrefix(e.Name(), "."):
		case !e.Type().IsRegular():
			return nil, nil
		case language == "python3" && e.Name() == "main.py":
			// Kattis starts Python programs with main.py, Gate with the grader.py entry.
			result = append(result, spec.File{Name: "grader.py", Path: path.Join(dir, e.Name())})
		default:
			result = append(result, spec.File{Name: e.Name(), Path: path.Join(dir, e.Name())})
		}
	}
	return result, nil
}

// withoutGraders drops copies of the graders that old Kattis packages keep beside a submission in its folder.
func withoutGraders(graders []spec.File) func(string) bool {
	names := map[string]bool{}
	for _, g := range graders {
		names[g.Name] = true
		names[path.Base(g.Path)] = true
	}
	return func(name string) bool { return names[name] }
}
