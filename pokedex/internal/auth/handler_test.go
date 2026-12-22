package auth

import (
	"context"
	"encoding/json"
	"errors"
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
	"github.com/lefteriskaragiorgis-bit/golang/internal/repository"
	"github.com/lefteriskaragiorgis-bit/golang/internal/testutil"
)

const testSetupToken = "test-setup-token"

var (
	// testDB is the database started in TestMain.
	testDB *pgxpool.Pool
	// testHandler is the auth handler served by testServer.
	testHandler *Handler
	// testServer serves testHandler under /api/auth, plus a protected route.
	testServer *httptest.Server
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
	testDB = db

	testHandler, err = newTestHandler(testSetupToken)
	if err != nil {
		log.Printf("could not create auth handler: %v", err)
		return 1
	}

	// Mirrors the routes registered in cmd/server/main.go.
	mux := http.NewServeMux()
	mux.Handle("/api/auth/", http.StripPrefix("/api/auth", testHandler))
	mux.HandleFunc("GET /api/protected", testHandler.RequireAdmin(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	testServer = httptest.NewServer(mux)
	defer testServer.Close()

	return m.Run()
}

func newTestHandler(setupToken string) (*Handler, error) {
	wa, err := webauthn.New(&webauthn.Config{
		RPID:          "localhost",
		RPDisplayName: "Pokédex test",
		RPOrigins:     []string{"http://localhost:8082"},
	})
	if err != nil {
		return nil, err
	}

	return NewHandler(NewService(
		wa,
		&repository.AdminRepository{DB: testDB},
		&repository.SessionRepository{DB: testDB},
		setupToken,
	), false), nil
}

// client does not follow redirects so they can be asserted on.
var client = &http.Client{
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

// do sends a request to testServer with optional cookies.
func do(t *testing.T, method, path, body string, cookies ...*http.Cookie) (*http.Response, string) {
	t.Helper()
	return send(t, method, testServer.URL+path, body, nil, cookies...)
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

	token, _, err := testHandler.Service.StartSession(context.Background(), ensureTestAdmin(t))
	if err != nil {
		t.Fatalf("could not start session: %v", err)
	}
	return &http.Cookie{Name: SessionCookieName, Value: token}
}

// post sends a POST to the given server with optional headers and cookies.
func post(
	t *testing.T,
	baseURL, path, body string,
	headers map[string]string,
	cookies ...*http.Cookie,
) (*http.Response, string) {
	t.Helper()
	return send(t, http.MethodPost, baseURL+path, body, headers, cookies...)
}

func send(
	t *testing.T,
	method, url, body string,
	headers map[string]string,
	cookies ...*http.Cookie,
) (*http.Response, string) {
	t.Helper()

	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatalf("could not build request: %v", err)
	}
	for key, value := range headers {
		req.Header.Set(key, value)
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

func TestRegistrationBegin(t *testing.T) {
	const path = "/api/auth/register/begin"
	withToken := map[string]string{setupTokenHeader: testSetupToken}

	t.Run("missing token", func(t *testing.T) {
		resp, _ := post(t, testServer.URL, path, "", nil)
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("expected status %d, got %d", http.StatusUnauthorized, resp.StatusCode)
		}
	})

	t.Run("wrong token", func(t *testing.T) {
		resp, _ := post(t, testServer.URL, path, "", map[string]string{setupTokenHeader: "nope"})
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("expected status %d, got %d", http.StatusUnauthorized, resp.StatusCode)
		}
	})

	t.Run("valid token", func(t *testing.T) {
		resp, body := post(t, testServer.URL, path, "", withToken)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected status %d, got %d: %s", http.StatusOK, resp.StatusCode, body)
		}

		var got struct {
			PublicKey struct {
				Challenge string `json:"challenge"`
				RP        struct {
					ID string `json:"id"`
				} `json:"rp"`
				User struct {
					Name string `json:"name"`
				} `json:"user"`
				AuthenticatorSelection struct {
					ResidentKey      string `json:"residentKey"`
					UserVerification string `json:"userVerification"`
				} `json:"authenticatorSelection"`
			} `json:"publicKey"`
		}
		if err := json.Unmarshal([]byte(body), &got); err != nil {
			t.Fatalf("could not decode response: %v", err)
		}

		pk := got.PublicKey
		if pk.Challenge == "" || pk.RP.ID != "localhost" || pk.User.Name != admin.Username {
			t.Errorf("unexpected options: %+v", pk)
		}
		if pk.AuthenticatorSelection.ResidentKey != "required" ||
			pk.AuthenticatorSelection.UserVerification != "required" {
			t.Errorf("expected a discoverable, user-verified credential: %+v", pk.AuthenticatorSelection)
		}

		var cookie *http.Cookie
		for _, c := range resp.Cookies() {
			if c.Name == challengeCookieName {
				cookie = c
			}
		}
		if cookie == nil || cookie.Value == "" || !cookie.HttpOnly {
			t.Errorf("expected an httpOnly challenge cookie, got %+v", cookie)
		}
	})

	// Keep last: it creates the admin, which closes registration.
	t.Run("closed once an admin exists", func(t *testing.T) {
		ensureTestAdmin(t)

		resp, _ := post(t, testServer.URL, path, "", withToken)
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("expected status %d, got %d", http.StatusForbidden, resp.StatusCode)
		}
	})
}

func TestRegistrationBegin_Disabled(t *testing.T) {
	h, err := newTestHandler("")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(h)
	defer server.Close()

	// With no ADMIN_SETUP_TOKEN configured, even an empty token must not work.
	resp, _ := post(t, server.URL, "/register/begin", "",
		map[string]string{setupTokenHeader: ""})
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("expected status %d, got %d", http.StatusForbidden, resp.StatusCode)
	}
}

