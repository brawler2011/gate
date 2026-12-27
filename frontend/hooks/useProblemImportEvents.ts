import {useEffect, useRef} from "react";

import {env} from "@/lib/env";

import type ProblemImportUpdatedMessage from "@/contracts/observer/v1/ProblemImportUpdatedMessage";

// onChange runs after each (re)connect and on every change of the import, so the caller refetches it.
export const useProblemImportEvents = (importId: string, enabled: boolean, onChange: () => void): void => {
  const latest = useRef(onChange);
  useEffect(() => {
    latest.current = onChange;
  }, [onChange]);

  useEffect(() => {
    if (!enabled) {
      return;
    }
    let disposed = false;
    let attempts = 0;
    let socket: WebSocket | null = null;
    let retry: ReturnType<typeof setTimeout> | undefined;
    const connect = () => {
      const ws = new WebSocket(`${env.getWebSocketUrl()}/imports?importId=${importId}`);
      socket = ws;
      ws.onopen = () => {
        if (disposed) {
          return;
        }
        attempts = 0;
        latest.current();
      };
      ws.onmessage = (event: MessageEvent<string>) => {
        if (disposed) {
          return;
        }
        let message: ProblemImportUpdatedMessage;
        try {
          message = JSON.parse(event.data) as ProblemImportUpdatedMessage;
        } catch {
          return;
        }
        if (message?.payload?.id === importId) {
          latest.current();
        }
      };
      ws.onclose = () => {
        if (disposed) {
          return;
        }
        retry = setTimeout(connect, Math.min(1000 * 1.5 ** attempts, 10000));
        attempts += 1;
      };
    };
    connect();
    return () => {
      disposed = true;
      clearTimeout(retry);
      if (socket) {
        socket.onopen = null;
        socket.onmessage = null;
        socket.onclose = null;
        socket.close();
      }
    };
  }, [importId, enabled]);
};
