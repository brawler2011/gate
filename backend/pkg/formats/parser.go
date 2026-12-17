package formats

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/brawler2011/gate/backend/pkg"
	"github.com/brawler2011/gate/backend/pkg/formats/ejudge"
	"github.com/brawler2011/gate/backend/pkg/formats/gfmt"
	"github.com/brawler2011/gate/backend/pkg/formats/icpc"
	"github.com/brawler2011/gate/backend/pkg/formats/pcms2"
	"github.com/brawler2011/gate/backend/pkg/formats/polygon"
	"github.com/brawler2011/gate/backend/pkg/formats/spec"
	"github.com/brawler2011/gate/backend/pkg/formats/tps"
	"gopkg.in/yaml.v3"
)

func DetectFormat(dir string) (string, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", fmt.Errorf("open package: %w", err)
	}
	defer root.Close()
	return detect(root.FS())
}

func isPCMS2XML(data []byte) bool {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	dec.CharsetReader = func(_ string, input io.Reader) (io.Reader, error) { return input, nil }
	for {
		tok, err := dec.Token()
		if err != nil {
			if err == io.EOF {
				return false
			}
			return false
		}
		switch t := tok.(type) {
		case xml.Directive:
			d := string(t)
			if strings.Contains(d, "pcms2.ru") || strings.Contains(d, "-//PCMS2//") {
				return true
			}
		case xml.StartElement:
			switch t.Name.Local {
			case "problem":
				for _, attr := range t.Attr {
					if attr.Name.Local == "id" {
						return true
					}
				}
			case "script":
				for _, attr := range t.Attr {
					if attr.Name.Local == "type" && strings.HasPrefix(attr.Value, "%") {
						return true
					}
				}
			}
		}
	}
}

func detect(fsys fs.FS) (string, error) {
	if _, err := fs.Stat(fsys, "problem.xml"); err == nil {
		data, err := spec.ReadFile(fsys, "problem.xml")
		if err != nil {
			return "", err
		}
		if isPCMS2XML(data) {
			return "pcms2", nil
		}
		return "polygon", nil
	}
	if exists(fsys, "problem.json") && exists(fsys, "subtasks.json") {
		return "tps", nil
	}
	if exists(fsys, ejudge.ContestConfig) || exists(fsys, ejudge.ProblemConfig) {
		return "ejudge", nil
	}
	if exists(fsys, "task.yaml") && !exists(fsys, "problem.yaml") {
		return "", spec.Fail(pkg.ErrUnsupported, "task.yaml", "", "This is a CMS task in the Italian format (task.yaml), which Gate does not import: its statements follow each organizer's own templates. Import the task's TPS, Polygon or ICPC package instead")
	}
	if _, err := fs.Stat(fsys, "problem.yaml"); err != nil {
		if _, err := fs.Stat(fsys, "problem.properties"); err == nil {
			return "", spec.Fail(pkg.ErrUnsupported, "problem.properties", "", "The directory has only problem.properties, without problem.xml, tests or a statement: import the problem's Polygon or ICPC package instead")
		}
		return "", spec.Fail(pkg.ErrPackageLayout, "", "", "No problem.xml, problem.yaml, problem.json, problem.cfg or conf/serve.cfg in the package root: Gate imports Polygon, PCMS2, ICPC, TPS, ejudge and Gate packages")
	}
	data, err := spec.ReadFile(fsys, "problem.yaml")
	if err != nil {
		return "", err
	}
	var config map[string]any
	if err := yaml.Unmarshal(data, &config); err != nil {
		return "", spec.Syntax("problem.yaml", err)
	}
	if config == nil {
		return "", spec.Fail(pkg.ErrPackageSyntax, "problem.yaml", "", "problem.yaml must contain a mapping")
	}
	if _, ok := config["format_version"]; ok {
		return "gfmt", nil
	}
	return "icpc", nil
}

// Readers are confined to the package root.
func Read(dir string) (*spec.Problem, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("open package: %w", err)
	}
	defer root.Close()
	fsys := root.FS()
	format, err := detect(fsys)
	if err != nil {
		return nil, err
	}
	p, err := read(fsys, format)
	if err != nil {
		return nil, err
	}
	systemTestlib(fsys, p)
	return p, nil
}

// ReadAll reads each problem of a package; only ejudge contests hold several.
func ReadAll(dir string) ([]*spec.Problem, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("open package: %w", err)
	}
	defer root.Close()
	fsys := root.FS()
	format, err := detect(fsys)
	if err != nil {
		return nil, err
	}
	if format == "ejudge" {
		return ejudge.ReadAll(fsys)
	}
	p, err := read(fsys, format)
	if err != nil {
		return nil, err
	}
	systemTestlib(fsys, p)
	return []*spec.Problem{p}, nil
}

var includesTestlib = regexp.MustCompile(`#\s*include\s*[<"]testlib\.h[">]`)

// systemTestlib gives Gate's testlib.h to judge programs that include it but find none in the package,
// as on judges with testlib.h installed or packages that keep it in another folder.
func systemTestlib(fsys fs.FS, p *spec.Problem) {
	programs := []*spec.Program{p.Checker, p.Interactor}
	for i := range p.Validators {
		programs = append(programs, &p.Validators[i])
	}
	for i := range p.Generators {
		programs = append(programs, &p.Generators[i])
	}
	library := func() string {
		for _, f := range p.Library {
			if f.Name == "testlib.h" {
				return f.Path
			}
		}
		p.Library = append(p.Library, spec.File{Name: "testlib.h", Path: "testlib.h", System: true})
		return "testlib.h"
	}
	for _, program := range programs {
		if program == nil || slices.ContainsFunc(program.Files, func(f spec.File) bool { return f.Name == "testlib.h" }) {
			continue
		}
		if _, ok := program.Dependencies["testlib.h"]; ok {
			continue
		}
		text := []byte(program.Text)
		if program.Text == "" {
			var err error
			if text, err = spec.ReadFile(fsys, program.Path); err != nil {
				continue
			}
		}
		if !includesTestlib.Match(text) {
			continue
		}
		rel := library()
		if program.Dependencies != nil {
			program.Dependencies["testlib.h"] = rel
		}
	}
}

func read(fsys fs.FS, format string) (*spec.Problem, error) {
	switch format {
	case "ejudge":
		return ejudge.Read(fsys)
	case "gfmt":
		return gfmt.Read(fsys)
	case "tps":
		return tps.Read(fsys)
	case "polygon":
		return polygon.Read(fsys)
	case "pcms2":
		// Polygon exports for PCMS2 keep the full Polygon descriptor beside the classic one.
		if _, err := fs.Stat(fsys, "problem.xml.polygon"); err == nil {
			return polygon.Read(renamed{fsys, "problem.xml.polygon", "problem.xml"})
		}
		return pcms2.Read(fsys)
	default:
		return icpc.Read(fsys)
	}
}

func exists(fsys fs.FS, name string) bool {
	info, err := fs.Stat(fsys, name)
	return err == nil && info.Mode().IsRegular()
}

// renamed serves a file under another name.
type renamed struct {
	fs.FS
	from, to string
}

func (r renamed) Open(name string) (fs.File, error) {
	if name == r.to {
		name = r.from
	}
	return r.FS.Open(name) //nolint:wrapcheck // errors pass through like the wrapped file system's
}
