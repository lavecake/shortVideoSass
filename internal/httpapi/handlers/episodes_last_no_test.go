package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"inspoflow/internal/httpapi/middleware"
	"inspoflow/internal/httpapi/response"
)

func TestEpisodesLastEpisodeNo_ReturnsEpisodeNo(t *testing.T) {
	called := false
	svc := &episodeServiceStub{
		lastNoFn: func(ctx context.Context, userID string, projectID string) (int32, error) {
			called = true
			if userID != "u1" {
				t.Fatalf("userID=%q, want %q", userID, "u1")
			}
			if projectID != "p1" {
				t.Fatalf("projectID=%q, want %q", projectID, "p1")
			}
			return 7, nil
		},
	}
	h := NewEpisodeHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/p1/episodes/last", nil)
	req.SetPathValue("projectId", "p1")
	req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

	rr := httptest.NewRecorder()
	h.LastEpisodeNo(rr, req)

	if !called {
		t.Fatalf("service LastEpisodeNo not called")
	}
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d, want %d", rr.Code, http.StatusOK)
	}

	var env response.Envelope[EpisodeLastNoDTO]
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if env.Code != response.CodeSuccess {
		t.Fatalf("env.Code=%d, want %d", env.Code, response.CodeSuccess)
	}
	if env.Data.EpisodeNo != 7 {
		t.Fatalf("episode_no=%d, want %d", env.Data.EpisodeNo, 7)
	}
}

func TestEpisodesLastEpisodeNo_RejectsMissingProjectID(t *testing.T) {
	svc := &episodeServiceStub{}
	h := NewEpisodeHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects//episodes/last", nil)
	req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

	rr := httptest.NewRecorder()
	h.LastEpisodeNo(rr, req)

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
	if env.Message != "missing projectId" {
		t.Fatalf("env.Message=%q, want %q", env.Message, "missing projectId")
	}
}
