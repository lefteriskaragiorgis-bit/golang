package main

import (
	"context"
	"log"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lefteriskaragiorgis-bit/golang/internal/config"
	"github.com/lefteriskaragiorgis-bit/golang/internal/seeder"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

	db, err := pgxpool.New(context.Background(), cfg.DatabaseURL())
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	if err := db.Ping(context.Background()); err != nil {
		log.Fatal(err)
	}

	pokemonSeeder := seeder.NewPokemonSeeder(db)

	if err := pokemonSeeder.SeedPokemon(context.Background(), "data/pokemon.json"); err != nil {
		log.Fatal(err)
	}

	log.Println("Pokémon import completed")
}
