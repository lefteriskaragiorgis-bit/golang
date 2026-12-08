# Pokédex

A Pokédex web application built with Go, using [PokéAPI](https://pokeapi.co/) as its Pokémon data source.

## Requirements

- Go
- Docker and Docker Compose

## Run the application

Create your `.env` from `.env-example` (set `DB_USER` and `DB_PASSWORD`), then start everything:

```bash
docker compose up --build
```

| Service  | URL                   | Notes                                              |
| -------- | --------------------- | -------------------------------------------------- |
| Frontend | http://localhost:8082 | React (Vite dev server), proxies `/api` to backend |
| Backend  | http://localhost:8081 | Go JSON API                                        |
| Postgres | localhost:`DB_PORT`   | `DB_PORT` from `.env`, default 5432                |

The backend container applies migrations and seeds `data/pokemon.json` on every start (both are idempotent).

### Without Docker for the apps

Run only Postgres in Docker and the apps locally:

```bash
docker compose up -d postgres
go run ./cmd/migrate up
go run ./cmd/seeder
go run ./cmd/server          # http://localhost:8081
cd frontend && npm install && npm run dev
```

## API

| Method | Path                         | Description                                   |
| ------ | ---------------------------- | --------------------------------------------- |
| GET    | `/api/pokemon?limit&offset`  | List Pokémon (default 20, max 100)            |
| GET    | `/api/pokemon/{id}`          | Pokémon details, including `prev_id`/`next_id` |
| GET    | `/api/pokemon/search?name=`  | Find a Pokémon by exact name                  |
| PUT    | `/api/admin/pokemon`         | Update a description (auth not added yet)     |

## Database migrations

Migrations are managed by a small Go migration runner. SQL files are stored in the `migrations/` directory, with separate `.up.sql` and `.down.sql` files.

Apply all pending migrations:

```bash
go run ./cmd/migrate up
```

Roll back the latest migration:

```bash
go run ./cmd/migrate down
```

Check applied migrations:

```bash
docker compose exec postgres \
  psql -U pokedex -d pokedex \
  -c "SELECT * FROM schema_migrations ORDER BY version;"
```

Create a new migration manually by adding two numbered SQL files:

```text
migrations/
├── 000001_create_pokemon_tables.up.sql
├── 000001_create_pokemon_tables.down.sql
├── 000002_create_types_tables.up.sql
└── 000002_create_types_tables.down.sql
```

## Run the importer

Import Pokémon data into the JSON file:

```bash
go run ./cmd/importer
```

## Run tests

Run all tests:

```bash
go test ./...
```

Run tests with the race detector:

```bash
go test -race ./...
```

Run tests with verbose output:

```bash
go test -v ./...
```

## Useful Docker commands

Stop containers:

```bash
docker compose down
```

Stop containers and remove PostgreSQL data:

```bash
docker compose down -v
```

**Warning:** The last command permanently deletes your local PostgreSQL data.


TODO: make sure to add Auth for the admin endpoints to update pokemons