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

func NewEmailService(deliver bool, apiKey, fromEmail, appBaseURL string) EmailService {
	appBaseURL = strings.TrimRight(appBaseURL, "/")
	if !deliver {
		logging.Component("email").Info("email delivery disabled; using LogEmailService")
		return &LogEmailService{AppBaseURL: appBaseURL}
	}
	logging.Component("email").Info("initializing Resend email delivery service", "from", fromEmail)
	return &ResendEmailService{
		APIKey:     apiKey,
		FromEmail:  fromEmail,
		AppBaseURL: appBaseURL,
		Client:     &http.Client{Timeout: 10 * time.Second},
	}
}

type LogEmailService struct {
	AppBaseURL string
}

func (s *LogEmailService) SendVerificationEmail(ctx context.Context, toEmail, username, token string) error {
	link := fmt.Sprintf("%s/auth/verify-email?token=%s", s.AppBaseURL, token)
	logging.Component("email").InfoContext(ctx, "[EMAIL MOCK] Verification email",
		"to", toEmail,
		"username", username,
		"link", link,
	)
	return nil
}

func (s *LogEmailService) SendPasswordResetEmail(ctx context.Context, toEmail, username, token string) error {
	link := fmt.Sprintf("%s/auth/reset-password?token=%s", s.AppBaseURL, token)
	logging.Component("email").InfoContext(ctx, "[EMAIL MOCK] Password reset email",
		"to", toEmail,
		"username", username,
		"link", link,
	)
	return nil
}

func (s *LogEmailService) SendEmailChangeVerification(ctx context.Context, toNewEmail, username, token string) error {
	link := fmt.Sprintf("%s/auth/confirm-email-change?token=%s", s.AppBaseURL, token)
	logging.Component("email").InfoContext(ctx, "[EMAIL MOCK] Email change verification",
		"to", toNewEmail,
		"username", username,
		"link", link,
	)
	return nil
}

func (s *LogEmailService) SendEmailChangeAlert(ctx context.Context, toOldEmail, username, newEmail string) error {
	logging.Component("email").InfoContext(ctx, "[EMAIL MOCK] Email change security alert",
		"to", toOldEmail,
		"username", username,
		"new_email", newEmail,
	)
	return nil
}

func (s *LogEmailService) SendOrgInvitationEmail(ctx context.Context, toEmail, username, orgName, orgLogin, role, inviterUsername string) error {
	link := fmt.Sprintf("%s/notifications", s.AppBaseURL)
	logging.Component("email").InfoContext(ctx, "[EMAIL MOCK] Org invitation email",
		"to", toEmail,
		"username", username,
		"org_name", orgName,
		"org_login", orgLogin,
		"role", role,
		"inviter", inviterUsername,
		"link", link,
	)
	return nil
}

func (s *LogEmailService) SendOrgJoinRequestEmail(ctx context.Context, toEmail, adminUsername, applicantUsername, orgName, orgLogin string) error {
	link := fmt.Sprintf("%s/%s/settings/members", s.AppBaseURL, orgLogin)
	logging.Component("email").InfoContext(ctx, "[EMAIL MOCK] Org join request email",
		"to", toEmail,
		"admin", adminUsername,
		"applicant", applicantUsername,
		"org_name", orgName,
		"org_login", orgLogin,
		"link", link,
	)
	return nil
}

func (s *LogEmailService) SendOrgJoinRequestResolvedEmail(ctx context.Context, toEmail, username, orgName, orgLogin string, approved bool) error {
	link := fmt.Sprintf("%s/%s", s.AppBaseURL, orgLogin)
	logging.Component("email").InfoContext(ctx, "[EMAIL MOCK] Org join request resolved email",
		"to", toEmail,
		"username", username,
		"org_name", orgName,
		"org_login", orgLogin,
		"approved", approved,
		"link", link,
	)
	return nil
}

func (s *LogEmailService) SendContestInvitationEmail(ctx context.Context, toEmail, username, title, body string) error {
	logging.Component("email").InfoContext(ctx, "[EMAIL MOCK] Contest invitation email",
		"to", toEmail, "username", username, "subject", title, "body", body,
		"link", s.AppBaseURL+"/notifications",
	)
	return nil
}

func (s *LogEmailService) SendContestJoinRequestEmail(ctx context.Context, toEmail, moderatorUsername, applicantUsername, contestTitle, orgLogin, contestLogin string) error {
	link := fmt.Sprintf("%s/%s/%s", s.AppBaseURL, orgLogin, contestLogin)
	logging.Component("email").InfoContext(ctx, "[EMAIL MOCK] Contest join request email",
		"to", toEmail,
		"moderator", moderatorUsername,
		"applicant", applicantUsername,
		"contest", contestTitle,
		"org_login", orgLogin,
		"contest_login", contestLogin,
		"link", link,
	)
	return nil
}

