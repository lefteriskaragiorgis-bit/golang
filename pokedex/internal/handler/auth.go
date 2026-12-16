package handler

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/lefteriskaragiorgis-bit/golang/internal/admin"
	"github.com/lefteriskaragiorgis-bit/golang/internal/service"
)

const (
	setupTokenHeader    = "X-Setup-Token"
	challengeCookieName = "webauthn_challenge"
	challengeCookieAge  = 5 * 60 // seconds, matches the service's challenge TTL
	sessionCookieName   = "session"
)

type AuthHandler struct {
	Service *service.AuthService
	// SecureCookies marks cookies HTTPS-only. Enable outside local development.
	SecureCookies bool
}

// ---------- Registration ----------

// BeginRegistration starts creating a passkey. It needs either the setup token
// (first admin) or a login session (adding another passkey).
func (h *AuthHandler) BeginRegistration(w http.ResponseWriter, r *http.Request) {
	// A valid session is optional here; without one the setup token is used.
	current := h.currentAdmin(r)

	options, challengeID, err := h.Service.BeginRegistration(
		r.Context(),
		r.Header.Get(setupTokenHeader),
		current,
	)
	if err != nil {
		h.writeAuthError(w, err)
		return
	}

	h.setChallengeCookie(w, challengeID, challengeCookieAge)
	writeJSON(w, options)
}

// FinishRegistration receives the authenticator's response and stores the passkey.
func (h *AuthHandler) FinishRegistration(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(challengeCookieName)
	if err != nil {
		http.Error(w, "No registration in progress", http.StatusBadRequest)
		return
	}

	// The challenge is single-use, so the cookie is cleared whatever happens.
	h.setChallengeCookie(w, "", -1)

	if err := h.Service.FinishRegistration(r.Context(), cookie.Value, r); err != nil {
		h.writeAuthError(w, err)
		return
	}

	w.WriteHeader(http.StatusCreated)
	writeJSON(w, map[string]string{"username": admin.Username})
}

// ---------- Login ----------

// BeginLogin starts a passkey login.
func (h *AuthHandler) BeginLogin(w http.ResponseWriter, r *http.Request) {
	options, challengeID, err := h.Service.BeginLogin()
	if err != nil {
		h.writeAuthError(w, err)
		return
	}

	h.setChallengeCookie(w, challengeID, challengeCookieAge)
	writeJSON(w, options)
}

// FinishLogin verifies the signed challenge and sets the session cookie.
func (h *AuthHandler) FinishLogin(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(challengeCookieName)
	if err != nil {
		http.Error(w, "No login in progress", http.StatusBadRequest)
		return
	}

	h.setChallengeCookie(w, "", -1)

	token, expiresAt, err := h.Service.FinishLogin(r.Context(), cookie.Value, r)
	if err != nil {
		h.writeAuthError(w, err)
		return
	}

	h.setSessionCookie(w, token, expiresAt)
	writeJSON(w, map[string]string{"username": admin.Username})
}

// Logout ends the session and clears the cookie.
func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookieName); err == nil {
		if err := h.Service.Logout(r.Context(), cookie.Value); err != nil {
			log.Printf("Could not delete session: %v", err)
		}
	}

	h.setSessionCookie(w, "", time.Unix(0, 0))
	w.WriteHeader(http.StatusNoContent)
}

// Me returns the logged-in admin. Used by the frontend to check the session.
func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	current := adminFromContext(r.Context())
	writeJSON(w, map[string]string{"username": current.Username})
}

// ---------- Middleware ----------

type contextKey struct{}

// RequireAdmin only lets requests with a valid session through.
func (h *AuthHandler) RequireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		current := h.currentAdmin(r)
		if current == nil {
			http.Error(w, service.ErrUnauthenticated.Error(), http.StatusUnauthorized)
			return
		}

		ctx := context.WithValue(r.Context(), contextKey{}, current)
		next(w, r.WithContext(ctx))
	}
}

func adminFromContext(ctx context.Context) *admin.Admin {
	current, _ := ctx.Value(contextKey{}).(*admin.Admin)
	return current
}

// currentAdmin returns the admin for the request's session cookie, or nil.
func (h *AuthHandler) currentAdmin(r *http.Request) *admin.Admin {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		return nil
	}

	current, err := h.Service.Authenticate(r.Context(), cookie.Value)
	if err != nil {
		if !errors.Is(err, service.ErrUnauthenticated) {
			log.Printf("Could not check session: %v", err)
		}
		return nil
	}
	return current
}

// ---------- Helpers ----------

func (h *AuthHandler) writeAuthError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, service.ErrSetupDisabled),
		errors.Is(err, service.ErrRegistrationClosed):
		http.Error(w, err.Error(), http.StatusForbidden)
	case errors.Is(err, service.ErrInvalidSetupToken):
		http.Error(w, err.Error(), http.StatusUnauthorized)
	case errors.Is(err, service.ErrChallengeNotFound):
		http.Error(w, err.Error(), http.StatusBadRequest)
	case errors.Is(err, service.ErrVerificationFailed):
		log.Printf("Passkey verification rejected: %v", err)
		http.Error(w, "Could not verify passkey", http.StatusUnauthorized)
	default:
		log.Printf("Passkey request failed: %v", err)
		http.Error(w, "Something went wrong", http.StatusInternalServerError)
	}
}

func (h *AuthHandler) setChallengeCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     challengeCookieName,
		Value:    value,
		Path:     "/api/auth",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   h.SecureCookies,
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *AuthHandler) setSessionCookie(w http.ResponseWriter, value string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    value,
		Path:     "/",
		Expires:  expires,
		HttpOnly: true,
		Secure:   h.SecureCookies,
		SameSite: http.SameSiteLaxMode,
	})
}
