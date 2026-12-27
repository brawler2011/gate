package main

import (
	"bytes"
	"context"
	"crypto/md5"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5"
)

func main() {
	oldMySQLDSN := flag.String("old-mysql", "root:oldgate@tcp(127.0.0.1:3307)/gate?charset=utf8", "legacy xelez/gate MariaDB DSN")
	newGateAPI := flag.String("new-api", "http://127.0.0.1:8080/api", "new Gate API base URL")
	newPGDSN := flag.String("new-pg", "postgres://postgres:postgres@localhost:5432/gate_stex_demo?sslmode=disable", "new Gate Postgres DSN (used only to verify admin email)")
	outConfig := flag.String("out-config", "test/staging/config.yaml", "path to write generated gateway config.yaml")
	flag.Parse()

	ctx := context.Background()

	fmt.Println("==> Seeding legacy xelez/gate (MariaDB)...")
	if err := seedOldGate(ctx, *oldMySQLDSN); err != nil {
		fatal("seed old gate: %v", err)
	}
	fmt.Println("    legacy users: judge/judgepass, ivanov/pass101, petrov/pass102")
	fmt.Println("    legacy contest #1: Пилотный контест (problems #10 A. Сумма двух чисел, #11 B. Умножение)")

	fmt.Println("==> Seeding new Gate (API + Postgres)...")
	contestID, apiKey, err := seedNewGate(ctx, *newGateAPI, *newPGDSN)
	if err != nil {
		fatal("seed new gate: %v", err)
	}
	fmt.Printf("    new contest_id: %s\n", contestID)
	fmt.Printf("    organization API key: %s...\n", apiKey[:min(18, len(apiKey))])

	cfgYAML := fmt.Sprintf(`listen_addr: ":8095"
mirror_secret: "staging-mirror-secret"
sqlite_path: "./test/staging/gateway.db"

old_gate:
  base_url: "http://127.0.0.1:8081"
  submit_path: "/tester/?page=submit"
  login_path: "/login/"
  login: "judge"
  password: "judgepass"
  session_cookie_name: "PHPSESSID"
  session_cache_ttl: "10m"
  timeout: "10s"

gate:
  base_url: "%s"
  api_key: "%s"
  timeout: "15s"

worker:
  poll_interval: "500ms"
  initial_backoff: "1s"
  max_backoff: "30s"
  mapping_retry_interval: "5s"
  batch_size: 20

telegram:
  bot_token: ""
  chat_id: ""

reconciler:
  enabled: true
  interval: "15s"
  grace_period: "5s"
  timeout: "10s"

mappings:
  compilers:
    G++: "cpp17"
    GCC: "c"
  contests:
    "1":
      contest_id: "%s"
      scoring: "acm"
      old_monitor_url: "http://127.0.0.1:8081/tester/?contest=1&page=monitor"
      old_submissions_url: "http://127.0.0.1:8081/tester/?contest=1&page=status"
`, strings.TrimRight(*newGateAPI, "/"), apiKey, contestID)

	if err := os.WriteFile(*outConfig, []byte(cfgYAML), 0o600); err != nil {
		fatal("write %s: %v", *outConfig, err)
	}
	fmt.Printf("==> Wrote staging gateway config to %s\n", *outConfig)
}

