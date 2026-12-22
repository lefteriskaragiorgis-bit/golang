// Package testutil holds helpers shared by the integration tests.
package testutil

import (
	"context"
	"fmt"
	"log"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ory/dockertest/v3"
	"github.com/ory/dockertest/v3/docker"

	"github.com/lefteriskaragiorgis-bit/golang/internal/migrate"
)

// StartPostgres starts a throwaway Postgres container and runs the migrations
// from migrationsDir on it. Call the returned function to stop it.
func StartPostgres(ctx context.Context, migrationsDir string) (*pgxpool.Pool, func(), error) {
	pool, err := dockertest.NewPool("")
	if err != nil {
		return nil, nil, fmt.Errorf("could not construct dockertest pool: %w", err)
	}
	if err := pool.Client.Ping(); err != nil {
		return nil, nil, fmt.Errorf("could not connect to docker: %w", err)
	}

	resource, err := pool.RunWithOptions(&dockertest.RunOptions{
		Repository: "postgres",
		Tag:        "18-alpine",
		Env: []string{
			"POSTGRES_USER=test",
			"POSTGRES_PASSWORD=test",
			"POSTGRES_DB=pokedex_test",
		},
	}, func(hc *docker.HostConfig) {
		hc.AutoRemove = true
		hc.RestartPolicy = docker.RestartPolicy{Name: "no"}
	})
	if err != nil {
		return nil, nil, fmt.Errorf("could not start postgres: %w", err)
	}

	var db *pgxpool.Pool
	stop := func() {
		if db != nil {
			db.Close()
		}
		if err := pool.Purge(resource); err != nil {
			log.Printf("could not purge postgres container: %v", err)
		}
	}

	// Kill the container even if the tests hang.
	_ = resource.Expire(120)

	dsn := (&url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword("test", "test"),
		Host:     resource.GetHostPort("5432/tcp"),
		Path:     "pokedex_test",
		RawQuery: "sslmode=disable",
	}).String()

	pool.MaxWait = 60 * time.Second
	if err := pool.Retry(func() error {
		p, err := pgxpool.New(ctx, dsn)
		if err != nil {
			return err
		}
		if err := p.Ping(ctx); err != nil {
			p.Close()
			return err
		}
		db = p
		return nil
	}); err != nil {
		stop()
		return nil, nil, fmt.Errorf("could not connect to postgres: %w", err)
	}

	if err := migrate.NewMigrationRunner(db, migrationsDir).Up(ctx); err != nil {
		stop()
		return nil, nil, fmt.Errorf("could not run migrations: %w", err)
	}

	return db, stop, nil
}
