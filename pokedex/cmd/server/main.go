package main

import (
	"context"
	"log"
	"net/http"

	"github.com/go-webauthn/webauthn/webauthn"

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
	authService := service.NewAuthService(
		webAuthn,
		adminRepository,
		sessionRepository,
		cfg.AdminSetupToken,
	)

	pokemonHandler := &handler.PokemonHandler{Service: pokemonService}
	authHandler := &handler.AuthHandler{
		Service:       authService,
		SecureCookies: cfg.AppEnv == "production",
	}

	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/pokemon", pokemonHandler.List)
	mux.HandleFunc("GET /api/pokemon/search", pokemonHandler.Search)
	mux.HandleFunc("GET /api/pokemon/{id}", pokemonHandler.GetByID)

	// mux.Handle("/api/auth", http.StripPrefix("/api/auth", auth.Handler))
	
	mux.HandleFunc("POST /api/auth/register/begin", authHandler.BeginRegistration)
	mux.HandleFunc("POST /api/auth/register/finish", authHandler.FinishRegistration)
	mux.HandleFunc("POST /api/auth/login/begin", authHandler.BeginLogin)
	mux.HandleFunc("POST /api/auth/login/finish", authHandler.FinishLogin)
	mux.HandleFunc("POST /api/auth/logout", authHandler.Logout)
	mux.HandleFunc("GET /api/auth/me", authHandler.RequireAdmin(authHandler.Me))

	// Everything under /api/admin needs a login session.
	mux.HandleFunc("PUT /api/admin/pokemon", authHandler.RequireAdmin(pokemonHandler.Update))

	log.Fatal(http.ListenAndServe(":8081", mux))
}
