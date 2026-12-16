package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ory/dockertest/v3"
	"github.com/ory/dockertest/v3/docker"

	"github.com/lefteriskaragiorgis-bit/golang/internal/migrate"
	"github.com/lefteriskaragiorgis-bit/golang/internal/pokemon"
	"github.com/lefteriskaragiorgis-bit/golang/internal/repository"
	"github.com/lefteriskaragiorgis-bit/golang/internal/seeder"
	"github.com/lefteriskaragiorgis-bit/golang/internal/service"
)

// testServer serves the handler backed by a real Postgres started in TestMain.
var testServer *httptest.Server

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	ctx := context.Background()

	pool, err := dockertest.NewPool("")
	if err != nil {
		log.Printf("could not construct dockertest pool: %v", err)
		return 1
	}
	if err := pool.Client.Ping(); err != nil {
		log.Printf("could not connect to docker: %v", err)
		return 1
	}

	resource, err := pool.RunWithOptions(&dockertest.RunOptions{
		Repository: "postgres",
		Tag:        "18-alpine",
		Env: []string{
			"POSTGRES_USER=test",
			"POSTGRES_PASSWORD=test",
			"POSTGRES_DB=pokedex_test",
		},
	}, func(hc *docker.HostConfig) {
		hc.AutoRemove = true
		hc.RestartPolicy = docker.RestartPolicy{Name: "no"}
	})
	if err != nil {
		log.Printf("could not start postgres: %v", err)
		return 1
	}
	defer func() {
		if err := pool.Purge(resource); err != nil {
			log.Printf("could not purge postgres container: %v", err)
		}
	}()

	// Kill the container even if the tests hang.
	_ = resource.Expire(120)

	dsn := (&url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword("test", "test"),
		Host:     resource.GetHostPort("5432/tcp"),
		Path:     "pokedex_test",
		RawQuery: "sslmode=disable",
	}).String()

	var db *pgxpool.Pool
	pool.MaxWait = 60 * time.Second
	if err := pool.Retry(func() error {
		p, err := pgxpool.New(ctx, dsn)
		if err != nil {
			return err
		}
		if err := p.Ping(ctx); err != nil {
			p.Close()
			return err
		}
		db = p
		return nil
	}); err != nil {
		log.Printf("could not connect to postgres: %v", err)
		return 1
	}
	defer db.Close()

	if err := migrate.NewMigrationRunner(db, "../../migrations").Up(ctx); err != nil {
		log.Printf("could not run migrations: %v", err)
		return 1
	}

	if err := seeder.NewPokemonSeeder(db).SeedPokemon(ctx, "testdata/pokemon.json"); err != nil {
		log.Printf("could not seed database: %v", err)
		return 1
	}

	testDB = db

	h := &PokemonHandler{
		Service: &service.PokemonService{
			Repository: &repository.PokemonRepository{DB: db},
		},
	}

	// Mirrors the routes registered in cmd/server/main.go.
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/pokemon", h.List)
	mux.HandleFunc("GET /api/pokemon/search", h.Search)
	mux.HandleFunc("GET /api/pokemon/{id}", h.GetByID)

	auth, err := newTestAuthHandler(testSetupToken)
	if err != nil {
		log.Printf("could not create auth handler: %v", err)
		return 1
	}
	testAuth = auth
	mux.HandleFunc("POST /api/auth/register/begin", auth.BeginRegistration)
	mux.HandleFunc("POST /api/auth/register/finish", auth.FinishRegistration)
	mux.HandleFunc("POST /api/auth/login/begin", auth.BeginLogin)
	mux.HandleFunc("POST /api/auth/login/finish", auth.FinishLogin)
	mux.HandleFunc("POST /api/auth/logout", auth.Logout)
	mux.HandleFunc("GET /api/auth/me", auth.RequireAdmin(auth.Me))
	mux.HandleFunc("PUT /api/admin/pokemon", auth.RequireAdmin(h.Update))

	testServer = httptest.NewServer(mux)
	defer testServer.Close()

	return m.Run()
}

