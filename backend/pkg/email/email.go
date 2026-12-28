package email

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/brawler2011/gate/backend/pkg/logging"
)

type EmailService interface {
	SendVerificationEmail(ctx context.Context, toEmail, username, token string) error
	SendPasswordResetEmail(ctx context.Context, toEmail, username, token string) error
	SendEmailChangeVerification(ctx context.Context, toNewEmail, username, token string) error
	SendEmailChangeAlert(ctx context.Context, toOldEmail, username, newEmail string) error
	SendOrgInvitationEmail(ctx context.Context, toEmail, username, orgName, orgLogin, role, inviterUsername string) error
	SendOrgJoinRequestEmail(ctx context.Context, toEmail, adminUsername, applicantUsername, orgName, orgLogin string) error
	SendOrgJoinRequestResolvedEmail(ctx context.Context, toEmail, username, orgName, orgLogin string, approved bool) error
	SendContestInvitationEmail(ctx context.Context, toEmail, username, title, body string) error
	SendContestJoinRequestEmail(ctx context.Context, toEmail, moderatorUsername, applicantUsername, contestTitle, orgLogin, contestLogin string) error
	SendContestJoinRequestResolvedEmail(ctx context.Context, toEmail, username, contestTitle, orgLogin, contestLogin string, approved bool) error
}

// Sender delivers a rendered email message.
type Sender interface {
	Send(ctx context.Context, to, subject, textBody, htmlBody string) error
}

type Mailer struct {
	AppBaseURL string
	Sender     Sender
}

func NewEmailService(deliver bool, apiKey, fromEmail, appBaseURL string) EmailService {
	appBaseURL = strings.TrimRight(appBaseURL, "/")
	if !deliver {
		logging.Component("email").Info("email delivery disabled; using log sender")
		return &Mailer{AppBaseURL: appBaseURL, Sender: logSender{}}
	}
	logging.Component("email").Info("initializing Resend email delivery service", "from", fromEmail)
	return &Mailer{
		AppBaseURL: appBaseURL,
		Sender: &resendSender{
			APIKey:    apiKey,
			FromEmail: fromEmail,
			Client:    &http.Client{Timeout: 10 * time.Second},
		},
	}
}

type logSender struct{}

func (logSender) Send(ctx context.Context, to, subject, textBody, _ string) error {
	logging.Component("email").InfoContext(ctx, "[EMAIL MOCK]",
		"to", to,
		"subject", subject,
		"text", textBody,
	)
	return nil
}

type resendSender struct {
	APIKey    string
	FromEmail string
	Client    *http.Client
}

type resendSendRequest struct {
	From    string   `json:"from"`
	To      []string `json:"to"`
	Subject string   `json:"subject"`
	Html    string   `json:"html"`
	Text    string   `json:"text"`
}

