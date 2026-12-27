package telegram

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/brawler2011/gate/gateway/internal/store"
)

// Bot polls Telegram getUpdates and handles operational commands from the configured chat_id.
type Bot struct {
	client *Client
	store  *store.Store
	wakeCh chan<- struct{}
}

func NewBot(client *Client, st *store.Store, wakeCh chan<- struct{}) *Bot {
	return &Bot{client: client, store: st, wakeCh: wakeCh}
}

type tgUpdatesResponse struct {
	OK     bool       `json:"ok"`
	Result []tgUpdate `json:"result"`
}

type tgUpdate struct {
	UpdateID int64 `json:"update_id"`
	Message  *struct {
		Chat struct {
			ID int64 `json:"id"`
		} `json:"chat"`
		Text string `json:"text"`
	} `json:"message"`
}

func (b *Bot) Run(ctx context.Context) {
	if !b.client.Enabled() {
		return
	}
	pollClient := &http.Client{Timeout: 35 * time.Second}
	var offset int64
	for {
		if ctx.Err() != nil {
			return
		}
		endpoint := fmt.Sprintf("%s/bot%s/getUpdates?timeout=25&offset=%d", b.client.baseURL, b.client.botToken, offset)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return
		}
		resp, err := pollClient.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			slog.WarnContext(ctx, "telegram_poll_failed", "err", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(5 * time.Second):
			}
			continue
		}
		var updates tgUpdatesResponse
		decodeErr := json.NewDecoder(resp.Body).Decode(&updates)
		_ = resp.Body.Close()
		if decodeErr != nil || !updates.OK {
			select {
			case <-ctx.Done():
				return
			case <-time.After(3 * time.Second):
			}
			continue
		}
		for _, u := range updates.Result {
			if u.UpdateID >= offset {
				offset = u.UpdateID + 1
			}
			if u.Message == nil {
				continue
			}
			if strconv.FormatInt(u.Message.Chat.ID, 10) != b.client.chatID {
				continue
			}
			if reply := b.HandleCommand(ctx, u.Message.Text); reply != "" {
				_ = b.client.Notify(ctx, reply)
			}
		}
	}
}

// HandleCommand executes a single bot command and returns the text reply.
func (b *Bot) HandleCommand(ctx context.Context, text string) string {
	fields := strings.Fields(strings.TrimSpace(text))
	if len(fields) == 0 || !strings.HasPrefix(fields[0], "/") {
		return ""
	}
	cmd := strings.Split(fields[0], "@")[0]
	switch cmd {
	case "/status":
		sum, err := b.store.Summary(ctx, 5)
		if err != nil {
			return "status error: " + err.Error()
		}
		var out strings.Builder
		fmt.Fprintf(&out, "Gateway status (total %d):\n- delivered: %d\n- pending: %d\n- needs_mapping: %d\n- failed: %d",
			sum.TotalEvents,
			sum.Counts[store.StatusDelivered],
			sum.Counts[store.StatusPending],
			sum.Counts[store.StatusNeedsMapping],
			sum.Counts[store.StatusFailed],
		)
		if len(sum.RecentErrors) > 0 {
			out.WriteString("\n\nRecent errors:")
			for _, e := range sum.RecentErrors {
				fmt.Fprintf(&out, "\n- old#%s [%s]: %s", e.OldSubmissionID, e.Status, e.LastError)
			}
		}
		return out.String()

	case "/replay":
		n, err := b.store.Replay(ctx, nil)
		if err != nil {
			return "replay error: " + err.Error()
		}
		b.wake()
		return fmt.Sprintf("Re-queued %d event(s) for immediate delivery.", n)

	case "/map":
		return b.handleMap(ctx, fields[1:])

	case "/help", "/start":
		return "Commands:\n/status — queue & error summary\n/replay — retry failed & needs_mapping events\n/map problem <old_contest>/<old_problem> <new_uuid>\n/map user <old_user_id> <new_uuid>"

	default:
		return ""
	}
}

func (b *Bot) handleMap(ctx context.Context, args []string) string {
	if len(args) < 3 {
		return "Usage:\n/map problem <old_contest>/<old_problem> <new_uuid>\n/map user <old_user_id> <new_uuid>"
	}
	kind, key, newUUID := args[0], args[1], args[2]
	switch kind {
	case "problem":
		parts := strings.SplitN(key, "/", 2)
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			return "Expected <old_contest>/<old_problem>, e.g. /map problem 1/42 <uuid>"
		}
		if err := b.store.SaveProblemMapping(ctx, parts[0], parts[1], newUUID, ""); err != nil {
			return "save problem mapping error: " + err.Error()
		}
		n, _ := b.store.Replay(ctx, []store.Status{store.StatusNeedsMapping})
		b.wake()
		return fmt.Sprintf("Mapped problem %s/%s -> %s. Re-queued %d waiting event(s).", parts[0], parts[1], newUUID, n)

	case "user":
		if err := b.store.SaveUserMapping(ctx, store.UserMappingRecord{OldUserID: key, NewUserID: newUUID}); err != nil {
			return "save user mapping error: " + err.Error()
		}
		n, _ := b.store.Replay(ctx, []store.Status{store.StatusNeedsMapping})
		b.wake()
		return fmt.Sprintf("Mapped user %s -> %s. Re-queued %d waiting event(s).", key, newUUID, n)

	default:
		return "Unknown target " + kind + " (expected problem or user)"
	}
}

func (b *Bot) wake() {
	if b.wakeCh == nil {
		return
	}
	select {
	case b.wakeCh <- struct{}{}:
	default:
	}
}