// client does not follow redirects so they can be asserted on.
var client = &http.Client{
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

func do(t *testing.T, method, path, body string, cookies ...*http.Cookie) (*http.Response, string) {
	t.Helper()

	req, err := http.NewRequest(method, testServer.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatalf("could not build request: %v", err)
	}

	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}

	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("could not read response: %v", err)
	}

	return resp, string(data)
}

func TestList(t *testing.T) {
	tests := []struct {
		name      string
		query     string
		wantNames []string
	}{
		{"defaults", "", []string{"bulbasaur", "ivysaur", "pikachu"}},
		{"limit", "?limit=2", []string{"bulbasaur", "ivysaur"}},
		{"offset", "?limit=2&offset=1", []string{"ivysaur", "pikachu"}},
		{"offset past end", "?offset=10", []string{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, body := do(t, http.MethodGet, "/api/pokemon"+tt.query, "")

			if resp.StatusCode != http.StatusOK {
				t.Fatalf("expected status %d, got %d", http.StatusOK, resp.StatusCode)
			}
			if ct := resp.Header.Get("Content-Type"); ct != "application/json" {
				t.Errorf("expected application/json, got %s", ct)
			}

			var got []pokemon.PokemonListItem
			if err := json.Unmarshal([]byte(body), &got); err != nil {
				t.Fatalf("could not decode response: %v", err)
			}

			if len(got) != len(tt.wantNames) {
				t.Fatalf("expected %d pokemon, got %d", len(tt.wantNames), len(got))
			}
			for i, name := range tt.wantNames {
				if got[i].Name != name {
					t.Errorf("item %d: expected %q, got %q", i, name, got[i].Name)
				}
			}
		})
	}
}

func TestList_ImageURL(t *testing.T) {
	_, body := do(t, http.MethodGet, "/api/pokemon?limit=1", "")

	var got []pokemon.PokemonListItem
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("could not decode response: %v", err)
	}

	if got[0].ID != 1 || got[0].ImageURL != "https://img.test/1.png" {
		t.Errorf("unexpected item: %+v", got[0])
	}
}

func TestList_InvalidParams(t *testing.T) {
	resp, _ := do(t, http.MethodGet, "/api/pokemon?limit=1000", "")
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d", http.StatusBadRequest, resp.StatusCode)
	}
}

func getPokemon(t *testing.T, path string) (*http.Response, pokemon.Pokemon) {
	t.Helper()

	resp, body := do(t, http.MethodGet, path, "")

	var got pokemon.Pokemon
	if resp.StatusCode == http.StatusOK {
		if err := json.Unmarshal([]byte(body), &got); err != nil {
			t.Fatalf("could not decode response: %v", err)
		}
	}
	return resp, got
}

func TestGetByID(t *testing.T) {
	resp, got := getPokemon(t, "/api/pokemon/2")

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, resp.StatusCode)
	}
	if got.ID != 2 || got.Name != "ivysaur" {
		t.Errorf("unexpected pokemon: %+v", got)
	}
	if got.PrevID != 1 || got.NextID != 3 {
		t.Errorf("expected prev 1 and next 3, got prev %d and next %d", got.PrevID, got.NextID)
	}
	if got.Sprites.Other.OfficialArtwork.FrontDefault != "https://img.test/2.png" {
		t.Errorf("unexpected artwork: %q", got.Sprites.Other.OfficialArtwork.FrontDefault)
	}
	if len(got.Types) == 0 || len(got.Stats) == 0 {
		t.Errorf("expected types and stats, got %+v", got)
	}
}

func TestGetByID_First(t *testing.T) {
	resp, got := getPokemon(t, "/api/pokemon/1")

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, resp.StatusCode)
	}
	if got.PrevID != 0 {
		t.Errorf("first pokemon should not have a previous id, got %d", got.PrevID)
	}
}

