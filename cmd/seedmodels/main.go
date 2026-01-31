package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"inspoflow/internal/config"
	"inspoflow/internal/db"

	"github.com/jackc/pgx/v5"
)

type OptionalString struct {
	Set   bool
	Value *string
}

func (o *OptionalString) UnmarshalJSON(b []byte) error {
	o.Set = true
	if string(b) == "null" {
		o.Value = nil
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	o.Value = &s
	return nil
}

type OptionalBool struct {
	Set   bool
	Value bool
}

func (o *OptionalBool) UnmarshalJSON(b []byte) error {
	o.Set = true
	if string(b) == "null" {
		o.Value = false
		return nil
	}
	return json.Unmarshal(b, &o.Value)
}

type SeedModel struct {
	Type           string         `json:"type"`
	Provider       string         `json:"provider"`
	Code           string         `json:"code"`
	DisplayName    string         `json:"display_name"`
	Token          OptionalString `json:"token"`
	MaxConcurrency *int           `json:"max_concurrency"`
	IsActive       OptionalBool   `json:"is_active"`
}

func (m *SeedModel) Normalize() {
	m.Type = strings.ToLower(strings.TrimSpace(m.Type))
	m.Provider = strings.TrimSpace(m.Provider)
	m.Code = strings.TrimSpace(m.Code)
	m.DisplayName = strings.TrimSpace(m.DisplayName)
}

func (m SeedModel) Validate() error {
	switch m.Type {
	case "images", "videos":
	default:
		return fmt.Errorf("invalid type %q (must be images|videos)", m.Type)
	}
	if strings.TrimSpace(m.Provider) == "" {
		return fmt.Errorf("provider is required")
	}
	if strings.TrimSpace(m.Code) == "" {
		return fmt.Errorf("code is required")
	}
	if strings.TrimSpace(m.DisplayName) == "" {
		return fmt.Errorf("display_name is required")
	}
	if m.MaxConcurrency != nil && *m.MaxConcurrency <= 0 {
		return fmt.Errorf("max_concurrency must be > 0")
	}
	return nil
}

func main() {
	var (
		filePath    string
		dryRun      bool
		databaseURL string
	)

	flag.StringVar(&filePath, "file", "db/seeds/models.json", "Path to JSON seed file (array of models)")
	flag.BoolVar(&dryRun, "dry-run", false, "Validate and print what would be upserted without writing to DB")
	flag.StringVar(&databaseURL, "database-url", "", "Override DATABASE_URL (otherwise loads from env/.env)")
	flag.Parse()

	if strings.TrimSpace(filePath) == "" {
		fatalf("missing --file")
	}

	b, err := os.ReadFile(filePath)
	if err != nil {
		if os.IsNotExist(err) && filePath == "db/seeds/models.json" {
			fatalf("seed file %q not found (copy from db/seeds/models.example.json)", filePath)
		}
		fatalf("read seed file %q: %v", filePath, err)
	}

	var items []SeedModel
	if err := json.Unmarshal(b, &items); err != nil {
		fatalf("parse %q as JSON array: %v", filePath, err)
	}
	if len(items) == 0 {
		fatalf("seed file %q is empty (no models)", filePath)
	}

	for i := range items {
		items[i].Normalize()
		if err := items[i].Validate(); err != nil {
			fatalf("invalid models[%d]: %v", i, err)
		}
		if items[i].MaxConcurrency == nil {
			v := 1
			items[i].MaxConcurrency = &v
		}
		if !items[i].IsActive.Set {
			items[i].IsActive.Set = true
			items[i].IsActive.Value = true
		}
	}

	if dryRun {
		for _, m := range items {
			fmt.Printf("upsert models: type=%s provider=%s code=%s display_name=%s max_concurrency=%d is_active=%t token_set=%t\n",
				m.Type, m.Provider, m.Code, m.DisplayName, *m.MaxConcurrency, m.IsActive.Value, m.Token.Set)
		}
		return
	}

	cfg := config.FromEnv()
	if strings.TrimSpace(databaseURL) != "" {
		cfg.DatabaseURL = databaseURL
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, closePool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		fatalf("open db: %v", err)
	}
	defer closePool()

	tx, err := pool.Begin(ctx)
	if err != nil {
		fatalf("begin tx: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Clean old model rows first so the seed file becomes the single source of truth.
	// This avoids stale models that are no longer present in db/seeds/models.json.
	//
	// Note: FKs referencing models use ON DELETE SET NULL, so historical jobs/settings
	// remain, but their model_id/preferred_model_id may become null.
	if _, err := tx.Exec(ctx, `DELETE FROM models`); err != nil {
		fatalf("clear models: %v", err)
	}

	for _, m := range items {
		if err := upsertModel(ctx, tx, m); err != nil {
			fatalf("upsert model provider=%s code=%s: %v", m.Provider, m.Code, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		fatalf("commit: %v", err)
	}

	fmt.Printf("done: upserted %d models\n", len(items))
}

func upsertModel(ctx context.Context, tx pgx.Tx, m SeedModel) error {
	if m.Token.Set {
		const q = `
INSERT INTO models (type, provider, code, display_name, token, max_concurrency, is_active)
VALUES ($1::model_type, $2, $3, $4, $5, $6, $7)
ON CONFLICT (provider, code) DO UPDATE
SET type = EXCLUDED.type,
    display_name = EXCLUDED.display_name,
    token = EXCLUDED.token,
    max_concurrency = EXCLUDED.max_concurrency,
    is_active = EXCLUDED.is_active
`
		_, err := tx.Exec(ctx, q, m.Type, m.Provider, m.Code, m.DisplayName, m.Token.Value, *m.MaxConcurrency, m.IsActive.Value)
		return err
	}

	const q = `
INSERT INTO models (type, provider, code, display_name, max_concurrency, is_active)
VALUES ($1::model_type, $2, $3, $4, $5, $6)
ON CONFLICT (provider, code) DO UPDATE
SET type = EXCLUDED.type,
    display_name = EXCLUDED.display_name,
    max_concurrency = EXCLUDED.max_concurrency,
    is_active = EXCLUDED.is_active
`
	_, err := tx.Exec(ctx, q, m.Type, m.Provider, m.Code, m.DisplayName, *m.MaxConcurrency, m.IsActive.Value)
	return err
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "error: "+format+"\n", args...)
	os.Exit(1)
}
