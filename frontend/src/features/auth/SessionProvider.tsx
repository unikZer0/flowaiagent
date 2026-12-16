import { createContext, type ReactNode, useCallback, useContext, useEffect, useMemo, useState } from "react";
import { CHAT_STORAGE_KEY, clearToken, getToken, saveToken, sessionExpiresAt, setUnauthorizedHandler } from "../../services/api/apiClient";
import { flowApi, type SocialProvider } from "../../services/api/flowApi";
import type { LoginResult } from "../../types/api";

interface Session {
  signedIn: boolean;
  expiredNotice: boolean;
  signIn: (email: string, password: string) => Promise<void>;
  /** Finishes Google/LINE sign-in after the redirect back. */
  signInWithProvider: (provider: SocialProvider) => Promise<void>;
  signOut: () => void;
}

const SessionContext = createContext<Session | null>(null);

export function SessionProvider({ children }: { children: ReactNode }) {
  const [signedIn, setSignedIn] = useState(() => getToken() !== null);
  const [expiredNotice, setExpiredNotice] = useState(false);

  useEffect(() => {
    setUnauthorizedHandler(() => {
      setSignedIn(false);
      setExpiredNotice(true);
    });
  }, []);

  useEffect(() => {
    if (!signedIn) return;
    const timer = window.setTimeout(() => {
      clearToken();
      setSignedIn(false);
      setExpiredNotice(true);
    }, Math.max(0, sessionExpiresAt() - Date.now()));
    return () => window.clearTimeout(timer);
  }, [signedIn]);

  const start = useCallback((result: LoginResult) => {
    saveToken(result.access_token, result.expires_in);
    setExpiredNotice(false);
    setSignedIn(true);
  }, []);

  const signIn = useCallback(
    async (email: string, password: string) => start(await flowApi.login(email, password)),
    [start],
  );

  const signInWithProvider = useCallback(
    async (provider: SocialProvider) => start(await flowApi.exchangeSocialLogin(provider)),
    [start],
  );

  const signOut = useCallback(() => {
    const token = getToken();
    const saved = sessionStorage.getItem(CHAT_STORAGE_KEY);
    if (token && saved) {
      try {
        const { sessions } = JSON.parse(saved) as { sessions?: Record<string, string> };
        for (const id of new Set(Object.values(sessions ?? {}))) {
          void fetch(`/api/v1/sessions/${encodeURIComponent(id)}`, {
            method: "DELETE",
            headers: { Authorization: `Bearer ${token}` },
            keepalive: true,
          }).catch(() => {});
        }
      } catch {
        // The local conversation is cleared even if its saved context is unreadable.
      }
    }
    clearToken();
    setSignedIn(false);
  }, []);

  const value = useMemo(
    () => ({ signedIn, expiredNotice, signIn, signInWithProvider, signOut }),
    [signedIn, expiredNotice, signIn, signInWithProvider, signOut],
  );
  return <SessionContext.Provider value={value}>{children}</SessionContext.Provider>;
}

export function useSession(): Session {
  const session = useContext(SessionContext);
  if (!session) throw new Error("useSession must be used inside SessionProvider");
  return session;
}
