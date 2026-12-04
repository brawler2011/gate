package problemsmodel

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/brawler2011/gate/backend/pkg/formats/spec"
)

// ErrSampleNotBuilt is what a sample's open returns for a file only the build makes.
var ErrSampleNotBuilt = errors.New("sample file is made by the build")

const maxSampleBytes = 128 * 1024

// StatementSample is what the statement shows for test t, nil when nothing; open reads the test's input or answer file.
func (d *Draft) StatementSample(t DraftTest, open func(answer bool) (io.ReadCloser, error)) (*Sample, error) {
	// Interactive and multi-pass test files are jury data, not what the participant sees.
	jury := spec.Interactive(d.Type) || d.Passes > 0
	if !t.Sample || (jury && t.StatementInput == nil) {
		return nil, nil
	}
	read := func(custom *string, answer bool) (string, error) {
		if custom != nil {
			return *custom, nil
		}
		if answer && jury {
			return "", nil
		}
		f, err := open(answer)
		if err != nil {
			return "", err
		}
		defer f.Close()
		return sampleText(f)
	}
	input, err := read(t.StatementInput, false)
	if err != nil {
		return nil, err
	}
	output, err := read(t.StatementOutput, true)
	if err != nil {
		return nil, err
	}
	return &Sample{Input: input, Output: output}, nil
}

func sampleText(r io.Reader) (string, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxSampleBytes+1))
	if err != nil {
		return "", fmt.Errorf("read: %w", err)
	}
	if len(data) > maxSampleBytes {
		data = append(data[:maxSampleBytes], []byte("\n…")...)
	}
	// PostgreSQL JSON text holds neither NUL nor invalid UTF-8.
	return strings.ReplaceAll(strings.ToValidUTF8(string(data), "�"), "\x00", "�"), nil
}
