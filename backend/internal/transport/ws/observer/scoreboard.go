package observer

import (
	"uuid"

	observerv1 "github.com/brawler2011/gate/backend/contracts/observer/v1"
	"github.com/brawler2011/gate/backend/pkg/logging"
)

func scoreboardInvalidatedFrame(contestID uuid.UUID) ([]byte, error) {
	return marshalEvent(&observerv1.ScoreboardUpdatedMessage{
		EventType: observerv1.ScoreboardUpdatedMessageEventTypeScoreboardUpdated,
		Payload:   observerv1.MessageScoreboardUpdated{ContestID: contestID},
	})
}

func (h *Hub) notifyScoreboard(contestID uuid.UUID) {
	frame, err := scoreboardInvalidatedFrame(contestID)
	if err != nil {
		logging.Component("ws").Warn("marshal scoreboard signal", "contest", contestID, "error", err)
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
