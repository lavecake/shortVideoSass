package db

import (
	"context"
	"errors"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func Open(ctx context.Context, databaseURL string) (*pgxpool.Pool, func(), error) {
	if strings.TrimSpace(databaseURL) == "" {
		return nil, nil, errors.New("DATABASE_URL is empty")
	}

	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, nil, err
	}

	// Simple protocol is friendlier for multi-statement scripts (schema bootstrap),
	// and avoids prepared statement cache in early MVP.
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, nil, err
	}

	return pool, pool.Close, nil
}

func ApplySchema(ctx context.Context, pool *pgxpool.Pool) error {
	// Keep schema as a plain file so DB and Go sources stay in sync without duplicating.
	b, err := os.ReadFile("db/schema.sql")
	if err != nil {
		return err
	}
	schemaSQL := string(b)
	if strings.TrimSpace(schemaSQL) == "" {
		return errors.New("db/schema.sql is empty")
	}
	_, err = pool.Exec(ctx, schemaSQL)
	return err
}
