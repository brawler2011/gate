//go:build integration

package integration

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	corev1 "github.com/brawler2011/gate/backend/contracts/core/v1"
	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	"github.com/brawler2011/gate/backend/internal/ratelimit"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/stretchr/testify/require"
	"github.com/valkey-io/valkey-go"
)

// rateClock is the limiter's clock; the zero time means the real one.
type rateClock struct {
	mu sync.Mutex
	at time.Time
}

func (c *rateClock) set(at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = at
}

func (c *rateClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.at.IsZero() {
		return time.Now()
	}
	return c.at
}

func (s *IntegrationTestSuite) requireRateLimited(err error) {
	s.T().Helper()
	s.Require().Error(err)
	s.Require().Equal(http.StatusTooManyRequests, s.getStatusCode(err))
	seconds, parseErr := strconv.Atoi(s.transport.lastResponse.Header.Get("Retry-After"))
	s.Require().NoError(parseErr)
	s.Positive(seconds)
}

func (s *IntegrationTestSuite) TestRateLimitedLogin() {
	s.limiter.Clock = s.rateClock.now
	now := time.Now()
	s.rateClock.set(now)
	name := "limited_login"
	password := "Password12345"
	registered, err := s.client.Register(s.ctx, &corev1.RegisterRequestModel{Username: name, Email: name + "@example.com", Password: password})
	s.Require().NoError(err)
	_, err = s.dbPool.Exec(s.ctx, "UPDATE users SET is_email_verified = TRUE WHERE id = $1", registered.User.ID)
	s.Require().NoError(err)
	identifier := name
	login := func(password string) error {
		_, err := s.client.Login(s.ctx, &corev1.LoginRequestModel{Identifier: identifier, Password: password})
		return err
	}
	s.rateClock.set(now.Add(-5 * time.Minute))
	s.Equal(http.StatusUnauthorized, s.getStatusCode(login("wrong-password")))
	s.rateClock.set(now)
	for attempt := range 15 {
		identifier = name
		if attempt%2 == 0 {
			identifier = strings.ToUpper(name)
		}
		s.Equal(http.StatusUnauthorized, s.getStatusCode(login("wrong-password")))
	}
	identifier = name
	s.requireRateLimited(login("wrong-password"))
	s.Equal("120", s.transport.lastResponse.Header.Get("Retry-After"))
	// Correct credentials with different casing must clear the same failure key.
	identifier = strings.ToUpper(name)
	s.Require().NoError(login(password))
	for range 15 {
		s.Equal(http.StatusUnauthorized, s.getStatusCode(login("wrong-password")))
	}
	s.requireRateLimited(login("wrong-password"))
	s.rateClock.set(now.Add(time.Minute + 500*time.Millisecond))
	s.requireRateLimited(login("wrong-password"))
	s.Equal("60", s.transport.lastResponse.Header.Get("Retry-After"))
	s.rateClock.set(now.Add(2 * time.Minute))
	s.Equal(http.StatusUnauthorized, s.getStatusCode(login("wrong-password")))
	// Unverified accounts are rejected after the password check and do not consume failure quota.
	other, err := s.client.Register(s.ctx, &corev1.RegisterRequestModel{Username: "unverified_limit", Email: "unverified_limit@example.com", Password: password})
	s.Require().NoError(err)
	_, err = s.client.Login(s.ctx, &corev1.LoginRequestModel{Identifier: other.User.Username, Password: password})
	s.Equal(http.StatusForbidden, s.getStatusCode(err))
}

func (s *IntegrationTestSuite) TestRateLimitedEmail() {
	s.limiter.Clock = s.rateClock.now
	for _, endpoint := range []string{"register", "forgot-password"} {
		s.Run(endpoint, func() {
			name := "email_limit_" + uuid.New().String()[:8]
			email := name + "@example.com"
			now := time.Now()
			s.rateClock.set(now)
			register := func() error {
				_, err := s.client.Register(s.ctx, &corev1.RegisterRequestModel{Username: name, Email: email, Password: "Password12345"})
				return err
			}
			s.Require().NoError(register())
			send := register
			if endpoint == "forgot-password" {
				send = func() error {
					return s.client.ForgotPassword(s.ctx, &corev1.ForgotPasswordRequestModel{Identifier: name})
				}
			}
			// Register and password reset share the recipient's budget.
			for range 4 {
				s.Require().NoError(send())
			}
			s.requireRateLimited(send())
			// Moving through short windows still enforces hourly and daily quotas.
			for batch := 1; batch < 4; batch++ {
				s.rateClock.set(now.Add(time.Duration(batch) * 5 * time.Minute))
				for range 5 {
					s.Require().NoError(send())
				}
			}
			s.rateClock.set(now.Add(20 * time.Minute))
			s.requireRateLimited(send())
			s.Equal("2400", s.transport.lastResponse.Header.Get("Retry-After"))
			s.rateClock.set(now.Add(time.Hour))
			for batch := 0; batch < 4; batch++ {
				s.rateClock.set(now.Add(time.Hour + time.Duration(batch)*5*time.Minute))
				for range 5 {
					s.Require().NoError(send())
				}
			}
			s.rateClock.set(now.Add(2 * time.Hour))
			for batch := 0; batch < 2; batch++ {
				s.rateClock.set(now.Add(2*time.Hour + time.Duration(batch)*5*time.Minute))
				for range 5 {
					s.Require().NoError(send())
				}
			}
			s.rateClock.set(now.Add(3 * time.Hour))
			s.requireRateLimited(send())
			s.rateClock.set(now.Add(24 * time.Hour))
			s.Require().NoError(send())
			s.rateClock.set(time.Time{})
		})
	}
}

