package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/lefteriskaragiorgis-bit/golang/internal/pokemon"
	"github.com/lefteriskaragiorgis-bit/golang/internal/service"
)

const (
	defaultLimit = 20
	maxLimit     = 100
)

type PokemonHandler struct {
	Service *service.PokemonService
}

func (h *PokemonHandler) List(w http.ResponseWriter, r *http.Request) {
	log.Printf("Received request: %s %s", r.Method, r.URL.String())

	limit, offset, err := parseListQueryParams(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	pokemons, err := h.Service.List(r.Context(), limit, offset)
	if err != nil {
		http.Error(w, "Could not retrieve Pokémon", http.StatusInternalServerError)
		return
	}

	writeJSON(w, pokemons)
}

func parseListQueryParams(r *http.Request) (int, int, error) {
	limit, offset := defaultLimit, 0

	if value := r.URL.Query().Get("limit"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 || parsed > maxLimit {
			return 0, 0, fmt.Errorf("invalid limit")
		}
		limit = parsed
	}

	if value := r.URL.Query().Get("offset"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 0 {
			return 0, 0, fmt.Errorf("invalid offset")
		}
		offset = parsed
	}

	return limit, offset, nil
}

func (h *PokemonHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	log.Printf("Received request: %s %s", r.Method, r.URL.String())

	id := r.PathValue("id")

	pokemonID, err := strconv.Atoi(id)
	if err != nil || pokemonID < 1 {
		http.Error(w, "Invalid Pokémon ID", http.StatusBadRequest)
		return
	}

	p, err := h.Service.GetByID(r.Context(), pokemonID)
	if errors.Is(err, pokemon.ErrNotFound) {
		http.Error(w, "Pokémon not found", http.StatusNotFound)
		return
	}
	if err != nil {
		log.Printf("Error handling fetch: %s %s", err, r.URL.String())
		http.Error(w, "Could not retrieve Pokémon", http.StatusInternalServerError)
		return
	}

	writeJSON(w, p)
}

func (h *PokemonHandler) Search(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")

	if strings.TrimSpace(name) == "" {
		http.Error(w, "Pokemon name is required", http.StatusBadRequest)
		return
	}

	p, err := h.Service.GetPokemonByName(r.Context(), name)
	if errors.Is(err, pokemon.ErrNotFound) {
		http.Error(w, "Pokemon not found", http.StatusNotFound)
		return
	}
	if err != nil {
		log.Printf("Error handling search: %s %s", err, r.URL.String())
		http.Error(w, "Could not search Pokémon", http.StatusInternalServerError)
		return
	}

	writeJSON(w, p)
}

func (h *PokemonHandler) Update(w http.ResponseWriter, r *http.Request) {
	log.Printf("Received request: %s %s", r.Method, r.URL.String())

	var req pokemon.PokemonUpdateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	updatedPokemon, err := h.Service.Update(r.Context(), req)
	if errors.Is(err, pokemon.ErrNotFound) {
		http.Error(w, "Pokémon not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "Could not update Pokémon", http.StatusInternalServerError)
		return
	}

	writeJSON(w, updatedPokemon)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")

	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("Could not encode response: %v", err)
	}
}
