import { createContext, useContext, useEffect, useState } from "react";
import type { ReactNode } from "react";

import * as api from "./api";
import type { Admin } from "./api";

interface AuthState {
  admin: Admin | null;
  loading: boolean; // true until the first "who am I?" check finishes
  login: () => Promise<void>;
  logout: () => Promise<void>;
}

const AuthContext = createContext<AuthState | null>(null);

// Keeps track of who is logged in. The session itself lives in an httpOnly
// cookie that JavaScript cannot read, so we ask the server (/api/auth/me).
export function AuthProvider({ children }: { children: ReactNode }) {
  const [admin, setAdmin] = useState<Admin | null>(null);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    api
      .getMe()
      .then(setAdmin)
      .catch(() => setAdmin(null)) // 401: not logged in
      .finally(() => setLoading(false));
  }, []);

  async function login() {
    setAdmin(await api.loginWithPasskey());
  }

  async function logout() {
    await api.logout();
    setAdmin(null);
  }

  return (
    <AuthContext.Provider value={{ admin, loading, login, logout }}>
      {children}
    </AuthContext.Provider>
  );
}

export function useAuth(): AuthState {
  const context = useContext(AuthContext);
  if (!context) throw new Error("useAuth must be used inside <AuthProvider>");
  return context;
}