func TestRegistrationFinish(t *testing.T) {
	const path = "/api/auth/register/finish"

	t.Run("without a challenge cookie", func(t *testing.T) {
		resp, _ := post(t, testServer.URL, path, "{}", nil)
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("expected status %d, got %d", http.StatusBadRequest, resp.StatusCode)
		}
	})

	t.Run("with an unknown challenge", func(t *testing.T) {
		resp, _ := post(t, testServer.URL, path, "{}", nil,
			&http.Cookie{Name: challengeCookieName, Value: "unknown"})
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("expected status %d, got %d", http.StatusBadRequest, resp.StatusCode)
		}
	})
}

func TestRegistrationBegin_LoggedIn(t *testing.T) {
	// A logged-in admin can add another passkey without the setup token, and
	// the existing passkey is excluded so it cannot be registered twice.
	resp, body := post(t, testServer.URL, "/api/auth/register/begin", "", nil, sessionCookie(t))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, resp.StatusCode, body)
	}

	var got struct {
		PublicKey struct {
			ExcludeCredentials []struct{ ID string } `json:"excludeCredentials"`
		} `json:"publicKey"`
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("could not decode response: %v", err)
	}
	if len(got.PublicKey.ExcludeCredentials) != 1 {
		t.Errorf("expected 1 excluded credential, got %d", len(got.PublicKey.ExcludeCredentials))
	}
}

func TestLoginBegin(t *testing.T) {
	resp, body := post(t, testServer.URL, "/api/auth/login/begin", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, resp.StatusCode, body)
	}

	var got struct {
		PublicKey struct {
			Challenge        string `json:"challenge"`
			RPID             string `json:"rpId"`
			UserVerification string `json:"userVerification"`
			AllowCredentials []any  `json:"allowCredentials"`
		} `json:"publicKey"`
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("could not decode response: %v", err)
	}

	pk := got.PublicKey
	if pk.Challenge == "" || pk.RPID != "localhost" || pk.UserVerification != "required" {
		t.Errorf("unexpected options: %+v", pk)
	}
	// No username is sent, so the browser must offer all of its passkeys.
	if len(pk.AllowCredentials) != 0 {
		t.Errorf("expected no allowCredentials, got %v", pk.AllowCredentials)
	}

	found := false
	for _, c := range resp.Cookies() {
		found = found || (c.Name == challengeCookieName && c.Value != "" && c.HttpOnly)
	}
	if !found {
		t.Errorf("expected an httpOnly challenge cookie")
	}
}

func TestLoginFinish(t *testing.T) {
	const path = "/api/auth/login/finish"

	t.Run("without a challenge cookie", func(t *testing.T) {
		resp, _ := post(t, testServer.URL, path, "{}", nil)
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("expected status %d, got %d", http.StatusBadRequest, resp.StatusCode)
		}
	})

	t.Run("with an unknown challenge", func(t *testing.T) {
		resp, _ := post(t, testServer.URL, path, "{}", nil,
			&http.Cookie{Name: challengeCookieName, Value: "unknown"})
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("expected status %d, got %d", http.StatusBadRequest, resp.StatusCode)
		}
	})

	t.Run("with a real challenge but a bogus response", func(t *testing.T) {
		begin, _ := post(t, testServer.URL, "/api/auth/login/begin", "", nil)
		var challenge *http.Cookie
		for _, c := range begin.Cookies() {
			if c.Name == challengeCookieName {
				challenge = c
			}
		}
		if challenge == nil {
			t.Fatal("no challenge cookie")
		}

		resp, _ := post(t, testServer.URL, path, "{}", nil, challenge)
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("expected status %d, got %d", http.StatusUnauthorized, resp.StatusCode)
		}
		for _, c := range resp.Cookies() {
			if c.Name == SessionCookieName && c.Value != "" {
				t.Errorf("a failed login must not set a session")
			}
		}
	})
}

func TestAdminEndpointsRequireSession(t *testing.T) {
	t.Run("protected route without a session", func(t *testing.T) {
		resp, _ := do(t, http.MethodGet, "/api/protected", "")
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("expected status %d, got %d", http.StatusUnauthorized, resp.StatusCode)
		}
	})

	t.Run("protected route with an invalid session", func(t *testing.T) {
		resp, _ := do(t, http.MethodGet, "/api/protected", "",
			&http.Cookie{Name: SessionCookieName, Value: "made-up"})
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("expected status %d, got %d", http.StatusUnauthorized, resp.StatusCode)
		}
	})

	t.Run("me without a session", func(t *testing.T) {
		resp, _ := do(t, http.MethodGet, "/api/auth/me", "")
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("expected status %d, got %d", http.StatusUnauthorized, resp.StatusCode)
		}
	})

	t.Run("me with a session", func(t *testing.T) {
		resp, body := do(t, http.MethodGet, "/api/auth/me", "", sessionCookie(t))
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected status %d, got %d", http.StatusOK, resp.StatusCode)
		}
		if !strings.Contains(body, admin.Username) {
			t.Errorf("unexpected body: %s", body)
		}
	})
}

func TestLogout(t *testing.T) {
	cookie := sessionCookie(t)

	resp, _ := post(t, testServer.URL, "/api/auth/logout", "", nil, cookie)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected status %d, got %d", http.StatusNoContent, resp.StatusCode)
	}

	// The old cookie value must now be useless, even if a client keeps sending it.
	resp, _ = do(t, http.MethodGet, "/api/auth/me", "", cookie)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("expected status %d after logout, got %d", http.StatusUnauthorized, resp.StatusCode)
	}

	// Logging out without a session is harmless.
	resp, _ = post(t, testServer.URL, "/api/auth/logout", "", nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Errorf("expected status %d, got %d", http.StatusNoContent, resp.StatusCode)
	}
}
