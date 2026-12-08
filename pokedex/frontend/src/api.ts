import type { Pokemon, PokemonListItem } from "./types";

export class ApiError extends Error {
  status: number;

  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

// Single place for every backend call, so auth headers can be added later.
async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(path, init);

  if (!response.ok) {
    const message = (await response.text()).trim();
    throw new ApiError(response.status, message || `Request failed: ${response.status}`);
  }

  return response.json() as Promise<T>;
}

export function listPokemon(
  limit: number,
  offset: number,
  signal?: AbortSignal,
): Promise<PokemonListItem[]> {
  return request(`/api/pokemon?limit=${limit}&offset=${offset}`, { signal });
}

export function getPokemon(id: string, signal?: AbortSignal): Promise<Pokemon> {
  return request(`/api/pokemon/${encodeURIComponent(id)}`, { signal });
}

export function searchPokemon(name: string): Promise<PokemonListItem> {
  return request(`/api/pokemon/search?name=${encodeURIComponent(name)}`);
}
