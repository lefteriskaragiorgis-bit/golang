import { useState } from "react";
import type { FormEvent } from "react";
import { Link } from "react-router";

import { errorMessage, registerPasskey } from "../api";

export default function Register() {
  const [token, setToken] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [done, setDone] = useState(false);

  async function handleSubmit(event: FormEvent) {
    event.preventDefault();
    setBusy(true);
    setError("");

    try {
      await registerPasskey(token);
      setDone(true);
    } catch (err) {
      setError(errorMessage(err, "Could not create passkey"));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="detail">
      <h1 className="detail-name">Create admin passkey</h1>

      {done ? (
        <p>
          Passkey created. <Link to="/login">Sign in</Link> to continue.
        </p>
      ) : (
        <form className="auth-form" onSubmit={handleSubmit}>
          <label htmlFor="setup-token">Setup token</label>
          <input
            id="setup-token"
            type="password"
            value={token}
            onChange={(event) => setToken(event.target.value)}
            autoComplete="off"
            required
          />
          <button type="submit" disabled={busy}>
            {busy ? "Waiting for passkey..." : "Create passkey"}
          </button>
          {error && <p role="alert">{error}</p>}
        </form>
      )}

      <Link to="/" className="back-link">
        ← Back to Pokédex
      </Link>
    </div>
  );
}
