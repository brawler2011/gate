package sandbox

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Typesetter runs TeX Live, pandoc and rsvg-convert in the typeset go-judge, never in a plain container: both read files by name.
type Typesetter struct {
	client *Client
	limits FileRunLimits
}

func NewTypesetter(client *Client, limits FileRunLimits) *Typesetter {
	return &Typesetter{client: client, limits: limits}
}

// TeXError is the first LaTeX error; Line counts lines of the compiled document, 0 when the log names none.
type TeXError struct {
	Line    int
	Message string
}

func (e *TeXError) Error() string {
	if e.Line == 0 {
		return "LaTeX error: " + e.Message
	}
	return fmt.Sprintf("LaTeX error at line %d: %s", e.Line, e.Message)
}

// PandocContents is the text of a log entry, or compact JSON when pandoc logs an AST node.
type PandocContents string

func (c *PandocContents) UnmarshalJSON(data []byte) error {
	var s string
	if json.Unmarshal(data, &s) == nil {
		*c = PandocContents(s)
		return nil
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, data); err != nil {
		return fmt.Errorf("compact contents: %w", err)
	}
	*c = PandocContents(buf.String())
	return nil
}

// PandocMessage is an entry of pandoc --log.
type PandocMessage struct {
	Type     string         `json:"type"`
	Contents PandocContents `json:"contents"`
	Line     int            `json:"line"`
	Column   int            `json:"column"`
	Pretty   string         `json:"pretty"`
	// Path names the file of a CouldNotLoadIncludeFile entry.
	Path string `json:"path"`
}

var texErrorLine = regexp.MustCompile(`(?m)^\./doc\.tex:(\d+): (.*)$`)

// copyIn passes text inline and uploads binary files; release frees the uploads.
func (t *Typesetter) copyIn(ctx context.Context, files map[string][]byte) (copyIn map[string]cmdFile, release func(), err error) {
	copyIn = map[string]cmdFile{}
	var uploaded []string
	release = func() { t.client.release(uploaded...) }
	for _, name := range slices.Sorted(maps.Keys(files)) {
		data := files[name]
		if utf8.Valid(data) {
			copyIn[name] = *memoryFile(string(data))
			continue
		}
		id, err := t.client.upload(ctx, data)
		if err != nil {
			release()
			return nil, nil, fmt.Errorf("%w: upload %s: %w", ErrUnavailable, name, err)
		}
		uploaded = append(uploaded, id)
		copyIn[name] = *cachedFile(id)
	}
	return copyIn, release, nil
}

// PDF compiles doc.tex twice, for references, next to files; SVG images are converted to sibling PDFs without overwriting the originals.
func (t *Typesetter) PDF(ctx context.Context, doc string, files map[string][]byte) ([]byte, error) {
	copyIn, release, err := t.copyIn(ctx, files)
	if err != nil {
		return nil, err
	}
	defer release()
	copyIn["doc.tex"] = *memoryFile(doc)
	var svgs []string
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if strings.HasSuffix(strings.ToLower(name), ".svg") {
			svgs = append(svgs, name)
		}
	}
	const script = `set -e
. /usr/bin/typeset-env
for f in "$@"; do
  rsvg-convert -f pdf -o "${f%.*}.pdf" "$f"
done
lualatex -no-shell-escape -file-line-error -interaction=nonstopmode -halt-on-error doc.tex >/dev/null
lualatex -no-shell-escape -file-line-error -interaction=nonstopmode -halt-on-error doc.tex >/dev/null`
	res, err := t.run(ctx, script, copyIn, svgs, []string{"doc.log?"}, []string{"doc.pdf?"})
	if err != nil {
		return nil, err
	}
	id := res.FileIDs["doc.pdf"]
	defer t.client.release(id)
	switch {
	case res.Status == resultNonzeroExit && res.Files["doc.log"] != "":
		log := res.Files["doc.log"]
		if len(log) > int(t.limits.Diagnostic) {
			log = log[len(log)-int(t.limits.Diagnostic):]
		}
		return nil, texError(log)
	case res.Status != resultAccepted:
		return nil, fmt.Errorf("typeset PDF: %s (exit %d): %s", res.Status, res.ExitStatus, res.Files["stderr"])
	case id == "":
		return nil, errors.New("typeset PDF: lualatex wrote no doc.pdf")
	}
	var pdf bytes.Buffer
	if _, err := t.client.get(ctx, id, &pdf, int64(t.limits.Output)); err != nil {
		return nil, fmt.Errorf("download PDF: %w", err)
	}
	return pdf.Bytes(), nil
}

