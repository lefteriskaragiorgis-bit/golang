package auth

import (
	"context"
	"errors"
	"log"
	"net/http"

	"github.com/lefteriskaragiorgis-bit/golang/internal/admin"
)

type contextKey struct{}

// RequireAdmin only lets requests with a valid session through.
func (h *Handler) RequireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		current := h.currentAdmin(r)
		if current == nil {
			http.Error(w, ErrUnauthenticated.Error(), http.StatusUnauthorized)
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
func (h *Handler) currentAdmin(r *http.Request) *admin.Admin {
	cookie, err := r.Cookie(SessionCookieName)
	if err != nil {
		return nil
	}

	current, err := h.Service.Authenticate(r.Context(), cookie.Value)
	if err != nil {
		if !errors.Is(err, ErrUnauthenticated) {
			log.Printf("Could not check session: %v", err)
		}
		return nil
	}
	return current
}
