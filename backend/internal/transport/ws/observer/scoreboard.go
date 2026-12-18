package observer

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"uuid"

	observerv1 "github.com/brawler2011/gate/backend/contracts/observer/v1"
)

func scoreboardInvalidatedFrame(contestID uuid.UUID) ([]byte, error) {
	msg := observerv1.ScoreboardUpdatedMessage{
		EventType: new(observerv1.ScoreboardUpdatedMessageEventType),
		Payload:   &observerv1.MessageScoreboardUpdated{ContestId: contestID},
	}
	data, err := json.Marshal(msg)
	if err != nil {
		return nil, fmt.Errorf("marshal scoreboard signal: %w", err)
	}
	return data, nil
}

func (h *Hub) notifyScoreboard(contestID uuid.UUID) {
	frame, err := scoreboardInvalidatedFrame(contestID)
	if err != nil {
		slog.Warn("marshal scoreboard signal", "contest", contestID, "error", err)
		return
	}
	h.mu.RLock()
	var recipients []*Subscriber
	for _, sub := range h.subscribers {
		if sub.filter.ContestId != nil && *sub.filter.ContestId == contestID {
			recipients = append(recipients, sub)
		}
	}
	h.mu.RUnlock()
	out := &frames{scoreboard: frame}
	for _, sub := range recipients {
		if !sub.enqueue(out) {
			sub.close("event queue overflow", nil)
		}
	}
}
