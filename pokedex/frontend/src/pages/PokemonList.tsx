import { useEffect, useState } from "react";
import type { FormEvent } from "react";

import { Link } from "react-router";

import { listPokemon, searchPokemon } from "../api";
import { useAuth } from "../auth";
import PokemonCard from "../components/PokemonCard";
import type { PokemonListItem } from "../types";

const LIMIT = 20;

export default function PokemonList() {
  const { admin } = useAuth();
  const [pokemons, setPokemons] = useState<PokemonListItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [done, setDone] = useState(false);
  const [error, setError] = useState("");

  const [query, setQuery] = useState("");
  const [searchResult, setSearchResult] = useState<PokemonListItem | null>(null);
  const [searching, setSearching] = useState(false);
  const [searchError, setSearchError] = useState("");

  // Fetch the next batch. Used for the first page and for "Load more".
  async function load(offset: number, signal?: AbortSignal) {
    setLoading(true);
    setError("");

    try {
      const batch = await listPokemon(LIMIT, offset, signal);
      setPokemons((current) => [...current, ...batch]);
      if (batch.length < LIMIT) setDone(true);
    } catch (err) {
      if (signal?.aborted) return;
      console.error("Error loading Pokémon:", err);
      setError("Could not load Pokémon. Please try again.");
    } finally {
      if (!signal?.aborted) setLoading(false);
    }
  }

  useEffect(() => {
    const controller = new AbortController();
    load(0, controller.signal);
    return () => controller.abort();
  }, []);

  async function handleSearch(event: FormEvent) {
    event.preventDefault();

    const name = query.trim();
    if (!name) return;

    setSearching(true);
    setSearchError("");
    setSearchResult(null);

    try {
      setSearchResult(await searchPokemon(name));
    } catch {
      setSearchError("Pokémon not found");
    } finally {
      setSearching(false);
    }
  }

  return (
    <div className="container">
      <h1 className="page-title">Golang Pokédex</h1>

      <form className="search-form" onSubmit={handleSearch}>
        <input
          type="search"
          placeholder="Search Pokémon by name..."
          value={query}
          onChange={(event) => setQuery(event.target.value)}
          required
        />
        <button type="submit" disabled={searching}>
          Search
        </button>
      </form>

      <div className="search-results">
        {searching && <p>Searching...</p>}
        {searchResult && <PokemonCard pokemon={searchResult} />}
        {searchError && <p role="alert">{searchError}</p>}
      </div>

      <div className="pokemon-list">
        {pokemons.map((pokemon) => (
          <PokemonCard key={pokemon.id} pokemon={pokemon} />
        ))}
      </div>

      <div className="load-more-container">
        {!done && (
          <button
            id="load-more"
            disabled={loading}
            onClick={() => load(pokemons.length)}
          >
            {loading ? "Loading..." : "Load More Pokémon"}
          </button>
        )}
        {done && <p id="end-message">You've reached the end!</p>}
        {error && <p id="error-message">{error}</p>}
      </div>

      <footer className="site-footer">
        <Link to={admin ? "/admin" : "/login"}>{admin ? "Admin" : "Admin sign in"}</Link>
      </footer>
    </div>
  );
}
