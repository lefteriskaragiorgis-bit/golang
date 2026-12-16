import { useState } from "react";
import { Link, useNavigate } from "react-router";

import { errorMessage, registerPasskey } from "../api";
import { useAuth } from "../auth";

export default function Admin() {
  const { admin, logout } = useAuth();
  const navigate = useNavigate();
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");

  async function handleAddPasskey() {
    setBusy(true);
    setMessage("");
    setError("");

    try {
      await registerPasskey(); // logged in, so no setup token is needed
      setMessage("Passkey added.");
    } catch (err) {
      setError(errorMessage(err, "Could not add passkey"));
    } finally {
      setBusy(false);
    }
  }

  async function handleLogout() {
    await logout();
    navigate("/");
  }

  return (
    <div className="detail">
      <h1 className="detail-name">Admin</h1>
      <p>Signed in as {admin?.username}.</p>
      <p>Open a Pokémon to edit its description.</p>

      <div className="auth-form">
        <button type="button" onClick={handleAddPasskey} disabled={busy}>
          {busy ? "Waiting for passkey..." : "Add another passkey"}
        </button>
        <button type="button" className="secondary" onClick={handleLogout}>
          Sign out
        </button>
        {message && <p>{message}</p>}
        {error && <p role="alert">{error}</p>}
      </div>

      <Link to="/" className="back-link">
        ← Back to Pokédex
      </Link>
    </div>
  );
}
