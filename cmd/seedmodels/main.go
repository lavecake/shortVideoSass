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
	Type        string         `json:"type"`
	Provider    string         `json:"provider"`
	Code        string         `json:"code"`
	DisplayName string         `json:"display_name"`
	Token       OptionalString `json:"token"`
	IsActive    OptionalBool   `json:"is_active"`
}

func (m *SeedModel) Normalize() {
	m.Type = strings.ToLower(strings.TrimSpace(m.Type))
	m.Provider = strings.TrimSpace(m.Provider)
	m.Code = strings.TrimSpace(m.Code)
	m.DisplayName = strings.TrimSpace(m.DisplayName)
}

func (m SeedModel) Validate() error {
	switch m.Type {
	case "image", "video":
	default:
		return fmt.Errorf("invalid type %q (must be image|video)", m.Type)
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
		if !items[i].IsActive.Set {
			items[i].IsActive.Set = true
			items[i].IsActive.Value = true
		}
	}

	if dryRun {
		for _, m := range items {
			fmt.Printf("upsert models: type=%s provider=%s code=%s display_name=%s is_active=%t token_set=%t\n",
				m.Type, m.Provider, m.Code, m.DisplayName, m.IsActive.Value, m.Token.Set)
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
INSERT INTO models (type, provider, code, display_name, token, is_active)
VALUES ($1::model_type, $2, $3, $4, $5, $6)
ON CONFLICT (provider, code) DO UPDATE
SET type = EXCLUDED.type,
    display_name = EXCLUDED.display_name,
    token = EXCLUDED.token,
    is_active = EXCLUDED.is_active
`
		_, err := tx.Exec(ctx, q, m.Type, m.Provider, m.Code, m.DisplayName, m.Token.Value, m.IsActive.Value)
		return err
	}

	const q = `
INSERT INTO models (type, provider, code, display_name, is_active)
VALUES ($1::model_type, $2, $3, $4, $5)
ON CONFLICT (provider, code) DO UPDATE
SET type = EXCLUDED.type,
    display_name = EXCLUDED.display_name,
    is_active = EXCLUDED.is_active
`
	_, err := tx.Exec(ctx, q, m.Type, m.Provider, m.Code, m.DisplayName, m.IsActive.Value)
	return err
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "error: "+format+"\n", args...)
	os.Exit(1)
}
