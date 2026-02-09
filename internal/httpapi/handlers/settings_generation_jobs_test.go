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

func TestGetSettingGenerationJob_ImagesURLArray(t *testing.T) {
	ts := time.Unix(1700000000, 0).UTC()
	url1 := "https://example.com/1.png"
	url2 := "https://example.com/2.png"

	getCalled := false
	listCalled := false
	svc := &settingServiceStub{
		getJobFn: func(ctx context.Context, userID string, projectID string, jobID string) (service.SettingGenerationJob, error) {
			getCalled = true
			if userID != "u1" || projectID != "p1" || jobID != "j1" {
				t.Fatalf("GetGenerationJob args userID=%q projectID=%q jobID=%q", userID, projectID, jobID)
			}
			return service.SettingGenerationJob{
				ID:          "j1",
				SettingID:   "st1",
				Status:      "finished",
				ModelID:     nil,
				Prompt:      "prompt",
				OutputCount: 2,
				CreatedAt:   ts,
			}, nil
		},
		listJobImgsFn: func(ctx context.Context, userID string, projectID string, jobID string) ([]service.SettingImage, error) {
			listCalled = true
			if userID != "u1" || projectID != "p1" || jobID != "j1" {
				t.Fatalf("ListImagesByGenerationJob args userID=%q projectID=%q jobID=%q", userID, projectID, jobID)
			}
			return []service.SettingImage{
				{ID: "i1", AssetID: ptrString("a1"), URL: &url1, Source: "generated", IsSelected: false, Status: "succeeded", CreatedAt: ts},
				{ID: "i2", AssetID: ptrString("a2"), URL: &url2, Source: "generated", IsSelected: false, Status: "succeeded", CreatedAt: ts},
			}, nil
		},
	}
	h := NewSettingHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/p1/setting-generation-jobs/j1", nil)
	req.SetPathValue("projectId", "p1")
	req.SetPathValue("jobId", "j1")
	req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

	rr := httptest.NewRecorder()
	h.GetGenerationJob(rr, req)

	if !getCalled {
		t.Fatalf("GetGenerationJob not called")
	}
	if !listCalled {
		t.Fatalf("ListImagesByGenerationJob not called")
	}
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d, want %d", rr.Code, http.StatusOK)
	}

	var env response.Envelope[[]SettingGenerationJobDTO]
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
	if got.ID != "j1" || got.SettingID != "st1" || got.OutputCount != 2 || got.Status != "finished" {
		t.Fatalf("unexpected job: %#v", got)
	}
	if got.CreatedAt != ts.Format(time.RFC3339) {
		t.Fatalf("created_at=%q, want %q", got.CreatedAt, ts.Format(time.RFC3339))
	}
	if got.SelfURL != "/api/v1/projects/p1/setting-generation-jobs/j1" {
		t.Fatalf("self_url=%q, want %q", got.SelfURL, "/api/v1/projects/p1/setting-generation-jobs/j1")
	}
	if len(got.ImagesURL) != 2 || got.ImagesURL[0] != url1 || got.ImagesURL[1] != url2 {
		t.Fatalf("images_url=%v, want [%q %q]", got.ImagesURL, url1, url2)
	}
}

func TestGetSettingGenerationJob_EmptyImagesURLNotNull(t *testing.T) {
	ts := time.Unix(1700000000, 0).UTC()

	svc := &settingServiceStub{
		getJobFn: func(ctx context.Context, userID string, projectID string, jobID string) (service.SettingGenerationJob, error) {
			return service.SettingGenerationJob{
				ID:          "j1",
				SettingID:   "st1",
				Status:      "queued",
				ModelID:     nil,
				Prompt:      "prompt",
				OutputCount: 2,
				CreatedAt:   ts,
			}, nil
		},
		listJobImgsFn: func(ctx context.Context, userID string, projectID string, jobID string) ([]service.SettingImage, error) {
			return []service.SettingImage{}, nil
		},
	}
	h := NewSettingHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/p1/setting-generation-jobs/j1", nil)
	req.SetPathValue("projectId", "p1")
	req.SetPathValue("jobId", "j1")
	req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

	rr := httptest.NewRecorder()
	h.GetGenerationJob(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d, want %d", rr.Code, http.StatusOK)
	}

	var env response.Envelope[[]SettingGenerationJobDTO]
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
