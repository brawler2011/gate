package main

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	api "github.com/brawler2011/gate/backend/contracts/core/v1"
	"github.com/ogen-go/ogen/ogenerrors"
	"github.com/spf13/cobra"
	"golang.org/x/term"
	"gopkg.in/yaml.v3"
)

type config struct {
	Active    string            `yaml:"active"`
	Instances map[string]string `yaml:"instances"`
}

func loadConfig() (config, string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return config{}, "", fmt.Errorf("config directory: %w", err)
	}
	path := filepath.Join(dir, "gate", "config.yaml")
	var cfg config
	data, err := os.ReadFile(path)
	if err == nil {
		err = yaml.Unmarshal(data, &cfg)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return cfg, path, fmt.Errorf("read %s: %w", path, err)
	}
	if cfg.Instances == nil {
		cfg.Instances = make(map[string]string)
	}
	return cfg, path, nil
}

func saveYAML(path string, value any) error {
	data, err := yaml.Marshal(value)
	if err != nil {
		return fmt.Errorf("encode %s: %w", path, err)
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".gate-*")
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return fmt.Errorf("save %s: %w", path, err)
	}
	return nil
}

func instanceURL(raw string) (string, error) {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	if raw == "" {
		return "", errors.New("no instance selected, run gate auth login or specify --url")
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", errors.New("expected an http(s) instance URL without credentials, query or fragment")
	}
	return raw, nil
}

func (o *options) prompt(cmd *cobra.Command) error {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return nil
	}
	if o.url == "" {
		fmt.Fprint(cmd.ErrOrStderr(), "Gate URL: ")
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil {
			return fmt.Errorf("read URL: %w", err)
		}
		o.url = strings.TrimSpace(line)
	}
	if o.token == "" {
		fmt.Fprint(cmd.ErrOrStderr(), "API key: ")
		key, err := term.ReadPassword(fd)
		fmt.Fprintln(cmd.ErrOrStderr())
		if err != nil {
			return fmt.Errorf("read API key: %w", err)
		}
		o.token = strings.TrimSpace(string(key))
	}
	return nil
}

func (o *options) auth(cmd *cobra.Command, _ []string) error {
	cfg, path, err := loadConfig()
	if err != nil {
		return err
	}
	login := cmd.Name() == "login"
	if login {
		if err := o.prompt(cmd); err != nil {
			return err
		}
		if o.token == "" {
			return errors.New("provide --token or log in from a terminal")
		}
	}
	instance, err := instanceURL(cmp.Or(o.url, cfg.Active))
	if err != nil {
		return err
	}
	if cmd.Name() == "logout" {
		if _, ok := cfg.Instances[instance]; !ok {
			return fmt.Errorf("no saved credentials for %s", instance)
		}
		delete(cfg.Instances, instance)
		if cfg.Active == instance {
			cfg.Active = ""
		}
		if len(cfg.Instances) == 0 {
			if err := os.Remove(path); err != nil {
				return fmt.Errorf("remove config: %w", err)
			}
		} else if err := saveYAML(path, cfg); err != nil {
			return err
		}
		fmt.Fprintln(cmd.OutOrStdout(), "Logged out of", instance)
		return nil
	}
	client, err := newClient(instance, cmp.Or(o.token, cfg.Instances[instance]))
	if err != nil {
		return err
	}
	me, err := client.GetMe(cmd.Context())
	if err != nil {
		return fmt.Errorf("verify credentials for %s: %w", instance, err)
	}
	if login {
		cfg.Active = instance
		cfg.Instances[instance] = o.token
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return fmt.Errorf("create config directory: %w", err)
		}
		if err := saveYAML(path, cfg); err != nil {
			return err
		}
	}
	fmt.Fprintf(cmd.OutOrStdout(), "%s on %s\nConfig: %s\n", me.User.Username, instance, path)
	return nil
}

type bearer string

func (b bearer) BearerAuth(_ context.Context, _ api.OperationName, r *http.Request) error {
	r.Header.Set("Authorization", "Bearer "+string(b))
	return nil
}
func (bearer) CookieAuth(context.Context, api.OperationName, *http.Request) error {
	return ogenerrors.ErrSkipClientSecurity
}

func newClient(instance, token string) (*api.Client, error) {
	if !strings.HasPrefix(token, "gate_") || len(token) <= 5 || strings.ContainsAny(token, " \r\n\t") {
		return nil, fmt.Errorf("a gate_ API key is required for %s, run gate auth login", instance)
	}
	hc := &http.Client{Timeout: 5 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return api.NewClient(instance+"/api", bearer(token), api.WithClient(hc))
}

func explain(err error) error {
	var problem *api.ProblemStatusCodeWithHeaders
	if !errors.As(err, &problem) {
		return err
	}
	p := problem.Response
	var b strings.Builder
	fmt.Fprintf(&b, "HTTP %d: %s", problem.StatusCode, cmp.Or(p.Detail.Value, p.Title, string(p.Code)))
	for _, field := range p.Errors {
		fmt.Fprintf(&b, "\n%s: %s", field.Pointer, cmp.Or(field.Detail.Value, string(field.Code)))
	}
	return errors.New(b.String())
}
