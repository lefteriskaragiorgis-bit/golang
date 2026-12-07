package seeder

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lefteriskaragiorgis-bit/golang/internal/pokemon"
)

const (
	pokemonSQL = `
		INSERT INTO pokemon (id, name, height, weight)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (id) DO UPDATE
		SET name = EXCLUDED.name,
		    height = EXCLUDED.height,
		    weight = EXCLUDED.weight,
		    updated_at = NOW()`
	typeSQL = `
		INSERT INTO pokemon_types (pokemon_id, type_id, slot)
		VALUES ($1, $2, $3)
		ON CONFLICT DO NOTHING`
	statSQL = `
		INSERT INTO pokemon_stats (pokemon_id, stat_id, base_stat, effort)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (pokemon_id, stat_id) DO UPDATE
		SET base_stat = EXCLUDED.base_stat,
		    effort = EXCLUDED.effort`
	spriteSQL = `
		INSERT INTO pokemon_sprites (pokemon_id, official_artwork)
		VALUES ($1, $2)
		ON CONFLICT (pokemon_id) DO UPDATE
		SET official_artwork = EXCLUDED.official_artwork`
)

type PokemonSeeder struct {
	DB        *pgxpool.Pool
	InputPath string
}

func NewPokemonSeeder(db *pgxpool.Pool) *PokemonSeeder {
	return &PokemonSeeder{
		DB: db,
	}
}

func (p *PokemonSeeder) SeedPokemon(ctx context.Context, inputPath string) error {
	p.InputPath = inputPath
	pokemons, err := p.loadPokemon()
	if err != nil {
		return err
	}

	tx, err := p.DB.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx) // no-op after a successful Commit

	// description is intentionally left out: it is managed by admins via the CRUD endpoints.
	// Caches so each type/stat name is only resolved once.
	typeIDs := make(map[string]int)
	statIDs := make(map[string]int)

	for _, pk := range pokemons {
		if _, err := tx.Exec(ctx, pokemonSQL, pk.ID, pk.Name, pk.Height, pk.Weight); err != nil {
			return fmt.Errorf("insert pokemon %q: %w", pk.Name, err)
		}

		for _, t := range pk.Types {
			typeID, err := getOrCreateID(ctx, tx, typeIDs, "types", t.Type.Name)
			if err != nil {
				return fmt.Errorf("resolve type %q for %q: %w", t.Type.Name, pk.Name, err)
			}
			if _, err := tx.Exec(ctx, typeSQL, pk.ID, typeID, t.Slot); err != nil {
				return fmt.Errorf("insert pokemon_type %q for %q: %w", t.Type.Name, pk.Name, err)
			}
		}

		for _, s := range pk.Stats {
			statID, err := getOrCreateID(ctx, tx, statIDs, "stats", s.Stat.Name)
			if err != nil {
				return fmt.Errorf("resolve stat %q for %q: %w", s.Stat.Name, pk.Name, err)
			}
			if _, err := tx.Exec(ctx, statSQL, pk.ID, statID, s.BaseStat, s.Effort); err != nil {
				return fmt.Errorf("insert pokemon_stat %q for %q: %w", s.Stat.Name, pk.Name, err)
			}
		}

		if _, err := tx.Exec(ctx, spriteSQL,
			pk.ID,
			nullIfEmpty(pk.Sprites.Other.OfficialArtwork.FrontDefault),
		); err != nil {
			return fmt.Errorf("insert sprites for %q: %w", pk.Name, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

func (p *PokemonSeeder) loadPokemon() ([]pokemon.Pokemon, error) {
	data, err := os.ReadFile(p.InputPath)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", p.InputPath, err)
	}

	var pokemons []pokemon.Pokemon
	if err := json.Unmarshal(data, &pokemons); err != nil {
		return nil, fmt.Errorf("unmarshal %s: %w", p.InputPath, err)
	}

	return pokemons, nil
}

// getOrCreateID returns the id for a name in a lookup table ("types" or "stats"),
// inserting it when missing. The table argument is only ever a hardcoded constant.
func getOrCreateID(ctx context.Context, tx pgx.Tx, cache map[string]int, table, name string) (int, error) {
	if id, ok := cache[name]; ok {
		return id, nil
	}

	var id int
	query := fmt.Sprintf(`
		INSERT INTO %s (name) VALUES ($1)
		ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name
		RETURNING id`, table)

	if err := tx.QueryRow(ctx, query, name).Scan(&id); err != nil {
		return 0, err
	}

	cache[name] = id
	return id, nil
}

// nullIfEmpty stores NULL instead of an empty string for nullable columns.
func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
