package observer

import (
	"encoding/json"
	"fmt"
	"uuid"

	observerv1 "github.com/brawler2011/gate/backend/contracts/observer/v1"
	contestsmodel "github.com/brawler2011/gate/backend/internal/contests/model"
	"github.com/brawler2011/gate/backend/internal/submissions"
	submissionsmodel "github.com/brawler2011/gate/backend/internal/submissions/model"
)

func strPtrIfNotEmpty(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}

func adminSubmission(eventType string, event any) ([]byte, error) {
	return projectSubmission(eventType, event, submissions.SubmissionVisibility{Source: true, Results: contestsmodel.FeedbackFull})
}

func projectSubmission(eventType string, event any, view submissions.SubmissionVisibility) ([]byte, error) {
	var msg observerv1.SubmissionsMessage
	switch e := event.(type) {
	case *submissionsmodel.SubmissionCreatedEvent:
		if view.Hidden() {
			msg = observerv1.SubmissionCreatedHiddenMessage{
				EventType: new(observerv1.SubmissionCreatedHiddenMessageEventType),
				Payload:   hiddenSubmission(e.Id, e.SubmissionEventMeta),
			}
		} else {
			msg = observerv1.SubmissionCreatedMessage{
				EventType: new(observerv1.SubmissionCreatedMessageEventType),
				Payload:   new(submissionCreatedDTO(*e, view)),
			}
		}
	case *submissionsmodel.SubmissionProgressEvent:
		if view.Hidden() {
			return nil, nil
		}
		payload := new(progressDTO(*e))
		switch eventType {
		case submissionsmodel.SubmissionEventQueued:
			msg = observerv1.SubmissionQueuedMessage{EventType: new(observerv1.SubmissionQueuedMessageEventType), Payload: payload}
		case submissionsmodel.SubmissionEventCompilingStarted:
			msg = observerv1.SubmissionCompilingStartedMessage{EventType: new(observerv1.SubmissionCompilingStartedMessageEventType), Payload: payload}
		case submissionsmodel.SubmissionEventTestingStarted:
			msg = observerv1.SubmissionTestingStartedMessage{EventType: new(observerv1.SubmissionTestingStartedMessageEventType), Payload: payload}
		default:
			return nil, fmt.Errorf("unknown submission progress: %s", eventType)
		}
	case *submissionsmodel.SubmissionTestStartedEvent:
		if view.Hidden() || !view.Progress() {
			return nil, nil
		}
		msg = observerv1.SubmissionTestStartedMessage{
			EventType: new(observerv1.SubmissionTestStartedMessageEventType),
			Payload:   new(SubmissionTestStartedDTO(*e)),
		}
	case *submissionsmodel.SubmissionCompletedEvent:
		if view.Hidden() {
			msg = observerv1.SubmissionCompletedHiddenMessage{
				EventType: new(observerv1.SubmissionCompletedHiddenMessageEventType),
				Payload:   hiddenSubmission(e.Id, e.SubmissionEventMeta),
			}
		} else {
			msg = observerv1.SubmissionCompletedMessage{
				EventType: new(observerv1.SubmissionCompletedMessageEventType),
				Payload:   new(submissionCompletedDTO(*e, view)),
			}
		}
	default:
		return nil, fmt.Errorf("unknown submission event: %T", event)
	}
	return marshalEvent(msg)
}

func hiddenSubmission(id uuid.UUID, meta submissionsmodel.SubmissionEventMeta) *observerv1.MessageSubmissionHidden {
	return &observerv1.MessageSubmissionHidden{
		Id:           id,
		ResultHidden: true,
		Revision:     meta.Revision,
		UpdatedAt:    &meta.UpdatedAt,
		CreatedAt:    &meta.CreatedAt,
		ContestId:    meta.ContestId,
		ContestTitle: strPtrIfNotEmpty(meta.ContestTitle),
		UserId:       meta.UserId,
		Username:     strPtrIfNotEmpty(meta.Username),
		ProblemId:    meta.ProblemId,
		ProblemTitle: strPtrIfNotEmpty(meta.ProblemTitle),
		Position:     meta.Position,
		Language:     strPtrIfNotEmpty(meta.Language),
	}
}

