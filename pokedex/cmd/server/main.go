package main

import (
	"context"
	"log"
	"net/http"

	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/lefteriskaragiorgis-bit/golang/internal/auth"
	"github.com/lefteriskaragiorgis-bit/golang/internal/config"
	"github.com/lefteriskaragiorgis-bit/golang/internal/handler"
	"github.com/lefteriskaragiorgis-bit/golang/internal/repository"
	"github.com/lefteriskaragiorgis-bit/golang/internal/service"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

	db, err := cfg.ConnectDB(context.Background())
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	webAuthn, err := webauthn.New(&webauthn.Config{
		RPID:          cfg.WebAuthnRPID,
		RPDisplayName: cfg.WebAuthnRPName,
		RPOrigins:     []string{cfg.WebAuthnOrigin},
	})
	if err != nil {
		log.Fatal(err)
	}

	pokemonRepository := &repository.PokemonRepository{DB: db}
	adminRepository := &repository.AdminRepository{DB: db}
	sessionRepository := &repository.SessionRepository{DB: db}

	pokemonService := &service.PokemonService{Repository: pokemonRepository}
	authService := auth.NewService(
		webAuthn,
		adminRepository,
		sessionRepository,
		cfg.AdminSetupToken,
	)

	pokemonHandler := &handler.PokemonHandler{Service: pokemonService}
	authHandler := auth.NewHandler(authService, cfg.AppEnv == "production")

	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/pokemon", pokemonHandler.List)
	mux.HandleFunc("GET /api/pokemon/search", pokemonHandler.Search)
	mux.HandleFunc("GET /api/pokemon/{id}", pokemonHandler.GetByID)

	mux.Handle("/api/auth/", http.StripPrefix("/api/auth", authHandler))

	// Everything under /api/admin needs a login session.
	mux.HandleFunc("PUT /api/admin/pokemon", authHandler.RequireAdmin(pokemonHandler.Update))

	log.Fatal(http.ListenAndServe(":8081", mux))
}
