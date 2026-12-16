package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/lefteriskaragiorgis-bit/golang/internal/admin"
	"github.com/lefteriskaragiorgis-bit/golang/internal/repository"
)

// SessionTTL is how long a login lasts.
const SessionTTL = 24 * time.Hour

var (
	// ErrSetupDisabled means ADMIN_SETUP_TOKEN is not configured.
	ErrSetupDisabled = errors.New("registration is disabled")
	// ErrInvalidSetupToken means the setup token did not match.
	ErrInvalidSetupToken = errors.New("invalid setup token")
	// ErrRegistrationClosed means an admin exists and the caller is not logged in.
	ErrRegistrationClosed = errors.New("registration is closed")
	// ErrChallengeNotFound means the ceremony is unknown, expired or already used.
	ErrChallengeNotFound = errors.New("challenge not found or expired")
	// ErrVerificationFailed means the authenticator's response was rejected.
	ErrVerificationFailed = errors.New("could not verify passkey")
	// ErrUnauthenticated means there is no valid login session.
	ErrUnauthenticated = errors.New("authentication required")
)

type AuthService struct {
	WebAuthn   *webauthn.WebAuthn
	Admins     *repository.AdminRepository
	Sessions   *repository.SessionRepository
	SetupToken string

	challenges *challengeStore
}

func NewAuthService(
	wa *webauthn.WebAuthn,
	admins *repository.AdminRepository,
	sessions *repository.SessionRepository,
	setupToken string,
) *AuthService {
	return &AuthService{
		WebAuthn:   wa,
		Admins:     admins,
		Sessions:   sessions,
		SetupToken: setupToken,
		challenges: newChallengeStore(),
	}
}

// ---------- Registration ----------

// BeginRegistration starts creating a passkey. It returns the options for the
// browser and the id that links this call to FinishRegistration.
//
// There are two ways in:
//   - current == nil: creating the very first admin. Needs the setup token and
//     only works while no admin exists.
//   - current != nil: a logged-in admin adding another passkey (e.g. a phone
//     as a backup for the laptop).
func (s *AuthService) BeginRegistration(
	ctx context.Context,
	setupToken string,
	current *admin.Admin,
) (*protocol.CredentialCreation, string, error) {
	var user *admin.Admin
	var opts []webauthn.RegistrationOption

	if current != nil {
		existing, err := s.Admins.FindByID(ctx, current.ID)
		if err != nil {
			return nil, "", err
		}
		user = existing

		// Stop the browser from registering an authenticator we already know.
		exclusions := make([]protocol.CredentialDescriptor, 0, len(existing.Credentials))
		for _, credential := range existing.Credentials {
			exclusions = append(exclusions, credential.Descriptor())
		}
		opts = append(opts, webauthn.WithExclusions(exclusions))
	} else {
		if s.SetupToken == "" {
			return nil, "", ErrSetupDisabled
		}
		if !equalConstantTime(setupToken, s.SetupToken) {
			return nil, "", ErrInvalidSetupToken
		}

		exists, err := s.Admins.Exists(ctx)
		if err != nil {
			return nil, "", err
		}
		if exists {
			return nil, "", ErrRegistrationClosed
		}

		// The user handle is a random, opaque id that identifies this account
		// to authenticators. It must not contain personal data.
		handle := make([]byte, 64)
		if _, err := rand.Read(handle); err != nil {
			return nil, "", err
		}
		user = &admin.Admin{Username: admin.Username, Handle: handle}
	}

	// A passkey is a discoverable credential, protected by user verification
	// (Touch ID, PIN, ...).
	opts = append(opts, webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
		ResidentKey:        protocol.ResidentKeyRequirementRequired,
		RequireResidentKey: protocol.ResidentKeyRequired(),
		UserVerification:   protocol.VerificationRequired,
	}))

	options, session, err := s.WebAuthn.BeginRegistration(user, opts...)
	if err != nil {
		return nil, "", fmt.Errorf("begin registration: %w", err)
	}

	id, err := s.challenges.put(*session)
	if err != nil {
		return nil, "", err
	}

	return options, id, nil
}

