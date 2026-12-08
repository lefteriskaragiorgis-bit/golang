// Mirrors internal/pokemon/pokemon.go.

export interface PokemonListItem {
  id: number;
  name: string;
  image_url: string;
}

export interface NamedResource {
  name: string;
  url: string;
}

export interface Pokemon {
  id: number;
  name: string;
  height: number;
  weight: number;
  description?: string;
  next_id: number;
  prev_id: number; // 0 when there is no previous Pokémon
  types: { slot: number; type: NamedResource }[];
  stats: { base_stat: number; effort: number; stat: NamedResource }[];
  sprites: {
    other: { "official-artwork": { front_default: string } };
  };
}
