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
	copy := v
	return &copy
}

func int32Ptr(v *int32) *int32 {
	if v == nil {
		return nil
	}
	copy := *v
	return &copy
}

func adminSubmission(eventType string, event any) ([]byte, error) {
	return projectSubmission(eventType, event, submissions.SubmissionVisibility{Source: true, Results: contestsmodel.FeedbackFull})
}

func projectSubmission(eventType string, event any, view submissions.SubmissionVisibility) ([]byte, error) {
	if view.Hidden() && eventType != submissionsmodel.SubmissionEventCreated && eventType != submissionsmodel.SubmissionEventCompleted {
		return nil, nil
	}
	if eventType == submissionsmodel.SubmissionEventTestStarted && !view.Progress() {
		return nil, nil
	}

	var msg observerv1.SubmissionsMessage

	switch eventType {
	case submissionsmodel.SubmissionEventCreated:
		e, ok := event.(*submissionsmodel.SubmissionCreatedEvent)
		if !ok || e == nil {
			return nil, fmt.Errorf("invalid event payload for %s: %T", eventType, event)
		}
		if view.Hidden() {
			msg = observerv1.SubmissionCreatedHiddenMessage{
				EventType: new(observerv1.SubmissionCreatedHiddenMessageEventType),
				Payload:   hiddenSubmission(e.Id, e.SubmissionEventMeta),
			}
			break
		}
		payload := submissionCreatedDTO(*e, view)
		msg = observerv1.SubmissionCreatedMessage{
			EventType: new(observerv1.SubmissionCreatedMessageEventType),
			Payload:   &payload,
		}
	case submissionsmodel.SubmissionEventQueued:
		e, ok := event.(*submissionsmodel.SubmissionQueuedEvent)
		if !ok || e == nil {
			return nil, fmt.Errorf("invalid event payload for %s: %T", eventType, event)
		}
		payload := SubmissionQueuedDTO(*e)
		msg = observerv1.SubmissionQueuedMessage{
			EventType: new(observerv1.SubmissionQueuedMessageEventType),
			Payload:   &payload,
		}
	case submissionsmodel.SubmissionEventCompilingStarted:
		e, ok := event.(*submissionsmodel.SubmissionCompilingStartedEvent)
		if !ok || e == nil {
			return nil, fmt.Errorf("invalid event payload for %s: %T", eventType, event)
		}
		payload := SubmissionCompilingStartedDTO(*e)
		msg = observerv1.SubmissionCompilingStartedMessage{
			EventType: new(observerv1.SubmissionCompilingStartedMessageEventType),
			Payload:   &payload,
		}
	case submissionsmodel.SubmissionEventTestingStarted:
		e, ok := event.(*submissionsmodel.SubmissionTestingStartedEvent)
		if !ok || e == nil {
			return nil, fmt.Errorf("invalid event payload for %s: %T", eventType, event)
		}
		payload := SubmissionTestingStartedDTO(*e)
		msg = observerv1.SubmissionTestingStartedMessage{
			EventType: new(observerv1.SubmissionTestingStartedMessageEventType),
			Payload:   &payload,
		}
	case submissionsmodel.SubmissionEventTestStarted:
		e, ok := event.(*submissionsmodel.SubmissionTestStartedEvent)
		if !ok || e == nil {
			return nil, fmt.Errorf("invalid event payload for %s: %T", eventType, event)
		}
		payload := SubmissionTestStartedDTO(*e)
		msg = observerv1.SubmissionTestStartedMessage{
			EventType: new(observerv1.SubmissionTestStartedMessageEventType),
			Payload:   &payload,
		}
	case submissionsmodel.SubmissionEventCompleted:
		e, ok := event.(*submissionsmodel.SubmissionCompletedEvent)
		if !ok || e == nil {
			return nil, fmt.Errorf("invalid event payload for %s: %T", eventType, event)
		}
		if view.Hidden() {
			msg = observerv1.SubmissionCompletedHiddenMessage{
				EventType: new(observerv1.SubmissionCompletedHiddenMessageEventType),
				Payload:   hiddenSubmission(e.Id, e.SubmissionEventMeta),
			}
			break
		}
		payload := submissionCompletedDTO(*e, view)
		msg = observerv1.SubmissionCompletedMessage{
			EventType: new(observerv1.SubmissionCompletedMessageEventType),
			Payload:   &payload,
		}
	default:
		return nil, fmt.Errorf("unknown event type: %s", eventType)
	}

	data, err := json.Marshal(msg)
	if err != nil {
		return nil, fmt.Errorf("marshal submissions message: %w", err)
	}

	return data, nil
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
		Position:     int32Ptr(meta.Position),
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
		Position:     int32Ptr(e.Position),
		ProblemId:    e.ProblemId,
		ProblemTitle: strPtrIfNotEmpty(e.ProblemTitle),
		Source:       source,
		State:        e.State,
		UserId:       e.UserId,
		Username:     strPtrIfNotEmpty(e.Username),
	}
}

func SubmissionQueuedDTO(e submissionsmodel.SubmissionQueuedEvent) observerv1.MessageSubmissionQueued {
	return observerv1.MessageSubmissionQueued{
		ContestId:    e.ContestId,
		ContestTitle: strPtrIfNotEmpty(e.ContestTitle),
		CreatedAt:    &e.CreatedAt,
		Revision:     e.Revision,
		UpdatedAt:    &e.UpdatedAt,
		Id:           e.Id,
		Language:     strPtrIfNotEmpty(e.Language),
		Position:     int32Ptr(e.Position),
		ProblemId:    e.ProblemId,
		ProblemTitle: strPtrIfNotEmpty(e.ProblemTitle),
		UserId:       e.UserId,
		Username:     strPtrIfNotEmpty(e.Username),
	}
}

func SubmissionCompilingStartedDTO(e submissionsmodel.SubmissionCompilingStartedEvent) observerv1.MessageSubmissionCompilingStarted {
	return observerv1.MessageSubmissionCompilingStarted{
		ContestId:    e.ContestId,
		ContestTitle: strPtrIfNotEmpty(e.ContestTitle),
		CreatedAt:    &e.CreatedAt,
		Revision:     e.Revision,
		UpdatedAt:    &e.UpdatedAt,
		Id:           e.Id,
		Language:     strPtrIfNotEmpty(e.Language),
		Position:     int32Ptr(e.Position),
		ProblemId:    e.ProblemId,
		ProblemTitle: strPtrIfNotEmpty(e.ProblemTitle),
		UserId:       e.UserId,
		Username:     strPtrIfNotEmpty(e.Username),
	}
}

func SubmissionTestingStartedDTO(e submissionsmodel.SubmissionTestingStartedEvent) observerv1.MessageSubmissionTestingStarted {
	return observerv1.MessageSubmissionTestingStarted{
		ContestId:    e.ContestId,
		ContestTitle: strPtrIfNotEmpty(e.ContestTitle),
		CreatedAt:    &e.CreatedAt,
		Revision:     e.Revision,
		UpdatedAt:    &e.UpdatedAt,
		Id:           e.Id,
		Language:     strPtrIfNotEmpty(e.Language),
		Position:     int32Ptr(e.Position),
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
		Position:     int32Ptr(e.Position),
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
		Position:     int32Ptr(e.Position),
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

	data, err := json.Marshal(msg)
	if err != nil {
		return nil, fmt.Errorf("marshal contest message: %w", err)
	}

	return data, nil
}
