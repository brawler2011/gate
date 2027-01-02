package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/brawler2011/gate/backend/pkg/cpus"
	"github.com/brawler2011/gate/backend/pkg/logging"
	"gopkg.in/yaml.v3"
)

type Config struct {
	IntegrityURL string        `yaml:"integrity_url"`
	LogLevel     string        `yaml:"log_level"`
	EncoderURL   string        `yaml:"encoder_url"`
	Valkey       Valkey        `yaml:"valkey"`
	HTTP         HTTP          `yaml:"http"`
	GoJudge      GoJudge       `yaml:"go_judge"`
	Typeset      Typeset       `yaml:"typeset"`
	Storage      Storage       `yaml:"storage"`
	Email        Email         `yaml:"email"`
	Judge        Judge         `yaml:"judge"`
	Problems     ProblemPolicy `yaml:"problems"`

	Secrets Secrets `yaml:"-"`
}

type Valkey struct {
	Address string `yaml:"address"`
}

type HTTP struct {
	Address string `yaml:"address"`
	// Empty trusts only directly connected clients.
	TrustedProxy  netip.Addr `yaml:"trusted_proxy"`
	SecureCookies bool       `yaml:"secure_cookies"`
}

type GoJudge struct {
	HTTPURL string `yaml:"http_url"`
	// Where go-judge sees problems.work_dir; it reads test files from there by path.
	WorkDir string `yaml:"work_dir"`
	// Programs go-judge runs at once, and one build's concurrent steps; 0 means the physical cores available.
	// Strict mode requires 0: judge.cpus decides.
	Parallelism *int `yaml:"parallelism"`
}

// Typeset is the go-judge of the typeset image, which API instances and workers share.
type Typeset struct {
	HTTPURL string `yaml:"http_url"`
}

// Parallelism is how many programs go-judge runs at once.
func (c Config) Parallelism() (int, error) {
	if c.Judge.Mode == JudgeStrict {
		cores, err := c.Judge.Cores()
		return len(cores), err
	}
	if *c.GoJudge.Parallelism > 0 {
		return *c.GoJudge.Parallelism, nil
	}
	n, err := cpus.Physical()
	if err != nil {
		return 0, fmt.Errorf("detect go_judge.parallelism: %w", err)
	}
	return n, nil
}

// GoJudgeArgs are the go-judge flags the worker's settings imply.
func (c Config) GoJudgeArgs() ([]string, error) {
	n, err := c.Parallelism()
	if err != nil {
		return nil, err
	}
	args := []string{"-parallelism=" + strconv.Itoa(n)}
	if c.Judge.Mode == JudgeStrict {
		cores, err := c.Judge.Cores()
		if err != nil {
			return nil, err
		}
		args = append(args, cpuset(cores))
	}
	return args, nil
}

// cpuset lists single cores: go-judge starts one run loop per listed cpuset.
func cpuset(cores []int) string {
	list := make([]string, len(cores))
	for i, core := range cores {
		list[i] = strconv.Itoa(core)
	}
	return "-cpuset=" + strings.Join(list, ",")
}

type Storage struct {
	S3Endpoint string `yaml:"s3_endpoint"`
}

const (
	EmailProviderResend = "resend"
	EmailProviderLog    = "log"
)

type Email struct {
	Provider   string `yaml:"provider"`
	From       string `yaml:"from"`
	AppBaseURL string `yaml:"app_base_url"`
}

type JudgeMode string

const (
	// JudgeDirty shares the CPU with everything else, with no host checks.
	JudgeDirty JudgeMode = "dirty"
	// JudgeStrict judges only on verified dedicated cores (deploy/strict-judging.md).
	JudgeStrict JudgeMode = "strict"
)

type Judge struct {
	Mode JudgeMode `yaml:"mode"`
	// Strict mode: the kernel CPU list go-judge runs programs on, one at a time per core.
	CPUs    string `yaml:"cpus"`
	Workers int    `yaml:"workers"`
	// API instances read judge languages here because they have no sandbox.
	ManifestDir string `yaml:"manifest_dir"`
}

// Cores are the strict mode's judge cores.
func (j Judge) Cores() ([]int, error) {
	cores, err := cpus.ParseList(j.CPUs)
	if err != nil {
		return nil, fmt.Errorf("judge.cpus: %w", err)
	}
	return cores, nil
}

type Mode string

const (
	ModeAll    Mode = "all"
	ModeAPI    Mode = "api"
	ModeWorker Mode = "worker"
)

func ParseMode(s string) (Mode, error) {
	switch m := Mode(s); m {
	case ModeAll, ModeAPI, ModeWorker:
		return m, nil
	default:
		return "", fmt.Errorf("unknown mode %q: want %q, %q or %q", s, ModeAll, ModeAPI, ModeWorker)
	}
}

func (m Mode) API() bool { return m != ModeWorker }

func (m Mode) Worker() bool { return m != ModeAPI }

// Secret holds a sensitive configuration string that never leaks into logs or fmt output.
type Secret string

func (Secret) String() string       { return "[REDACTED]" }
func (Secret) GoString() string     { return "[REDACTED]" }
func (Secret) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }
func (s Secret) Value() string      { return string(s) }

