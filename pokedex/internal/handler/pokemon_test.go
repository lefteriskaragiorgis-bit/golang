package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lefteriskaragiorgis-bit/golang/internal/admin"
	"github.com/lefteriskaragiorgis-bit/golang/internal/auth"
	"github.com/lefteriskaragiorgis-bit/golang/internal/pokemon"
	"github.com/lefteriskaragiorgis-bit/golang/internal/repository"
	"github.com/lefteriskaragiorgis-bit/golang/internal/seeder"
	"github.com/lefteriskaragiorgis-bit/golang/internal/service"
	"github.com/lefteriskaragiorgis-bit/golang/internal/testutil"
)

var (
	// testServer serves the handler backed by a real Postgres started in TestMain.
	testServer *httptest.Server
	// testDB is the database started in TestMain.
	testDB *pgxpool.Pool
	// testAuthService starts the login sessions the update tests need.
	testAuthService *auth.Service
)

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	ctx := context.Background()

	db, stop, err := testutil.StartPostgres(ctx, "../../migrations")
	if err != nil {
		log.Print(err)
		return 1
	}
	defer stop()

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

	wa, err := webauthn.New(&webauthn.Config{
		RPID:          "localhost",
		RPDisplayName: "Pokédex test",
		RPOrigins:     []string{"http://localhost:8082"},
	})
	if err != nil {
		log.Printf("could not create webauthn: %v", err)
		return 1
	}
	testAuthService = auth.NewService(
		wa,
		&repository.AdminRepository{DB: db},
		&repository.SessionRepository{DB: db},
		"",
	)
	authHandler := auth.NewHandler(testAuthService, false)

	// Mirrors the routes registered in cmd/server/main.go.
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/pokemon", h.List)
	mux.HandleFunc("GET /api/pokemon/search", h.Search)
	mux.HandleFunc("GET /api/pokemon/{id}", h.GetByID)
	mux.HandleFunc("PUT /api/admin/pokemon", authHandler.RequireAdmin(h.Update))

	testServer = httptest.NewServer(mux)
	defer testServer.Close()

	return m.Run()
}

// ensureTestAdmin creates the admin (with a fake passkey) if it does not exist yet.
func ensureTestAdmin(t *testing.T) int64 {
	t.Helper()

	ctx := context.Background()
	var id int64

	err := testDB.QueryRow(ctx, `SELECT id FROM admins WHERE username = $1`, admin.Username).Scan(&id)
	if err == nil {
		return id
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("could not look up admin: %v", err)
	}

	a := &admin.Admin{Username: admin.Username, Handle: []byte("handle")}
	err = (&repository.AdminRepository{DB: testDB}).Create(ctx, a, &webauthn.Credential{ID: []byte("credential")})
	if err != nil {
		t.Fatalf("could not create admin: %v", err)
	}
	return a.ID
}

// sessionCookie logs the test admin in and returns the session cookie.
func sessionCookie(t *testing.T) *http.Cookie {
	t.Helper()

	token, _, err := testAuthService.StartSession(context.Background(), ensureTestAdmin(t))
	if err != nil {
		t.Fatalf("could not start session: %v", err)
	}
	return &http.Cookie{Name: auth.SessionCookieName, Value: token}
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
