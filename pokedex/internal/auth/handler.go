package auth

import (
	"log"
	"net/http"
	"time"

	"github.com/lefteriskaragiorgis-bit/golang/internal/admin"
)

// Handler serves the passkey endpoints. Mount it under /api/auth:
//
//	mux.Handle("/api/auth/", http.StripPrefix("/api/auth", handler))
type Handler struct {
	Service *Service
	// SecureCookies marks cookies HTTPS-only. Enable outside local development.
	SecureCookies bool

	mux *http.ServeMux
}

func NewHandler(service *Service, secureCookies bool) *Handler {
	h := &Handler{Service: service, SecureCookies: secureCookies}

	h.mux = http.NewServeMux()
	h.mux.HandleFunc("POST /register/begin", h.BeginRegistration)
	h.mux.HandleFunc("POST /register/finish", h.FinishRegistration)
	h.mux.HandleFunc("POST /login/begin", h.BeginLogin)
	h.mux.HandleFunc("POST /login/finish", h.FinishLogin)
	h.mux.HandleFunc("POST /logout", h.Logout)
	h.mux.HandleFunc("GET /me", h.RequireAdmin(h.Me))

	return h
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mux.ServeHTTP(w, r)
}

// BeginRegistration starts creating a passkey. It needs either the setup token
// (first admin) or a login session (adding another passkey).
func (h *Handler) BeginRegistration(w http.ResponseWriter, r *http.Request) {
	// A valid session is optional here; without one the setup token is used.
	current := h.currentAdmin(r)

	options, challengeID, err := h.Service.BeginRegistration(
		r.Context(),
		r.Header.Get(setupTokenHeader),
		current,
	)
	if err != nil {
		h.writeError(w, err)
		return
	}

	h.setChallengeCookie(w, challengeID, challengeCookieAge)
	writeJSON(w, options)
}

// FinishRegistration receives the authenticator's response and stores the passkey.
func (h *Handler) FinishRegistration(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(challengeCookieName)
	if err != nil {
		http.Error(w, "No registration in progress", http.StatusBadRequest)
		return
	}

	// The challenge is single-use, so the cookie is cleared whatever happens.
	h.setChallengeCookie(w, "", -1)

	if err := h.Service.FinishRegistration(r.Context(), cookie.Value, r); err != nil {
		h.writeError(w, err)
		return
	}

	w.WriteHeader(http.StatusCreated)
	writeJSON(w, map[string]string{"username": admin.Username})
}

// BeginLogin starts a passkey login.
func (h *Handler) BeginLogin(w http.ResponseWriter, r *http.Request) {
	options, challengeID, err := h.Service.BeginLogin()
	if err != nil {
		h.writeError(w, err)
		return
	}

	h.setChallengeCookie(w, challengeID, challengeCookieAge)
	writeJSON(w, options)
}

// FinishLogin verifies the signed challenge and sets the session cookie.
func (h *Handler) FinishLogin(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(challengeCookieName)
	if err != nil {
		http.Error(w, "No login in progress", http.StatusBadRequest)
		return
	}

	h.setChallengeCookie(w, "", -1)

	token, expiresAt, err := h.Service.FinishLogin(r.Context(), cookie.Value, r)
	if err != nil {
		h.writeError(w, err)
		return
	}

	h.setSessionCookie(w, token, expiresAt)
	writeJSON(w, map[string]string{"username": admin.Username})
}

// Logout ends the session and clears the cookie.
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(SessionCookieName); err == nil {
		if err := h.Service.Logout(r.Context(), cookie.Value); err != nil {
			log.Printf("Could not delete session: %v", err)
		}
	}

	h.setSessionCookie(w, "", time.Unix(0, 0))
	w.WriteHeader(http.StatusNoContent)
}

// Me returns the logged-in admin. Used by the frontend to check the session.
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	current := adminFromContext(r.Context())
	writeJSON(w, map[string]string{"username": current.Username})
}