func submissionCreatedDTO(e submissionsmodel.SubmissionCreatedEvent, view submissions.SubmissionVisibility) observerv1.MessageSubmissionCreated {
	var source *string
	if view.Source {
		source = &e.Source
	}
	return observerv1.MessageSubmissionCreated{
		ContestId:    e.ContestId,
		ContestTitle: strPtrIfNotEmpty(e.ContestTitle),
		CreatedAt:    &e.CreatedAt,
		Revision:     e.Revision,
		UpdatedAt:    &e.UpdatedAt,
		Id:           e.Id,
		Language:     strPtrIfNotEmpty(e.Language),
		Position:     e.Position,
		ProblemId:    e.ProblemId,
		ProblemTitle: strPtrIfNotEmpty(e.ProblemTitle),
		Source:       source,
		State:        e.State,
		UserId:       e.UserId,
		Username:     strPtrIfNotEmpty(e.Username),
	}
}

func progressDTO(e submissionsmodel.SubmissionProgressEvent) observerv1.SubmissionEventMeta {
	return observerv1.SubmissionEventMeta{
		ContestId:    e.ContestId,
		ContestTitle: strPtrIfNotEmpty(e.ContestTitle),
		CreatedAt:    &e.CreatedAt,
		Revision:     e.Revision,
		UpdatedAt:    &e.UpdatedAt,
		Id:           e.Id,
		Language:     strPtrIfNotEmpty(e.Language),
		Position:     e.Position,
		ProblemId:    e.ProblemId,
		ProblemTitle: strPtrIfNotEmpty(e.ProblemTitle),
		UserId:       e.UserId,
		Username:     strPtrIfNotEmpty(e.Username),
	}
}

func SubmissionTestStartedDTO(e submissionsmodel.SubmissionTestStartedEvent) observerv1.MessageSubmissionTestStarted {
	return observerv1.MessageSubmissionTestStarted{
		ContestId:    e.ContestId,
		ContestTitle: strPtrIfNotEmpty(e.ContestTitle),
		CreatedAt:    &e.CreatedAt,
		Revision:     e.Revision,
		UpdatedAt:    &e.UpdatedAt,
		Id:           e.Id,
		Language:     strPtrIfNotEmpty(e.Language),
		Number:       e.Number,
		Position:     e.Position,
		ProblemId:    e.ProblemId,
		ProblemTitle: strPtrIfNotEmpty(e.ProblemTitle),
		UserId:       e.UserId,
		Username:     strPtrIfNotEmpty(e.Username),
	}
}

func submissionCompletedDTO(e submissionsmodel.SubmissionCompletedEvent, view submissions.SubmissionVisibility) observerv1.MessageSubmissionCompleted {
	var failedTest *int32
	if !view.Groups || submissionsmodel.FeedbackShowsFailure(e.FailedTestFeedback) {
		failedTest = e.FailedTest
	}
	return observerv1.MessageSubmissionCompleted{
		Revision:     e.Revision,
		UpdatedAt:    &e.UpdatedAt,
		ContestId:    e.ContestId,
		ContestTitle: strPtrIfNotEmpty(e.ContestTitle),
		CreatedAt:    &e.CreatedAt,
		Id:           e.Id,
		Language:     strPtrIfNotEmpty(e.Language),
		MemoryStat:   e.MemoryStat,
		FailedTest:   failedTest,
		Pretests:     e.Pretests,
		Penalty:      e.Penalty,
		Position:     e.Position,
		ProblemId:    e.ProblemId,
		ProblemTitle: strPtrIfNotEmpty(e.ProblemTitle),
		Score:        e.Score.Float64(),
		State:        e.State,
		TimeStat:     e.TimeStat,
		UserId:       e.UserId,
		Username:     strPtrIfNotEmpty(e.Username),
	}
}

