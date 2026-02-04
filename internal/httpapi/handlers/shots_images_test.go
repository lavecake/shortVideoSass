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
				{ID: "i1", AssetID: "a1", URL: &url1, Source: "generated", JobID: nil, CreatedAt: ts},
			}, nil
		},
	}
	h := NewShotHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/p1/shots/s1/images?limit=20&offset=0", nil)
	req.SetPathValue("projectId", "p1")
	req.SetPathValue("shotId", "s1")
	req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

	rr := httptest.NewRecorder()
	h.ListImages(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d, want %d", rr.Code, http.StatusOK)
	}

	var env response.Envelope[[]ShotImageDTO]
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if env.Code != response.CodeSuccess {
		t.Fatalf("code=%d, want %d (success)", env.Code, response.CodeSuccess)
	}
	if len(env.Data) != 1 {
		t.Fatalf("len(data)=%d, want 1", len(env.Data))
	}
	if env.Data[0].ID != "i1" || env.Data[0].AssetID != "a1" || env.Data[0].URL == nil || *env.Data[0].URL != url1 {
		t.Fatalf("unexpected image: %#v", env.Data[0])
	}
}

func TestListShotImages_AllIncludesGeneratingJobs(t *testing.T) {
	ts := time.Unix(1700000000, 0).UTC()
	url1 := "https://example.com/1.png"
	url2 := "https://example.com/2.png"

	svc := &shotServiceStub{
		listImagesFn: func(ctx context.Context, userID string, projectID string, shotID string, limit *int32, offset *int32) ([]service.ShotImage, error) {
			return []service.ShotImage{
				{ID: "i1", AssetID: "a1", URL: &url1, Source: "generated", JobID: nil, CreatedAt: ts},
			}, nil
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
				{ID: "i2", AssetID: "a2", URL: &url2, Source: "generated", JobID: &jobID, CreatedAt: ts},
			}, nil
		},
	}
	h := NewShotHandler(svc)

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
	if len(env.Data.Images) != 1 {
		t.Fatalf("len(images)=%d, want 1", len(env.Data.Images))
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
