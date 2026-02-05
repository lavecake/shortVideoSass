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

type episodeServiceStub struct {
	createFn      func(ctx context.Context, userID string, projectID string, episodeNo int32) (service.Episode, error)
	createBatchFn func(ctx context.Context, userID string, projectID string, episodeNos []int32) ([]service.Episode, int64, int64, error)
	lastNoFn      func(ctx context.Context, userID string, projectID string) (int32, error)
}

func (s *episodeServiceStub) List(ctx context.Context, userID string, projectID string, limit *int32, offset *int32) ([]service.Episode, error) {
	panic("not implemented")
}
func (s *episodeServiceStub) CountByProject(ctx context.Context, userID string, projectID string) (int64, error) {
	panic("not implemented")
}
func (s *episodeServiceStub) Delete(ctx context.Context, userID string, projectID string, episodeID string) error {
	panic("not implemented")
}
func (s *episodeServiceStub) Create(ctx context.Context, userID string, projectID string, episodeNo int32) (service.Episode, error) {
	if s.createFn == nil {
		return service.Episode{}, nil
	}
	return s.createFn(ctx, userID, projectID, episodeNo)
}
func (s *episodeServiceStub) CreateBatch(ctx context.Context, userID string, projectID string, episodeNos []int32) ([]service.Episode, int64, int64, error) {
	if s.createBatchFn == nil {
		return nil, 0, 0, nil
	}
	return s.createBatchFn(ctx, userID, projectID, episodeNos)
}
func (s *episodeServiceStub) LastEpisodeNo(ctx context.Context, userID string, projectID string) (int32, error) {
	if s.lastNoFn == nil {
		return 0, nil
	}
	return s.lastNoFn(ctx, userID, projectID)
}

func TestEpisodesCreate_ReturnsCreatedEpisode(t *testing.T) {
	now := time.Unix(1738540800, 0).UTC()

	called := false
	svc := &episodeServiceStub{
		createFn: func(ctx context.Context, userID string, projectID string, episodeNo int32) (service.Episode, error) {
			called = true
			if userID != "u1" {
				t.Fatalf("userID=%q, want %q", userID, "u1")
			}
			if projectID != "p1" {
				t.Fatalf("projectID=%q, want %q", projectID, "p1")
			}
			if episodeNo != 3 {
				t.Fatalf("episodeNo=%d, want %d", episodeNo, 3)
			}
			return service.Episode{
				ID:        "e1",
				EpisodeNo: 3,
				CreatedAt: now,
			}, nil
		},
	}
	h := NewEpisodeHandler(svc)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/projects/p1/episodes", bytes.NewBufferString(`{"episode_no":3}`))
	req.SetPathValue("projectId", "p1")
	req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

	rr := httptest.NewRecorder()
	h.Create(rr, req)

	if !called {
		t.Fatalf("service Create not called")
	}
	if rr.Code != http.StatusCreated {
		t.Fatalf("status=%d, want %d", rr.Code, http.StatusCreated)
	}

	var env response.Envelope[EpisodeDTO]
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if env.Code != response.CodeSuccess {
		t.Fatalf("env.Code=%d, want %d", env.Code, response.CodeSuccess)
	}
	if env.Data.ID != "e1" {
		t.Fatalf("env.Data.ID=%q, want %q", env.Data.ID, "e1")
	}
	if env.Data.EpisodeNo != 3 {
		t.Fatalf("env.Data.EpisodeNo=%d, want %d", env.Data.EpisodeNo, 3)
	}
	if env.Data.CreatedAt != now.Format(time.RFC3339) {
		t.Fatalf("env.Data.CreatedAt=%q, want %q", env.Data.CreatedAt, now.Format(time.RFC3339))
	}
}

func TestEpisodesCreate_RejectsInvalidEpisodeNo(t *testing.T) {
	svc := &episodeServiceStub{
		createFn: func(ctx context.Context, userID string, projectID string, episodeNo int32) (service.Episode, error) {
			t.Fatalf("service Create called unexpectedly")
			return service.Episode{}, nil
		},
	}
	h := NewEpisodeHandler(svc)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/projects/p1/episodes", bytes.NewBufferString(`{"episode_no":0}`))
	req.SetPathValue("projectId", "p1")
	req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

	rr := httptest.NewRecorder()
	h.Create(rr, req)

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
	if env.Message != "episode_no must be > 0" {
		t.Fatalf("env.Message=%q, want %q", env.Message, "episode_no must be > 0")
	}
}
