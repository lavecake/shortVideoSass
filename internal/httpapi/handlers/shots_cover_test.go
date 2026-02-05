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

func TestPutCover_RequiresFieldPresence(t *testing.T) {
	h := NewShotHandler(&shotServiceStub{}, nil)

	req := httptest.NewRequest(http.MethodPut, "/api/v1/projects/p/shots/s1/cover", bytes.NewBufferString(`{}`))
	req.SetPathValue("projectId", "p")
	req.SetPathValue("shotId", "s1")
	req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

	rr := httptest.NewRecorder()
	h.PutCover(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d, want %d", rr.Code, http.StatusOK)
	}
	var env response.Envelope[any]
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if env.Code != response.CodeBusinessError {
		t.Fatalf("env.Code=%d, want %d", env.Code, response.CodeBusinessError)
	}
	if env.Message != "cover is required" {
		t.Fatalf("env.Message=%q, want %q", env.Message, "cover is required")
	}
}

func TestPutCover_ImageURL_Success(t *testing.T) {
	called := false
	svc := &shotServiceStub{
		updateCoverFn: func(ctx context.Context, userID string, projectID string, shotID string, cover *string) (service.Shot, error) {
			called = true
			if userID != "u1" {
				t.Fatalf("userID=%q, want %q", userID, "u1")
			}
			if projectID != "p" {
				t.Fatalf("projectID=%q, want %q", projectID, "p")
			}
			if shotID != "s1" {
				t.Fatalf("shotID=%q, want %q", shotID, "s1")
			}
			if cover == nil || *cover != "https://example.com/a.png" {
				t.Fatalf("cover=%v, want %q", cover, "https://example.com/a.png")
			}

			now := time.Unix(1738540800, 0).UTC()
			return service.Shot{
				ID:          "s1",
				SortIndex:   1,
				ShotNo:      nil,
				Description: nil,
				Cover:       cover,
				Status:      "not_started",
				CreatedAt:   now,
				UpdatedAt:   now,
			}, nil
		},
	}
	h := NewShotHandler(svc, nil)

	req := httptest.NewRequest(http.MethodPut, "/api/v1/projects/p/shots/s1/cover", bytes.NewBufferString(`{"image_url":"https://example.com/a.png"}`))
	req.SetPathValue("projectId", "p")
	req.SetPathValue("shotId", "s1")
	req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

	rr := httptest.NewRecorder()
	h.PutCover(rr, req)

	if !called {
		t.Fatalf("service UpdateCover not called")
	}
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d, want %d", rr.Code, http.StatusOK)
	}

	var env response.Envelope[ShotDTO]
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if env.Code != response.CodeSuccess {
		t.Fatalf("env.Code=%d, want %d", env.Code, response.CodeSuccess)
	}
	if env.Data.ID != "s1" {
		t.Fatalf("env.Data.ID=%q, want %q", env.Data.ID, "s1")
	}
	if env.Data.Cover == nil || *env.Data.Cover != "https://example.com/a.png" {
		t.Fatalf("env.Data.Cover=%v, want %q", env.Data.Cover, "https://example.com/a.png")
	}
}
