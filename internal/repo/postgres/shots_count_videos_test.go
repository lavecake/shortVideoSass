package postgres

import (
	"context"
	"os"
	"testing"
	"time"

	"inspoflow/internal/db"
)

func TestShotRepo_CountVideos_IncludesFailed(t *testing.T) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		t.Skip("DATABASE_URL is empty; skipping postgres integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, closePool, err := db.Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer closePool()

	if err := db.ApplySchema(ctx, pool); err != nil {
		t.Fatalf("db.ApplySchema: %v", err)
	}

	repo := &ShotRepo{pool: pool}

	var userID string
	phone := "test+" + time.Now().UTC().Format("20060102150405.000000000") + "@example.com"
	if err := pool.QueryRow(ctx, `INSERT INTO users (phone_e164) VALUES ($1) RETURNING id::text`, phone).Scan(&userID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1::uuid`, userID)
	})

	var projectID string
	if err := pool.QueryRow(ctx, `INSERT INTO projects (owner_user_id, name) VALUES ($1::uuid, 't') RETURNING id::text`, userID).Scan(&projectID); err != nil {
		t.Fatalf("insert project: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM projects WHERE id = $1::uuid`, projectID)
	})

	var episodeID string
	if err := pool.QueryRow(ctx, `INSERT INTO episodes (project_id, episode_no, title) VALUES ($1::uuid, 1, 'e') RETURNING id::text`, projectID).Scan(&episodeID); err != nil {
		t.Fatalf("insert episode: %v", err)
	}

	var shotID string
	if err := pool.QueryRow(ctx, `INSERT INTO shots (episode_id, sort_index, description) VALUES ($1::uuid, 1, 's') RETURNING id::text`, episodeID).Scan(&shotID); err != nil {
		t.Fatalf("insert shot: %v", err)
	}

	insertAsset := func(t *testing.T, suffix string) string {
		t.Helper()
		var assetID string
		storageKey := "test/shot-video/" + suffix + "/" + time.Now().UTC().Format("20060102150405.000000000")
		if err := pool.QueryRow(
			ctx,
			`INSERT INTO assets (owner_user_id, kind, storage_key, url)
			 VALUES ($1::uuid, 'shot_generated_video'::asset_kind, $2, 'https://example.com/v.mp4')
			 RETURNING id::text`,
			userID,
			storageKey,
		).Scan(&assetID); err != nil {
			t.Fatalf("insert asset: %v", err)
		}
		t.Cleanup(func() {
			_, _ = pool.Exec(context.Background(), `DELETE FROM assets WHERE id = $1::uuid`, assetID)
		})
		return assetID
	}

	assetSucceeded := insertAsset(t, "succeeded")

	if _, err := pool.Exec(
		ctx,
		`INSERT INTO shot_videos (shot_id, asset_id, status)
		 VALUES ($1::uuid, $2::uuid, 'succeeded'::shot_video_status)`,
		shotID,
		assetSucceeded,
	); err != nil {
		t.Fatalf("insert shot_video succeeded: %v", err)
	}

	if _, err := pool.Exec(
		ctx,
		`INSERT INTO shot_videos (shot_id, status, error_message)
		 VALUES ($1::uuid, 'failed'::shot_video_status, 'render failed')`,
		shotID,
	); err != nil {
		t.Fatalf("insert shot_video failed: %v", err)
	}

	total, projectOK, shotOK, err := repo.CountVideos(ctx, userID, projectID, shotID)
	if err != nil {
		t.Fatalf("CountVideos: %v", err)
	}
	if !projectOK || !shotOK {
		t.Fatalf("CountVideos ok flags project=%v shot=%v, want true/true", projectOK, shotOK)
	}
	if total != 2 {
		t.Fatalf("total=%d, want 2", total)
	}
}

