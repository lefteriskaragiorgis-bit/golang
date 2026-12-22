package auth

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"
)

const (
	setupTokenHeader    = "X-Setup-Token"
	challengeCookieName = "webauthn_challenge"
	challengeCookieAge  = 5 * 60 // seconds, matches challengeTTL
	// SessionCookieName is the cookie that holds the login session token.
	SessionCookieName = "session"
)

func (h *Handler) writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrSetupDisabled),
		errors.Is(err, ErrRegistrationClosed):
		http.Error(w, err.Error(), http.StatusForbidden)
	case errors.Is(err, ErrInvalidSetupToken):
		http.Error(w, err.Error(), http.StatusUnauthorized)
	case errors.Is(err, ErrChallengeNotFound):
		http.Error(w, err.Error(), http.StatusBadRequest)
	case errors.Is(err, ErrVerificationFailed):
		log.Printf("Passkey verification rejected: %v", err)
		http.Error(w, "Could not verify passkey", http.StatusUnauthorized)
	default:
		log.Printf("Passkey request failed: %v", err)
		http.Error(w, "Something went wrong", http.StatusInternalServerError)
	}
}

func (h *Handler) setChallengeCookie(w http.ResponseWriter, value string, maxAge int) {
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

func (h *Handler) setSessionCookie(w http.ResponseWriter, value string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    value,
		Path:     "/",
		Expires:  expires,
		HttpOnly: true,
		Secure:   h.SecureCookies,
		SameSite: http.SameSiteLaxMode,
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")

	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("Could not encode response: %v", err)
	}
}
