package repository

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lefteriskaragiorgis-bit/golang/internal/admin"
)

// dbtx is satisfied by both *pgxpool.Pool and pgx.Tx.
type dbtx interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type AdminRepository struct {
	DB *pgxpool.Pool
}

// Exists reports whether any admin account has been created.
func (r *AdminRepository) Exists(ctx context.Context) (bool, error) {
	var exists bool
	err := r.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM admins)`).Scan(&exists)
	return exists, err
}

// FindByID returns an admin together with their passkeys.
func (r *AdminRepository) FindByID(ctx context.Context, id int64) (*admin.Admin, error) {
	return r.find(ctx, `SELECT id, username, user_handle FROM admins WHERE id = $1`, id)
}

// FindByHandle returns an admin, with their passkeys, by WebAuthn user handle.
func (r *AdminRepository) FindByHandle(ctx context.Context, handle []byte) (*admin.Admin, error) {
	return r.find(ctx, `SELECT id, username, user_handle FROM admins WHERE user_handle = $1`, handle)
}

func (r *AdminRepository) find(ctx context.Context, query string, arg any) (*admin.Admin, error) {
	var a admin.Admin

	err := r.DB.QueryRow(ctx, query, arg).Scan(&a.ID, &a.Username, &a.Handle)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, admin.ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	a.Credentials, err = r.credentials(ctx, a.ID)
	if err != nil {
		return nil, err
	}

	return &a, nil
}

func (r *AdminRepository) credentials(ctx context.Context, adminID int64) ([]webauthn.Credential, error) {
	rows, err := r.DB.Query(ctx, `
        SELECT credential
        FROM webauthn_credentials
        WHERE admin_id = $1
        ORDER BY created_at
    `, adminID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var credentials []webauthn.Credential
	for rows.Next() {
		var data []byte
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}

		var credential webauthn.Credential
		if err := json.Unmarshal(data, &credential); err != nil {
			return nil, err
		}
		credentials = append(credentials, credential)
	}

	return credentials, rows.Err()
}

// Create stores a new admin together with their first passkey. Both are
// written in one transaction, so an admin never exists without a credential.
func (r *AdminRepository) Create(
	ctx context.Context,
	a *admin.Admin,
	credential *webauthn.Credential,
) error {
	tx, err := r.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	err = tx.QueryRow(ctx, `
        INSERT INTO admins (username, user_handle)
        VALUES ($1, $2)
        RETURNING id
    `, a.Username, a.Handle).Scan(&a.ID)

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" { // unique_violation
		return admin.ErrExists
	}
	if err != nil {
		return err
	}

	if err := insertCredential(ctx, tx, a.ID, credential); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

// AddCredential stores an additional passkey for an existing admin.
func (r *AdminRepository) AddCredential(
	ctx context.Context,
	adminID int64,
	credential *webauthn.Credential,
) error {
	return insertCredential(ctx, r.DB, adminID, credential)
}

// UpdateCredential saves a credential's changed state, such as its sign
// count, after a successful login.
func (r *AdminRepository) UpdateCredential(ctx context.Context, credential *webauthn.Credential) error {
	data, err := json.Marshal(credential)
	if err != nil {
		return err
	}

	_, err = r.DB.Exec(ctx, `
        UPDATE webauthn_credentials SET credential = $2 WHERE id = $1
    `, credential.ID, data)
	return err
}

func insertCredential(
	ctx context.Context,
	db dbtx,
	adminID int64,
	credential *webauthn.Credential,
) error {
	data, err := json.Marshal(credential)
	if err != nil {
		return err
	}

	_, err = db.Exec(ctx, `
        INSERT INTO webauthn_credentials (id, admin_id, credential)
        VALUES ($1, $2, $3)
    `, credential.ID, adminID, data)
	return err
}
