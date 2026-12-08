import { Link } from "react-router";

import type { PokemonListItem } from "../types";

export default function PokemonCard({ pokemon }: { pokemon: PokemonListItem }) {
  return (
    <Link className="pokemon-card" to={`/pokemon/${pokemon.id}`}>
      <img
        className="pokemon-image"
        src={pokemon.image_url}
        alt={pokemon.name}
        loading="lazy"
      />
      <span className="pokemon-id">#{String(pokemon.id).padStart(3, "0")}</span>
      <span className="pokemon-name">{pokemon.name}</span>
    </Link>
  );
}
