package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"inspoflow/internal/httpapi/middleware"
	"inspoflow/internal/httpapi/response"
	"inspoflow/internal/service"
)

func TestPatchShot_Unauthorized(t *testing.T) {
	svc := &shotServiceStub{}
	h := NewShotHandler(svc, nil)

	req := httptest.NewRequest(http.MethodPatch, "/api/v1/projects/p/shots/s1", strings.NewReader(`{"description":"x"}`))
	req.SetPathValue("projectId", "p")
	req.SetPathValue("shotId", "s1")

	rr := httptest.NewRecorder()
	h.Patch(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d, want %d", rr.Code, http.StatusUnauthorized)
	}
}

func TestPatchShot_RequiresDescriptionField(t *testing.T) {
	called := false
	svc := &shotServiceStub{
		updateDescriptionFn: func(ctx context.Context, userID string, projectID string, shotID string, description *string) (service.Shot, error) {
			called = true
			return service.Shot{}, nil
		},
	}
	h := NewShotHandler(svc, nil)

	req := httptest.NewRequest(http.MethodPatch, "/api/v1/projects/p/shots/s1", strings.NewReader(`{}`))
	req.SetPathValue("projectId", "p")
	req.SetPathValue("shotId", "s1")
	req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

	rr := httptest.NewRecorder()
	h.Patch(rr, req)

	if called {
		t.Fatalf("service UpdateDescription should not be called")
	}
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
	if env.Message != "description is required" {
		t.Fatalf("message=%q, want %q", env.Message, "description is required")
	}
}

func TestPatchShot_OK(t *testing.T) {
	ts1 := time.Unix(1700000000, 0).UTC()
	ts2 := time.Unix(1700001234, 0).UTC()
	desc := "new desc"

	svc := &shotServiceStub{
		updateDescriptionFn: func(ctx context.Context, userID string, projectID string, shotID string, description *string) (service.Shot, error) {
			if userID != "u1" {
				t.Fatalf("userID=%q, want %q", userID, "u1")
			}
			if projectID != "p" {
				t.Fatalf("projectID=%q, want %q", projectID, "p")
			}
			if shotID != "s1" {
				t.Fatalf("shotID=%q, want %q", shotID, "s1")
			}
			if description == nil || *description != "  new desc  " {
				t.Fatalf("description=%v, want %q", description, "  new desc  ")
			}

			return service.Shot{
				ID:          "s1",
				SortIndex:   1,
				ShotNo:      nil,
				Description: &desc,
				Cover:       nil,
				Status:      "not_started",
				CreatedAt:   ts1,
				UpdatedAt:   ts2,
			}, nil
		},
	}
	h := NewShotHandler(svc, nil)

	req := httptest.NewRequest(http.MethodPatch, "/api/v1/projects/p/shots/s1", strings.NewReader(`{"description":"  new desc  "}`))
	req.SetPathValue("projectId", "p")
	req.SetPathValue("shotId", "s1")
	req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

	rr := httptest.NewRecorder()
	h.Patch(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d, want %d", rr.Code, http.StatusOK)
	}
	var env response.Envelope[ShotDTO]
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if env.Code != response.CodeSuccess {
		t.Fatalf("code=%d, want %d (success)", env.Code, response.CodeSuccess)
	}
	if env.Data.ID != "s1" || env.Data.SortIndex != 1 || env.Data.Status != "not_started" {
		t.Fatalf("unexpected data: %#v", env.Data)
	}
	if env.Data.Description == nil || *env.Data.Description != "new desc" {
		t.Fatalf("description=%v, want %q", env.Data.Description, "new desc")
	}
	if env.Data.CreatedAt != ts1.Format(time.RFC3339) {
		t.Fatalf("created_at=%q, want %q", env.Data.CreatedAt, ts1.Format(time.RFC3339))
	}
	if env.Data.UpdatedAt != ts2.Format(time.RFC3339) {
		t.Fatalf("updated_at=%q, want %q", env.Data.UpdatedAt, ts2.Format(time.RFC3339))
	}
}