func TestSharedEmailQuota(t *testing.T) {
	ctx := t.Context()
	client := newValkey(t)
	replicas := []*ratelimit.Limiter{ratelimit.New(client), ratelimit.New(newValkey(t))}
	now := time.Now()
	for _, l := range replicas {
		l.Clock = func() time.Time { return now }
	}
	email := uuid.New().String() + "@example.com"
	addresses := []string{email, strings.ToUpper(email)}
	results := make(chan error, 32)
	for i := range cap(results) {
		go func() {
			results <- replicas[i%2].Email(ctx, addresses[i%2])
		}()
	}
	accepted := 0
	for range cap(results) {
		if err := <-results; err == nil {
			accepted++
		} else {
			var limited *pkg.RateLimitError
			require.ErrorAs(t, err, &limited)
			require.Equal(t, 5*time.Minute, limited.RetryAfter)
		}
	}
	require.Equal(t, 5, accepted)
	ttl, err := client.Do(ctx, client.B().Pttl().Key("email:"+email).Build()).ToInt64()
	require.NoError(t, err)
	require.InDelta(t, (24 * time.Hour).Milliseconds(), ttl, 5000)

	client.Close()
	require.ErrorIs(t, replicas[0].Email(ctx, "other@example.com"), valkey.ErrClosing)
	require.NoError(t, replicas[0].Allow(ctx, "local", ratelimit.SubmissionQuotas...))
}

func (s *IntegrationTestSuite) TestRateLimitedSubmissions() {
	s.limiter.Clock = s.rateClock.now
	user := s.createUser("limited_submitter", accessmodel.UserRoleUser)
	other := s.createUser("other_submitter", accessmodel.UserRoleUser)
	query := "?problem_id=" + uuid.New().String() + "&contest_id=" + uuid.New().String()
	send := func(id uuid.UUID, outputs bool) *httptest.ResponseRecorder {
		path, contentType := "/submissions"+query+"&language=python3", "application/json"
		if outputs {
			path, contentType = "/submissions/outputs"+query, "multipart/form-data; boundary=test"
		}
		body := strings.NewReader(`{"submission":"print(1)"}`)
		r := httptest.NewRequest(http.MethodPost, path, body)
		r.Header.Set("Content-Type", contentType)
		r.Header.Set("X-Test-User-ID", id.String())
		rr := httptest.NewRecorder()
		s.handler.ServeHTTP(rr, r)
		if rr.Code == http.StatusTooManyRequests {
			s.Equal(body.Size(), int64(body.Len()), "rejected submissions must not read the body")
		}
		return rr
	}
	now := time.Now()
	s.rateClock.set(now)
	for batch := 0; batch < 5; batch++ {
		s.rateClock.set(now.Add(time.Duration(batch) * 5 * time.Minute))
		// Malformed output uploads and ordinary submissions share both windows.
		for range 30 {
			s.Require().Equal(http.StatusNotFound, send(user.Id, false).Code)
			s.Require().Equal(http.StatusBadRequest, send(user.Id, true).Code)
		}
		rr := send(user.Id, batch%2 == 0)
		s.Require().Equal(http.StatusTooManyRequests, rr.Code)
		s.NotEmpty(rr.Header().Get("Retry-After"))
		var body map[string]any
		s.Require().NoError(json.Unmarshal(rr.Body.Bytes(), &body))
		s.Equal("rate_limited", body["code"])
	}
	s.rateClock.set(now.Add(25 * time.Minute))
	s.Equal(http.StatusTooManyRequests, send(user.Id, false).Code)
	s.Equal(http.StatusBadRequest, send(other.Id, true).Code)
	s.rateClock.set(now.Add(time.Hour))
	s.Equal(http.StatusNotFound, send(user.Id, false).Code)
}

func (s *IntegrationTestSuite) TestRateLimitedProxyClients() {
	send := func(peer, forwarded string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/health", nil)
		r.RemoteAddr = peer + ":1234"
		r.Header.Set("X-Forwarded-For", forwarded)
		rr := httptest.NewRecorder()
		s.handler.ServeHTTP(rr, r)
		return rr
	}
	for attempt := range 300 {
		// A changing attacker-controlled prefix must not change the selected IP.
		s.Require().Equal(http.StatusOK, send("192.0.2.254", fmt.Sprintf("198.51.100.%d, 203.0.113.1", attempt%255)).Code)
	}
	blocked := send("192.0.2.254", "203.0.113.1")
	s.Equal(http.StatusTooManyRequests, blocked.Code)
	s.NotEmpty(blocked.Header().Get("Retry-After"))
	s.Equal(http.StatusOK, send("192.0.2.254", "203.0.113.2").Code)
	for attempt := range 300 {
		s.Require().Equal(http.StatusOK, send("192.0.2.3", fmt.Sprintf("198.51.100.%d", attempt%255)).Code)
	}
	s.Equal(http.StatusTooManyRequests, send("192.0.2.3", "203.0.113.2").Code)
}
