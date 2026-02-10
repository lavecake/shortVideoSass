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

func TestListByEpisode_IncludesImageAndVideoCounts(t *testing.T) {
	now := time.Unix(1738540800, 0).UTC()

	calledList := false
	calledCount := false
	svc := &shotServiceStub{
		listByEpisodeFn: func(ctx context.Context, userID string, projectID string, episodeID string, query *string, limit *int32, offset *int32) ([]service.Shot, error) {
			calledList = true
			if userID != "u1" {
				t.Fatalf("userID=%q, want %q", userID, "u1")
			}
			if projectID != "p1" {
				t.Fatalf("projectID=%q, want %q", projectID, "p1")
			}
			if episodeID != "e1" {
				t.Fatalf("episodeID=%q, want %q", episodeID, "e1")
			}
			if query != nil {
				t.Fatalf("query=%v, want nil", *query)
			}
			if limit == nil || *limit != 20 {
				t.Fatalf("limit=%v, want %d", limit, 20)
			}
			if offset == nil || *offset != 0 {
				t.Fatalf("offset=%v, want %d", offset, 0)
			}

			return []service.Shot{
				{
					ID:         "s1",
					SortIndex:  1,
					Status:     "not_started",
					ImageCount: 3,
					VideoCount: 1,
					CreatedAt:  now,
					UpdatedAt:  now,
				},
				{
					ID:         "s2",
					SortIndex:  2,
					Status:     "not_started",
					ImageCount: 0,
					VideoCount: 2,
					CreatedAt:  now,
					UpdatedAt:  now,
				},
			}, nil
		},
		countByEpisodeFn: func(ctx context.Context, userID string, projectID string, episodeID string, query *string) (int64, error) {
			calledCount = true
			if query != nil {
				t.Fatalf("query=%v, want nil", *query)
			}
			return 2, nil
		},
	}

	h := NewShotHandler(svc, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/p1/episodes/e1/shots?limit=20&offset=0", nil)
	req.SetPathValue("projectId", "p1")
	req.SetPathValue("episodeId", "e1")
	req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

	rr := httptest.NewRecorder()
	h.ListByEpisode(rr, req)

	if !calledList {
		t.Fatalf("service ListByEpisode not called")
	}
	if !calledCount {
		t.Fatalf("service CountByEpisode not called")
	}
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d, want %d", rr.Code, http.StatusOK)
	}

	var env response.Envelope[Paginated[ShotDTO]]
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if env.Code != response.CodeSuccess {
		t.Fatalf("env.Code=%d, want %d", env.Code, response.CodeSuccess)
	}
	if env.Data.Total != 2 {
		t.Fatalf("env.Data.Total=%d, want %d", env.Data.Total, 2)
	}
	if len(env.Data.Items) != 2 {
		t.Fatalf("len(items)=%d, want %d", len(env.Data.Items), 2)
	}

	if env.Data.Items[0].ImageCount == nil || *env.Data.Items[0].ImageCount != 3 {
		t.Fatalf("items[0].image_count=%v, want %d", env.Data.Items[0].ImageCount, 3)
	}
	if env.Data.Items[0].VideoCount == nil || *env.Data.Items[0].VideoCount != 1 {
		t.Fatalf("items[0].video_count=%v, want %d", env.Data.Items[0].VideoCount, 1)
	}
	if env.Data.Items[1].ImageCount == nil || *env.Data.Items[1].ImageCount != 0 {
		t.Fatalf("items[1].image_count=%v, want %d", env.Data.Items[1].ImageCount, 0)
	}
	if env.Data.Items[1].VideoCount == nil || *env.Data.Items[1].VideoCount != 2 {
		t.Fatalf("items[1].video_count=%v, want %d", env.Data.Items[1].VideoCount, 2)
	}
}

func TestListByEpisode_QueryParam(t *testing.T) {
	now := time.Unix(1738540800, 0).UTC()

	calledList := false
	calledCount := false
	svc := &shotServiceStub{
		listByEpisodeFn: func(ctx context.Context, userID string, projectID string, episodeID string, query *string, limit *int32, offset *int32) ([]service.Shot, error) {
			calledList = true
			if query == nil || *query != "Alice" {
				t.Fatalf("query=%v, want %q", query, "Alice")
			}
			return []service.Shot{{
				ID:         "s1",
				SortIndex:  1,
				Status:     "not_started",
				ImageCount: 0,
				VideoCount: 0,
				CreatedAt:  now,
				UpdatedAt:  now,
			}}, nil
		},
		countByEpisodeFn: func(ctx context.Context, userID string, projectID string, episodeID string, query *string) (int64, error) {
			calledCount = true
			if query == nil || *query != "Alice" {
				t.Fatalf("query=%v, want %q", query, "Alice")
			}
			return 1, nil
		},
	}

	h := NewShotHandler(svc, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/p1/episodes/e1/shots?limit=20&offset=0&q=Alice", nil)
	req.SetPathValue("projectId", "p1")
	req.SetPathValue("episodeId", "e1")
	req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

	rr := httptest.NewRecorder()
	h.ListByEpisode(rr, req)

	if !calledList {
		t.Fatalf("service ListByEpisode not called")
	}
	if !calledCount {
		t.Fatalf("service CountByEpisode not called")
	}
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d, want %d", rr.Code, http.StatusOK)
	}
}