// Secrets come only from the environment.
type Secrets struct {
	ValkeyPassword Secret
	PostgresDSN    Secret
	S3AccessKey    Secret
	S3SecretKey    Secret
	ResendAPIKey   Secret
}

// Read decodes a config file without secrets or validation, so tests can share the deploy configs.
func Read(path string) (Config, error) {
	var cfg Config
	f, err := os.Open(path)
	if err != nil {
		return cfg, fmt.Errorf("open config: %w", err)
	}
	defer f.Close()
	decoder := yaml.NewDecoder(f)
	decoder.KnownFields(true)
	if err := decoder.Decode(&cfg); err != nil {
		return cfg, fmt.Errorf("decode config %s: %w", path, err)
	}
	cfg.Problems.Limits.DeriveWalls()
	return cfg, nil
}

func Load(path string, mode Mode) (Config, error) {
	cfg, err := Read(path)
	if err != nil {
		return cfg, err
	}
	if level := os.Getenv("LOG_LEVEL"); level != "" {
		cfg.LogLevel = level
	}
	cfg.Secrets = Secrets{
		ValkeyPassword: Secret(os.Getenv("VALKEY_PASSWORD")),
		PostgresDSN:    Secret(os.Getenv("POSTGRES_DSN")),
		S3AccessKey:    Secret(os.Getenv("S3_ACCESS_KEY")),
		S3SecretKey:    Secret(os.Getenv("S3_SECRET_KEY")),
		ResendAPIKey:   Secret(os.Getenv("RESEND_API_KEY")),
	}
	if err := cfg.Validate(mode); err != nil {
		return cfg, fmt.Errorf("invalid config %s: %w", path, err)
	}
	return cfg, nil
}

// Settings unused by the selected mode are not validated.
func (c Config) Validate(mode Mode) error {
	var v validator
	if _, err := logging.ParseLevel(c.LogLevel); err != nil {
		v.fail("log_level", "%v", err)
	}
	v.required("http.address", c.HTTP.Address)
	if c.IntegrityURL != "" {
		v.url("integrity_url", c.IntegrityURL)
	}
	if mode.API() {
		v.url("encoder_url", c.EncoderURL)
		v.required("valkey.address", c.Valkey.Address)
		v.required("VALKEY_PASSWORD", c.Secrets.ValkeyPassword.Value())
	}
	if mode.Worker() {
		v.url("go_judge.http_url", c.GoJudge.HTTPURL)
		v.check(filepath.IsAbs(c.GoJudge.WorkDir), "go_judge.work_dir", "must be an absolute path")
		v.check(c.Judge.Workers >= 1, "judge.workers", "must be at least 1")
		v.check(c.GoJudge.Parallelism != nil && *c.GoJudge.Parallelism >= 0, "go_judge.parallelism", "must be set, 0 to detect physical cores")
		cores, err := c.Judge.Cores()
		switch c.Judge.Mode {
		case JudgeDirty:
			v.check(c.Judge.CPUs == "", "judge.cpus", "is only for strict mode")
		case JudgeStrict:
			v.check(err == nil && len(cores) > 0, "judge.cpus", "must be a non-empty CPU list")
			v.check(c.GoJudge.Parallelism == nil || *c.GoJudge.Parallelism == 0, "go_judge.parallelism", "must be 0 in strict mode, judge.cpus decides")
		default:
			v.fail("judge.mode", "must be %q or %q", JudgeDirty, JudgeStrict)
		}
	}
	if mode == ModeAPI {
		v.required("judge.manifest_dir", c.Judge.ManifestDir)
	}
	v.url("typeset.http_url", c.Typeset.HTTPURL)
	v.url("storage.s3_endpoint", c.Storage.S3Endpoint)
	switch c.Email.Provider {
	case EmailProviderResend:
		v.required("email.from", c.Email.From)
		v.required("RESEND_API_KEY", c.Secrets.ResendAPIKey.Value())
	case EmailProviderLog:
	default:
		v.fail("email.provider", "must be %q or %q", EmailProviderResend, EmailProviderLog)
	}
	v.url("email.app_base_url", c.Email.AppBaseURL)
	c.Problems.validate(&v)

	v.required("POSTGRES_DSN", c.Secrets.PostgresDSN.Value())
	v.required("S3_ACCESS_KEY", c.Secrets.S3AccessKey.Value())
	v.required("S3_SECRET_KEY", c.Secrets.S3SecretKey.Value())
	return errors.Join(v.errs...)
}

type validator struct{ errs []error }

func (v *validator) fail(field, format string, args ...any) {
	v.errs = append(v.errs, fmt.Errorf("%s: %s", field, fmt.Sprintf(format, args...)))
}

func (v *validator) check(ok bool, field, message string) {
	if !ok {
		v.fail(field, "%s", message)
	}
}

func (v *validator) required(field, value string) {
	v.check(value != "", field, "is required")
}

func (v *validator) url(field, value string) {
	if value == "" {
		v.fail(field, "is required")
		return
	}
	u, err := url.Parse(value)
	v.check(err == nil && u.Scheme != "" && u.Host != "", field, "must be an absolute URL")
}
