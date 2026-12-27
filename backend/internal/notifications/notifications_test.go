package notifications

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"uuid"

	accessmodel "github.com/brawler2011/gate/backend/internal/access/model"
	notificationsmodel "github.com/brawler2011/gate/backend/internal/notifications/model"
	"github.com/brawler2011/gate/backend/pkg/email"
	"github.com/stretchr/testify/require"
)

type recipient struct{ user accessmodel.User }

func (r recipient) GetUserById(context.Context, uuid.UUID) (accessmodel.User, error) {
	return r.user, nil
}

type mailCapture struct {
	To                  []string
	Subject, Text, HTML string
}

func (m *mailCapture) RoundTrip(req *http.Request) (*http.Response, error) {
	defer req.Body.Close()
	if err := json.NewDecoder(req.Body).Decode(m); err != nil {
		return nil, fmt.Errorf("decode email: %w", err)
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(""))}, nil
}

func TestContestInvitationEmail(t *testing.T) {
	var msg mailCapture
	service := &email.ResendEmailService{AppBaseURL: "https://gate.test", Client: &http.Client{Transport: &msg}}
	address := "user@example.org"
	user := accessmodel.User{Id: uuid.New(), Username: "Alex", Email: &address}
	uc := NewNotificationsUseCase(nil, recipient{user}, service)
	n := notificationsmodel.Notification{
		UserID: user.Id, Type: notificationsmodel.NotificationTypeContestInvitation,
		Title: "Приглашение на контест <Cup>",
		Body:  "Пользователь @host пригласил вас участвовать в контесте <Cup>",
	}
	uc.SendEmail(t.Context(), n)
	require.Equal(t, []string{address}, msg.To)
	require.Contains(t, msg.Subject, n.Title)
	require.Contains(t, msg.Text, n.Body)
	require.Contains(t, msg.HTML, "&lt;Cup&gt;")
	for _, body := range []string{msg.Text, msg.HTML} {
		require.Contains(t, body, user.Username)
		require.Contains(t, body, "@host")
		require.Contains(t, body, "https://gate.test/notifications")
	}
}