func seedOldGate(ctx context.Context, dsn string) error {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("ping mysql: %w", err)
	}

	// xelez/gate password hash: MD5(LOWER(login) + "#RANDOM_SEED#" + password)
	hashPass := func(login, pass string) string {
		sum := md5.Sum([]byte(strings.ToLower(login) + "#RANDOM_SEED#" + pass))
		return hex.EncodeToString(sum[:])
	}

	now := time.Now().Unix()
	exec := func(query string, args ...any) error {
		_, err := db.ExecContext(ctx, query, args...)
		return err
	}

	// Users (id=1 is root created by xelez/gate).
	users := []struct {
		id     int
		name   string
		login  string
		pass   string
		access int
	}{
		{2, "Жюри Тест", "judge", "judgepass", 7},
		{101, "Иванов Иван", "ivanov", "pass101", 0},
		{102, "Петров Пётр", "petrov", "pass102", 0},
	}
	for _, u := range users {
		if err := exec(`
REPLACE INTO user (id, name, login, password, access, email, authorized, timestamp, last_act, settings)
VALUES (?, ?, ?, ?, ?, ?, 1, ?, ?, '')`,
			u.id, u.name, u.login, hashPass(u.login, u.pass), u.access, u.login+"@staging.local", now, now); err != nil {
			return fmt.Errorf("insert user %s: %w", u.login, err)
		}
	}

	// Groups & memberships.
	if err := exec(`REPLACE INTO `+"`group`"+` (id, name, `+"`default`"+`, refcount, settings) VALUES (1, 'Участники', 1, 0, ''), (2, 'Жюри', 0, 0, '')`); err != nil {
		return fmt.Errorf("insert groups: %w", err)
	}
	if err := exec(`DELETE FROM usergroup WHERE user_id IN (2, 101, 102)`); err != nil {
		return err
	}
	if err := exec(`INSERT INTO usergroup (user_id, group_id) VALUES (101, 1), (102, 1), (2, 1), (2, 2)`); err != nil {
		return fmt.Errorf("insert usergroup: %w", err)
	}

	// Running ACM contest (lid=0 is CGMInformatics, status=1 is running).
	startTS := now - 60
	contestSettings := fmt.Sprintf(
		`a:7:{s:9:"timestamp";i:%d;s:8:"duration";i:300;s:7:"penalty";i:20;s:9:"compilers";a:2:{s:3:"G++";i:1;s:3:"GCC";i:1;}s:5:"rules";i:0;s:10:"freezetime";i:0;s:9:"ignore_ce";i:0;}`,
		startTS,
	)
	if err := exec(`REPLACE INTO tester_contests (id, name, lid, status, settings) VALUES (1, 'Пилотный контест', 0, 1, ?)`, contestSettings); err != nil {
		return fmt.Errorf("insert contest: %w", err)
	}
	if err := exec(`DELETE FROM tester_contestgroup WHERE contest_id = 1`); err != nil {
		return err
	}
	if err := exec(`INSERT INTO tester_contestgroup (contest_id, group_id) VALUES (1, 1)`); err != nil {
		return err
	}
	if err := exec(`DELETE FROM tester_judgegroup WHERE contest_id = 1`); err != nil {
		return err
	}
	if err := exec(`INSERT INTO tester_judgegroup (contest_id, group_id) VALUES (1, 2)`); err != nil {
		return err
	}

	// Problems & contest tasks (xelez/gate core_alpha is 1-based: letter=1 -> A, letter=2 -> B).
	probSettings := `a:0:{}`
	if err := exec(`REPLACE INTO tester_problems (id, lid, name, description, settings, uploaded) VALUES (10, 0, 'Сумма двух чисел', '', ?, 1), (11, 0, 'Умножение', '', ?, 1)`, probSettings, probSettings); err != nil {
		return fmt.Errorf("insert problems: %w", err)
	}
	if err := exec(`DELETE FROM tester_tasks WHERE contest_id = 1`); err != nil {
		return err
	}
	if err := exec(`INSERT INTO tester_tasks (contest_id, problem_id, letter, catid, settings) VALUES (1, 10, 1, 0, ''), (1, 11, 2, 0, '')`); err != nil {
		return fmt.Errorf("insert tasks: %w", err)
	}
	if err := exec(`DELETE FROM tester_solutions WHERE contest_id = 1`); err != nil {
		return err
	}
	return nil
}

type apiClient struct {
	base string
	hc   *http.Client
}

func (a *apiClient) do(ctx context.Context, method, path string, body any, dst any) error {
	var r io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, a.base+path, r)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := a.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("%s %s -> HTTP %d: %s", method, path, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if dst != nil && len(raw) > 0 {
		return json.Unmarshal(raw, dst)
	}
	return nil
}

