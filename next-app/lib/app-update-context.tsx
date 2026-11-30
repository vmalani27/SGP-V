'use client';

import { createContext, useContext, useState, useEffect, useCallback, ReactNode } from 'react';
import { api } from '@/lib/api';

export type ManagedImageStatus = NonNullable<
  Awaited<ReturnType<typeof api.system.imageStatus>>
>;

interface AppUpdateContextType {
  status: ManagedImageStatus | null;
  hasUpdate: boolean;
  dismissed: boolean;
  checking: boolean;
  pullingLabs: boolean;
  pullError: string | null;
  dismiss: () => void;
  checkNow: () => Promise<void>;
  pullLabs: () => Promise<void>;
}

const AppUpdateContext = createContext<AppUpdateContextType>({
  status: null,
  hasUpdate: false,
  dismissed: false,
  checking: false,
  pullingLabs: false,
  pullError: null,
  dismiss: () => {},
  checkNow: async () => {},
  pullLabs: async () => {},
});

export function AppUpdateProvider({ children }: { children: ReactNode }) {
  const [status, setStatus] = useState<ManagedImageStatus | null>(null);
  const [dismissedVersion, setDismissedVersion] = useState<string | null>(null);
  const [checking, setChecking] = useState(false);
  const [pullingLabs, setPullingLabs] = useState(false);
  const [pullError, setPullError] = useState<string | null>(null);

  const fetchStatus = useCallback(async () => {
    try {
      const res = await api.system.imageStatus();
      if (res) {
        setStatus(res);
      }
    } catch {
      // Orchestrator may still be booting
    }
  }, []);

  useEffect(() => {
    fetchStatus();

    const interval = setInterval(fetchStatus, 5 * 60 * 1000);
    const onFocus = () => {
      fetchStatus();
    };
    window.addEventListener('focus', onFocus);

    return () => {
      clearInterval(interval);
      window.removeEventListener('focus', onFocus);
    };
  }, [fetchStatus]);

  const checkNow = useCallback(async () => {
    setChecking(true);
    setPullError(null);
    try {
      const res = await api.system.checkImageUpdates();
      if (res) {
        setStatus(res);
        setDismissedVersion(null);
      }
    } catch {
      // Ignore transient offline errors
    } finally {
      setChecking(false);
    }
  }, []);

  const pullLabs = useCallback(async () => {
    setPullingLabs(true);
    setPullError(null);
    try {
      const res = await api.system.pullLabImages();
      if (res?.status) {
        setStatus(res.status);
      }
      if (res?.failed?.length) {
        setPullError(res.failed.map((f) => `${f.key}: ${f.error}`).join('; '));
      }
    } catch (e) {
      setPullError((e as Error).message || 'Failed to update lab images');
    } finally {
      setPullingLabs(false);
    }
  }, []);

  const currentKey = status?.release_version || `${status?.outdated_count ?? 0}-${status?.missing_count ?? 0}`;
  const dismissed = Boolean(dismissedVersion && dismissedVersion === currentKey);
  const hasUpdate = Boolean(status?.has_update);

  const dismiss = useCallback(() => {
    setDismissedVersion(currentKey);
  }, [currentKey]);

  return (
    <AppUpdateContext.Provider
      value={{
        status,
        hasUpdate,
        dismissed,
        checking,
        pullingLabs,
        pullError,
        dismiss,
        checkNow,
        pullLabs,
      }}
    >
      {children}
    </AppUpdateContext.Provider>
  );
}

export function useAppUpdate() {
  return useContext(AppUpdateContext);
}
