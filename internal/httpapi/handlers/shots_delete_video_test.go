package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"inspoflow/internal/httpapi/middleware"
	"inspoflow/internal/httpapi/response"
	"inspoflow/internal/service"
)

func TestDeleteShotVideo(t *testing.T) {
	t.Run("missing_video_id", func(t *testing.T) {
		called := false
		svc := &shotServiceStub{
			deleteVideoFn: func(ctx context.Context, userID string, projectID string, shotID string, shotVideoID string) error {
				called = true
				return nil
			},
		}
		h := NewShotHandler(svc, nil)

		req := httptest.NewRequest(http.MethodDelete, "/api/v1/projects/p1/shots/s1/videos/", nil)
		req.SetPathValue("projectId", "p1")
		req.SetPathValue("shotId", "s1")
		req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

		rr := httptest.NewRecorder()
		h.DeleteVideo(rr, req)

		if called {
			t.Fatalf("service DeleteVideo should not be called")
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
		if env.Message != "missing videoId" {
			t.Fatalf("message=%q, want %q", env.Message, "missing videoId")
		}
	})

	t.Run("not_found", func(t *testing.T) {
		called := false
		svc := &shotServiceStub{
			deleteVideoFn: func(ctx context.Context, userID string, projectID string, shotID string, shotVideoID string) error {
				called = true
				return errors.New("shot video not found")
			},
		}
		h := NewShotHandler(svc, nil)

		req := httptest.NewRequest(http.MethodDelete, "/api/v1/projects/p1/shots/s1/videos/v1", nil)
		req.SetPathValue("projectId", "p1")
		req.SetPathValue("shotId", "s1")
		req.SetPathValue("videoId", "v1")
		req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

		rr := httptest.NewRecorder()
		h.DeleteVideo(rr, req)

		if !called {
			t.Fatalf("service DeleteVideo not called")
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
		if env.Message != "shot video not found" {
			t.Fatalf("message=%q, want %q", env.Message, "shot video not found")
		}
	})

	t.Run("ok", func(t *testing.T) {
		called := false
		svc := &shotServiceStub{
			deleteVideoFn: func(ctx context.Context, userID string, projectID string, shotID string, shotVideoID string) error {
				called = true
				if userID != "u1" || projectID != "p1" || shotID != "s1" || shotVideoID != "v1" {
					t.Fatalf("unexpected ids userID=%q projectID=%q shotID=%q shotVideoID=%q", userID, projectID, shotID, shotVideoID)
				}
				return nil
			},
		}
		h := NewShotHandler(svc, nil)

		req := httptest.NewRequest(http.MethodDelete, "/api/v1/projects/p1/shots/s1/videos/v1", nil)
		req.SetPathValue("projectId", "p1")
		req.SetPathValue("shotId", "s1")
		req.SetPathValue("videoId", "v1")
		req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

		rr := httptest.NewRecorder()
		h.DeleteVideo(rr, req)

		if rr.Code != http.StatusOK {
			t.Fatalf("status=%d, want %d", rr.Code, http.StatusOK)
		}
		if !called {
			t.Fatalf("service DeleteVideo not called")
		}
		var env response.Envelope[map[string]any]
		if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if env.Code != response.CodeSuccess {
			t.Fatalf("code=%d, want %d (success)", env.Code, response.CodeSuccess)
		}
		if ok, _ := env.Data["ok"].(bool); !ok {
			t.Fatalf("data.ok=%v, want true", env.Data["ok"])
		}
	})

	t.Run("adopted_video_not_allowed", func(t *testing.T) {
		called := false
		svc := &shotServiceStub{
			deleteVideoFn: func(ctx context.Context, userID string, projectID string, shotID string, shotVideoID string) error {
				called = true
				return service.ErrDeleteAdoptedShotVideoNotAllowed
			},
		}
		h := NewShotHandler(svc, nil)

		req := httptest.NewRequest(http.MethodDelete, "/api/v1/projects/p1/shots/s1/videos/v1", nil)
		req.SetPathValue("projectId", "p1")
		req.SetPathValue("shotId", "s1")
		req.SetPathValue("videoId", "v1")
		req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

		rr := httptest.NewRecorder()
		h.DeleteVideo(rr, req)

		if !called {
			t.Fatalf("service DeleteVideo not called")
		}
		if rr.Code != http.StatusOK {
			t.Fatalf("status=%d, want %d", rr.Code, http.StatusOK)
		}
		var env response.Envelope[any]
		if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if env.Code != response.CodeNotAllowed {
			t.Fatalf("code=%d, want %d (not allowed)", env.Code, response.CodeNotAllowed)
		}
		if env.Message != service.ErrDeleteAdoptedShotVideoNotAllowed.Error() {
			t.Fatalf("message=%q, want %q", env.Message, service.ErrDeleteAdoptedShotVideoNotAllowed.Error())
		}
	})
}