func seedNewGate(ctx context.Context, apiBase, pgDSN string) (contestID, orgAPIKey string, err error) {
	jar, _ := cookiejar.New(nil)
	cli := &apiClient{
		base: strings.TrimRight(apiBase, "/"),
		hc:   &http.Client{Timeout: 30 * time.Second, Jar: jar},
	}

	// 1. Register & verify admin user.
	_ = cli.do(ctx, http.MethodPost, "/auth/register", map[string]any{
		"username": "staging_admin",
		"email":    "admin@staging.local",
		"password": "Password123!",
	}, nil)

	pgConn, err := pgx.Connect(ctx, pgDSN)
	if err != nil {
		return "", "", fmt.Errorf("connect postgres: %w", err)
	}
	defer pgConn.Close(ctx)
	if _, err := pgConn.Exec(ctx, `UPDATE users SET is_email_verified = true, role = 'admin' WHERE username = 'staging_admin'`); err != nil {
		return "", "", fmt.Errorf("verify admin in postgres: %w", err)
	}

	if err := cli.do(ctx, http.MethodPost, "/auth/login", map[string]any{
		"identifier": "staging_admin",
		"password":   "Password123!",
	}, nil); err != nil {
		return "", "", fmt.Errorf("login admin: %w", err)
	}

	// 2. Create or fetch organization "school".
	var orgID string
	var getOrgResp struct {
		Organization struct {
			ID string `json:"id"`
		} `json:"organization"`
		ID string `json:"id"`
	}
	if err := cli.do(ctx, http.MethodGet, "/organizations/school", nil, &getOrgResp); err == nil {
		if getOrgResp.Organization.ID != "" {
			orgID = getOrgResp.Organization.ID
		} else {
			orgID = getOrgResp.ID
		}
	}
	if orgID == "" {
		var createOrgResp struct {
			ID string `json:"id"`
		}
		if err := cli.do(ctx, http.MethodPost, "/organizations?name="+url.QueryEscape("Школа №9")+"&login=school&join_policy=open", nil, &createOrgResp); err != nil {
			return "", "", fmt.Errorf("create org: %w", err)
		}
		orgID = createOrgResp.ID
	}
	orgResp := struct{ ID string }{ID: orgID}

	// 3. Create organization API key with submissions:import.
	var keyResp struct {
		Secret string `json:"secret"`
	}
	if err := cli.do(ctx, http.MethodPost, "/organizations/school/api-keys", map[string]any{
		"name":     fmt.Sprintf("gateway-staging-%d", time.Now().Unix()),
		"scopes":   []string{"contests:read", "submissions:read", "submissions:import", "organizations:read"},
		"ttl_days": 30,
	}, &keyResp); err != nil {
		return "", "", fmt.Errorf("create org api key: %w", err)
	}
	if keyResp.Secret == "" {
		return "", "", fmt.Errorf("empty organization API key secret")
	}

	// 4. Batch-create managed accounts for Иванов Иван and Петров Пётр (unique team/prefix per run).
	suffix := fmt.Sprintf("%d", time.Now().Unix()%10000)
	var batchResp struct {
		Team struct {
			ID string `json:"id"`
		} `json:"team"`
	}
	if err := cli.do(ctx, http.MethodPost, "/organizations/school/members/batch", map[string]any{
		"kind":          "managed",
		"team_name":     "Класс 10А " + suffix,
		"prefix":        "sch" + suffix + "_",
		"display_names": []string{"Иванов Иван", "Петров Пётр"},
	}, &batchResp); err != nil {
		return "", "", fmt.Errorf("batch create users: %w", err)
	}

	// 5. Create & build two runnable problems using Gate's built-in A+B template.
	templateID := "builtin:a-plus-b"

	problemTitles := []string{"Сумма двух чисел", "Умножение"}
	var problemIDs []string
	for _, title := range problemTitles {
		var createProb struct {
			ID string `json:"id"`
		}
		path := fmt.Sprintf("/problems?title=%s&organization_id=%s&template_id=%s",
			url.QueryEscape(title), url.QueryEscape(orgResp.ID), url.QueryEscape(templateID))
		if err := cli.do(ctx, http.MethodPost, path, nil, &createProb); err != nil {
			return "", "", fmt.Errorf("create problem %q: %w", title, err)
		}
		var buildResp struct {
			BuildID string `json:"build_id"`
		}
		if err := cli.do(ctx, http.MethodPost, fmt.Sprintf("/problems/%s/packages/build", createProb.ID), map[string]any{
			"expected_revision": 1,
		}, &buildResp); err != nil {
			return "", "", fmt.Errorf("build problem %q: %w", title, err)
		}
		if err := waitBuild(ctx, cli, createProb.ID, buildResp.BuildID); err != nil {
			return "", "", fmt.Errorf("wait build %q: %w", title, err)
		}
		problemIDs = append(problemIDs, createProb.ID)
	}

	// 6. Create running contest, add problems and class team.
	var contestResp struct {
		ID string `json:"id"`
	}
	if err := cli.do(ctx, http.MethodPost, "/contests", map[string]any{
		"organization_id": orgResp.ID,
		"title":           "Пилотный контест",
		"login":           "pilot-" + suffix,
	}, &contestResp); err != nil {
		return "", "", fmt.Errorf("create contest: %w", err)
	}

	start := time.Now().UTC().Add(-time.Minute)
	end := start.Add(5 * time.Hour)
	if err := cli.do(ctx, http.MethodPatch, "/contests/"+contestResp.ID, map[string]any{
		"start_time": start.Format(time.RFC3339),
		"end_time":   end.Format(time.RFC3339),
		"languages":  []string{"cpp17", "c"},
	}, nil); err != nil {
		return "", "", fmt.Errorf("update contest schedule: %w", err)
	}

	for _, pid := range problemIDs {
		if err := cli.do(ctx, http.MethodPost, fmt.Sprintf("/contests/%s/problems?problem_id=%s", contestResp.ID, pid), nil, nil); err != nil {
			return "", "", fmt.Errorf("add problem %s to contest: %w", pid, err)
		}
	}
	if err := cli.do(ctx, http.MethodPost, fmt.Sprintf("/contests/%s/teams?team_id=%s&role=participant", contestResp.ID, batchResp.Team.ID), nil, nil); err != nil {
		return "", "", fmt.Errorf("add team to contest: %w", err)
	}

	return contestResp.ID, keyResp.Secret, nil
}

func waitBuild(ctx context.Context, cli *apiClient, problemID, buildID string) error {
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		var st struct {
			State string `json:"state"`
		}
		if err := cli.do(ctx, http.MethodGet, fmt.Sprintf("/problems/%s/builds/%s", problemID, buildID), nil, &st); err != nil {
			return err
		}
		switch st.State {
		case "succeeded":
			return nil
		case "failed", "cancelled":
			return fmt.Errorf("build %s", st.State)
		}
		time.Sleep(500 * time.Millisecond)
	}
	return fmt.Errorf("timed out waiting for problem build %s", buildID)
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "ERROR: "+format+"\n", args...)
	os.Exit(1)
}
