import {createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode} from "react";

const SIDEBAR_STORAGE_KEY = "gate:workshop:sidebar-open";

type WorkshopContextValue = {
  sidebarOpen: boolean;
  setSidebarOpen: (open: boolean) => void;
  toggleSidebar: () => void;
  dirtyKeys: ReadonlySet<string>;
  setDirty: (key: string, dirty: boolean) => void;
  hasUnsaved: boolean;
};

const WorkshopContext = createContext<WorkshopContextValue | null>(null);

const readStoredSidebar = (): boolean => {
  try {
    const raw = window.localStorage.getItem(SIDEBAR_STORAGE_KEY);
    return raw === null ? true : raw === "1";
  } catch {
    return true;
  }
};

export const WorkshopProvider = ({children}: {children: ReactNode}): ReactNode => {
  const [sidebarOpen, setSidebarOpenState] = useState<boolean>(readStoredSidebar);
  const [dirtyMap, setDirtyMap] = useState<Record<string, boolean>>({});

  const setSidebarOpen = useCallback((open: boolean) => {
    setSidebarOpenState(open);
    try {
      window.localStorage.setItem(SIDEBAR_STORAGE_KEY, open ? "1" : "0");
    } catch {
      // Ignore storage failures in private browsing modes.
    }
  }, []);

  const toggleSidebar = useCallback(() => {
    setSidebarOpenState((prev) => {
      const next = !prev;
      try {
        window.localStorage.setItem(SIDEBAR_STORAGE_KEY, next ? "1" : "0");
      } catch {
        // Ignore storage failures.
      }
      return next;
    });
  }, []);

  // IDE-standard Ctrl+B / Cmd+B sidebar toggle (physical KeyB works on any keyboard layout).
  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if ((event.ctrlKey || event.metaKey) && !event.shiftKey && !event.altKey && event.code === "KeyB") {
        event.preventDefault();
        toggleSidebar();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [toggleSidebar]);

  const setDirty = useCallback((key: string, dirty: boolean) => {
    setDirtyMap((prev) => {
      if (Boolean(prev[key]) === dirty) {
        return prev;
      }
      if (!dirty) {
        const next = {...prev};
        delete next[key];
        return next;
      }
      return {...prev, [key]: true};
    });
  }, []);

  const dirtyKeys = useMemo(() => new Set(Object.keys(dirtyMap)), [dirtyMap]);
  const hasUnsaved = dirtyKeys.size > 0;

  useEffect(() => {
    if (!hasUnsaved) {
      return;
    }
    const onBeforeUnload = (event: BeforeUnloadEvent) => {
      event.preventDefault();
      event.returnValue = "";
    };
    window.addEventListener("beforeunload", onBeforeUnload);
    return () => window.removeEventListener("beforeunload", onBeforeUnload);
  }, [hasUnsaved]);

  const value = useMemo(
    () => ({sidebarOpen, setSidebarOpen, toggleSidebar, dirtyKeys, setDirty, hasUnsaved}),
    [sidebarOpen, setSidebarOpen, toggleSidebar, dirtyKeys, setDirty, hasUnsaved],
  );

  return <WorkshopContext.Provider value={value}>{children}</WorkshopContext.Provider>;
};

export const useWorkshopContext = (): WorkshopContextValue | null => useContext(WorkshopContext);

export const useWorkshopDirty = (key: string, dirty: boolean): void => {
  const ctx = useWorkshopContext();
  const setDirty = ctx?.setDirty;
  useEffect(() => {
    if (!setDirty) {
      return;
    }
    setDirty(key, dirty);
    return () => setDirty(key, false);
  }, [setDirty, key, dirty]);
};
