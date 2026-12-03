package sandbox

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

// stderr past its collector does not change the verdict, while stdout past the output limit stays OLE; responses as go-judge sends them.
func TestStderrOverflowKeepsTheVerdict(t *testing.T) {
	for response, want := range map[string]string{
		`[{"status":"Output Limit Exceeded","exitStatus":0,"fileError":[{"name":"stderr","type":"CollectSizeExceeded"}]}]`: resultAccepted,
		`[{"status":"Output Limit Exceeded","exitStatus":25,"fileError":[{"name":"stderr","type":"CollectSizeExceeded"}]}]`: resultOutputLimit,
		`[{"status":"Output Limit Exceeded","exitStatus":0,"fileError":[{"name":"stdout","type":"CollectSizeExceeded"}]}]`: resultOutputLimit,
		`[{"status":"Output Limit Exceeded","exitStatus":0,"fileError":[{"name":"stdout","type":"CollectSizeExceeded"},{"name":"stderr","type":"CollectSizeExceeded"}]}]`: resultOutputLimit,
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(response)) }))
		client, err := NewClient(server.URL, server.Client())
		require.NoError(t, err)
		results, err := client.run(context.Background(), request{Cmd: []cmd{{Args: []string{"/bin/true"}}}})
		server.Close()
		require.NoError(t, err)
		require.Equal(t, want, results[0].Status, response)
	}
}

// A go-judge that dies mid-response must be retried, not reported as a compile or checker failure.
func TestRunTruncatedResponseIsUnavailable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`[{"status":"Acc`))
	}))
	defer server.Close()
	client, err := NewClient(server.URL, server.Client())
	require.NoError(t, err)
	_, err = client.run(context.Background(), request{Cmd: []cmd{{Args: []string{"/bin/true"}}}})
	require.ErrorIs(t, err, ErrUnavailable)
}
