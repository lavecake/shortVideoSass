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

func TestListShotImages_DefaultReturnsArray(t *testing.T) {
	ts := time.Unix(1700000000, 0).UTC()
	url1 := "https://example.com/1.png"

	svc := &shotServiceStub{
		listImagesFn: func(ctx context.Context, userID string, projectID string, shotID string, limit *int32, offset *int32) ([]service.ShotImage, error) {
			if userID != "u1" || projectID != "p1" || shotID != "s1" {
				t.Fatalf("ListImages args userID=%q projectID=%q shotID=%q", userID, projectID, shotID)
			}
			if limit == nil || *limit != 20 {
				t.Fatalf("limit=%v, want 20", limit)
			}
			if offset == nil || *offset != 0 {
				t.Fatalf("offset=%v, want 0", offset)
			}
			return []service.ShotImage{
				{ID: "i1", AssetID: ptr("a1"), URL: &url1, Source: "generated", Status: "succeeded", JobID: nil, CreatedAt: ts},
			}, nil
		},
		countImagesFn: func(ctx context.Context, userID string, projectID string, shotID string) (int64, error) {
			if userID != "u1" || projectID != "p1" || shotID != "s1" {
				t.Fatalf("CountImages args userID=%q projectID=%q shotID=%q", userID, projectID, shotID)
			}
			return 1, nil
		},
	}
	h := NewShotHandler(svc, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/p1/shots/s1/images?limit=20&offset=0", nil)
	req.SetPathValue("projectId", "p1")
	req.SetPathValue("shotId", "s1")
	req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

	rr := httptest.NewRecorder()
	h.ListImages(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d, want %d", rr.Code, http.StatusOK)
	}

	var env response.Envelope[Paginated[ShotImageDTO]]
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
	if env.Data.Items[0].ID != "i1" || env.Data.Items[0].AssetID == nil || *env.Data.Items[0].AssetID != "a1" || env.Data.Items[0].URL == nil || *env.Data.Items[0].URL != url1 {
		t.Fatalf("unexpected image: %#v", env.Data.Items[0])
	}
}

func TestListShotImages_AllIncludesGeneratingJobs(t *testing.T) {
	ts := time.Unix(1700000000, 0).UTC()
	url1 := "https://example.com/1.png"
	url2 := "https://example.com/2.png"

	svc := &shotServiceStub{
		listImagesFn: func(ctx context.Context, userID string, projectID string, shotID string, limit *int32, offset *int32) ([]service.ShotImage, error) {
			return []service.ShotImage{
				{ID: "i1", AssetID: ptr("a1"), URL: &url1, Source: "generated", Status: "succeeded", JobID: nil, CreatedAt: ts},
			}, nil
		},
		countImagesFn: func(ctx context.Context, userID string, projectID string, shotID string) (int64, error) {
			return 1, nil
		},
		listActiveJobsFn: func(ctx context.Context, userID string, projectID string, shotID string, limit *int32) ([]service.ShotImageJob, error) {
			if userID != "u1" || projectID != "p1" || shotID != "s1" {
				t.Fatalf("ListActiveImageJobsByShot args userID=%q projectID=%q shotID=%q", userID, projectID, shotID)
			}
			return []service.ShotImageJob{
				{ID: "j1", Status: "running", ModelID: nil, PromptOriginal: "prompt", PromptPolished: nil, OutputCount: 2, CreatedAt: ts},
			}, nil
		},
		listImagesByJobFn: func(ctx context.Context, userID string, projectID string, shotID string, jobID string) ([]service.ShotImage, error) {
			if jobID != "j1" {
				t.Fatalf("jobID=%q, want %q", jobID, "j1")
			}
			return []service.ShotImage{
				{ID: "i2", AssetID: ptr("a2"), URL: &url2, Source: "generated", Status: "succeeded", JobID: &jobID, CreatedAt: ts},
			}, nil
		},
	}
	h := NewShotHandler(svc, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/p1/shots/s1/images?limit=20&offset=0&all=true", nil)
	req.SetPathValue("projectId", "p1")
	req.SetPathValue("shotId", "s1")
	req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

	rr := httptest.NewRecorder()
	h.ListImages(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d, want %d", rr.Code, http.StatusOK)
	}

	var env response.Envelope[ShotImagesAllDTO]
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
	if env.Data.GeneratingJobs[0].ImagesURL == nil || len(env.Data.GeneratingJobs[0].ImagesURL) != 1 || env.Data.GeneratingJobs[0].ImagesURL[0] != url2 {
		t.Fatalf("unexpected images_url: %v", env.Data.GeneratingJobs[0].ImagesURL)
	}
}
