import { useEffect, useState } from "react";
import { Link, useParams } from "react-router";

import { ApiError, getPokemon } from "../api";
import { useAuth } from "../auth";
import DescriptionEditor from "../components/DescriptionEditor";
import type { Pokemon } from "../types";

export default function PokemonDetail() {
  const { id = "" } = useParams();
  const { admin } = useAuth();
  const [pokemon, setPokemon] = useState<Pokemon | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    const controller = new AbortController();

    setPokemon(null);
    setError("");

    getPokemon(id, controller.signal)
      .then(setPokemon)
      .catch((err) => {
        if (controller.signal.aborted) return;
        setError(
          err instanceof ApiError && err.status < 500
            ? "Pokémon not found"
            : "Could not load Pokémon",
        );
      });

    return () => controller.abort();
  }, [id]);

  useEffect(() => {
    document.title = pokemon ? `${pokemon.name} - My Pokédex` : "Golang Pokédex";
  }, [pokemon]);

  if (error) {
    return (
      <div className="detail">
        <p role="alert">{error}</p>
        <Link to="/" className="back-link">
          ← Back to Pokédex
        </Link>
      </div>
    );
  }

  if (!pokemon) {
    return (
      <div className="detail">
        <p>Loading...</p>
      </div>
    );
  }

  return (
    <div className="detail">
      <div className="detail-header">
        <span className="detail-id">#{pokemon.id}</span>
        <h1 className="detail-name">{pokemon.name}</h1>

        <img
          className="detail-image"
          src={pokemon.sprites.other["official-artwork"].front_default}
          alt={pokemon.name}
        />

        <div className="pokemon-types">
          {pokemon.types.map(({ type }) => (
            <span className="type" key={type.name}>
              {type.name}
            </span>
          ))}
        </div>
      </div>

      <h2>About</h2>
      {pokemon.description && (
        <div className="pokemon-description">
          <div className="description">
            <span className="stat-value">{pokemon.description}</span>
          </div>
        </div>
      )}
      {admin && (
        <DescriptionEditor key={pokemon.id} pokemon={pokemon} onSaved={setPokemon} />
      )}
      <div className="pokemon-info">
        <div className="stat">
          <span className="stat-label">Height</span>
          <span className="stat-value">{pokemon.height}</span>
        </div>
        <div className="stat">
          <span className="stat-label">Weight</span>
          <span className="stat-value">{pokemon.weight}</span>
        </div>
      </div>

      <h2>Base Stats</h2>
      <div className="pokemon-info">
        {pokemon.stats.map(({ stat, base_stat }) => (
          <div className="stat" key={stat.name}>
            <span className="stat-label">{stat.name}</span>
            <span className="stat-value">{base_stat}</span>
          </div>
        ))}
      </div>

      <Link to="/" className="back-link">
        ← Back to Pokédex
      </Link>

      <div className="navigation">
        {pokemon.prev_id > 0 && (
          <Link to={`/pokemon/${pokemon.prev_id}`} className="prev-link">
            ← Previous Pokémon
          </Link>
        )}
        <Link to={`/pokemon/${pokemon.next_id}`} className="next-link">
          Next Pokémon →
        </Link>
      </div>
    </div>
  );
}
