package problemsmodel

import (
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSampleTextStoresValidBoundedText(t *testing.T) {
	exact := strings.Repeat("a", maxSampleBytes)
	// A two-byte character split by the limit becomes a replacement character.
	split := strings.Repeat("a", maxSampleBytes-1) + "é"
	for name, tc := range map[string]struct{ text, want string }{
		"plain":       {"1 2\n", "1 2\n"},
		"nul":         {"a\x00b", "a�b"},
		"invalid":     {"a\xffb", "a�b"},
		"exact limit": {exact, exact},
		"truncated":   {exact + "b", exact + "\n…"},
		"split rune":  {split, strings.Repeat("a", maxSampleBytes-1) + "�\n…"},
	} {
		got, err := sampleText(strings.NewReader(tc.text))
		require.NoError(t, err, name)
		require.Equal(t, tc.want, got, name)
	}
}

func TestStatementSample(t *testing.T) {
	custom := func(s string) *string { return &s }
	files := func(answer bool) (io.ReadCloser, error) {
		if answer {
			return io.NopCloser(strings.NewReader("3")), nil
		}
		return io.NopCloser(strings.NewReader("1 2")), nil
	}
	unbuilt := func(answer bool) (io.ReadCloser, error) {
		if answer {
			return nil, ErrSampleNotBuilt
		}
		return files(answer)
	}
	for name, tc := range map[string]struct {
		draft Draft
		test  DraftTest
		open  func(bool) (io.ReadCloser, error)
		want  *Sample
		err   error
	}{
		"not a sample":            {Draft{Type: "standard"}, DraftTest{}, files, nil, nil},
		"files":                   {Draft{Type: "standard"}, DraftTest{Sample: true}, files, &Sample{Input: "1 2", Output: "3"}, nil},
		"custom output":           {Draft{Type: "standard"}, DraftTest{Sample: true, StatementOutput: custom("three")}, files, &Sample{Input: "1 2", Output: "three"}, nil},
		"interactive files":       {Draft{Type: "interactive"}, DraftTest{Sample: true}, files, nil, nil},
		"interactive custom":      {Draft{Type: "interactive"}, DraftTest{Sample: true, StatementInput: custom("10")}, files, &Sample{Input: "10"}, nil},
		"multi-pass custom":       {Draft{Type: "standard", Passes: 2}, DraftTest{Sample: true, StatementInput: custom("a"), StatementOutput: custom("b")}, unbuilt, &Sample{Input: "a", Output: "b"}, nil},
		"answer made by build":    {Draft{Type: "standard"}, DraftTest{Sample: true}, unbuilt, nil, ErrSampleNotBuilt},
		"custom over build files": {Draft{Type: "standard"}, DraftTest{Sample: true, StatementOutput: custom("3")}, unbuilt, &Sample{Input: "1 2", Output: "3"}, nil},
	} {
		got, err := tc.draft.StatementSample(tc.test, tc.open)
		if tc.err != nil {
			require.ErrorIs(t, err, tc.err, name)
		} else {
			require.NoError(t, err, name)
		}
		require.Equal(t, tc.want, got, name)
	}
}
