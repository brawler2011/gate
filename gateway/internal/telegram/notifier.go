package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"
)

type Notifier interface {
	Notify(ctx context.Context, text string) error
}

type Client struct {
	botToken   string
	chatID     string
	baseURL    string
	httpClient *http.Client
}

func New(botToken, chatID string) *Client {
	return &Client{
		botToken: botToken,
		chatID:   chatID,
		baseURL:  "https://api.telegram.org",
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

func (c *Client) WithBaseURL(url string) *Client {
	c.baseURL = url
	return c
}

func (c *Client) Enabled() bool {
	return c != nil && c.botToken != "" && c.chatID != ""
}

func (c *Client) Notify(ctx context.Context, text string) error {
	if !c.Enabled() {
		slog.WarnContext(ctx, "telegram_alert_logged_only", "text", text)
		return nil
	}
	if len(text) > 3900 {
		text = text[:3900] + "\n…(truncated)"
	}
	body, err := json.Marshal(map[string]any{
		"chat_id":                  c.chatID,
		"text":                     text,
		"disable_web_page_preview": true,
	})
	if err != nil {
		return err
	}
	endpoint := fmt.Sprintf("%s/bot%s/sendMessage", c.baseURL, c.botToken)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("telegram sendMessage: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return fmt.Errorf("telegram sendMessage status %d: %s", resp.StatusCode, string(raw))
	}
	return nil
}
