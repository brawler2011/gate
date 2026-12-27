package builder

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/require"
)

func TestFailureTruncatesAtRuneBoundary(t *testing.T) {
	prefix := strings.Repeat("a", 8191)
	var failure *Failure
	require.ErrorAs(t, fail("compile", 0, "author", errors.New(prefix+"я")), &failure)
	require.True(t, failure.Truncated)
	require.True(t, utf8.ValidString(failure.Message))
	require.Equal(t, prefix, failure.Message)
}
