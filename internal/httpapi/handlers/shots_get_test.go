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

func TestGetShot_Unauthorized(t *testing.T) {
	svc := &shotServiceStub{}
	h := NewShotHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/p/shots/s1", nil)
	req.SetPathValue("projectId", "p")
	req.SetPathValue("shotId", "s1")

	rr := httptest.NewRecorder()
	h.Get(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d, want %d", rr.Code, http.StatusUnauthorized)
	}
	var env response.Envelope[any]
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if env.Code != response.CodeUnauthenticated {
		t.Fatalf("code=%d, want %d (unauthenticated)", env.Code, response.CodeUnauthenticated)
	}
}

func TestGetShot_IncludesAdoptedVideo(t *testing.T) {
	ts1 := time.Unix(1700000000, 0).UTC()
	ts2 := time.Unix(1700001234, 0).UTC()
	shotDesc := "shot desc"
	adoptedID := "v1"
	adoptedURL := "https://cdn.example.com/video.mp4"
	adoptedJobID := "j1"
	adoptedCreatedAt := time.Unix(1700009999, 0).UTC()

	svc := &shotServiceStub{
		getDetailFn: func(ctx context.Context, userID string, projectID string, shotID string) (service.ShotDetail, error) {
			if userID != "u1" {
				t.Fatalf("userID=%q, want %q", userID, "u1")
			}
			if projectID != "p" {
				t.Fatalf("projectID=%q, want %q", projectID, "p")
			}
			if shotID != "s1" {
				t.Fatalf("shotID=%q, want %q", shotID, "s1")
			}

			return service.ShotDetail{
				Shot: service.ShotDetailShot{
					ID:             "s1",
					EpisodeID:      "e1",
					SortIndex:      1,
					ShotNo:         nil,
					Description:    &shotDesc,
					Cover:          nil,
					Status:         "not_started",
					AdoptedVideoID: &adoptedID,
					AdoptedVideo: &service.ShotVideo{
						ID:        "v1",
						AssetID:   "a1",
						URL:       &adoptedURL,
						JobID:     &adoptedJobID,
						CreatedAt: adoptedCreatedAt,
					},
					CreatedAt: ts1,
					UpdatedAt: ts2,
				},
				Scenes:     []service.Setting{},
				Characters: []service.Setting{},
				Items:      []service.Setting{},
			}, nil
		},
	}
	h := NewShotHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/p/shots/s1", nil)
	req.SetPathValue("projectId", "p")
	req.SetPathValue("shotId", "s1")
	req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

	rr := httptest.NewRecorder()
	h.Get(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d, want %d", rr.Code, http.StatusOK)
	}
	var env response.Envelope[ShotDetailDTO]
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if env.Code != response.CodeSuccess {
		t.Fatalf("code=%d, want %d (success)", env.Code, response.CodeSuccess)
	}
	if env.Data.Shot.AdoptedVideoID == nil || *env.Data.Shot.AdoptedVideoID != "v1" {
		t.Fatalf("adopted_video_id=%v, want %q", env.Data.Shot.AdoptedVideoID, "v1")
	}
	if env.Data.Shot.AdoptedVideo == nil {
		t.Fatalf("adopted_video is nil, want object")
	}
	if env.Data.Shot.AdoptedVideo.ID != "v1" || env.Data.Shot.AdoptedVideo.AssetID != "a1" {
		t.Fatalf("unexpected adopted_video: %#v", env.Data.Shot.AdoptedVideo)
	}
	if env.Data.Shot.AdoptedVideo.URL == nil || *env.Data.Shot.AdoptedVideo.URL != adoptedURL {
		t.Fatalf("adopted_video.url=%v, want %q", env.Data.Shot.AdoptedVideo.URL, adoptedURL)
	}
	if env.Data.Shot.AdoptedVideo.JobID == nil || *env.Data.Shot.AdoptedVideo.JobID != adoptedJobID {
		t.Fatalf("adopted_video.job_id=%v, want %q", env.Data.Shot.AdoptedVideo.JobID, adoptedJobID)
	}
	if env.Data.Shot.AdoptedVideo.CreatedAt != adoptedCreatedAt.Format(time.RFC3339) {
		t.Fatalf("adopted_video.created_at=%q, want %q", env.Data.Shot.AdoptedVideo.CreatedAt, adoptedCreatedAt.Format(time.RFC3339))
	}
}

