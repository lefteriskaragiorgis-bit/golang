import type { ReactNode } from "react";
import { Navigate } from "react-router";

import { useAuth } from "../auth";

// Only renders its children for a logged-in admin; everyone else goes to /login.
// This is a convenience for the UI. The real protection is on the server,
// which rejects admin requests without a valid session.
export default function RequireAdmin({ children }: { children: ReactNode }) {
  const { admin, loading } = useAuth();

  if (loading) {
    return (
      <div className="detail">
        <p>Loading...</p>
      </div>
    );
  }

  return admin ? children : <Navigate to="/login" replace />;
}
