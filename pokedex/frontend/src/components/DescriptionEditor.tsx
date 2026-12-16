import { useState } from "react";
import type { FormEvent } from "react";

import { ApiError, updateDescription } from "../api";
import type { Pokemon } from "../types";

// Lets a logged-in admin edit a Pokémon's description.
export default function DescriptionEditor({
  pokemon,
  onSaved,
}: {
  pokemon: Pokemon;
  onSaved: (updated: Pokemon) => void;
}) {
  const [editing, setEditing] = useState(false);
  const [text, setText] = useState(pokemon.description ?? "");
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");

  async function handleSubmit(event: FormEvent) {
    event.preventDefault();
    setSaving(true);
    setError("");

    try {
      onSaved(await updateDescription(pokemon.id, text));
      setEditing(false);
    } catch (err) {
      setError(
        err instanceof ApiError && err.status === 401
          ? "Your session expired. Please sign in again."
          : "Could not save the description.",
      );
    } finally {
      setSaving(false);
    }
  }

  if (!editing) {
    return (
      <button
        type="button"
        className="edit-button"
        onClick={() => {
          setText(pokemon.description ?? "");
          setEditing(true);
        }}
      >
        Edit description
      </button>
    );
  }

  return (
    <form className="description-form" onSubmit={handleSubmit}>
      <textarea
        value={text}
        onChange={(event) => setText(event.target.value)}
        rows={4}
        aria-label="Description"
      />
      <div className="description-actions">
        <button type="submit" disabled={saving}>
          {saving ? "Saving..." : "Save"}
        </button>
        <button type="button" className="secondary" onClick={() => setEditing(false)}>
          Cancel
        </button>
      </div>
      {error && <p role="alert">{error}</p>}
    </form>
  );
}
