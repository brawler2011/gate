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

func optStr(v string) observerv1.OptString {
	if v == "" {
		return observerv1.OptString{}
	}
	return observerv1.NewOptString(v)
}

func optStrPtr(v *string) observerv1.OptString {
	if v == nil {
		return observerv1.OptString{}
	}
	return observerv1.NewOptString(*v)
}

func optUUID(v *uuid.UUID) observerv1.OptUUID {
	if v == nil {
		return observerv1.OptUUID{}
	}
	return observerv1.NewOptUUID(*v)
}

func optInt32(v *int32) observerv1.OptInt32 {
	if v == nil {
		return observerv1.OptInt32{}
	}
	return observerv1.NewOptInt32(*v)
}

func adminSubmission(eventType string, event any) ([]byte, error) {
	return projectSubmission(eventType, event, submissions.SubmissionVisibility{Source: true, Results: contestsmodel.FeedbackFull})
}

func projectSubmission(eventType string, event any, view submissions.SubmissionVisibility) ([]byte, error) {
	var msg json.Marshaler
	switch e := event.(type) {
	case *submissionsmodel.SubmissionCreatedEvent:
		if view.Hidden() {
			msg = &observerv1.SubmissionCreatedHiddenMessage{
				EventType: observerv1.SubmissionCreatedHiddenMessageEventTypeSubmissionsCreatedHidden,
				Payload:   hiddenSubmission(e.Id, e.SubmissionEventMeta),
			}
		} else {
			msg = &observerv1.SubmissionCreatedMessage{
				EventType: observerv1.SubmissionCreatedMessageEventTypeSubmissionsCreated,
				Payload:   submissionCreatedDTO(*e, view),
			}
		}
	case *submissionsmodel.SubmissionProgressEvent:
		if view.Hidden() {
			return nil, nil
		}
		payload := progressDTO(*e)
		switch eventType {
		case submissionsmodel.SubmissionEventQueued:
			msg = &observerv1.SubmissionQueuedMessage{
				EventType: observerv1.SubmissionQueuedMessageEventTypeSubmissionsQueued,
				Payload:   payload,
			}
		case submissionsmodel.SubmissionEventCompilingStarted:
			msg = &observerv1.SubmissionCompilingStartedMessage{
				EventType: observerv1.SubmissionCompilingStartedMessageEventTypeSubmissionsCompilingStarted,
				Payload:   payload,
			}
		case submissionsmodel.SubmissionEventTestingStarted:
			msg = &observerv1.SubmissionTestingStartedMessage{
				EventType: observerv1.SubmissionTestingStartedMessageEventTypeSubmissionsTestingStarted,
				Payload:   payload,
			}
		default:
			return nil, fmt.Errorf("unknown submission progress: %s", eventType)
		}
	case *submissionsmodel.SubmissionTestStartedEvent:
		if view.Hidden() || !view.Progress() {
			return nil, nil
		}
		msg = &observerv1.SubmissionTestStartedMessage{
			EventType: observerv1.SubmissionTestStartedMessageEventTypeSubmissionsTestStarted,
			Payload:   submissionTestStartedDTO(*e),
		}
	case *submissionsmodel.SubmissionCompletedEvent:
		if view.Hidden() {
			msg = &observerv1.SubmissionCompletedHiddenMessage{
				EventType: observerv1.SubmissionCompletedHiddenMessageEventTypeSubmissionsCompletedHidden,
				Payload:   hiddenSubmission(e.Id, e.SubmissionEventMeta),
			}
		} else {
			msg = &observerv1.SubmissionCompletedMessage{
				EventType: observerv1.SubmissionCompletedMessageEventTypeSubmissionsCompleted,
				Payload:   submissionCompletedDTO(*e, view),
			}
		}
	default:
		return nil, fmt.Errorf("unknown submission event: %T", event)
	}
	return marshalEvent(msg)
}