func TestGetByID_Invalid(t *testing.T) {
	for _, id := range []string{"abc", "0", "-1"} {
		t.Run(id, func(t *testing.T) {
			resp, _ := do(t, http.MethodGet, "/api/pokemon/"+id, "")
			if resp.StatusCode != http.StatusBadRequest {
				t.Errorf("expected status %d, got %d", http.StatusBadRequest, resp.StatusCode)
			}
		})
	}
}

func TestGetByID_NotFound(t *testing.T) {
	resp, _ := do(t, http.MethodGet, "/api/pokemon/999", "")
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("expected status %d, got %d", http.StatusNotFound, resp.StatusCode)
	}
}

func TestSearch(t *testing.T) {
	tests := []struct {
		name  string
		query string
	}{
		{"exact", "pikachu"},
		{"case and whitespace insensitive", "%20PiKaChu%20"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, body := do(t, http.MethodGet, "/api/pokemon/search?name="+tt.query, "")

			if resp.StatusCode != http.StatusOK {
				t.Fatalf("expected status %d, got %d", http.StatusOK, resp.StatusCode)
			}
			if ct := resp.Header.Get("Content-Type"); ct != "application/json" {
				t.Errorf("expected application/json, got %s", ct)
			}

			var got pokemon.PokemonListItem
			if err := json.Unmarshal([]byte(body), &got); err != nil {
				t.Fatalf("could not decode response: %v", err)
			}

			if got.ID != 25 || got.Name != "pikachu" || got.ImageURL != "https://img.test/25.png" {
				t.Errorf("unexpected pokemon: %+v", got)
			}
		})
	}
}

func TestSearch_MissingName(t *testing.T) {
	for _, query := range []string{"", "?name=", "?name=%20%20"} {
		t.Run(query, func(t *testing.T) {
			resp, _ := do(t, http.MethodGet, "/api/pokemon/search"+query, "")
			if resp.StatusCode != http.StatusBadRequest {
				t.Errorf("expected status %d, got %d", http.StatusBadRequest, resp.StatusCode)
			}
		})
	}
}

func TestSearch_NotFound(t *testing.T) {
	resp, _ := do(t, http.MethodGet, "/api/pokemon/search?name=missingno", "")
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("expected status %d, got %d", http.StatusNotFound, resp.StatusCode)
	}
}

// TestUpdate modifies pokemon 25 only; no other test depends on its description.
func TestUpdate(t *testing.T) {
	const description = "Electric mouse pokémon"

	resp, body := do(t, http.MethodPut, "/api/admin/pokemon",
		fmt.Sprintf(`{"id": 25, "description": %q}`, description), sessionCookie(t))

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, resp.StatusCode, body)
	}

	var updated pokemon.Pokemon
	if err := json.Unmarshal([]byte(body), &updated); err != nil {
		t.Fatalf("could not decode response: %v", err)
	}
	if updated.ID != 25 || updated.Description != description {
		t.Errorf("unexpected response: %+v", updated)
	}

	// The change must be persisted and returned by the detail endpoint.
	_, persisted := getPokemon(t, "/api/pokemon/25")
	if persisted.Description != description {
		t.Errorf("expected persisted description %q, got %q", description, persisted.Description)
	}
}

func TestUpdate_InvalidBody(t *testing.T) {
	resp, _ := do(t, http.MethodPut, "/api/admin/pokemon", "not json", sessionCookie(t))
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d", http.StatusBadRequest, resp.StatusCode)
	}
}

func TestUpdate_NotFound(t *testing.T) {
	resp, _ := do(t, http.MethodPut, "/api/admin/pokemon", `{"id": 999, "description": "x"}`, sessionCookie(t))
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("expected status %d, got %d", http.StatusNotFound, resp.StatusCode)
	}
}
