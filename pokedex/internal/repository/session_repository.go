package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lefteriskaragiorgis-bit/golang/internal/admin"
)

// SessionRepository stores login sessions. Callers pass the SHA-256 hash of
// the session token, never the token itself.
type SessionRepository struct {
	DB *pgxpool.Pool
}

func (r *SessionRepository) Create(
	ctx context.Context,
	tokenHash []byte,
	adminID int64,
	expiresAt time.Time,
) error {
	// Housekeeping: drop sessions that have expired.
	if _, err := r.DB.Exec(ctx, `DELETE FROM sessions WHERE expires_at < NOW()`); err != nil {
		return err
	}

	_, err := r.DB.Exec(ctx, `
        INSERT INTO sessions (token_hash, admin_id, expires_at)
        VALUES ($1, $2, $3)
    `, tokenHash, adminID, expiresAt)
	return err
}

// FindAdmin returns the admin who owns a valid, unexpired session.
func (r *SessionRepository) FindAdmin(ctx context.Context, tokenHash []byte) (*admin.Admin, error) {
	var a admin.Admin

	err := r.DB.QueryRow(ctx, `
        SELECT a.id, a.username, a.user_handle
        FROM sessions s
        JOIN admins a ON a.id = s.admin_id
        WHERE s.token_hash = $1 AND s.expires_at > NOW()
    `, tokenHash).Scan(&a.ID, &a.Username, &a.Handle)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, admin.ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	return &a, nil
}

func (r *SessionRepository) Delete(ctx context.Context, tokenHash []byte) error {
	_, err := r.DB.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, tokenHash)
	return err
}
