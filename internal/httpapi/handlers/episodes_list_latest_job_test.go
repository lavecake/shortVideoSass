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

type episodeListServiceStub struct {
	listFn  func(ctx context.Context, userID string, projectID string, limit *int32, offset *int32) ([]service.Episode, error)
	countFn func(ctx context.Context, userID string, projectID string) (int64, error)
}

func (s *episodeListServiceStub) List(ctx context.Context, userID string, projectID string, limit *int32, offset *int32) ([]service.Episode, error) {
	if s.listFn == nil {
		return nil, nil
	}
	return s.listFn(ctx, userID, projectID, limit, offset)
}

func (s *episodeListServiceStub) CountByProject(ctx context.Context, userID string, projectID string) (int64, error) {
	if s.countFn == nil {
		return 0, nil
	}
	return s.countFn(ctx, userID, projectID)
}

func (s *episodeListServiceStub) Delete(ctx context.Context, userID string, projectID string, episodeID string) error {
	panic("not implemented")
}

func (s *episodeListServiceStub) Create(ctx context.Context, userID string, projectID string, episodeNo int32) (service.Episode, error) {
	panic("not implemented")
}

func (s *episodeListServiceStub) CreateBatch(ctx context.Context, userID string, projectID string, episodeNos []int32) ([]service.Episode, int64, int64, error) {
	panic("not implemented")
}

func (s *episodeListServiceStub) LastEpisodeNo(ctx context.Context, userID string, projectID string) (int32, error) {
	panic("not implemented")
}

func TestEpisodesList_IncludesLatestParseJob(t *testing.T) {
	now := time.Unix(1738540800, 0).UTC()
	started := now.Add(2 * time.Second)
	updated := now.Add(3 * time.Second)

	svc := &episodeListServiceStub{
		listFn: func(ctx context.Context, userID string, projectID string, limit *int32, offset *int32) ([]service.Episode, error) {
			return []service.Episode{
				{
					ID:        "e1",
					EpisodeNo: 1,
					Title:     ptr("Ep 1"),
					CreatedAt: now,
					LatestParseJob: &service.ParseJob{
						ID:        "j1",
						ProjectID: "p1",
						ScriptURL: "https://example.com/script.txt",
						EpisodeID: "e1",
						StyleCode: "anime",
						Status:    "running",
						CreatedAt: now,
						StartedAt: &started,
						UpdatedAt: &updated,
					},
				},
			}, nil
		},
		countFn: func(ctx context.Context, userID string, projectID string) (int64, error) {
			return 1, nil
		},
	}
	h := NewEpisodeHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/p1/episodes?limit=20&offset=0", nil)
	req.SetPathValue("projectId", "p1")
	req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

	rr := httptest.NewRecorder()
	h.List(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d, want %d", rr.Code, http.StatusOK)
	}

	var env response.Envelope[Paginated[EpisodeDTO]]
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if env.Code != response.CodeSuccess {
		t.Fatalf("env.Code=%d, want %d", env.Code, response.CodeSuccess)
	}
	if len(env.Data.Items) != 1 {
		t.Fatalf("len(items)=%d, want %d", len(env.Data.Items), 1)
	}
	if env.Data.Items[0].LatestParseJob == nil {
		t.Fatalf("latest_parse_job is nil")
	}
	if env.Data.Items[0].LatestParseJob.ID != "j1" {
		t.Fatalf("job.id=%q, want %q", env.Data.Items[0].LatestParseJob.ID, "j1")
	}
	if env.Data.Items[0].LatestParseJob.Status != "running" {
		t.Fatalf("job.status=%q, want %q", env.Data.Items[0].LatestParseJob.Status, "running")
	}
	if env.Data.Items[0].LatestParseJob.CreatedAt != now.Format(time.RFC3339) {
		t.Fatalf("job.created_at=%q, want %q", env.Data.Items[0].LatestParseJob.CreatedAt, now.Format(time.RFC3339))
	}
	if env.Data.Items[0].LatestParseJob.StartedAt == nil || *env.Data.Items[0].LatestParseJob.StartedAt != started.Format(time.RFC3339) {
		t.Fatalf("job.started_at=%v, want %q", env.Data.Items[0].LatestParseJob.StartedAt, started.Format(time.RFC3339))
	}
	if env.Data.Items[0].LatestParseJob.UpdatedAt == nil || *env.Data.Items[0].LatestParseJob.UpdatedAt != updated.Format(time.RFC3339) {
		t.Fatalf("job.updated_at=%v, want %q", env.Data.Items[0].LatestParseJob.UpdatedAt, updated.Format(time.RFC3339))
	}
	if env.Data.Items[0].LatestParseJob.ScriptURL != "https://example.com/script.txt" {
		t.Fatalf("job.script_url=%q, want %q", env.Data.Items[0].LatestParseJob.ScriptURL, "https://example.com/script.txt")
	}
}

func ptr(s string) *string { return &s }
