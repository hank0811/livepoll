import { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react';
import * as authApi from '../api/auth';
import { setSessionExpiredHandler } from '../api/client';
import { readSession, saveSession, SESSION_KEY } from '../api/storage';

const AuthContext = createContext(null);

export function AuthProvider({ children }) {
  const [session, setSession] = useState(readSession);

  const update = useCallback((next) => {
    saveSession(next);
    setSession(next);
  }, []);

  useEffect(() => {
    setSessionExpiredHandler(() => update(null));
    // Logging in or out in another tab applies here too.
    const onStorage = (event) => {
      if (event.key === SESSION_KEY || event.key === null) setSession(readSession());
    };
    window.addEventListener('storage', onStorage);
    return () => window.removeEventListener('storage', onStorage);
  }, [update]);

  const value = useMemo(
    () => ({
      user: session?.user ?? null,
      login: async (input) => update(await authApi.login(input)),
      signup: async (input) => update(await authApi.signup(input)),
      logout: () => update(null),
    }),
    [session, update],
  );
  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export const useAuth = () => useContext(AuthContext);
