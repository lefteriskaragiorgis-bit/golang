-- Admin accounts. There is no password: admins sign in with passkeys.
CREATE TABLE admins (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    username VARCHAR(100) NOT NULL UNIQUE,
    -- Random opaque id (the WebAuthn "user handle") sent to authenticators.
    user_handle BYTEA NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Passkeys. One admin can have several (e.g. laptop + phone).
CREATE TABLE webauthn_credentials (
    -- Credential ID chosen by the authenticator.
    id BYTEA PRIMARY KEY,
    admin_id BIGINT NOT NULL REFERENCES admins(id) ON DELETE CASCADE,
    -- Full webauthn.Credential as JSON: public key, sign count, flags, ...
    credential JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX webauthn_credentials_admin_id_idx ON webauthn_credentials(admin_id);

-- Login sessions. Only a hash of the cookie value is stored.
CREATE TABLE sessions (
    token_hash BYTEA PRIMARY KEY,
    admin_id BIGINT NOT NULL REFERENCES admins(id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX sessions_expires_at_idx ON sessions(expires_at);
