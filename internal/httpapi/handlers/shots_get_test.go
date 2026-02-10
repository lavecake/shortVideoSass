package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"inspoflow/internal/httpapi/middleware"
	"inspoflow/internal/httpapi/response"
	"inspoflow/internal/service"
)

func TestGetShot_Unauthorized(t *testing.T) {
	svc := &shotServiceStub{}
	h := NewShotHandler(svc, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/p/shots/s1", nil)
	req.SetPathValue("projectId", "p")
	req.SetPathValue("shotId", "s1")

	rr := httptest.NewRecorder()
	h.Get(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d, want %d", rr.Code, http.StatusUnauthorized)
	}
	var env response.Envelope[any]
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if env.Code != response.CodeUnauthenticated {
		t.Fatalf("code=%d, want %d (unauthenticated)", env.Code, response.CodeUnauthenticated)
	}
}

func TestGetShot_IncludesAdoptedVideo(t *testing.T) {
	ts1 := time.Unix(1700000000, 0).UTC()
	ts2 := time.Unix(1700001234, 0).UTC()
	shotDesc := "shot desc"
	adoptedID := "v1"
	adoptedURL := "https://cdn.example.com/video.mp4"
	adoptedJobID := "j1"
	adoptedCreatedAt := time.Unix(1700009999, 0).UTC()
	modelID := "m1"

	svc := &shotServiceStub{
		getDetailFn: func(ctx context.Context, userID string, projectID string, shotID string) (service.ShotDetail, error) {
			if userID != "u1" {
				t.Fatalf("userID=%q, want %q", userID, "u1")
			}
			if projectID != "p" {
				t.Fatalf("projectID=%q, want %q", projectID, "p")
			}
			if shotID != "s1" {
				t.Fatalf("shotID=%q, want %q", shotID, "s1")
			}

			return service.ShotDetail{
				Shot: service.ShotDetailShot{
					ID:             "s1",
					EpisodeID:      "e1",
					SortIndex:      1,
					ShotNo:         nil,
					Description:    &shotDesc,
					Cover:          nil,
					Status:         "not_started",
					AdoptedVideoID: &adoptedID,
					AdoptedVideo: &service.ShotVideo{
						ID:        "v1",
						AssetID:   ptrString("a1"),
						URL:       &adoptedURL,
						JobID:     &adoptedJobID,
						Status:    "succeeded",
						CreatedAt: adoptedCreatedAt,
					},
					CreatedAt: ts1,
					UpdatedAt: ts2,
				},
				Scenes:     []service.Setting{},
				Characters: []service.Setting{},
				Items:      []service.Setting{},
			}, nil
		},
		getVideoJobFn: func(ctx context.Context, userID string, projectID string, shotID string, jobID string) (service.ShotVideoJob, error) {
			if userID != "u1" || projectID != "p" || shotID != "s1" || jobID != adoptedJobID {
				t.Fatalf("GetVideoJob args userID=%q projectID=%q shotID=%q jobID=%q", userID, projectID, shotID, jobID)
			}
			return service.ShotVideoJob{
				ID:                adoptedJobID,
				Status:            "succeeded",
				Mode:              "image_to_video",
				ModelID:           &modelID,
				DurationSeconds:   nil,
				FirstFrameImageID: nil,
				LastFrameImageID:  nil,
				CreatedAt:         adoptedCreatedAt,
			}, nil
		},
	}
	modelSvc := &modelServiceStub{
		getByIDFn: func(ctx context.Context, id string) (service.Model, error) {
			if id != modelID {
				t.Fatalf("GetByID id=%q, want %q", id, modelID)
			}
			return service.Model{
				ID:          modelID,
				Type:        "videos",
				Provider:    "test",
				Code:        "kling-1.6",
				DisplayName: "Kling 1.6",
				IsActive:    true,
				CreatedAt:   time.Unix(1700001111, 0).UTC(),
			}, nil
		},
	}
	h := NewShotHandler(svc, modelSvc)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/p/shots/s1", nil)
	req.SetPathValue("projectId", "p")
	req.SetPathValue("shotId", "s1")
	req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

	rr := httptest.NewRecorder()
	h.Get(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d, want %d", rr.Code, http.StatusOK)
	}
	var env response.Envelope[ShotDetailDTO]
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if env.Code != response.CodeSuccess {
		t.Fatalf("code=%d, want %d (success)", env.Code, response.CodeSuccess)
	}
	if env.Data.Shot.AdoptedVideoID == nil || *env.Data.Shot.AdoptedVideoID != "v1" {
		t.Fatalf("adopted_video_id=%v, want %q", env.Data.Shot.AdoptedVideoID, "v1")
	}
	if env.Data.Shot.AdoptedVideo == nil {
		t.Fatalf("adopted_video is nil, want object")
	}
	if env.Data.Shot.AdoptedVideo.ID != "v1" || env.Data.Shot.AdoptedVideo.AssetID == nil || *env.Data.Shot.AdoptedVideo.AssetID != "a1" {
		t.Fatalf("unexpected adopted_video: %#v", env.Data.Shot.AdoptedVideo)
	}
	if env.Data.Shot.AdoptedVideo.URL == nil || *env.Data.Shot.AdoptedVideo.URL != adoptedURL {
		t.Fatalf("adopted_video.url=%v, want %q", env.Data.Shot.AdoptedVideo.URL, adoptedURL)
	}
	if env.Data.Shot.AdoptedVideo.JobID == nil || *env.Data.Shot.AdoptedVideo.JobID != adoptedJobID {
		t.Fatalf("adopted_video.job_id=%v, want %q", env.Data.Shot.AdoptedVideo.JobID, adoptedJobID)
	}
	if env.Data.Shot.AdoptedVideo.CreatedAt != adoptedCreatedAt.Format(time.RFC3339) {
		t.Fatalf("adopted_video.created_at=%q, want %q", env.Data.Shot.AdoptedVideo.CreatedAt, adoptedCreatedAt.Format(time.RFC3339))
	}

	if env.Data.Shot.AdoptedVideoJob == nil {
		t.Fatalf("adopted_video_job is nil, want object")
	}
	if env.Data.Shot.AdoptedVideoJob.ID != adoptedJobID || env.Data.Shot.AdoptedVideoJob.Status != "succeeded" {
		t.Fatalf("unexpected adopted_video_job: %#v", env.Data.Shot.AdoptedVideoJob)
	}
	if env.Data.Shot.AdoptedVideoJob.ModelID == nil || *env.Data.Shot.AdoptedVideoJob.ModelID != modelID {
		t.Fatalf("adopted_video_job.model_id=%v, want %q", env.Data.Shot.AdoptedVideoJob.ModelID, modelID)
	}
	if env.Data.Shot.AdoptedVideoJob.Model == nil || env.Data.Shot.AdoptedVideoJob.Model.ID != modelID {
		t.Fatalf("adopted_video_job.model=%v, want id=%q", env.Data.Shot.AdoptedVideoJob.Model, modelID)
	}
}

type modelServiceStub struct {
	getByIDFn func(ctx context.Context, modelID string) (service.Model, error)
}

func (m *modelServiceStub) GetByID(ctx context.Context, modelID string) (service.Model, error) {
	if m.getByIDFn == nil {
		return service.Model{}, nil
	}
	return m.getByIDFn(ctx, modelID)
}
