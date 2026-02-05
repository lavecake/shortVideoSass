package postgres

import (
	"context"
	"os"
	"testing"
	"time"

	"inspoflow/internal/db"
)

func TestShotRepo_AdoptVideo_BackfillsShotDuration(t *testing.T) {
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

	type fixture struct {
		userID      string
		projectID   string
		episodeID   string
		shotID      string
		assetID     string
		jobID       *string
		shotVideoID string
	}

	mkFixture := func(t *testing.T, assetDurationMS *int32, jobDurationSeconds *int32) fixture {
		t.Helper()

		var f fixture

		phone := "test+" + time.Now().UTC().Format("20060102150405.000000000") + "@example.com"
		if err := pool.QueryRow(ctx, `INSERT INTO users (phone_e164) VALUES ($1) RETURNING id::text`, phone).Scan(&f.userID); err != nil {
			t.Fatalf("insert user: %v", err)
		}
		t.Cleanup(func() {
			_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1::uuid`, f.userID)
		})

		if err := pool.QueryRow(ctx, `INSERT INTO projects (owner_user_id, name) VALUES ($1::uuid, 't') RETURNING id::text`, f.userID).Scan(&f.projectID); err != nil {
			t.Fatalf("insert project: %v", err)
		}
		t.Cleanup(func() {
			_, _ = pool.Exec(context.Background(), `DELETE FROM projects WHERE id = $1::uuid`, f.projectID)
		})

		if err := pool.QueryRow(ctx, `INSERT INTO episodes (project_id, episode_no, title) VALUES ($1::uuid, 1, 'e') RETURNING id::text`, f.projectID).Scan(&f.episodeID); err != nil {
			t.Fatalf("insert episode: %v", err)
		}

		if err := pool.QueryRow(ctx, `INSERT INTO shots (episode_id, sort_index, description) VALUES ($1::uuid, 1, 's') RETURNING id::text`, f.episodeID).Scan(&f.shotID); err != nil {
			t.Fatalf("insert shot: %v", err)
		}

		storageKey := "test/shot-video/" + time.Now().UTC().Format("20060102150405.000000000")
		if err := pool.QueryRow(
			ctx,
			`INSERT INTO assets (owner_user_id, kind, storage_key, url, duration_ms)
			 VALUES ($1::uuid, 'shot_generated_video'::asset_kind, $2, 'https://example.com/v.mp4', $3)
			 RETURNING id::text`,
			f.userID,
			storageKey,
			assetDurationMS,
		).Scan(&f.assetID); err != nil {
			t.Fatalf("insert asset: %v", err)
		}
		t.Cleanup(func() {
			_, _ = pool.Exec(context.Background(), `DELETE FROM assets WHERE id = $1::uuid`, f.assetID)
		})

		if jobDurationSeconds != nil {
			var jobID string
			if err := pool.QueryRow(
				ctx,
				`INSERT INTO shot_video_jobs (shot_id, mode, duration_seconds)
				 VALUES ($1::uuid, 'image_to_video'::video_mode, $2)
				 RETURNING id::text`,
				f.shotID,
				jobDurationSeconds,
			).Scan(&jobID); err != nil {
				t.Fatalf("insert shot_video_job: %v", err)
			}
			f.jobID = &jobID
			t.Cleanup(func() {
				_, _ = pool.Exec(context.Background(), `DELETE FROM shot_video_jobs WHERE id = $1::uuid`, jobID)
			})
		}

		var jobIDParam any
		if f.jobID != nil {
			jobIDParam = *f.jobID
		}
		if err := pool.QueryRow(
			ctx,
			`INSERT INTO shot_videos (shot_id, asset_id, job_id)
			 VALUES ($1::uuid, $2::uuid, $3::uuid)
			 RETURNING id::text`,
			f.shotID,
			f.assetID,
			jobIDParam,
		).Scan(&f.shotVideoID); err != nil {
			t.Fatalf("insert shot_video: %v", err)
		}
		t.Cleanup(func() {
			_, _ = pool.Exec(context.Background(), `DELETE FROM shot_videos WHERE id = $1::uuid`, f.shotVideoID)
		})

		return f
	}

	t.Run("prefers_asset_duration_ms", func(t *testing.T) {
		dms := int32(5500)
		jobSec := int32(7)
		f := mkFixture(t, &dms, &jobSec)

		if _, projectOK, shotOK, videoOK, err := repo.AdoptVideo(ctx, f.userID, f.projectID, f.shotID, f.shotVideoID, nil); err != nil {
			t.Fatalf("AdoptVideo: %v", err)
		} else if !projectOK || !shotOK || !videoOK {
			t.Fatalf("AdoptVideo ok flags project=%v shot=%v video=%v, want all true", projectOK, shotOK, videoOK)
		}

		var duration float64
		if err := pool.QueryRow(ctx, `SELECT duration::float8 FROM shots WHERE id = $1::uuid`, f.shotID).Scan(&duration); err != nil {
			t.Fatalf("select shot duration: %v", err)
		}
		if duration != 5.5 {
			t.Fatalf("duration=%v, want %v", duration, 5.5)
		}
	})

	t.Run("falls_back_to_job_duration_seconds", func(t *testing.T) {
		jobSec := int32(7)
		f := mkFixture(t, nil, &jobSec)

		if _, projectOK, shotOK, videoOK, err := repo.AdoptVideo(ctx, f.userID, f.projectID, f.shotID, f.shotVideoID, nil); err != nil {
			t.Fatalf("AdoptVideo: %v", err)
		} else if !projectOK || !shotOK || !videoOK {
			t.Fatalf("AdoptVideo ok flags project=%v shot=%v video=%v, want all true", projectOK, shotOK, videoOK)
		}

		var duration float64
		if err := pool.QueryRow(ctx, `SELECT duration::float8 FROM shots WHERE id = $1::uuid`, f.shotID).Scan(&duration); err != nil {
			t.Fatalf("select shot duration: %v", err)
		}
		if duration != 7 {
			t.Fatalf("duration=%v, want %v", duration, 7)
		}
	})
}

