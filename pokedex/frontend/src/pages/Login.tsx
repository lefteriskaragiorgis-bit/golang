import { useState } from "react";
import { Link, Navigate } from "react-router";

import { errorMessage } from "../api";
import { useAuth } from "../auth";

export default function Login() {
  const { admin, login } = useAuth();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  if (admin) {
    return <Navigate to="/admin" replace />;
  }

  async function handleLogin() {
    setBusy(true);
    setError("");

    try {
      await login();
    } catch (err) {
      setError(errorMessage(err, "Could not sign in"));
      setBusy(false);
    }
  }

  return (
    <div className="detail">
      <h1 className="detail-name">Admin sign in</h1>

      <div className="auth-form">
        <button type="button" onClick={handleLogin} disabled={busy}>
          {busy ? "Waiting for passkey..." : "Sign in with passkey"}
        </button>
        {error && <p role="alert">{error}</p>}
      </div>

      <Link to="/" className="back-link">
        ← Back to Pokédex
      </Link>
    </div>
  );
}
