import type {SubmissionsSelection, SubmissionWithProgress} from './submissions';
import type {ListSubmissionsResponseModel} from '@/contracts/core/v1/schema';
import type SubmissionsMessage from '@/contracts/observer/v1/SubmissionsMessage';

const progressTypes = ['submissions.queued', 'submissions.compiling_started',
  'submissions.testing_started', 'submissions.test_started'] as const;

export type SubmissionProgressEvent = Extract<SubmissionsMessage, {event_type: typeof progressTypes[number]}>;
export const isSubmissionProgress = (message: SubmissionsMessage): message is SubmissionProgressEvent =>
  progressTypes.some(type => type === message.event_type);

export type LiveSubmissions = Omit<ListSubmissionsResponseModel, 'submissions'> & {submissions: SubmissionWithProgress[]};

const metadataMatches = (row: SubmissionProgressEvent['payload'], selection: SubmissionsSelection): boolean =>
  row.contest_id === selection.contestId && (!selection.userId || row.user_id === selection.userId)
  && (!selection.problemId || row.problem_id === selection.problemId)
  && (selection.language === undefined || row.language === selection.language);

// Durable events refetch lists; only transient progress is patched locally.
export const applySubmissionEvent = (data: LiveSubmissions | undefined, event: SubmissionProgressEvent,
  selection: SubmissionsSelection, revisions: Map<string, number>): LiveSubmissions | undefined => {
  if (!data || !metadataMatches(event.payload, selection)) {
    return data;
  }
  const payload = event.payload;
  const existing = data.submissions.find(s => s.id === payload.id);
  if (!existing || payload.revision < Math.max(existing.revision, revisions.get(payload.id) ?? 0)) {
    return data;
  }
  let progress: SubmissionWithProgress['progress'];
  switch (event.event_type) {
    case 'submissions.queued': progress = {phase: 'queued'}; break;
    case 'submissions.compiling_started': progress = {phase: 'compiling'}; break;
    case 'submissions.testing_started': progress = {phase: 'testing'}; break;
    case 'submissions.test_started': progress = {phase: 'testing', testNumber: event.payload.number}; break;
    default: return data;
  }
  return {...data, submissions: data.submissions.map(s => s.id === payload.id ? {...s, progress} : s)};
};
