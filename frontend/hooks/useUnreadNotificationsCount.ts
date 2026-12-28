import {useCallback, useEffect, useState} from "react";

import {http} from "@/lib/api";

const NOTIFICATIONS_UPDATED_EVENT = "gate:notifications_updated";

export const dispatchNotificationsUpdated = (): void => {
  window.dispatchEvent(new CustomEvent(NOTIFICATIONS_UPDATED_EVENT));
};

type UseUnreadNotificationsCountResult = {
  unreadCount: number;
  refetch: () => Promise<void>;
};

export const useUnreadNotificationsCount = (
  isAuthenticated: boolean,
): UseUnreadNotificationsCountResult => {
  const [unreadCount, setUnreadCount] = useState<number>(0);

  const fetchCount = useCallback(async () => {
    if (!isAuthenticated) {
      setUnreadCount(0);
      return;
    }
    const {error, data} = await http.GET("/notifications/unread-count");
    if (!error && data) {
      setUnreadCount(data.count);
    }
  }, [isAuthenticated]);

  useEffect(() => {
    fetchCount();

    if (!isAuthenticated) {
      return;
    }

    const interval = setInterval(fetchCount, 45000);

    window.addEventListener(NOTIFICATIONS_UPDATED_EVENT, fetchCount);
    window.addEventListener("focus", fetchCount);

    return () => {
      clearInterval(interval);
      window.removeEventListener(NOTIFICATIONS_UPDATED_EVENT, fetchCount);
      window.removeEventListener("focus", fetchCount);
    };
  }, [fetchCount, isAuthenticated]);

  return {unreadCount, refetch: fetchCount};
};
