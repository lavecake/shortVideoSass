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

func TestListShotVideos_DefaultReturnsArray(t *testing.T) {
	ts := time.Unix(1700000000, 0).UTC()
	url1 := "https://example.com/1.mp4"

		svc := &shotServiceStub{
			listVideosFn: func(ctx context.Context, userID string, projectID string, shotID string, limit *int32, offset *int32) ([]service.ShotVideo, error) {
			if userID != "u1" || projectID != "p1" || shotID != "s1" {
				t.Fatalf("ListVideos args userID=%q projectID=%q shotID=%q", userID, projectID, shotID)
			}
			if limit == nil || *limit != 20 {
				t.Fatalf("limit=%v, want 20", limit)
			}
			if offset == nil || *offset != 0 {
				t.Fatalf("offset=%v, want 0", offset)
			}
			return []service.ShotVideo{
				{ID: "v1", AssetID: ptrString("a1"), URL: &url1, Status: "succeeded", JobID: nil, CreatedAt: ts},
			}, nil
		},
		countVideosFn: func(ctx context.Context, userID string, projectID string, shotID string) (int64, error) {
			if userID != "u1" || projectID != "p1" || shotID != "s1" {
				t.Fatalf("CountVideos args userID=%q projectID=%q shotID=%q", userID, projectID, shotID)
			}
			return 1, nil
		},
	}
	h := NewShotHandler(svc, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/p1/shots/s1/videos?limit=20&offset=0", nil)
	req.SetPathValue("projectId", "p1")
	req.SetPathValue("shotId", "s1")
	req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

	rr := httptest.NewRecorder()
	h.ListVideos(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d, want %d", rr.Code, http.StatusOK)
	}

	var env response.Envelope[Paginated[ShotVideoDTO]]
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if env.Code != response.CodeSuccess {
		t.Fatalf("code=%d, want %d (success)", env.Code, response.CodeSuccess)
	}
	if env.Data.Total != 1 {
		t.Fatalf("total=%d, want 1", env.Data.Total)
	}
	if len(env.Data.Items) != 1 {
		t.Fatalf("len(items)=%d, want 1", len(env.Data.Items))
	}
	if env.Data.Items[0].ID != "v1" || env.Data.Items[0].AssetID == nil || *env.Data.Items[0].AssetID != "a1" || env.Data.Items[0].URL == nil || *env.Data.Items[0].URL != url1 {
		t.Fatalf("unexpected video: %#v", env.Data.Items[0])
	}
}

func TestListShotVideos_AllIncludesGeneratingJobs(t *testing.T) {
	ts := time.Unix(1700000000, 0).UTC()
	url1 := "https://example.com/1.mp4"

	svc := &shotServiceStub{
		listVideosFn: func(ctx context.Context, userID string, projectID string, shotID string, limit *int32, offset *int32) ([]service.ShotVideo, error) {
			return []service.ShotVideo{
				{ID: "v1", AssetID: ptrString("a1"), URL: &url1, Status: "succeeded", JobID: nil, CreatedAt: ts},
			}, nil
		},
		countVideosFn: func(ctx context.Context, userID string, projectID string, shotID string) (int64, error) {
			return 1, nil
		},
		listActiveVideoJobsFn: func(ctx context.Context, userID string, projectID string, shotID string, limit *int32) ([]service.ShotVideoJob, error) {
			if userID != "u1" || projectID != "p1" || shotID != "s1" {
				t.Fatalf("ListActiveVideoJobsByShot args userID=%q projectID=%q shotID=%q", userID, projectID, shotID)
			}
			return []service.ShotVideoJob{
				{ID: "j1", Status: "running", Mode: "image_to_video", ModelID: nil, DurationSeconds: nil, FirstFrameImageID: nil, LastFrameImageID: nil, CreatedAt: ts},
			}, nil
		},
	}
	h := NewShotHandler(svc, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/p1/shots/s1/videos?limit=20&offset=0&all=true", nil)
	req.SetPathValue("projectId", "p1")
	req.SetPathValue("shotId", "s1")
	req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

	rr := httptest.NewRecorder()
	h.ListVideos(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d, want %d", rr.Code, http.StatusOK)
	}

	var env response.Envelope[ShotVideosAllDTO]
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if env.Code != response.CodeSuccess {
		t.Fatalf("code=%d, want %d (success)", env.Code, response.CodeSuccess)
	}
	if env.Data.Total != 1 {
		t.Fatalf("total=%d, want 1", env.Data.Total)
	}
	if len(env.Data.Items) != 1 {
		t.Fatalf("len(items)=%d, want 1", len(env.Data.Items))
	}
	if len(env.Data.GeneratingJobs) != 1 {
		t.Fatalf("len(generating_jobs)=%d, want 1", len(env.Data.GeneratingJobs))
	}
	if env.Data.GeneratingJobs[0].ID != "j1" || env.Data.GeneratingJobs[0].Status != "running" {
		t.Fatalf("unexpected job: %#v", env.Data.GeneratingJobs[0])
	}
	if env.Data.GeneratingJobs[0].SelfURL != "/api/v1/projects/p1/shots/s1/video-jobs/j1" {
		t.Fatalf("self_url=%q, want %q", env.Data.GeneratingJobs[0].SelfURL, "/api/v1/projects/p1/shots/s1/video-jobs/j1")
	}
	if env.Data.GeneratingJobs[0].VideosURL != "/api/v1/projects/p1/shots/s1/videos" {
		t.Fatalf("videos_url=%q, want %q", env.Data.GeneratingJobs[0].VideosURL, "/api/v1/projects/p1/shots/s1/videos")
	}
}
