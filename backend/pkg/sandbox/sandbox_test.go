package sandbox

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestExtractScore(t *testing.T) {
	tests := []struct {
		input    string
		expected *float64
	}{
		{
			input:    "points 0.833 Your solution is 83.3% optimal",
			expected: func(val float64) *float64 { return &val }(0.833),
		},
		{
			input:    "points 0.5\nSome other message",
			expected: func(val float64) *float64 { return &val }(0.5),
		},
		{
			input:    "0.833",
			expected: func(val float64) *float64 { return &val }(0.833),
		},
		{
			input:    "0.833 Your solution is 83.3% optimal",
			expected: func(val float64) *float64 { return &val }(0.833),
		},
		{
			input:    "Wrong Answer on test 1",
			expected: nil,
		},
	}

	for _, tc := range tests {
		res := parseScore(tc.input)
		if tc.expected == nil {
			if res != nil {
				t.Errorf("expected nil for input %q, got %f", tc.input, *res)
			}
		} else {
			if res == nil {
				t.Errorf("expected %f for input %q, got nil", *tc.expected, tc.input)
			} else if *res != *tc.expected {
				t.Errorf("expected %f for input %q, got %f", *tc.expected, tc.input, *res)
			}
		}
	}
}

func TestCompilationClassifiesOnlyConfirmedFailures(t *testing.T) {
	for _, tc := range []struct {
		result result
		want   CompilationReason
	}{
		{result{Status: resultTimeLimit, FileError: []fileError{{Name: "solution", Type: "CopyOutOpen"}}}, CompileTimeLimit},
		{result{Status: resultMemoryLimit}, CompileMemoryLimit},
		{result{Status: resultSignalled, ExitStatus: 11}, ""},
		{result{Status: resultAccepted}, ""},
		{result{Status: resultOutputLimit, ExitStatus: 25}, ""},
		{result{Status: "Internal Error", Error: "time limit exceeded"}, ""},
	} {
		got, err := tc.result.compilation("solution", 128)
		if tc.want == "" {
			require.Error(t, err, tc.result.Status)
		} else {
			require.NoError(t, err)
			require.NotNil(t, got.Failure)
			require.Equal(t, tc.want, got.Failure.Reason)
		}
	}
}