func hiddenSubmission(id uuid.UUID, meta submissionsmodel.SubmissionEventMeta) observerv1.MessageSubmissionHidden {
	return observerv1.MessageSubmissionHidden{
		ID:           id,
		ResultHidden: true,
		Revision:     meta.Revision,
		UpdatedAt:    observerv1.NewOptDateTime(meta.UpdatedAt),
		CreatedAt:    observerv1.NewOptDateTime(meta.CreatedAt),
		ContestID:    optUUID(meta.ContestId),
		ContestTitle: optStr(meta.ContestTitle),
		UserID:       optUUID(meta.UserId),
		Username:     optStr(meta.Username),
		ProblemID:    optUUID(meta.ProblemId),
		ProblemTitle: optStr(meta.ProblemTitle),
		Position:     optInt32(meta.Position),
		Language:     optStr(meta.Language),
	}
}

func submissionCreatedDTO(e submissionsmodel.SubmissionCreatedEvent, view submissions.SubmissionVisibility) observerv1.MessageSubmissionCreated {
	var source observerv1.OptString
	if view.Source {
		source = observerv1.NewOptString(e.Source)
	}
	return observerv1.MessageSubmissionCreated{
		ContestID:    optUUID(e.ContestId),
		ContestTitle: optStr(e.ContestTitle),
		CreatedAt:    observerv1.NewOptDateTime(e.CreatedAt),
		Revision:     e.Revision,
		UpdatedAt:    observerv1.NewOptDateTime(e.UpdatedAt),
		ID:           e.Id,
		Language:     optStr(e.Language),
		Position:     optInt32(e.Position),
		ProblemID:    optUUID(e.ProblemId),
		ProblemTitle: optStr(e.ProblemTitle),
		Source:       source,
		State:        e.State,
		UserID:       optUUID(e.UserId),
		Username:     optStr(e.Username),
	}
}

func progressDTO(e submissionsmodel.SubmissionProgressEvent) observerv1.SubmissionEventMeta {
	return observerv1.SubmissionEventMeta{
		ContestID:    optUUID(e.ContestId),
		ContestTitle: optStr(e.ContestTitle),
		CreatedAt:    observerv1.NewOptDateTime(e.CreatedAt),
		Revision:     e.Revision,
		UpdatedAt:    observerv1.NewOptDateTime(e.UpdatedAt),
		ID:           e.Id,
		Language:     optStr(e.Language),
		Position:     optInt32(e.Position),
		ProblemID:    optUUID(e.ProblemId),
		ProblemTitle: optStr(e.ProblemTitle),
		UserID:       optUUID(e.UserId),
		Username:     optStr(e.Username),
	}
}

func submissionTestStartedDTO(e submissionsmodel.SubmissionTestStartedEvent) observerv1.MessageSubmissionTestStarted {
	return observerv1.MessageSubmissionTestStarted{
		ContestID:    optUUID(e.ContestId),
		ContestTitle: optStr(e.ContestTitle),
		CreatedAt:    observerv1.NewOptDateTime(e.CreatedAt),
		Revision:     e.Revision,
		UpdatedAt:    observerv1.NewOptDateTime(e.UpdatedAt),
		ID:           e.Id,
		Language:     optStr(e.Language),
		Number:       e.Number,
		Position:     optInt32(e.Position),
		ProblemID:    optUUID(e.ProblemId),
		ProblemTitle: optStr(e.ProblemTitle),
		UserID:       optUUID(e.UserId),
		Username:     optStr(e.Username),
	}
}

func submissionCompletedDTO(e submissionsmodel.SubmissionCompletedEvent, view submissions.SubmissionVisibility) observerv1.MessageSubmissionCompleted {
	var failedTest observerv1.OptNilInt32
	if (!view.Groups || submissionsmodel.FeedbackShowsFailure(e.FailedTestFeedback)) && e.FailedTest != nil {
		failedTest = observerv1.NewOptNilInt32(*e.FailedTest)
	}
	return observerv1.MessageSubmissionCompleted{
		Revision:     e.Revision,
		UpdatedAt:    observerv1.NewOptDateTime(e.UpdatedAt),
		ContestID:    optUUID(e.ContestId),
		ContestTitle: optStr(e.ContestTitle),
		CreatedAt:    observerv1.NewOptDateTime(e.CreatedAt),
		ID:           e.Id,
		Language:     optStr(e.Language),
		MemoryStat:   e.MemoryStat,
		FailedTest:   failedTest,
		Pretests:     e.Pretests,
		Penalty:      e.Penalty,
		Position:     optInt32(e.Position),
		ProblemID:    optUUID(e.ProblemId),
		ProblemTitle: optStr(e.ProblemTitle),
		Score:        e.Score.Float64(),
		State:        e.State,
		TimeStat:     e.TimeStat,
		UserID:       optUUID(e.UserId),
		Username:     optStr(e.Username),
	}
}