// pictureScript builds explicit PostScript and TikZ files into out/<idx>.svg, and MetaPost sources into /tmp/mp.
// dvisvgm runs Ghostscript without SAFER, so it reads only the EPS that SAFER Ghostscript rewrote.
const pictureScript = `shopt -s nullglob
mkdir -p out
to_svg() {
  gs -q -dSAFER -dBATCH -dNOPAUSE -dLastPage=1 -sDEVICE=eps2write -dEPSCrop -o /tmp/safe.eps "$1" </dev/null >/dev/null 2>&1 || return 1
  dvisvgm --eps --no-fonts --output="$2" /tmp/safe.eps >/dev/null 2>&1 && [ -s "$2" ]
}
tex_init=0
while [ $# -gt 0 ]; do
  kind=$1
  shift
  case "$kind" in
    ps)
      src=$1 dst=$2; shift 2
      to_svg "./$src" "$dst" || rm -f "$dst"
      ;;
    tex)
      src=$1 dst=$2; shift 2
      if [ "$tex_init" -eq 0 ]; then
        . /usr/bin/typeset-env
        mkdir -p /tmp/tikz
        tex_init=1
      fi
      if lualatex -no-shell-escape -interaction=batchmode -halt-on-error -output-directory=/tmp/tikz "./$src" </dev/null >/dev/null 2>&1; then
        to_svg "/tmp/tikz/${src%.tex}.pdf" "$dst" || rm -f "$dst"
      fi
      ;;
    mp)
      src=$1; shift
      workdir=$PWD
      rm -rf /tmp/mp && mkdir -p /tmp/mp
      (cd /tmp/mp && MPINPUTS="$workdir:" mpost -interaction=batchmode -s prologues=3 "$workdir/$src") </dev/null >/dev/null 2>&1 || true
      for out_ps in /tmp/mp/*; do
        [ -f "$out_ps" ] || continue
        case "$out_ps" in *.log|*.mpx|*.dvi|*.tex) continue ;; esac
        name="${out_ps#/tmp/mp/}"
        if to_svg "$out_ps" /tmp/mp.svg; then
          printf '%s\t' "$name" >> mp.svg
          base64 -w0 /tmp/mp.svg >> mp.svg
          echo >> mp.svg
          rm -f /tmp/mp.svg
        fi
      done
      ;;
  esac
done
true`

// Pictures converts MetaPost sources, EPS or PS files and TikZ figures to SVG, keyed by the name of the PostScript file or figure it comes from.
func (t *Typesetter) Pictures(ctx context.Context, files map[string][]byte) (map[string][]byte, error) {
	copyIn, release, err := t.copyIn(ctx, files)
	if err != nil {
		return nil, err
	}
	defer release()

	var args []string
	var copyOut []string
	directOutputs := map[string]string{}
	hasMP := false
	for _, name := range slices.Sorted(maps.Keys(files)) {
		data := files[name]
		switch {
		case strings.HasSuffix(name, ".mp"):
			hasMP = true
			args = append(args, "mp", name)
		case strings.HasSuffix(name, ".tex"):
			dst := fmt.Sprintf("out/%d.svg", len(directOutputs))
			directOutputs[dst] = name
			copyOut = append(copyOut, dst+"?")
			args = append(args, "tex", name, dst)
		case bytes.HasPrefix(data, []byte("%!")):
			dst := fmt.Sprintf("out/%d.svg", len(directOutputs))
			directOutputs[dst] = name
			copyOut = append(copyOut, dst+"?")
			args = append(args, "ps", name, dst)
		}
	}
	if len(args) == 0 {
		return map[string][]byte{}, nil
	}
	if hasMP {
		copyOut = append(copyOut, "mp.svg?")
	}

	res, err := t.run(ctx, pictureScript, copyIn, args, copyOut, nil)
	if err != nil {
		return nil, err
	}
	if res.Status != resultAccepted {
		return nil, fmt.Errorf("convert pictures: %s (exit %d): %s", res.Status, res.ExitStatus, res.Files["stderr"])
	}
	svgs := map[string][]byte{}
	for dst, name := range directOutputs {
		if content := res.Files[dst]; content != "" {
			svgs[name] = []byte(content)
		}
	}
	if hasMP {
		for line := range strings.Lines(res.Files["mp.svg"]) {
			name, data, ok := strings.Cut(strings.TrimSuffix(line, "\n"), "\t")
			if !ok {
				continue
			}
			svg, err := base64.StdEncoding.DecodeString(data)
			if err != nil {
				return nil, fmt.Errorf("decode SVG of %s: %w", name, err)
			}
			svgs[name] = svg
		}
	}
	return svgs, nil
}

