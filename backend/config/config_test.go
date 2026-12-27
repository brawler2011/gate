package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setSecrets(t *testing.T) {
	t.Helper()
	for k, v := range map[string]string{
		"POSTGRES_DSN": "postgres://db:5432/app", "VALKEY_PASSWORD": "password",
		"S3_ACCESS_KEY": "key", "S3_SECRET_KEY": "secret", "RESEND_API_KEY": "re_key",
	} {
		t.Setenv(k, v)
	}
}

var prodTemplate = strings.NewReplacer(
	"${DOMAIN}", "example.org",
	"${EMAIL_FROM}", "Gate <no-reply@mail.example.org>",
)

func loadEnvConfig(t *testing.T, env string, mode Mode) (Config, error) {
	t.Helper()
	src := filepath.Join("..", "..", "deploy", env, "config.yaml")
	if env != "prod" {
		return Load(src, mode)
	}
	data, err := os.ReadFile(src)
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte(prodTemplate.Replace(string(data))), 0o600))
	return Load(path, mode)
}

func TestEnvironmentConfigsLoad(t *testing.T) {
	setSecrets(t)
	envModes := map[string][]Mode{"local": {ModeAll}, "prod": {ModeAll, ModeAPI, ModeWorker}}
	for env, modes := range envModes {
		for _, mode := range modes {
			t.Run(env+"/"+string(mode), func(t *testing.T) {
				cfg, err := loadEnvConfig(t, env, mode)
				require.NoError(t, err)
				assert.Equal(t, "postgres://db:5432/app", cfg.Secrets.PostgresDSN)
				assert.Equal(t, 30*time.Second, cfg.Problems.Lease)
			})
		}
	}
}

func loadModified(t *testing.T, edit func(string) string) error {
	t.Helper()
	return loadModifiedAs(t, ModeAll, edit)
}

func loadModifiedAs(t *testing.T, mode Mode, edit func(string) string) error {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "deploy", "prod", "config.yaml"))
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte(edit(prodTemplate.Replace(string(data)))), 0o600))
	_, err = Load(path, mode)
	return err
}

func TestInvalidConfigNamesField(t *testing.T) {
	cases := []struct {
		name, from, to, field string
	}{
		{"missing encoder", "encoder_url: http://encoder:8090", "", "encoder_url"},
		{"missing address", "address: :8080", "address: ''", "http.address"},
		{"relative go-judge url", "http_url: http://go-judge:5050", "http_url: go-judge:5050", "go_judge.http_url"},
		{"unknown email provider", "provider: resend", "provider: smtp", "email.provider"},
		{"no judge workers", "workers: 1", "workers: 0", "judge.workers"},
		{"no go-judge parallelism", "  parallelism: 0\n", "", "go_judge.parallelism"},
		{"unknown judge mode", "mode: dirty", "mode: fast", "judge.mode"},
		{"lease too short", "lease: 30s", "lease: 1s", "problems.lease"},
		{"no wall factor", "wall_factor: 3", "wall_factor: 0", "problems.limits.wall_factor"},
		{"compile diagnostic too large", "diagnostic: 64KiB", "diagnostic: 65KiB", "problems.limits.compile.diagnostic"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			setSecrets(t)
			err := loadModified(t, func(s string) string { return strings.Replace(s, c.from, c.to, 1) })
			require.Error(t, err)
			assert.Contains(t, err.Error(), c.field+":")
		})
	}
}

func TestStrictMode(t *testing.T) {
	setSecrets(t)
	strict := strings.NewReplacer("mode: dirty", "mode: strict\n  cpus: 2-3")
	require.NoError(t, loadModified(t, strict.Replace))
	err := loadModified(t, strings.NewReplacer("mode: dirty", "mode: strict").Replace)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "judge.cpus:")
	err = loadModified(t, strings.NewReplacer("mode: dirty", "mode: dirty\n  cpus: 2-3").Replace)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "judge.cpus:")
	err = loadModified(t, strings.NewReplacer("mode: dirty", "mode: strict\n  cpus: 2-3", "parallelism: 0", "parallelism: 2").Replace)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "go_judge.parallelism:")
	// A range would make one go-judge run loop share both cores.
	assert.Equal(t, "-cpuset=2,3", cpuset([]int{2, 3}))
}

func TestMissingSecretNamesVariable(t *testing.T) {
	setSecrets(t)
	t.Setenv("RESEND_API_KEY", "")
	t.Setenv("POSTGRES_DSN", "")
	err := loadModified(t, func(s string) string { return s })
	require.Error(t, err)
	assert.Contains(t, err.Error(), "RESEND_API_KEY: is required")
	assert.Contains(t, err.Error(), "POSTGRES_DSN: is required")
}

func TestUnknownFieldIsRejected(t *testing.T) {
	setSecrets(t)
	err := loadModified(t, func(s string) string { return s + "unexpected: true\n" })
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unexpected")
}

func TestModeChecksOnlyItsSettings(t *testing.T) {
	setSecrets(t)
	noSandbox := func(s string) string { return strings.Replace(s, "http_url: http://go-judge:5050", "http_url: ''", 1) }
	require.NoError(t, loadModifiedAs(t, ModeAPI, noSandbox))
	err := loadModifiedAs(t, ModeWorker, noSandbox)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "go_judge.http_url:")

	t.Setenv("VALKEY_PASSWORD", "")
	noManifest := func(s string) string { return strings.Replace(s, "manifest_dir: /etc/judge", "manifest_dir: ''", 1) }
	require.NoError(t, loadModifiedAs(t, ModeWorker, noManifest))
	err = loadModifiedAs(t, ModeAPI, noManifest)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "judge.manifest_dir:")
	assert.Contains(t, err.Error(), "VALKEY_PASSWORD:")
}

func TestParseMode(t *testing.T) {
	for _, m := range []Mode{ModeAll, ModeAPI, ModeWorker} {
		got, err := ParseMode(string(m))
		require.NoError(t, err)
		assert.Equal(t, m, got)
	}
	_, err := ParseMode("judge")
	require.Error(t, err)
}
