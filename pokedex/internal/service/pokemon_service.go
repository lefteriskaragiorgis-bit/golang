package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/lefteriskaragiorgis-bit/golang/internal/pokemon"
	"github.com/lefteriskaragiorgis-bit/golang/internal/repository"
)

type PokemonService struct {
	Repository *repository.PokemonRepository
}

func (s *PokemonService) List(
	ctx context.Context,
	limit int,
	offset int,
) ([]pokemon.PokemonListItem, error) {
	pokemons, err := s.Repository.List(ctx, limit, offset)
	if err != nil {
		return nil, err
	}
	return pokemons, nil
}

func (s *PokemonService) GetByID(
	ctx context.Context,
	id int,
) (pokemon.Pokemon, error) {
	p, err := s.Repository.FindByID(ctx, fmt.Sprintf("%d", id))
	if err != nil {
		return pokemon.Pokemon{}, err
	}

	setNeighbours(p)
	return *p, nil
}

// setNeighbours fills in the ids of the previous and next Pokémon.
func setNeighbours(p *pokemon.Pokemon) {
	p.NextID = p.ID + 1
	if p.ID > 1 {
		p.PrevID = p.ID - 1
	}
}

func (s *PokemonService) GetPokemonByName(
	ctx context.Context,
	name string,
) (pokemon.PokemonListItem, error) {
	name = strings.ToLower(strings.TrimSpace(name))

	if name == "" {
		return pokemon.PokemonListItem{}, fmt.Errorf("pokemon name cannot be empty")
	}

	p, err := s.Repository.SearchPokemonByName(ctx, name)
	if err != nil {
		return pokemon.PokemonListItem{}, err
	}

	return *p, nil
}

func (s *PokemonService) Update(
	ctx context.Context,
	pokemon pokemon.PokemonUpdateRequest,
) (*pokemon.Pokemon, error) {
	existingPokemon, err := s.Repository.FindByID(ctx, fmt.Sprintf("%d", pokemon.ID))
	if err != nil {
		return nil, err
	}

	existingPokemon.Description = pokemon.Description

	err = s.Repository.UpdatePokemon(ctx, existingPokemon)
	if err != nil {
		return nil, err
	}

	fmt.Printf("Updated Pokémon %s in database\n", existingPokemon.Name)
	setNeighbours(existingPokemon)
	return existingPokemon, nil
}
