package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAPIReadyHandler(t *testing.T) {
	t.Run("local ready skips DB check", func(t *testing.T) {
		var dbCalls atomic.Int32
		h := apiReadyHandler(
			func() (bool, []string) { return true, nil },
			func(context.Context) (bool, error) {
				dbCalls.Add(1)
				return false, nil
			},
		)

		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ready", nil))

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Zero(t, dbCalls.Load())
		var body map[string]bool
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.True(t, body["ready"])
	})

	t.Run("paused local worker falls back to DB and caches result", func(t *testing.T) {
		var dbCalls atomic.Int32
		h := apiReadyHandler(
			func() (bool, []string) { return false, []string{"thermal throttling"} },
			func(context.Context) (bool, error) {
				dbCalls.Add(1)
				return false, nil
			},
		)

		for range 2 {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ready", nil))
			assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
			var body map[string]bool
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
			assert.False(t, body["ready"])
		}
		assert.Equal(t, int32(1), dbCalls.Load())
	})

	t.Run("api-only mode reports DB error as 503", func(t *testing.T) {
		h := apiReadyHandler(
			nil,
			func(context.Context) (bool, error) { return false, errors.New("db down") },
		)

		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ready", nil))

		assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
		var body map[string]bool
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.False(t, body["ready"])
	})
}
