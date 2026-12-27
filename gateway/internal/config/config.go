package config

import (
	"fmt"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	ListenAddr   string           `yaml:"listen_addr"`
	MirrorSecret string           `yaml:"mirror_secret"`
	SQLitePath   string           `yaml:"sqlite_path"`
	OldGate      OldGateConfig    `yaml:"old_gate"`
	Gate         GateConfig       `yaml:"gate"`
	Worker       WorkerConfig     `yaml:"worker"`
	Telegram     TelegramConfig   `yaml:"telegram"`
	Reconciler   ReconcilerConfig `yaml:"reconciler"`
	Mappings     MappingsConfig   `yaml:"mappings"`
}

type OldGateConfig struct {
	BaseURL           string   `yaml:"base_url"`
	SubmitPath        string   `yaml:"submit_path"`
	LoginPath         string   `yaml:"login_path"`
	Login             string   `yaml:"login"`
	Password          string   `yaml:"password"`
	SessionCookieName string   `yaml:"session_cookie_name"`
	SessionCacheTTL   Duration `yaml:"session_cache_ttl"`
	Timeout           Duration `yaml:"timeout"`
}

type GateConfig struct {
	BaseURL string   `yaml:"base_url"`
	APIKey  string   `yaml:"api_key"`
	Timeout Duration `yaml:"timeout"`
}

type WorkerConfig struct {
	PollInterval         Duration `yaml:"poll_interval"`
	InitialBackoff       Duration `yaml:"initial_backoff"`
	MaxBackoff           Duration `yaml:"max_backoff"`
	MappingRetryInterval Duration `yaml:"mapping_retry_interval"`
	BatchSize            int      `yaml:"batch_size"`
}

type TelegramConfig struct {
	BotToken string `yaml:"bot_token"`
	ChatID   string `yaml:"chat_id"`
}

type ReconcilerConfig struct {
	Enabled     bool     `yaml:"enabled"`
	Interval    Duration `yaml:"interval"`
	GracePeriod Duration `yaml:"grace_period"`
	Timeout     Duration `yaml:"timeout"`
}

type MappingsConfig struct {
	Compilers map[string]string         `yaml:"compilers"`
	Users     map[string]UserMapping    `yaml:"users,omitempty"`
	Contests  map[string]ContestMapping `yaml:"contests"`
}

type UserMapping struct {
	UserID   string `yaml:"user_id"`
	Name     string `yaml:"name"`
	Username string `yaml:"username"`
}

type ContestMapping struct {
	ContestID         string                    `yaml:"contest_id"`
	Scoring           string                    `yaml:"scoring"` // "acm" or "kirov"
	OldMonitorURL     string                    `yaml:"old_monitor_url"`
	OldSubmissionsURL string                    `yaml:"old_submissions_url"`
	Problems          map[string]ProblemMapping `yaml:"problems,omitempty"`
}

type ProblemMapping struct {
	ProblemID string `yaml:"problem_id"`
	Letter    string `yaml:"letter"`
}

type Duration struct {
	time.Duration
}

func (d *Duration) UnmarshalYAML(value *yaml.Node) error {
	var raw string
	if err := value.Decode(&raw); err != nil {
		return err
	}
	if raw == "" {
		return nil
	}
	parsed, err := time.ParseDuration(raw)
	if err != nil {
		return fmt.Errorf("parse duration %q: %w", raw, err)
	}
	d.Duration = parsed
	return nil
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config %q: %w", path, err)
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("decode config %q: %w", path, err)
	}
	applyDefaults(&cfg)
	if err := validate(&cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func applyDefaults(c *Config) {
	if c.ListenAddr == "" {
		c.ListenAddr = ":8095"
	}
	if c.SQLitePath == "" {
		c.SQLitePath = "./gateway.db"
	}
	if c.OldGate.SubmitPath == "" {
		c.OldGate.SubmitPath = "/tester/?page=submit"
	}
	if c.OldGate.LoginPath == "" {
		c.OldGate.LoginPath = "/login/"
	}
	if c.OldGate.SessionCookieName == "" {
		c.OldGate.SessionCookieName = "PHPSESSID"
	}
	if c.OldGate.SessionCacheTTL.Duration == 0 {
		c.OldGate.SessionCacheTTL.Duration = 10 * time.Minute
	}
	if c.OldGate.Timeout.Duration == 0 {
		c.OldGate.Timeout.Duration = 10 * time.Second
	}
	if c.Gate.Timeout.Duration == 0 {
		c.Gate.Timeout.Duration = 15 * time.Second
	}
	if c.Worker.PollInterval.Duration == 0 {
		c.Worker.PollInterval.Duration = time.Second
	}
	if c.Worker.InitialBackoff.Duration == 0 {
		c.Worker.InitialBackoff.Duration = 2 * time.Second
	}
	if c.Worker.MaxBackoff.Duration == 0 {
		c.Worker.MaxBackoff.Duration = 5 * time.Minute
	}
	if c.Worker.MappingRetryInterval.Duration == 0 {
		c.Worker.MappingRetryInterval.Duration = 30 * time.Second
	}
	if c.Worker.BatchSize <= 0 {
		c.Worker.BatchSize = 20
	}
	if c.Reconciler.Interval.Duration == 0 {
		c.Reconciler.Interval.Duration = 60 * time.Second
	}
	if c.Reconciler.GracePeriod.Duration == 0 {
		c.Reconciler.GracePeriod.Duration = 90 * time.Second
	}
	if c.Reconciler.Timeout.Duration == 0 {
		c.Reconciler.Timeout.Duration = 15 * time.Second
	}
	if c.Mappings.Compilers == nil {
		c.Mappings.Compilers = map[string]string{}
	}
	if c.Mappings.Users == nil {
		c.Mappings.Users = map[string]UserMapping{}
	}
	if c.Mappings.Contests == nil {
		c.Mappings.Contests = map[string]ContestMapping{}
	}
}

func validate(c *Config) error {
	if c.Gate.BaseURL == "" {
		return fmt.Errorf("gate.base_url is required")
	}
	if c.Gate.APIKey == "" {
		return fmt.Errorf("gate.api_key is required")
	}
	for oldCID, cm := range c.Mappings.Contests {
		if cm.ContestID == "" {
			return fmt.Errorf("mappings.contests[%s].contest_id is required", oldCID)
		}
		if cm.Scoring != "" && cm.Scoring != "acm" && cm.Scoring != "kirov" {
			return fmt.Errorf("mappings.contests[%s].scoring must be acm or kirov, got %q", oldCID, cm.Scoring)
		}
	}
	return nil
}

// LookupContest resolves an old contest ID, falling back to "default" when oldContestID is empty.
func (m *MappingsConfig) LookupContest(oldContestID string) (string, ContestMapping, bool) {
	if oldContestID != "" {
		if cm, ok := m.Contests[oldContestID]; ok {
			return oldContestID, cm, true
		}
		return "", ContestMapping{}, false
	}
	if cm, ok := m.Contests["default"]; ok {
		return "default", cm, true
	}
	if len(m.Contests) == 1 {
		for k, cm := range m.Contests {
			return k, cm, true
		}
	}
	return "", ContestMapping{}, false
}

func (m *MappingsConfig) UserByNewID(newUserID string) (oldID string, u UserMapping, ok bool) {
	for id, item := range m.Users {
		if item.UserID == newUserID {
			return id, item, true
		}
	}
	return "", UserMapping{}, false
}
