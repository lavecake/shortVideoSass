package handlers

import (
	"bytes"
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

func TestPostShotImage_RequiresURL(t *testing.T) {
	svc := &shotServiceStub{
		attachImageByURLFn: func(ctx context.Context, userID string, projectID string, shotID string, url string) (service.ShotImage, error) {
			t.Fatalf("AttachImageByURL should not be called")
			return service.ShotImage{}, nil
		},
	}
	h := NewShotHandler(svc, nil)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/projects/p1/shots/s1/images", bytes.NewReader([]byte(`{}`)))
	req.SetPathValue("projectId", "p1")
	req.SetPathValue("shotId", "s1")
	req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

	rr := httptest.NewRecorder()
	h.PostImage(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d, want %d", rr.Code, http.StatusOK)
	}

	var env response.Envelope[any]
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if env.Code != response.CodeBusinessError {
		t.Fatalf("code=%d, want %d (business error)", env.Code, response.CodeBusinessError)
	}
	if env.Message != "url is required" {
		t.Fatalf("message=%q, want %q", env.Message, "url is required")
	}
}

func TestPostShotImage_ReturnsCreated(t *testing.T) {
	ts := time.Unix(1700000000, 0).UTC()
	imageURL := "https://example.com/1.png"

	called := false
	svc := &shotServiceStub{
		attachImageByURLFn: func(ctx context.Context, userID string, projectID string, shotID string, url string) (service.ShotImage, error) {
			called = true
			if userID != "u1" || projectID != "p1" || shotID != "s1" {
				t.Fatalf("AttachImageByURL args userID=%q projectID=%q shotID=%q", userID, projectID, shotID)
			}
			if url != imageURL {
				t.Fatalf("url=%q, want %q", url, imageURL)
			}
			return service.ShotImage{
				ID:        "i1",
				AssetID:   ptr("a1"),
				URL:       &imageURL,
				Source:    "uploaded",
				Status:    "succeeded",
				JobID:     nil,
				CreatedAt: ts,
			}, nil
		},
	}
	h := NewShotHandler(svc, nil)

	body, _ := json.Marshal(map[string]any{"url": imageURL})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/projects/p1/shots/s1/images", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.SetPathValue("projectId", "p1")
	req.SetPathValue("shotId", "s1")
	req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

	rr := httptest.NewRecorder()
	h.PostImage(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("status=%d, want %d", rr.Code, http.StatusCreated)
	}
	if !called {
		t.Fatalf("AttachImageByURL not called")
	}

	var env response.Envelope[ShotImageDTO]
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if env.Code != response.CodeSuccess {
		t.Fatalf("code=%d, want %d (success)", env.Code, response.CodeSuccess)
	}
	if env.Data.ID != "i1" || env.Data.AssetID == nil || *env.Data.AssetID != "a1" || env.Data.URL == nil || *env.Data.URL != imageURL || env.Data.Source != "uploaded" {
		t.Fatalf("unexpected data: %#v", env.Data)
	}
}
