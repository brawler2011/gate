package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRunHealthcheck(t *testing.T) {
	t.Run("accepts 2xx responses", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))
		defer srv.Close()

		if err := runHealthcheck(srv.URL + "/health"); err != nil {
			t.Fatalf("expected nil error, got %v", err)
		}
	})

	t.Run("rejects non-2xx responses", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		defer srv.Close()

		if err := runHealthcheck(srv.URL + "/health"); err == nil {
			t.Fatal("expected error for 503 response, got nil")
		}
	})

	t.Run("rejects unreachable endpoint", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
		url := srv.URL
		srv.Close()

		if err := runHealthcheck(url); err == nil {
			t.Fatal("expected error for closed server, got nil")
		}
	})
}