func (s *LogEmailService) SendContestJoinRequestResolvedEmail(ctx context.Context, toEmail, username, contestTitle, orgLogin, contestLogin string, approved bool) error {
	link := fmt.Sprintf("%s/%s/%s", s.AppBaseURL, orgLogin, contestLogin)
	logging.Component("email").InfoContext(ctx, "[EMAIL MOCK] Contest join request resolved email",
		"to", toEmail,
		"username", username,
		"contest", contestTitle,
		"org_login", orgLogin,
		"contest_login", contestLogin,
		"approved", approved,
		"link", link,
	)
	return nil
}

type ResendEmailService struct {
	APIKey     string
	FromEmail  string
	AppBaseURL string
	Client     *http.Client
}

type resendSendRequest struct {
	From    string   `json:"from"`
	To      []string `json:"to"`
	Subject string   `json:"subject"`
	Html    string   `json:"html"`
	Text    string   `json:"text"`
}

type emailData struct {
	Username, Link, Body, NewEmail, OrgName, Role, Inviter, Applicant, ContestTitle, Status string
}

func (s *ResendEmailService) tokenLink(path, token string) (string, error) {
	base, err := url.Parse(s.AppBaseURL)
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

func (s *ResendEmailService) send(ctx context.Context, toEmail, subject, textBody string, tmpl *template.Template, fields emailData) error {
	var body strings.Builder
	if err := tmpl.Execute(&body, fields); err != nil {
		return fmt.Errorf("render %s: %w", tmpl.Name(), err)
	}

	reqBody := resendSendRequest{
		From:    s.FromEmail,
		To:      []string{toEmail},
		Subject: subject,
		Html:    body.String(),
		Text:    textBody,
	}

	data, err := json.Marshal(reqBody)
	if err != nil {
		return fmt.Errorf("failed to marshal email request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.resend.com/emails", bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("failed to create email request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+s.APIKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.Client.Do(req)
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

var verificationEmailTemplate = parseEmail("verification.html")

func (s *ResendEmailService) SendVerificationEmail(ctx context.Context, toEmail, username, token string) error {
	link, err := s.tokenLink("verify-email", token)
	if err != nil {
		return err
	}
	subject := "Подтверждение регистрации на платформе Gate"
	textBody := fmt.Sprintf("Здравствуйте, %s!\n\nДля подтверждения почты перейдите по ссылке:\n%s\n\nСсылка действительна 24 часа.", username, link)

	return s.send(ctx, toEmail, subject, textBody, verificationEmailTemplate, emailData{Username: username, Link: link})
}

var passwordResetEmailTemplate = parseEmail("password_reset.html")

func (s *ResendEmailService) SendPasswordResetEmail(ctx context.Context, toEmail, username, token string) error {
	link, err := s.tokenLink("reset-password", token)
	if err != nil {
		return err
	}
	subject := "Сброс пароля на платформе Gate"
	textBody := fmt.Sprintf("Здравствуйте, %s!\n\nДля сброса пароля перейдите по ссылке:\n%s\n\nСсылка действительна 1 час.", username, link)

	return s.send(ctx, toEmail, subject, textBody, passwordResetEmailTemplate, emailData{Username: username, Link: link})
}

var emailChangeVerificationTemplate = parseEmail("email_change_verification.html")

func (s *ResendEmailService) SendEmailChangeVerification(ctx context.Context, toNewEmail, username, token string) error {
	link, err := s.tokenLink("confirm-email-change", token)
	if err != nil {
		return err
	}
	subject := "Подтверждение смены адреса электронной почты на платформе Gate"
	textBody := fmt.Sprintf("Здравствуйте, %s!\n\nДля подтверждения нового email перейдите по ссылке:\n%s\n\nСсылка действительна 24 часа.", username, link)

	return s.send(ctx, toNewEmail, subject, textBody, emailChangeVerificationTemplate, emailData{Username: username, NewEmail: toNewEmail, Link: link})
}

var emailChangeAlertTemplate = parseEmail("email_change_alert.html")

func (s *ResendEmailService) SendEmailChangeAlert(ctx context.Context, toOldEmail, username, newEmail string) error {
	subject := "Уведомление о запросе смены email на платформе Gate"
	textBody := fmt.Sprintf("Здравствуйте, %s!\n\nДля вашей учетной записи был создан запрос на смену email на %s.\nЕсли это были не вы, немедленно смените пароль.", username, newEmail)

	return s.send(ctx, toOldEmail, subject, textBody, emailChangeAlertTemplate, emailData{Username: username, NewEmail: newEmail})
}

var orgInvitationEmailTemplate = parseEmail("org_invitation.html")

func (s *ResendEmailService) SendOrgInvitationEmail(ctx context.Context, toEmail, username, orgName, orgLogin, role, inviterUsername string) error {
	link, err := url.JoinPath(s.AppBaseURL, "notifications")
	if err != nil {
		return fmt.Errorf("build email link: %w", err)
	}
	subject := fmt.Sprintf("Приглашение в организацию %s на платформе Gate", orgName)
	textBody := fmt.Sprintf("Здравствуйте, %s!\n\nПользователь @%s пригласил вас в организацию %s (роль: %s).\nПринять приглашение: %s", username, inviterUsername, orgName, role, link)

	return s.send(ctx, toEmail, subject, textBody, orgInvitationEmailTemplate, emailData{Username: username, Inviter: inviterUsername, OrgName: orgName, Role: role, Link: link})
}

var orgJoinRequestEmailTemplate = parseEmail("org_join_request.html")

func (s *ResendEmailService) SendOrgJoinRequestEmail(ctx context.Context, toEmail, adminUsername, applicantUsername, orgName, orgLogin string) error {
	link, err := url.JoinPath(s.AppBaseURL, url.PathEscape(orgLogin), "settings", "members")
	if err != nil {
		return fmt.Errorf("build email link: %w", err)
	}
	subject := fmt.Sprintf("Новая заявка на вступление в организацию %s", orgName)
	textBody := fmt.Sprintf("Здравствуйте, %s!\n\nПользователь @%s подал заявку на вступление в организацию %s.\nРассмотреть заявку: %s", adminUsername, applicantUsername, orgName, link)

	return s.send(ctx, toEmail, subject, textBody, orgJoinRequestEmailTemplate, emailData{Username: adminUsername, Applicant: applicantUsername, OrgName: orgName, Link: link})
}

var orgJoinRequestResolvedEmailTemplate = parseEmail("org_join_request_resolved.html")

func (s *ResendEmailService) SendOrgJoinRequestResolvedEmail(ctx context.Context, toEmail, username, orgName, orgLogin string, approved bool) error {
	link, err := url.JoinPath(s.AppBaseURL, url.PathEscape(orgLogin))
	if err != nil {
		return fmt.Errorf("build email link: %w", err)
	}
	statusText := "одобрена"
	if !approved {
		statusText = "отклонена"
	}
	subject := fmt.Sprintf("Ваша заявка в организацию %s %s", orgName, statusText)
	textBody := fmt.Sprintf("Здравствуйте, %s!\n\nВаша заявка на вступление в организацию %s была %s.\nСтраница организации: %s", username, orgName, statusText, link)

	return s.send(ctx, toEmail, subject, textBody, orgJoinRequestResolvedEmailTemplate, emailData{Username: username, OrgName: orgName, Status: statusText, Link: link})
}

var contestInvitationEmailTemplate = parseEmail("contest_invitation.html")

func (s *ResendEmailService) SendContestInvitationEmail(ctx context.Context, toEmail, username, title, body string) error {
	link, err := url.JoinPath(s.AppBaseURL, "notifications")
	if err != nil {
		return fmt.Errorf("build email link: %w", err)
	}
	textBody := fmt.Sprintf("Здравствуйте, %s!\n\n%s.\nПринять или отклонить приглашение: %s", username, body, link)

	return s.send(ctx, toEmail, title, textBody, contestInvitationEmailTemplate, emailData{Username: username, Body: body, Link: link})
}

var contestJoinRequestEmailTemplate = parseEmail("contest_join_request.html")

func (s *ResendEmailService) SendContestJoinRequestEmail(ctx context.Context, toEmail, moderatorUsername, applicantUsername, contestTitle, orgLogin, contestLogin string) error {
	link, err := url.JoinPath(s.AppBaseURL, url.PathEscape(orgLogin), url.PathEscape(contestLogin))
	if err != nil {
		return fmt.Errorf("build email link: %w", err)
	}
	subject := fmt.Sprintf("Новая заявка на участие в контесте %s", contestTitle)
	textBody := fmt.Sprintf("Здравствуйте, %s!\n\nПользователь @%s запросил доступ к контесту %s.\nСсылка: %s", moderatorUsername, applicantUsername, contestTitle, link)

	return s.send(ctx, toEmail, subject, textBody, contestJoinRequestEmailTemplate, emailData{Username: moderatorUsername, Applicant: applicantUsername, ContestTitle: contestTitle, Link: link})
}

var contestJoinRequestResolvedEmailTemplate = parseEmail("contest_join_request_resolved.html")

func (s *ResendEmailService) SendContestJoinRequestResolvedEmail(ctx context.Context, toEmail, username, contestTitle, orgLogin, contestLogin string, approved bool) error {
	link, err := url.JoinPath(s.AppBaseURL, url.PathEscape(orgLogin), url.PathEscape(contestLogin))
	if err != nil {
		return fmt.Errorf("build email link: %w", err)
	}
	statusText := "одобрена"
	if !approved {
		statusText = "отклонена"
	}
	subject := fmt.Sprintf("Ваша заявка на контест %s %s", contestTitle, statusText)
	textBody := fmt.Sprintf("Здравствуйте, %s!\n\nВаша заявка на участие в контесте %s была %s.\nСсылка: %s", username, contestTitle, statusText, link)

	return s.send(ctx, toEmail, subject, textBody, contestJoinRequestResolvedEmailTemplate, emailData{Username: username, ContestTitle: contestTitle, Status: statusText, Link: link})
}
