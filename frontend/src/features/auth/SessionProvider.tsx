import { createContext, type ReactNode, useCallback, useContext, useEffect, useMemo, useState } from "react";
import { clearToken, getToken, saveToken, setUnauthorizedHandler } from "../../services/api/apiClient";
import { flowApi } from "../../services/api/flowApi";
import type { LoginResult } from "../../types/api";

interface Session {
  signedIn: boolean;
  expiredNotice: boolean;
  signIn: (email: string, password: string) => Promise<void>;
  /** Finishes Google/LINE sign-in with the one-time code from the redirect. */
  signInWithCode: (code: string) => Promise<void>;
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

  const start = useCallback((result: LoginResult) => {
    saveToken(result.access_token, result.expires_in);
    setExpiredNotice(false);
    setSignedIn(true);
  }, []);

  const signIn = useCallback(
    async (email: string, password: string) => start(await flowApi.login(email, password)),
    [start],
  );

  const signInWithCode = useCallback(
    async (code: string) => start(await flowApi.exchangeLoginCode(code)),
    [start],
  );

  const signOut = useCallback(() => {
    clearToken();
    setSignedIn(false);
  }, []);

  const value = useMemo(
    () => ({ signedIn, expiredNotice, signIn, signInWithCode, signOut }),
    [signedIn, expiredNotice, signIn, signInWithCode, signOut],
  );
  return <SessionContext.Provider value={value}>{children}</SessionContext.Provider>;
}

export function useSession(): Session {
  const session = useContext(SessionContext);
  if (!session) throw new Error("useSession must be used inside SessionProvider");
  return session;
}