func (r *resendSender) Send(ctx context.Context, to, subject, textBody, htmlBody string) error {
	data, err := json.Marshal(resendSendRequest{
		From:    r.FromEmail,
		To:      []string{to},
		Subject: subject,
		Html:    htmlBody,
		Text:    textBody,
	})
	if err != nil {
		return fmt.Errorf("failed to marshal email request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.resend.com/emails", bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("failed to create email request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+r.APIKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := r.Client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send email via Resend: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		respBytes, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("resend API returned error status %d: %s", resp.StatusCode, string(respBytes))
	}
	return nil
}

type emailData struct {
	Username, Link, Body, NewEmail, OrgName, Role, Inviter, Applicant, ContestTitle, Status string
}

func (m *Mailer) tokenLink(path, token string) (string, error) {
	base, err := url.Parse(m.AppBaseURL)
	if err != nil {
		return "", fmt.Errorf("parse application URL: %w", err)
	}
	link := base.JoinPath("auth", path)
	query := link.Query()
	query.Set("token", token)
	link.RawQuery = query.Encode()
	return link.String(), nil
}

//go:embed templates/*.html
var emailFiles embed.FS

func parseEmail(name string) *template.Template {
	return template.Must(template.ParseFS(emailFiles, "templates/layout.html", "templates/"+name))
}

func (m *Mailer) send(ctx context.Context, toEmail, subject, textBody string, tmpl *template.Template, fields emailData) error {
	var body strings.Builder
	if err := tmpl.Execute(&body, fields); err != nil {
		return fmt.Errorf("render %s: %w", tmpl.Name(), err)
	}
	return m.Sender.Send(ctx, toEmail, subject, textBody, body.String())
}

var (
	verificationEmailTemplate            = parseEmail("verification.html")
	passwordResetEmailTemplate           = parseEmail("password_reset.html")
	emailChangeVerificationTemplate      = parseEmail("email_change_verification.html")
	emailChangeAlertTemplate             = parseEmail("email_change_alert.html")
	orgInvitationEmailTemplate           = parseEmail("org_invitation.html")
	orgJoinRequestEmailTemplate          = parseEmail("org_join_request.html")
	orgJoinRequestResolvedEmailTemplate  = parseEmail("org_join_request_resolved.html")
	contestInvitationEmailTemplate       = parseEmail("contest_invitation.html")
	contestJoinRequestEmailTemplate      = parseEmail("contest_join_request.html")
	contestJoinRequestResolvedEmailTmpl  = parseEmail("contest_join_request_resolved.html")
)

func (m *Mailer) SendVerificationEmail(ctx context.Context, toEmail, username, token string) error {
	link, err := m.tokenLink("verify-email", token)
	if err != nil {
		return err
	}
	subject := "Подтверждение регистрации на платформе Gate"
	textBody := fmt.Sprintf("Здравствуйте, %s!\n\nДля подтверждения почты перейдите по ссылке:\n%s\n\nСсылка действительна 24 часа.", username, link)
	return m.send(ctx, toEmail, subject, textBody, verificationEmailTemplate, emailData{Username: username, Link: link})
}

func (m *Mailer) SendPasswordResetEmail(ctx context.Context, toEmail, username, token string) error {
	link, err := m.tokenLink("reset-password", token)
	if err != nil {
		return err
	}
	subject := "Сброс пароля на платформе Gate"
	textBody := fmt.Sprintf("Здравствуйте, %s!\n\nДля сброса пароля перейдите по ссылке:\n%s\n\nСсылка действительна 1 час.", username, link)
	return m.send(ctx, toEmail, subject, textBody, passwordResetEmailTemplate, emailData{Username: username, Link: link})
}

func (m *Mailer) SendEmailChangeVerification(ctx context.Context, toNewEmail, username, token string) error {
	link, err := m.tokenLink("confirm-email-change", token)
	if err != nil {
		return err
	}
	subject := "Подтверждение смены адреса электронной почты на платформе Gate"
	textBody := fmt.Sprintf("Здравствуйте, %s!\n\nДля подтверждения нового email перейдите по ссылке:\n%s\n\nСсылка действительна 24 часа.", username, link)
	return m.send(ctx, toNewEmail, subject, textBody, emailChangeVerificationTemplate, emailData{Username: username, NewEmail: toNewEmail, Link: link})
}

func (m *Mailer) SendEmailChangeAlert(ctx context.Context, toOldEmail, username, newEmail string) error {
	subject := "Уведомление о запросе смены email на платформе Gate"
	textBody := fmt.Sprintf("Здравствуйте, %s!\n\nДля вашей учетной записи был создан запрос на смену email на %s.\nЕсли это были не вы, немедленно смените пароль.", username, newEmail)
	return m.send(ctx, toOldEmail, subject, textBody, emailChangeAlertTemplate, emailData{Username: username, NewEmail: newEmail})
}

func (m *Mailer) SendOrgInvitationEmail(ctx context.Context, toEmail, username, orgName, orgLogin, role, inviterUsername string) error {
	link, err := url.JoinPath(m.AppBaseURL, "notifications")
	if err != nil {
		return fmt.Errorf("build email link: %w", err)
	}
	subject := fmt.Sprintf("Приглашение в организацию %s на платформе Gate", orgName)
	textBody := fmt.Sprintf("Здравствуйте, %s!\n\nПользователь @%s пригласил вас в организацию %s (роль: %s).\nПринять приглашение: %s", username, inviterUsername, orgName, role, link)
	return m.send(ctx, toEmail, subject, textBody, orgInvitationEmailTemplate, emailData{Username: username, Inviter: inviterUsername, OrgName: orgName, Role: role, Link: link})
}

func (m *Mailer) SendOrgJoinRequestEmail(ctx context.Context, toEmail, adminUsername, applicantUsername, orgName, orgLogin string) error {
	link, err := url.JoinPath(m.AppBaseURL, url.PathEscape(orgLogin), "settings", "members")
	if err != nil {
		return fmt.Errorf("build email link: %w", err)
	}
	subject := fmt.Sprintf("Новая заявка на вступление в организацию %s", orgName)
	textBody := fmt.Sprintf("Здравствуйте, %s!\n\nПользователь @%s подал заявку на вступление в организацию %s.\nРассмотреть заявку: %s", adminUsername, applicantUsername, orgName, link)
	return m.send(ctx, toEmail, subject, textBody, orgJoinRequestEmailTemplate, emailData{Username: adminUsername, Applicant: applicantUsername, OrgName: orgName, Link: link})
}

func (m *Mailer) SendOrgJoinRequestResolvedEmail(ctx context.Context, toEmail, username, orgName, orgLogin string, approved bool) error {
	link, err := url.JoinPath(m.AppBaseURL, url.PathEscape(orgLogin))
	if err != nil {
		return fmt.Errorf("build email link: %w", err)
	}
	statusText := "одобрена"
	if !approved {
		statusText = "отклонена"
	}
	subject := fmt.Sprintf("Ваша заявка в организацию %s %s", orgName, statusText)
	textBody := fmt.Sprintf("Здравствуйте, %s!\n\nВаша заявка на вступление в организацию %s была %s.\nСтраница организации: %s", username, orgName, statusText, link)
	return m.send(ctx, toEmail, subject, textBody, orgJoinRequestResolvedEmailTemplate, emailData{Username: username, OrgName: orgName, Status: statusText, Link: link})
}

func (m *Mailer) SendContestInvitationEmail(ctx context.Context, toEmail, username, title, body string) error {
	link, err := url.JoinPath(m.AppBaseURL, "notifications")
	if err != nil {
		return fmt.Errorf("build email link: %w", err)
	}
	textBody := fmt.Sprintf("Здравствуйте, %s!\n\n%s.\nПринять или отклонить приглашение: %s", username, body, link)
	return m.send(ctx, toEmail, title, textBody, contestInvitationEmailTemplate, emailData{Username: username, Body: body, Link: link})
}

func (m *Mailer) SendContestJoinRequestEmail(ctx context.Context, toEmail, moderatorUsername, applicantUsername, contestTitle, orgLogin, contestLogin string) error {
	link, err := url.JoinPath(m.AppBaseURL, url.PathEscape(orgLogin), url.PathEscape(contestLogin))
	if err != nil {
		return fmt.Errorf("build email link: %w", err)
	}
	subject := fmt.Sprintf("Новая заявка на участие в контесте %s", contestTitle)
	textBody := fmt.Sprintf("Здравствуйте, %s!\n\nПользователь @%s запросил доступ к контесту %s.\nСсылка: %s", moderatorUsername, applicantUsername, contestTitle, link)
	return m.send(ctx, toEmail, subject, textBody, contestJoinRequestEmailTemplate, emailData{Username: moderatorUsername, Applicant: applicantUsername, ContestTitle: contestTitle, Link: link})
}

func (m *Mailer) SendContestJoinRequestResolvedEmail(ctx context.Context, toEmail, username, contestTitle, orgLogin, contestLogin string, approved bool) error {
	link, err := url.JoinPath(m.AppBaseURL, url.PathEscape(orgLogin), url.PathEscape(contestLogin))
	if err != nil {
		return fmt.Errorf("build email link: %w", err)
	}
	statusText := "одобрена"
	if !approved {
		statusText = "отклонена"
	}
	subject := fmt.Sprintf("Ваша заявка на контест %s %s", contestTitle, statusText)
	textBody := fmt.Sprintf("Здравствуйте, %s!\n\nВаша заявка на участие в контесте %s была %s.\nСсылка: %s", username, contestTitle, statusText, link)
	return m.send(ctx, toEmail, subject, textBody, contestJoinRequestResolvedEmailTmpl, emailData{Username: username, ContestTitle: contestTitle, Status: statusText, Link: link})
}
