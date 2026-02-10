package postgres

import (
	"context"
	"os"
	"testing"
	"time"

	"inspoflow/internal/db"
)

func TestSettingRepo_CountImages_IncludesFailed(t *testing.T) {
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

	repo := &SettingRepo{pool: pool}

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

	var settingID string
	if err := pool.QueryRow(ctx, `INSERT INTO settings (project_id, type, name) VALUES ($1::uuid, 'character'::setting_type, 's') RETURNING id::text`, projectID).Scan(&settingID); err != nil {
		t.Fatalf("insert setting: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM settings WHERE id = $1::uuid`, settingID)
	})

	insertAsset := func(t *testing.T, suffix string) string {
		t.Helper()
		var assetID string
		storageKey := "test/setting-image/" + suffix + "/" + time.Now().UTC().Format("20060102150405.000000000")
		if err := pool.QueryRow(
			ctx,
			`INSERT INTO assets (owner_user_id, kind, storage_key, url)
			 VALUES ($1::uuid, 'setting_image'::asset_kind, $2, 'https://example.com/i.png')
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

	assetSucceededUnselected := insertAsset(t, "succeeded-unselected")
	assetSucceededSelected := insertAsset(t, "succeeded-selected")

	if _, err := pool.Exec(
		ctx,
		`INSERT INTO setting_images (setting_id, asset_id, source, is_selected, status)
		 VALUES ($1::uuid, $2::uuid, 'generated'::image_source, false, 'succeeded'::shot_image_status)`,
		settingID,
		assetSucceededUnselected,
	); err != nil {
		t.Fatalf("insert setting_image succeeded/unselected: %v", err)
	}

	if _, err := pool.Exec(
		ctx,
		`INSERT INTO setting_images (setting_id, asset_id, source, is_selected, status)
		 VALUES ($1::uuid, $2::uuid, 'generated'::image_source, true, 'succeeded'::shot_image_status)`,
		settingID,
		assetSucceededSelected,
	); err != nil {
		t.Fatalf("insert setting_image succeeded/selected: %v", err)
	}

	if _, err := pool.Exec(
		ctx,
		`INSERT INTO setting_images (setting_id, source, is_selected, status, error_message)
		 VALUES ($1::uuid, 'generated'::image_source, false, 'failed'::shot_image_status, 'bad prompt')`,
		settingID,
	); err != nil {
		t.Fatalf("insert setting_image failed: %v", err)
	}

	selectedNilTotal, projectOK, settingOK, err := repo.CountImages(ctx, userID, projectID, settingID, nil)
	if err != nil {
		t.Fatalf("CountImages(selected=nil): %v", err)
	}
	if !projectOK || !settingOK {
		t.Fatalf("CountImages ok flags project=%v setting=%v, want true/true", projectOK, settingOK)
	}
	if selectedNilTotal != 3 {
		t.Fatalf("total(selected=nil)=%d, want 3", selectedNilTotal)
	}

	selectedFalse := false
	selectedFalseTotal, _, _, err := repo.CountImages(ctx, userID, projectID, settingID, &selectedFalse)
	if err != nil {
		t.Fatalf("CountImages(selected=false): %v", err)
	}
	if selectedFalseTotal != 2 {
		t.Fatalf("total(selected=false)=%d, want 2", selectedFalseTotal)
	}

	selectedTrue := true
	selectedTrueTotal, _, _, err := repo.CountImages(ctx, userID, projectID, settingID, &selectedTrue)
	if err != nil {
		t.Fatalf("CountImages(selected=true): %v", err)
	}
	if selectedTrueTotal != 1 {
		t.Fatalf("total(selected=true)=%d, want 1", selectedTrueTotal)
	}
}

