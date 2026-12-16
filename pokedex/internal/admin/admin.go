package admin

import (
	"errors"

	"github.com/go-webauthn/webauthn/webauthn"
)

var (
	// ErrExists is returned when trying to create an admin that already exists.
	ErrExists = errors.New("admin already exists")
	// ErrNotFound is returned when an admin or session does not exist.
	ErrNotFound = errors.New("admin not found")
)

// Username is the name of the single admin account.
const Username = "admin"

// Admin implements webauthn.User.
type Admin struct {
	ID          int64
	Username    string
	Handle      []byte
	Credentials []webauthn.Credential
}

func (a *Admin) WebAuthnID() []byte                         { return a.Handle }
func (a *Admin) WebAuthnName() string                       { return a.Username }
func (a *Admin) WebAuthnDisplayName() string                { return a.Username }
func (a *Admin) WebAuthnCredentials() []webauthn.Credential { return a.Credentials }