// FinishRegistration verifies the authenticator's response (the request body)
// and stores the passkey: as a new admin, or added to the existing one.
func (s *AuthService) FinishRegistration(
	ctx context.Context,
	challengeID string,
	r *http.Request,
) error {
	session, ok := s.challenges.take(challengeID)
	if !ok {
		return ErrChallengeNotFound
	}

	// The challenge was created for a specific user handle. If that admin
	// already exists we are adding a passkey, otherwise creating the account.
	user, err := s.Admins.FindByHandle(ctx, session.UserID)
	isNew := errors.Is(err, admin.ErrNotFound)
	if isNew {
		user = &admin.Admin{Username: admin.Username, Handle: session.UserID}
	} else if err != nil {
		return err
	}

	credential, err := s.WebAuthn.FinishRegistration(user, session, r)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrVerificationFailed, err)
	}

	if isNew {
		err = s.Admins.Create(ctx, user, credential)
		if errors.Is(err, admin.ErrExists) {
			return ErrRegistrationClosed
		}
		return err
	}

	return s.Admins.AddCredential(ctx, user.ID, credential)
}

// ---------- Login ----------

// BeginLogin starts a passkey login. No username is needed: the browser shows
// the passkeys it has for this site and the user picks one.
func (s *AuthService) BeginLogin() (*protocol.CredentialAssertion, string, error) {
	options, session, err := s.WebAuthn.BeginDiscoverableLogin(
		webauthn.WithUserVerification(protocol.VerificationRequired),
	)
	if err != nil {
		return nil, "", fmt.Errorf("begin login: %w", err)
	}

	id, err := s.challenges.put(*session)
	if err != nil {
		return nil, "", err
	}

	return options, id, nil
}

// FinishLogin verifies the signed challenge (the request body). On success it
// starts a session and returns its token.
func (s *AuthService) FinishLogin(
	ctx context.Context,
	challengeID string,
	r *http.Request,
) (token string, expiresAt time.Time, err error) {
	session, ok := s.challenges.take(challengeID)
	if !ok {
		return "", time.Time{}, ErrChallengeNotFound
	}

	// The authenticator tells us which account the passkey belongs to (the
	// user handle). The library calls this to load that account.
	var user *admin.Admin
	lookup := func(rawID, userHandle []byte) (webauthn.User, error) {
		found, err := s.Admins.FindByHandle(ctx, userHandle)
		if err != nil {
			return nil, err
		}
		user = found
		return found, nil
	}

	_, credential, err := s.WebAuthn.FinishPasskeyLogin(lookup, session, r)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("%w: %v", ErrVerificationFailed, err)
	}
	if credential.Authenticator.CloneWarning {
		return "", time.Time{}, fmt.Errorf("%w: authenticator may be cloned", ErrVerificationFailed)
	}

	// Persist the updated sign count and flags.
	if err := s.Admins.UpdateCredential(ctx, credential); err != nil {
		return "", time.Time{}, err
	}

	return s.StartSession(ctx, user.ID)
}

// ---------- Sessions ----------

// StartSession creates a login session for the admin. The returned token goes
// into a cookie; only its hash is stored, so a database leak does not expose
// usable sessions.
func (s *AuthService) StartSession(
	ctx context.Context,
	adminID int64,
) (token string, expiresAt time.Time, err error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", time.Time{}, err
	}
	token = base64.RawURLEncoding.EncodeToString(raw)
	expiresAt = time.Now().Add(SessionTTL)

	if err := s.Sessions.Create(ctx, hashToken(token), adminID, expiresAt); err != nil {
		return "", time.Time{}, err
	}

	return token, expiresAt, nil
}

// Authenticate returns the admin who owns the session token.
func (s *AuthService) Authenticate(ctx context.Context, token string) (*admin.Admin, error) {
	if token == "" {
		return nil, ErrUnauthenticated
	}

	a, err := s.Sessions.FindAdmin(ctx, hashToken(token))
	if errors.Is(err, admin.ErrNotFound) {
		return nil, ErrUnauthenticated
	}
	return a, err
}

// Logout ends the session. Unknown tokens are ignored.
func (s *AuthService) Logout(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	return s.Sessions.Delete(ctx, hashToken(token))
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// equalConstantTime compares secrets without leaking where they differ.
func equalConstantTime(a, b string) bool {
	hashA := sha256.Sum256([]byte(a))
	hashB := sha256.Sum256([]byte(b))
	return subtle.ConstantTimeCompare(hashA[:], hashB[:]) == 1
}
