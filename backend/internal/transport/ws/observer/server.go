package observer

import (
	"fmt"
	"log/slog"
	"net/http"
	"time"
	"uuid"

	"github.com/brawler2011/gate/backend/internal/access"
	submissionsmodel "github.com/brawler2011/gate/backend/internal/submissions/model"
	"github.com/brawler2011/gate/backend/pkg"
	"github.com/gorilla/websocket"
)

const timeToClose = time.Second * 1

type Observer struct {
	watches     *watchRegistry
	upgrader    *websocket.Upgrader
	handler     http.Handler
	hub         *Hub
	contestsHub *ContestsHub
	importsHub  *ImportsHub
	imports     ImportReader
	sessions    SessionValidator
	access      access.Loader
}

func NewObserver(hub *Hub, contestsHub *ContestsHub, importsHub *ImportsHub, middleware func(http.Handler) http.Handler, sessions SessionValidator, loader access.Loader, imports ImportReader) *Observer {
	mux := http.NewServeMux()

	observer := &Observer{
		watches:     newRegistry(),
		upgrader:    &websocket.Upgrader{},
		hub:         hub,
		contestsHub: contestsHub,
		importsHub:  importsHub,
		imports:     imports,
		sessions:    sessions,
		access:      loader,
	}
	mux.HandleFunc("/ws/submissions", observer.HandleSubmissions)
	mux.HandleFunc("/ws/contests", observer.HandleContests)
	mux.HandleFunc("/ws/imports", observer.HandleImports)
	observer.handler = middleware(mux)

	return observer
}

func (s *Observer) Handler() http.Handler {
	return s.handler
}

type ContestFilter struct {
	audience  access.ContestAudience
	owner     *uuid.UUID
	ContestId uuid.UUID
}

type SubmissionsFilter struct {
	audience  access.ContestAudience
	owner     *uuid.UUID
	board     scoreboardConfig
	ContestId *uuid.UUID
	UserId    *uuid.UUID
	ProblemId *uuid.UUID
	Language  *string
}

func metaMatches(meta *submissionsmodel.SubmissionEventMeta, filter *SubmissionsFilter) bool {
	if filter.ContestId != nil && (meta.ContestId == nil || *meta.ContestId != *filter.ContestId) {
		return false
	}
	if filter.UserId != nil && (meta.UserId == nil || *meta.UserId != *filter.UserId) {
		return false
	}
	if filter.ProblemId != nil && (meta.ProblemId == nil || *meta.ProblemId != *filter.ProblemId) {
		return false
	}
	if filter.Language != nil && meta.Language != *filter.Language {
		return false
	}
	return true
}

func (f *SubmissionsFilter) Matches(event *WrappedEvent) bool {
	if event.boardOnly {
		return f.ContestId != nil && *f.ContestId == *event.submissionMeta.ContestId
	}
	return event.submissionMeta != nil && metaMatches(event.submissionMeta, f)
}

func parseUUIDQueryParam(values []string, name string) (uuid.UUID, error) {
	if len(values) != 1 {
		return uuid.Nil(), fmt.Errorf("invalid %s", name)
	}
	id, err := uuid.Parse(values[0])
	if err != nil || id == uuid.Nil() {
		return uuid.Nil(), fmt.Errorf("invalid %s", name)
	}
	return id, nil
}

func parseSubmissionsFilter(r *http.Request) (*SubmissionsFilter, error) {
	filter := &SubmissionsFilter{}
	q := r.URL.Query()
	for key, target := range map[string]**uuid.UUID{"contestId": &filter.ContestId, "userId": &filter.UserId, "problemId": &filter.ProblemId} {
		if values, ok := q[key]; ok {
			id, err := parseUUIDQueryParam(values, key)
			if err != nil {
				return nil, err
			}
			*target = &id
		}
	}
	if values, ok := q["language"]; ok {
		if len(values) != 1 || values[0] == "" {
			return nil, fmt.Errorf("invalid language")
		}
		filter.Language = &values[0]
	}
	return filter, nil
}

func parseContestFilter(r *http.Request) (*ContestFilter, error) {
	q := r.URL.Query()
	values, ok := q["contestId"]
	if !ok {
		return nil, fmt.Errorf("missing contestId")
	}
	id, err := parseUUIDQueryParam(values, "contestId")
	if err != nil {
		return nil, err
	}
	for key := range q {
		if key != "contestId" {
			return nil, fmt.Errorf("unexpected parameter %s", key)
		}
	}
	return &ContestFilter{ContestId: id}, nil
}

func (s *Observer) HandleSubmissions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	filter, err := parseSubmissionsFilter(r)
	if err != nil {
		subscriptionError(w, r, pkg.Wrap(pkg.ErrInvalid, err, "invalid filter"))
		return
	}
	grant, release := s.watch(ctx, filter.ContestId)
	defer release()
	err = s.admitSubmissions(ctx, filter, grant)
	if err != nil {
		subscriptionError(w, r, err)
		return
	}
	sub := s.hub.subscribe(filter)
	s.hub.trackScoreboard(filter)
	defer s.hub.releaseScoreboard(filter.ContestId)
	s.serve(w, r, sub.subscription, grant)
}

func (s *Observer) HandleContests(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	filter, err := parseContestFilter(r)
	if err != nil {
		subscriptionError(w, r, pkg.Wrap(pkg.ErrInvalid, err, "invalid filter"))
		return
	}
	grant, release := s.watch(ctx, &filter.ContestId)
	defer release()
	err = s.admitContest(ctx, filter, grant)
	if err != nil {
		subscriptionError(w, r, err)
		return
	}
	sub := s.contestsHub.subscribe(filter)
	s.serve(w, r, sub.subscription, grant)
}

func (s *Observer) serve(w http.ResponseWriter, r *http.Request, sub *subscription, g *grant) {
	conn, err := s.upgrader.Upgrade(w, r, http.Header{"X-Request-ID": w.Header().Values("X-Request-ID")})
	if err != nil {
		sub.close("upgrade failed", err)
		slog.WarnContext(r.Context(), "upgrade websocket", "error", err)
		return
	}
	sub.attach(conn)
	sub.run(g)
}
