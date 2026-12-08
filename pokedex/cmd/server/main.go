package main

import (
	"context"
	"log"
	"net/http"

	"github.com/lefteriskaragiorgis-bit/golang/internal/config"
	"github.com/lefteriskaragiorgis-bit/golang/internal/handler"
	"github.com/lefteriskaragiorgis-bit/golang/internal/repository"
	"github.com/lefteriskaragiorgis-bit/golang/internal/service"
)

func main() {
	db, err := config.ConnectDB(context.Background())
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	repository := &repository.PokemonRepository{DB: db}
	service := &service.PokemonService{Repository: repository}

	pokemonHandler := &handler.PokemonHandler{Service: service}

	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/pokemon", pokemonHandler.List)
	mux.HandleFunc("GET /api/pokemon/search", pokemonHandler.Search)
	mux.HandleFunc("GET /api/pokemon/{id}", pokemonHandler.GetByID)

	mux.HandleFunc("PUT /api/admin/pokemon", pokemonHandler.Update)

	log.Fatal(http.ListenAndServe(":8081", mux))
}
