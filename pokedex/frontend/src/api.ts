import type { Pokemon, PokemonListItem } from "./types";

export class ApiError extends Error {
  status: number;

  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

// Single place for every backend call. Cookies (the login session) are sent
// automatically because the browser talks to the same origin.
async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(path, init);

  if (!response.ok) {
    const message = (await response.text()).trim();
    throw new ApiError(response.status, message || `Request failed: ${response.status}`);
  }

  if (response.status === 204) {
    return undefined as T;
  }
  return response.json() as Promise<T>;
}

const JSON_HEADERS = { "Content-Type": "application/json" };

// A readable message for the UI, including the browser's "user cancelled" case.
export function errorMessage(err: unknown, fallback: string): string {
  if (err instanceof DOMException && err.name === "NotAllowedError") {
    return "The passkey prompt was cancelled or timed out.";
  }
  if (err instanceof DOMException && err.name === "InvalidStateError") {
    return "This device already has a passkey registered.";
  }
  return err instanceof Error ? err.message : fallback;
}

// ---------- Pokémon ----------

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

// Admin only: needs a login session.
export function updateDescription(id: number, description: string): Promise<Pokemon> {
  return request("/api/admin/pokemon", {
    method: "PUT",
    headers: JSON_HEADERS,
    body: JSON.stringify({ id, description }),
  });
}

// ---------- Auth ----------

export interface Admin {
  username: string;
}

// Who is logged in? Rejects with a 401 ApiError when nobody is.
export function getMe(): Promise<Admin> {
  return request("/api/auth/me");
}

// Creates a passkey.
//  - First admin: pass the ADMIN_SETUP_TOKEN from the server's env.
//  - Already logged in: no token needed; adds another passkey.
export async function registerPasskey(setupToken?: string): Promise<void> {
  // 1. The server sends a challenge plus options (JSON, base64url-encoded).
  const { publicKey } = await request<{
    publicKey: PublicKeyCredentialCreationOptionsJSON;
  }>("/api/auth/register/begin", {
    method: "POST",
    headers: setupToken ? { "X-Setup-Token": setupToken } : {},
  });

  // 2. The browser asks the authenticator (Touch ID, security key, phone...)
  //    to create a key pair for this site and sign the challenge.
  const credential = await navigator.credentials.create({
    publicKey: PublicKeyCredential.parseCreationOptionsFromJSON(publicKey),
  });
  if (!(credential instanceof PublicKeyCredential)) {
    throw new Error("No passkey was created");
  }

  // 3. The server verifies the signed response and stores the public key.
  await request("/api/auth/register/finish", {
    method: "POST",
    headers: JSON_HEADERS,
    body: JSON.stringify(credential.toJSON()),
  });
}

// Signs in with a passkey. On success the server sets the session cookie.
export async function loginWithPasskey(): Promise<Admin> {
  // 1. The server sends a fresh challenge.
  const { publicKey } = await request<{
    publicKey: PublicKeyCredentialRequestOptionsJSON;
  }>("/api/auth/login/begin", { method: "POST" });

  // 2. The browser lets the user pick a passkey for this site and has the
  //    authenticator sign the challenge with its private key.
  const credential = await navigator.credentials.get({
    publicKey: PublicKeyCredential.parseRequestOptionsFromJSON(publicKey),
  });
  if (!(credential instanceof PublicKeyCredential)) {
    throw new Error("No passkey was selected");
  }

  // 3. The server checks the signature against the stored public key.
  return request("/api/auth/login/finish", {
    method: "POST",
    headers: JSON_HEADERS,
    body: JSON.stringify(credential.toJSON()),
  });
}

export function logout(): Promise<void> {
  return request("/api/auth/logout", { method: "POST" });
}