func ContestEnvelopeDTO(eventType string, event any) ([]byte, error) {
	var msg observerv1.ContestMessage

	switch eventType {
	case contestsmodel.ContestEventAnnouncementCreated:
		e, ok := event.(*contestsmodel.ContestAnnouncementCreatedEvent)
		if !ok || e == nil {
			return nil, fmt.Errorf("invalid event payload for %s: %T", eventType, event)
		}
		payload := observerv1.MessageContestAnnouncementCreated{
			AuthorId:       &e.AuthorID,
			AuthorUsername: e.AuthorUsername,
			Body:           e.Body,
			ContestId:      e.ContestID,
			CreatedAt:      e.CreatedAt,
			Id:             e.ID,
			ProblemId:      e.ProblemID,
			ProblemLetter:  e.ProblemLetter,
			ProblemTitle:   e.ProblemTitle,
			Title:          e.Title,
		}
		msg = observerv1.ContestAnnouncementCreatedMessage{
			EventType: new(observerv1.ContestAnnouncementCreatedMessageEventType),
			Payload:   &payload,
		}
	case contestsmodel.ContestEventAnnouncementDeleted:
		e, ok := event.(*contestsmodel.ContestAnnouncementDeletedEvent)
		if !ok || e == nil {
			return nil, fmt.Errorf("invalid event payload for %s: %T", eventType, event)
		}
		payload := observerv1.MessageContestAnnouncementDeleted{
			ContestId: e.ContestID,
			Id:        e.ID,
		}
		msg = observerv1.ContestAnnouncementDeletedMessage{
			EventType: new(observerv1.ContestAnnouncementDeletedMessageEventType),
			Payload:   &payload,
		}
	case contestsmodel.ContestEventClarificationCreated:
		e, ok := event.(*contestsmodel.ContestClarificationCreatedEvent)
		if !ok || e == nil {
			return nil, fmt.Errorf("invalid event payload for %s: %T", eventType, event)
		}
		payload := observerv1.MessageContestClarificationCreated{
			ContestId:     e.ContestID,
			CreatedAt:     e.CreatedAt,
			Id:            e.ID,
			ProblemId:     e.ProblemID,
			ProblemLetter: e.ProblemLetter,
			ProblemTitle:  e.ProblemTitle,
			Question:      e.Question,
			UserId:        e.UserID,
			Username:      e.Username,
		}
		msg = observerv1.ContestClarificationCreatedMessage{
			EventType: new(observerv1.ContestClarificationCreatedMessageEventType),
			Payload:   &payload,
		}
	case contestsmodel.ContestEventClarificationAnswered:
		e, ok := event.(*contestsmodel.ContestClarificationAnsweredEvent)
		if !ok || e == nil {
			return nil, fmt.Errorf("invalid event payload for %s: %T", eventType, event)
		}
		var ansBy *uuid.UUID
		if e.AnsweredBy != uuid.Nil() {
			ansBy = &e.AnsweredBy
		}
		var ansByUsername *string
		if e.AnsweredByUsername != "" {
			ansByUsername = &e.AnsweredByUsername
		}
		payload := observerv1.MessageContestClarificationAnswered{
			Answer:             e.Answer,
			AnsweredAt:         e.AnsweredAt,
			AnsweredBy:         ansBy,
			AnsweredByUsername: ansByUsername,
			ContestId:          e.ContestID,
			Id:                 e.ID,
			ProblemId:          e.ProblemID,
			ProblemLetter:      e.ProblemLetter,
			ProblemTitle:       e.ProblemTitle,
			Question:           e.Question,
			UserId:             e.UserID,
			Username:           e.Username,
		}
		msg = observerv1.ContestClarificationAnsweredMessage{
			EventType: new(observerv1.ContestClarificationAnsweredMessageEventType),
			Payload:   &payload,
		}
	default:
		return nil, fmt.Errorf("unknown contest event type: %s", eventType)
	}

	return marshalEvent(msg)
}

func marshalEvent(msg any) ([]byte, error) {
	data, err := json.Marshal(msg)
	if err != nil {
		return nil, fmt.Errorf("marshal %T: %w", msg, err)
	}

	return data, nil
}
