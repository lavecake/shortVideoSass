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

func TestEpisodesCreateBatch_ReturnsCreatedCountsAndItems(t *testing.T) {
	now := time.Unix(1738540800, 0).UTC()

	called := false
	svc := &episodeServiceStub{
		createBatchFn: func(ctx context.Context, userID string, projectID string, episodeNos []int32) ([]service.Episode, int64, int64, error) {
			called = true
			if userID != "u1" {
				t.Fatalf("userID=%q, want %q", userID, "u1")
			}
			if projectID != "p1" {
				t.Fatalf("projectID=%q, want %q", projectID, "p1")
			}
			if len(episodeNos) != 4 || episodeNos[0] != 1 || episodeNos[1] != 2 || episodeNos[2] != 2 || episodeNos[3] != 3 {
				t.Fatalf("episodeNos=%v, want %v", episodeNos, []int32{1, 2, 2, 3})
			}
			return []service.Episode{
				{ID: "e1", EpisodeNo: 1, CreatedAt: now},
				{ID: "e2", EpisodeNo: 2, CreatedAt: now},
				{ID: "e3", EpisodeNo: 3, CreatedAt: now},
			}, 2, 1, nil
		},
	}
	h := NewEpisodeHandler(svc)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/projects/p1/episodes/batch", bytes.NewBufferString(`{"episode_nos":[1,2,2,3]}`))
	req.SetPathValue("projectId", "p1")
	req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

	rr := httptest.NewRecorder()
	h.CreateBatch(rr, req)

	if !called {
		t.Fatalf("service CreateBatch not called")
	}
	if rr.Code != http.StatusCreated {
		t.Fatalf("status=%d, want %d", rr.Code, http.StatusCreated)
	}

	var env response.Envelope[EpisodeBatchResultDTO]
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if env.Code != response.CodeSuccess {
		t.Fatalf("env.Code=%d, want %d", env.Code, response.CodeSuccess)
	}
	if env.Data.CreatedCount != 2 {
		t.Fatalf("created_count=%d, want %d", env.Data.CreatedCount, 2)
	}
	if env.Data.SkippedCount != 1 {
		t.Fatalf("skipped_count=%d, want %d", env.Data.SkippedCount, 1)
	}
	if len(env.Data.Items) != 3 {
		t.Fatalf("len(items)=%d, want %d", len(env.Data.Items), 3)
	}
	if env.Data.Items[0].EpisodeNo != 1 || env.Data.Items[1].EpisodeNo != 2 || env.Data.Items[2].EpisodeNo != 3 {
		t.Fatalf("items episode_no=%v, want %v", []int32{env.Data.Items[0].EpisodeNo, env.Data.Items[1].EpisodeNo, env.Data.Items[2].EpisodeNo}, []int32{1, 2, 3})
	}
}

func TestEpisodesCreateBatch_RejectsEmptyEpisodeNos(t *testing.T) {
	svc := &episodeServiceStub{
		createBatchFn: func(ctx context.Context, userID string, projectID string, episodeNos []int32) ([]service.Episode, int64, int64, error) {
			t.Fatalf("service CreateBatch called unexpectedly")
			return nil, 0, 0, nil
		},
	}
	h := NewEpisodeHandler(svc)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/projects/p1/episodes/batch", bytes.NewBufferString(`{"episode_nos":[]}`))
	req.SetPathValue("projectId", "p1")
	req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

	rr := httptest.NewRecorder()
	h.CreateBatch(rr, req)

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
	if env.Message != "episode_nos are required" {
		t.Fatalf("env.Message=%q, want %q", env.Message, "episode_nos are required")
	}
}
