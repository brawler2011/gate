import {useQueryClient, type Query} from '@tanstack/react-query';
import {createContext, useEffect, useState} from 'react';

import {contestQueryKey} from '@/hooks/useContestData';
import {useWebSocketNotifications} from '@/hooks/useWebSocketNotifications';
import {api} from '@/lib/api';
import {env} from '@/lib/env';
import {connectSubmissions, type SubmissionsConnectionStatus} from '@/lib/submissionsConnection';
import {applySubmissionEvent, isSubmissionProgress} from '@/lib/submissionsUpdates';

import type SubmissionsMessage from '@/contracts/observer/v1/SubmissionsMessage';
import type {SubmissionsSelection} from '@/lib/submissions';
import type {LiveSubmissions, SubmissionProgressEvent} from '@/lib/submissionsUpdates';
import type {ReactNode} from 'react';

export const SubmissionsHighlights = createContext<ReadonlyMap<string, boolean>>(new Map());

export const SubmissionsProvider = ({contestId, orgLogin, contestLogin, userId, children}: {
  contestId: string; orgLogin: string; contestLogin: string; userId?: string; children: ReactNode;
}): ReactNode => {
  const client = useQueryClient();
  const [status, setStatus] = useState<SubmissionsConnectionStatus>({phase: 'idle'});
  const [highlights, setHighlights] = useState(new Map<string, boolean>());
  useWebSocketNotifications(status);

  useEffect(() => {
    setHighlights(new Map());
    if (!userId) {
      setStatus({phase: 'idle'});
      return;
    }
    const path = {contest_id: contestId};
    const submissions = {queryKey: api.queryOptions('get',
      '/contests/{contest_id}/submissions', {params: {path}}).queryKey};
    const scoreboard = {queryKey: api.queryOptions('get',
      '/contests/{contest_id}/scoreboard', {params: {path}}).queryKey};
    let disposed = false;
    const revisions = new Map<string, number>();
    const progress = new Map<string, SubmissionProgressEvent>();
    const highlightTimers = new Map<string, ReturnType<typeof setTimeout>>();
    let refreshTimer: ReturnType<typeof setTimeout> | undefined;
    let refreshing = false;
    let submissionsDirty = false;
    let scoreboardDirty = false;
    let reconnect = false;
    const applyProgress = (query: Query) => {
      if (disposed) {
        return;
      }
      const selection = query.meta?.selection as SubmissionsSelection | undefined;
      if (!selection) {
        return;
      }
      client.setQueryData<LiveSubmissions>(query.queryKey, data => {
        for (const message of progress.values()) {
          data = applySubmissionEvent(data, message, selection, revisions);
        }
        return data;
      });
    };
    // HTTP snapshots may overwrite progress; reapply only matching revisions.
    const unsubscribe = client.getQueryCache().subscribe(event => {
      if (event.type === 'updated' && event.action.type === 'success' && !event.action.manual
        && client.getQueryCache().findAll(submissions).includes(event.query)) {
        applyProgress(event.query);
      }
    });
    const refresh = async () => {
      refreshTimer = undefined;
      if (disposed || refreshing || (!submissionsDirty && !scoreboardDirty)) {
        return;
      }
      refreshing = true;
      const refreshSubmissions = submissionsDirty;
      const refreshScoreboard = scoreboardDirty;
      const isReconnect = reconnect;
      submissionsDirty = false;
      scoreboardDirty = false;
      reconnect = false;
      try {
        if (isReconnect) {
          await Promise.all([client.cancelQueries(submissions), client.cancelQueries(scoreboard)]);
        } else {
          // An in-flight fetch may predate the event, so wait for it before fetching again.
          await Promise.allSettled([
            ...(refreshSubmissions ? client.getQueryCache().findAll(submissions) : []),
            ...(refreshScoreboard ? client.getQueryCache().findAll(scoreboard) : []),
          ].map(query => query.promise));
        }
        if (disposed) {
          return;
        }
        await Promise.all([
          ...(refreshSubmissions ? [client.invalidateQueries(submissions, {cancelRefetch: false})] : []),
          ...(refreshScoreboard ? [client.invalidateQueries(scoreboard, {cancelRefetch: false})] : []),
        ]);
      } finally {
        refreshing = false;
        if (!disposed && (submissionsDirty || scoreboardDirty)) {
          refreshTimer = setTimeout(() => {
            void refresh();
          }, 100);
        }
      }
    };
    const requestRefresh = (targets: {submissions?: boolean; scoreboard?: boolean}, immediate = false) => {
      if (targets.submissions) {
        submissionsDirty = true;
      }
      if (targets.scoreboard) {
        scoreboardDirty = true;
      }
      if (refreshing || refreshTimer !== undefined) {
        return;
      }
      if (immediate) {
        void refresh();
      } else {
        // Fixed windows keep continuous traffic from postponing refreshes.
        refreshTimer = setTimeout(() => {
          void refresh();
        }, 100);
      }
    };
    const disconnect = connectSubmissions({
      url: () => `${env.getWebSocketUrl()}/submissions?contestId=${encodeURIComponent(contestId)}`,
      onStatusChange: next => {
        setStatus(next);
        if (next.phase === 'connected' || next.phase === 'reconnecting') {
          void client.invalidateQueries({queryKey: contestQueryKey(orgLogin, contestLogin)});
          void client.invalidateQueries({
            predicate: query => {
              const args = query.queryKey[2] as {params?: {path?: {contest_id?: string}}} | undefined;
              return query.queryKey[0] === 'get'
                && query.queryKey[1] === '/contests/{contest_id}/problems/{problem_id}'
                && args?.params?.path?.contest_id === contestId;
            },
          });
        }
        if (next.phase === 'connected') {
          reconnect = true;
          requestRefresh({submissions: true, scoreboard: true}, true);
        }
      },
      onMessage: event => {
        let message: SubmissionsMessage;
        try {
          message = JSON.parse(event.data);
        } catch {
          return;
        }
        if (!message?.payload) {
          return;
        }
        if (message.event_type === 'scoreboard.updated') {
          if (message.payload.contest_id === contestId) {
            requestRefresh({scoreboard: true});
          }
          return;
        }
        const {id, revision} = message.payload;
        const created = message.event_type === 'submissions.created' || message.event_type === 'submissions.created_hidden';
        const completed = message.event_type === 'submissions.completed' || message.event_type === 'submissions.completed_hidden';
        if (message.payload.contest_id !== contestId || typeof id !== 'string' || typeof revision !== 'number') {
          return;
        }
        const current = revision >= (revisions.get(id) ?? 0);
        if (created || completed) {
          if (current) {
            revisions.set(id, revision);
            const buffered = progress.get(id);
            if (buffered && (buffered.payload.revision < revision || completed)) {
              progress.delete(id);
            }
          }
          requestRefresh({submissions: true});
        } else if (isSubmissionProgress(message)) {
          if (current) {
            revisions.set(id, revision);
            progress.set(id, message);
            for (const query of client.getQueryCache().findAll(submissions)) {
              applyProgress(query);
            }
          }
        } else {
          return;
        }
        clearTimeout(highlightTimers.get(id));
        setHighlights(previous => new Map(previous).set(id, created || previous.get(id) === true));
        highlightTimers.set(id, setTimeout(() => {
          highlightTimers.delete(id);
          setHighlights(previous => {
            const next = new Map(previous); next.delete(id); return next;
          });
        }, 2000));
      },
    });
    return () => {
      disposed = true;
      disconnect();
      unsubscribe();
      clearTimeout(refreshTimer);
      progress.clear();
      highlightTimers.forEach(clearTimeout);
    };
  }, [client, contestId, orgLogin, contestLogin, userId]);
  return <SubmissionsHighlights.Provider value={highlights}>{children}</SubmissionsHighlights.Provider>;
};
