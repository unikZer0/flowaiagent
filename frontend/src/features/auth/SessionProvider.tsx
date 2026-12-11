import { createContext, type ReactNode, useCallback, useContext, useEffect, useMemo, useState } from "react";
import { clearToken, getToken, saveToken, setUnauthorizedHandler } from "../../services/api/apiClient";
import { flowApi } from "../../services/api/flowApi";

interface Session {
  signedIn: boolean;
  expiredNotice: boolean;
  signIn: (email: string, password: string) => Promise<void>;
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

  const signIn = useCallback(async (email: string, password: string) => {
    const result = await flowApi.login(email, password);
    saveToken(result.access_token, result.expires_in);
    setExpiredNotice(false);
    setSignedIn(true);
  }, []);

  const signOut = useCallback(() => {
    clearToken();
    setSignedIn(false);
  }, []);

  const value = useMemo(
    () => ({ signedIn, expiredNotice, signIn, signOut }),
    [signedIn, expiredNotice, signIn, signOut],
  );
  return <SessionContext.Provider value={value}>{children}</SessionContext.Provider>;
}

export function useSession(): Session {
  const session = useContext(SessionContext);
  if (!session) throw new Error("useSession must be used inside SessionProvider");
  return session;
}