func texError(log string) *TeXError {
	if m := texErrorLine.FindStringSubmatch(log); m != nil {
		line, _ := strconv.Atoi(m[1])
		return &TeXError{Line: line, Message: m[2]}
	}
	if i := strings.Index(log, "\n! "); i >= 0 {
		message, _, _ := strings.Cut(log[i+3:], "\n")
		return &TeXError{Message: message}
	}
	return &TeXError{Message: strings.TrimSpace(log[max(0, len(log)-512):])}
}

// HTML converts a LaTeX fragment with pandoc, leaving math to KaTeX in the browser.
func (t *Typesetter) HTML(ctx context.Context, tex string) (string, []PandocMessage, error) {
	return t.pandoc(ctx, tex, "-f", "latex", "-t", "html", "--mathjax")
}

//go:embed plain.lua
var plainLaTeX string

// LaTeX converts Markdown or HTML, as pandoc names the format, into LaTeX that HTML and PDF typesetting read back.
func (t *Typesetter) LaTeX(ctx context.Context, from, text string) (string, []PandocMessage, error) {
	return t.pandoc(ctx, text, "-f", from, "-t", "latex", "--lua-filter=plain.lua")
}

func (t *Typesetter) pandoc(ctx context.Context, input string, args ...string) (string, []PandocMessage, error) {
	cmdArgs := append([]string{"/usr/bin/pandoc", "--wrap=none", "--log=log.json", "-o", "out", "in"}, args...)
	files := map[string]cmdFile{"in": *memoryFile(input), "plain.lua": *memoryFile(plainLaTeX)}
	res, err := t.exec(ctx, cmdArgs, files, []string{"out?", "log.json?"}, nil)
	if err != nil {
		return "", nil, err
	}
	if res.Status != resultAccepted {
		return "", nil, fmt.Errorf("pandoc: %s (exit %d): %s", res.Status, res.ExitStatus, res.Files["stderr"])
	}
	var log []PandocMessage
	if err := json.Unmarshal([]byte(res.Files["log.json"]), &log); err != nil {
		return "", nil, fmt.Errorf("decode pandoc log: %w", err)
	}
	return res.Files["out"], log, nil
}

// run executes a bash script in the sandbox; go-judge failures, unlike the script's, are ErrUnavailable.
func (t *Typesetter) run(ctx context.Context, script string, copyIn map[string]cmdFile, args, copyOut, cached []string) (result, error) {
	return t.exec(ctx, append([]string{"/bin/bash", "-c", script, "typeset"}, args...), copyIn, copyOut, cached)
}

func (t *Typesetter) exec(ctx context.Context, cmdArgs []string, copyIn map[string]cmdFile, copyOut, cached []string) (result, error) {
	l := t.limits
	results, err := t.client.run(ctx, request{Cmd: []cmd{{
		Args:          cmdArgs,
		Files:         []*cmdFile{memoryFile(""), collector("stdout", int64(l.Diagnostic), false), collector("stderr", int64(l.Diagnostic), false)},
		CopyIn:        copyIn,
		CopyOut:       copyOut,
		CopyOutCached: cached,
		CopyOutMax:    safeUint64(int64(l.Output)),
		CPULimit:      safeUint64(l.CPU.Nanoseconds()),
		ClockLimit:    safeUint64(l.Wall.Nanoseconds()),
		MemoryLimit:   l.Memory.Uint64(),
		ProcLimit:     l.Processes,
		Env:           []string{"PATH=/usr/bin:/bin", "HOME=/tmp", "TEXMFVAR=/tmp/texmf-var", "TEXMFCONFIG=/tmp/texmf-config"},
	}}})
	if err != nil {
		return result{}, fmt.Errorf("%w: typeset run: %w", ErrUnavailable, err)
	}
	res := results[0]
	switch res.Status {
	case resultAccepted, resultNonzeroExit, resultTimeLimit, resultMemoryLimit, resultOutputLimit:
		return res, nil
	}
	t.client.release(slices.Collect(maps.Values(res.FileIDs))...)
	return result{}, fmt.Errorf("%w: typeset run: %s: %s", ErrUnavailable, res.Status, res.Error)
}