func contestEnvelopeDTO(event any) ([]byte, error) {
	var msg json.Marshaler

	switch e := event.(type) {
	case *contestsmodel.ContestAnnouncementCreatedEvent:
		if e == nil {
			return nil, fmt.Errorf("nil contest event: %T", event)
		}
		msg = &observerv1.ContestAnnouncementCreatedMessage{
			EventType: observerv1.ContestAnnouncementCreatedMessageEventTypeContestAnnouncementCreated,
			Payload: observerv1.MessageContestAnnouncementCreated{
				AuthorID:       optUUID(e.AuthorID),
				AuthorUsername: e.AuthorUsername,
				Body:           e.Body,
				ContestID:      e.ContestID,
				CreatedAt:      e.CreatedAt,
				ID:             e.ID,
				ProblemID:      optUUID(e.ProblemID),
				ProblemLetter:  optStrPtr(e.ProblemLetter),
				ProblemTitle:   optStrPtr(e.ProblemTitle),
				Title:          e.Title,
			},
		}
	case *contestsmodel.ContestAnnouncementDeletedEvent:
		if e == nil {
			return nil, fmt.Errorf("nil contest event: %T", event)
		}
		msg = &observerv1.ContestAnnouncementDeletedMessage{
			EventType: observerv1.ContestAnnouncementDeletedMessageEventTypeContestAnnouncementDeleted,
			Payload: observerv1.MessageContestAnnouncementDeleted{
				ContestID: e.ContestID,
				ID:        e.ID,
			},
		}
	case *contestsmodel.ContestClarificationCreatedEvent:
		if e == nil {
			return nil, fmt.Errorf("nil contest event: %T", event)
		}
		msg = &observerv1.ContestClarificationCreatedMessage{
			EventType: observerv1.ContestClarificationCreatedMessageEventTypeContestClarificationCreated,
			Payload: observerv1.MessageContestClarificationCreated{
				ContestID:     e.ContestID,
				CreatedAt:     e.CreatedAt,
				ID:            e.ID,
				ProblemID:     optUUID(e.ProblemID),
				ProblemLetter: optStrPtr(e.ProblemLetter),
				ProblemTitle:  optStrPtr(e.ProblemTitle),
				Question:      e.Question,
				UserID:        e.UserID,
				Username:      e.Username,
			},
		}
	case *contestsmodel.ContestClarificationAnsweredEvent:
		if e == nil {
			return nil, fmt.Errorf("nil contest event: %T", event)
		}
		var ansBy observerv1.OptUUID
		if e.AnsweredBy != uuid.Nil() {
			ansBy = observerv1.NewOptUUID(e.AnsweredBy)
		}
		msg = &observerv1.ContestClarificationAnsweredMessage{
			EventType: observerv1.ContestClarificationAnsweredMessageEventTypeContestClarificationAnswered,
			Payload: observerv1.MessageContestClarificationAnswered{
				Answer:             e.Answer,
				AnsweredAt:         e.AnsweredAt,
				AnsweredBy:         ansBy,
				AnsweredByUsername: optStr(e.AnsweredByUsername),
				ContestID:          e.ContestID,
				ID:                 e.ID,
				ProblemID:          optUUID(e.ProblemID),
				ProblemLetter:      optStrPtr(e.ProblemLetter),
				ProblemTitle:       optStrPtr(e.ProblemTitle),
				Question:           e.Question,
				UserID:             e.UserID,
				Username:           e.Username,
			},
		}
	default:
		return nil, fmt.Errorf("unknown contest event: %T", event)
	}

	return marshalEvent(msg)
}

func marshalEvent(msg json.Marshaler) ([]byte, error) {
	data, err := msg.MarshalJSON()
	if err != nil {
		return nil, fmt.Errorf("marshal %T: %w", msg, err)
	}

	return data, nil
}
