package oldgate

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

type AuthConfig struct {
	BaseURL   string
	LoginPath string
	Login     string
	Password  string
}

type Client struct {
	// rawClient has no cookie jar and does not follow redirects (used for per-student mirrored Cookies).
	rawClient *http.Client

	// authClient maintains a cookie jar for the technical reconciler account (login + password).
	auth       AuthConfig
	authClient *http.Client
	authMu     sync.Mutex
	loggedIn   bool
}

func NewClient(timeout time.Duration, auth AuthConfig) *Client {
	jar, _ := cookiejar.New(nil)
	noRedirect := func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	}
	return &Client{
		rawClient: &http.Client{
			Timeout:       timeout,
			CheckRedirect: noRedirect,
		},
		auth: auth,
		authClient: &http.Client{
			Timeout:       timeout,
			Jar:           jar,
			CheckRedirect: noRedirect,
		},
	}
}

func (c *Client) hasCredentials() bool {
	return c.auth.BaseURL != "" && c.auth.Login != ""
}

func (c *Client) ensureLoggedIn(ctx context.Context, force bool) error {
	if !c.hasCredentials() {
		return nil
	}
	c.authMu.Lock()
	defer c.authMu.Unlock()
	if c.loggedIn && !force {
		return nil
	}
	loginPath := c.auth.LoginPath
	if loginPath == "" {
		loginPath = "/login/"
	}
	endpoint := strings.TrimRight(c.auth.BaseURL, "/") + "/" + strings.TrimLeft(loginPath, "/")
	form := url.Values{
		"login":  {c.auth.Login},
		"passwd": {c.auth.Password},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("build old gate login request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.authClient.Do(req)
	if err != nil {
		return fmt.Errorf("old gate login failed: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode >= 400 {
		return fmt.Errorf("old gate login status %d", resp.StatusCode)
	}
	// xelez/gate redirects (302) on successful login; if it renders the login form again, credentials failed.
	if resp.StatusCode == http.StatusOK && looksLikeLoginPage(string(body)) {
		return fmt.Errorf("old gate login rejected for user %q", c.auth.Login)
	}
	c.loggedIn = true
	return nil
}

// FetchSubmitPage fetches xelez/gate's /tester/?page=submit using a student's mirrored Cookie header.
func (c *Client) FetchSubmitPage(ctx context.Context, baseURL, submitPath, cookie string) (*SubmitPageInfo, error) {
	endpoint := strings.TrimRight(baseURL, "/") + "/" + strings.TrimLeft(submitPath, "/")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	resp, err := c.rawClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch old submit page: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return nil, ErrSessionInvalid
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, ErrSessionInvalid
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("old submit page status %d: %s", resp.StatusCode, string(raw))
	}
	info, err := ParseSubmitPageHTML(resp.Body)
	if err != nil {
		return nil, err
	}
	// xelez/gate does not render the logged-in user's name on /tester/?page=submit;
	// fall back to one read-only GET /login/profile/ with the same Cookie (cached in session_cache).
	if info.OldUserID == "" && info.Username == "" && info.DisplayName == "" {
		profileURL := strings.TrimRight(baseURL, "/") + "/login/profile/"
		pReq, pErr := http.NewRequestWithContext(ctx, http.MethodGet, profileURL, nil)
		if pErr == nil {
			if cookie != "" {
				pReq.Header.Set("Cookie", cookie)
			}
			if pResp, pErr := c.rawClient.Do(pReq); pErr == nil {
				if pResp.StatusCode >= 200 && pResp.StatusCode < 300 {
					uid, uname, name, _ := ParseProfilePageHTML(pResp.Body)
					info.OldUserID = uid
					info.Username = uname
					info.DisplayName = name
				}
				_ = pResp.Body.Close()
			}
		}
	}
	return info, nil
}

func (c *Client) FetchMonitor(ctx context.Context, monitorURL, scoring string) ([]MonitorRow, error) {
	body, err := c.fetchAuthenticated(ctx, monitorURL)
	if err != nil {
		return nil, fmt.Errorf("fetch old monitor: %w", err)
	}
	return ParseMonitorHTML(strings.NewReader(body), scoring)
}

func (c *Client) FetchSubmissions(ctx context.Context, submissionsURL string) ([]Submission, error) {
	body, err := c.fetchAuthenticated(ctx, submissionsURL)
	if err != nil {
		return nil, fmt.Errorf("fetch old submissions: %w", err)
	}
	trimmed := strings.TrimSpace(body)
	if strings.HasPrefix(trimmed, "[") {
		var subs []Submission
		if err := json.Unmarshal([]byte(trimmed), &subs); err != nil {
			return nil, fmt.Errorf("decode old submissions JSON: %w", err)
		}
		return subs, nil
	}

	firstPage, maxPage, err := ParseSolutionsPageHTML(strings.NewReader(trimmed))
	if err != nil {
		return nil, err
	}
	if maxPage <= 1 {
		return firstPage, nil
	}

	seen := make(map[string]struct{}, len(firstPage)*maxPage)
	var all []Submission
	appendUnique := func(items []Submission) {
		for _, s := range items {
			if s.ID != "" {
				if _, dup := seen[s.ID]; dup {
					continue
				}
				seen[s.ID] = struct{}{}
			}
			all = append(all, s)
		}
	}
	appendUnique(firstPage)

	for page := 2; page <= maxPage; page++ {
		pageURL, err := withPageID(submissionsURL, page)
		if err != nil {
			return nil, err
		}
		pageBody, err := c.fetchAuthenticated(ctx, pageURL)
		if err != nil {
			return nil, err
		}
		pageSubs, discoveredMax, err := ParseSolutionsPageHTML(strings.NewReader(pageBody))
		if err != nil {
			return nil, err
		}
		if discoveredMax > maxPage {
			maxPage = discoveredMax
		}
		appendUnique(pageSubs)
	}
	return all, nil
}

func (c *Client) fetchAuthenticated(ctx context.Context, targetURL string) (string, error) {
	if err := c.ensureLoggedIn(ctx, false); err != nil {
		return "", err
	}
	for attempt := 0; attempt < 2; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
		if err != nil {
			return "", err
		}
		resp, err := c.authClient.Do(req)
		if err != nil {
			return "", err
		}
		raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		_ = resp.Body.Close()
		if readErr != nil {
			return "", readErr
		}
		body := string(raw)

		needsReauth := resp.StatusCode == http.StatusUnauthorized ||
			resp.StatusCode == http.StatusForbidden ||
			(resp.StatusCode >= 300 && resp.StatusCode < 400 && strings.Contains(strings.ToLower(resp.Header.Get("Location")), "login")) ||
			(resp.StatusCode == http.StatusOK && looksLikeLoginPage(body))

		if needsReauth && attempt == 0 && c.hasCredentials() {
			if err := c.ensureLoggedIn(ctx, true); err != nil {
				return "", err
			}
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			snippet := body
			if len(snippet) > 512 {
				snippet = snippet[:512]
			}
			return "", fmt.Errorf("status %d: %s", resp.StatusCode, strings.TrimSpace(snippet))
		}
		return body, nil
	}
	return "", fmt.Errorf("authentication failed after retry")
}

func looksLikeLoginPage(htmlBody string) bool {
	lower := strings.ToLower(htmlBody)
	return strings.Contains(lower, `name="passwd"`) && strings.Contains(lower, `name="login"`)
}

func withPageID(rawURL string, page int) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("pageid", strconv.Itoa(page))
	u.RawQuery = q.Encode()
	return u.String(), nil
}
