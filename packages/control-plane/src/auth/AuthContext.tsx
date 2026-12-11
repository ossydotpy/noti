import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from "react";
import { login as loginRequest, logout as logoutRequest, setCsrfToken, whoami as whoamiRequest, type Session } from "../api/client";

interface AuthState {
  session: Session | null;
  loading: boolean;
  login: (apiKey: string) => Promise<void>;
  logout: () => Promise<void>;
}

const AuthContext = createContext<AuthState>({ session: null, loading: true, login: async () => {}, logout: async () => {} });

export function AuthProvider({ children }: { children: ReactNode }) {
  const [session, setSession] = useState<Session | null>(null);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let cancelled = false;
    whoamiRequest()
      .then((identity) => {
        if (cancelled) {
          return;
        }
        setSession({
          name: identity.name,
          prefix: identity.prefix,
          scope: identity.scope,
          expires_at: identity.expires_at ?? "",
          csrf_token: identity.csrf_token ?? "",
        });
      })
      .catch(() => {
        if (!cancelled) {
          setSession(null);
        }
      })
      .finally(() => {
        if (!cancelled) {
          setLoading(false);
        }
      });
    return () => {
      cancelled = true;
    };
  }, []);

  const login = useCallback(async (apiKey: string) => {
    const next = await loginRequest(apiKey);
    setSession(next);
  }, []);

  const logout = useCallback(async () => {
    try {
      await logoutRequest();
    } finally {
      setCsrfToken(null);
      setSession(null);
    }
  }, []);

  return <AuthContext.Provider value={{ session, loading, login, logout }}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthState {
  return useContext(AuthContext);
}
