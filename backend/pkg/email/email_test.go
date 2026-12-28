package email

import (
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestResendEmails(t *testing.T) {
	var msg resendSendRequest
	s := &Mailer{
		AppBaseURL: "https://gate.test/base/",
		Sender: &resendSender{
			Client: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				defer r.Body.Close()
				if err := json.NewDecoder(r.Body).Decode(&msg); err != nil {
					return nil, fmt.Errorf("decode email: %w", err)
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(""))}, nil
			})},
		},
	}
	ctx := t.Context()
	const to = "user@example.org"
	const name = "<Иван & Оля>"
	const queryValue = "a+b &c=#?"
	const query = "?token=a%2Bb+%26c%3D%23%3F"
	check := func(err error, path string, fields ...string) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		for _, field := range append(fields, name) {
			if strings.Contains(msg.Html, field) || !strings.Contains(html.UnescapeString(msg.Html), field) {
				t.Errorf("incorrect HTML escaping for %q in %s", field, msg.Html)
			}
		}
		if !strings.Contains(msg.Text, name) {
			t.Errorf("plain text lost name: %s", msg.Text)
		}
		if path != "" {
			link := "https://gate.test/base/" + path
			body := html.UnescapeString(msg.Html)
			if !strings.Contains(body, `href="`+link+`"`) || !strings.Contains(msg.Text, link) {
				t.Errorf("expected link %q in HTML and text: %+v", link, msg)
			}
			if strings.HasPrefix(path, "auth/") && !strings.Contains(body, "<code>"+link+"</code>") {
				t.Errorf("incorrect copyable link in %s", body)
			}
		}
		msg = resendSendRequest{}
	}
	check(s.SendVerificationEmail(ctx, to, name, queryValue), "auth/verify-email"+query)
	check(s.SendPasswordResetEmail(ctx, to, name, queryValue), "auth/reset-password"+query)
	check(s.SendEmailChangeVerification(ctx, "a&b@example.org", name, queryValue), "auth/confirm-email-change"+query, "a&b@example.org")
	check(s.SendEmailChangeAlert(ctx, to, name, "a&b@example.org"), "", "a&b@example.org")
	check(s.SendOrgInvitationEmail(ctx, to, name, "<org>", "org", "<role>", "<inviter>"), "notifications", "<org>", "<role>", "<inviter>")
	check(s.SendOrgJoinRequestEmail(ctx, to, name, "<applicant>", "<org>", "a/b"), "a%2Fb/settings/members", "<applicant>", "<org>")
	check(s.SendOrgJoinRequestResolvedEmail(ctx, to, name, "<org>", "a/b", true), "a%2Fb", "<org>")
	check(s.SendContestJoinRequestEmail(ctx, to, name, "<applicant>", "<contest>", "a/b", "x?#"), "a%2Fb/x%3F%23", "<applicant>", "<contest>")
	check(s.SendContestJoinRequestResolvedEmail(ctx, to, name, "<contest>", "a/b", "x?#", false), "a%2Fb/x%3F%23", "<contest>")
}
