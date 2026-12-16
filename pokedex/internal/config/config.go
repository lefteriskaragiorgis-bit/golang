package config

import (
	"context"
	"errors"
	"net"
	"net/url"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

type Config struct {
	AppEnv     string
	DBHost     string
	DBPort     string
	DBName     string
	DBUser     string
	DBPassword string
	DBSSLMode  string

	// WebAuthn (passkeys). The origin must match the URL the browser uses.
	WebAuthnRPID    string
	WebAuthnRPName  string
	WebAuthnOrigin  string
	AdminSetupToken string
}

func Load() (*Config, error) {
	appEnv := os.Getenv("APP_ENV")

	// Load local environment files outside production.
	if appEnv != "production" {
		for _, file := range []string{".env.local", ".env"} {
			err := godotenv.Load(file)
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return nil, err
			}
		}
	}

	cfg := &Config{
		AppEnv:     getEnv("APP_ENV", "local"),
		DBHost:     os.Getenv("DB_HOST"),
		DBPort:     os.Getenv("DB_PORT"),
		DBName:     os.Getenv("DB_NAME"),
		DBUser:     os.Getenv("DB_USER"),
		DBPassword: os.Getenv("DB_PASSWORD"),
		DBSSLMode:  os.Getenv("DB_SSLMODE"),

		WebAuthnRPID:    getEnv("WEBAUTHN_RP_ID", "localhost"),
		WebAuthnRPName:  getEnv("WEBAUTHN_RP_NAME", "Pokédex"),
		WebAuthnOrigin:  getEnv("WEBAUTHN_ORIGIN", "http://localhost:8082"),
		AdminSetupToken: os.Getenv("ADMIN_SETUP_TOKEN"),
	}

	if cfg.DBHost == "" ||
		cfg.DBPort == "" ||
		cfg.DBName == "" ||
		cfg.DBUser == "" ||
		cfg.DBPassword == "" {
		return nil, errors.New("missing required database configuration")
	}

	if cfg.DBSSLMode == "" {
		cfg.DBSSLMode = "disable"
	}

	return cfg, nil
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}

	return fallback
}

// DatabaseURL builds the Postgres connection URL from the config.
func (cfg *Config) DatabaseURL() string {
	dbURL := &url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(cfg.DBUser, cfg.DBPassword),
		Host:   net.JoinHostPort(cfg.DBHost, cfg.DBPort),
		Path:   cfg.DBName,
	}

	query := dbURL.Query()
	query.Set("sslmode", cfg.DBSSLMode)
	dbURL.RawQuery = query.Encode()

	return dbURL.String()
}

// ConnectDB opens a pgx connection pool and verifies connectivity.
func (cfg *Config) ConnectDB(ctx context.Context) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL())
	if err != nil {
		return nil, err
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}

	return pool, nil
}
