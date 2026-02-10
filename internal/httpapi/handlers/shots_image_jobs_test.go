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

func TestGetImageJob_ImagesURLArray(t *testing.T) {
	ts := time.Unix(1700000000, 0).UTC()
	url1 := "https://example.com/1.png"
	url2 := "https://example.com/2.png"

	getCalled := false
	listCalled := false
	svc := &shotServiceStub{
		getImageJobFn: func(ctx context.Context, userID string, projectID string, shotID string, jobID string) (service.ShotImageJob, error) {
			getCalled = true
			if userID != "u1" || projectID != "p1" || shotID != "s1" || jobID != "j1" {
				t.Fatalf("GetImageJob args userID=%q projectID=%q shotID=%q jobID=%q", userID, projectID, shotID, jobID)
			}
			return service.ShotImageJob{
				ID:             "j1",
				Status:         "finished",
				ModelID:        nil,
				PromptOriginal: "prompt",
				PromptPolished: nil,
				OutputCount:    2,
				CreatedAt:      ts,
			}, nil
		},
		listImagesByJobFn: func(ctx context.Context, userID string, projectID string, shotID string, jobID string) ([]service.ShotImage, error) {
			listCalled = true
			if userID != "u1" || projectID != "p1" || shotID != "s1" || jobID != "j1" {
				t.Fatalf("ListImagesByJob args userID=%q projectID=%q shotID=%q jobID=%q", userID, projectID, shotID, jobID)
			}
			return []service.ShotImage{
				{ID: "i1", AssetID: ptrString("a1"), URL: &url1, Source: "generated", Status: "succeeded", JobID: ptrString("j1"), CreatedAt: ts},
				{ID: "i2", AssetID: ptrString("a2"), URL: &url2, Source: "generated", Status: "succeeded", JobID: ptrString("j1"), CreatedAt: ts},
			}, nil
		},
	}
	h := NewShotHandler(svc, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/p1/shots/s1/image-jobs/j1", nil)
	req.SetPathValue("projectId", "p1")
	req.SetPathValue("shotId", "s1")
	req.SetPathValue("jobId", "j1")
	req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

	rr := httptest.NewRecorder()
	h.GetImageJob(rr, req)

	if !getCalled {
		t.Fatalf("GetImageJob not called")
	}
	if !listCalled {
		t.Fatalf("ListImagesByJob not called")
	}
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d, want %d", rr.Code, http.StatusOK)
	}

	var env response.Envelope[[]ShotImageJobDTO]
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if env.Code != response.CodeSuccess {
		t.Fatalf("code=%d, want %d (success)", env.Code, response.CodeSuccess)
	}
	if len(env.Data) != 1 {
		t.Fatalf("len(data)=%d, want %d", len(env.Data), 1)
	}
	got := env.Data[0]
	if got.ID != "j1" || got.OutputCount != 2 || got.Status != "finished" {
		t.Fatalf("unexpected job: %#v", got)
	}
	if got.CreatedAt != ts.Format(time.RFC3339) {
		t.Fatalf("created_at=%q, want %q", got.CreatedAt, ts.Format(time.RFC3339))
	}
	if got.SelfURL != "/api/v1/projects/p1/shots/s1/image-jobs/j1" {
		t.Fatalf("self_url=%q, want %q", got.SelfURL, "/api/v1/projects/p1/shots/s1/image-jobs/j1")
	}
	if len(got.ImagesURL) != 2 || got.ImagesURL[0] != url1 || got.ImagesURL[1] != url2 {
		t.Fatalf("images_url=%v, want [%q %q]", got.ImagesURL, url1, url2)
	}
}

func TestGetImageJob_EmptyImagesURLNotNull(t *testing.T) {
	ts := time.Unix(1700000000, 0).UTC()

	svc := &shotServiceStub{
		getImageJobFn: func(ctx context.Context, userID string, projectID string, shotID string, jobID string) (service.ShotImageJob, error) {
			return service.ShotImageJob{
				ID:             "j1",
				Status:         "queued",
				ModelID:        nil,
				PromptOriginal: "prompt",
				PromptPolished: nil,
				OutputCount:    2,
				CreatedAt:      ts,
			}, nil
		},
		listImagesByJobFn: func(ctx context.Context, userID string, projectID string, shotID string, jobID string) ([]service.ShotImage, error) {
			return []service.ShotImage{}, nil
		},
	}
	h := NewShotHandler(svc, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/p1/shots/s1/image-jobs/j1", nil)
	req.SetPathValue("projectId", "p1")
	req.SetPathValue("shotId", "s1")
	req.SetPathValue("jobId", "j1")
	req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

	rr := httptest.NewRecorder()
	h.GetImageJob(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d, want %d", rr.Code, http.StatusOK)
	}

	var env response.Envelope[[]ShotImageJobDTO]
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(env.Data) != 1 {
		t.Fatalf("len(data)=%d, want %d", len(env.Data), 1)
	}
	if env.Data[0].ImagesURL == nil {
		t.Fatalf("images_url is nil, want empty array")
	}
	if len(env.Data[0].ImagesURL) != 0 {
		t.Fatalf("len(images_url)=%d, want 0", len(env.Data[0].ImagesURL))
	}
}
