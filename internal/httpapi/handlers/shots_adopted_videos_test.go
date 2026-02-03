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

type shotServiceStub struct {
	listAdoptedFn       func(ctx context.Context, userID string, projectID string, limit *int32, offset *int32) ([]service.AdoptedShotVideo, error)
	getDetailFn         func(ctx context.Context, userID string, projectID string, shotID string) (service.ShotDetail, error)
	updateDescriptionFn func(ctx context.Context, userID string, projectID string, shotID string, description *string) (service.Shot, error)
	updateCoverFn       func(ctx context.Context, userID string, projectID string, shotID string, cover *string) (service.Shot, error)
}

func (s *shotServiceStub) ListByEpisode(ctx context.Context, userID string, projectID string, episodeID string, limit *int32, offset *int32) ([]service.Shot, error) {
	panic("not implemented")
}
func (s *shotServiceStub) CreateByEpisode(ctx context.Context, userID string, projectID string, episodeID string, description *string) (service.Shot, error) {
	panic("not implemented")
}
func (s *shotServiceStub) InsertRelativeByEpisode(ctx context.Context, userID string, projectID string, episodeID string, anchorShotID string, position string, description *string) (service.Shot, error) {
	panic("not implemented")
}
func (s *shotServiceStub) ReorderByEpisode(ctx context.Context, userID string, projectID string, episodeID string, shotIDs []string) error {
	panic("not implemented")
}
func (s *shotServiceStub) GetDetail(ctx context.Context, userID string, projectID string, shotID string) (service.ShotDetail, error) {
	if s.getDetailFn == nil {
		return service.ShotDetail{}, nil
	}
	return s.getDetailFn(ctx, userID, projectID, shotID)
}
func (s *shotServiceStub) UpdateDescription(ctx context.Context, userID string, projectID string, shotID string, description *string) (service.Shot, error) {
	if s.updateDescriptionFn == nil {
		return service.Shot{}, nil
	}
	return s.updateDescriptionFn(ctx, userID, projectID, shotID, description)
}
func (s *shotServiceStub) UpdateCover(ctx context.Context, userID string, projectID string, shotID string, cover *string) (service.Shot, error) {
	if s.updateCoverFn == nil {
		return service.Shot{}, nil
	}
	return s.updateCoverFn(ctx, userID, projectID, shotID, cover)
}
func (s *shotServiceStub) ListScenes(ctx context.Context, userID string, projectID string, shotID string, limit *int32, offset *int32) ([]service.Setting, error) {
	panic("not implemented")
}
func (s *shotServiceStub) ListCharacters(ctx context.Context, userID string, projectID string, shotID string, limit *int32, offset *int32) ([]service.Setting, error) {
	panic("not implemented")
}
func (s *shotServiceStub) ListItems(ctx context.Context, userID string, projectID string, shotID string, limit *int32, offset *int32) ([]service.Setting, error) {
	panic("not implemented")
}
func (s *shotServiceStub) ReplaceScenes(ctx context.Context, userID string, projectID string, shotID string, sceneSettingIDs []string) error {
	panic("not implemented")
}
func (s *shotServiceStub) ReplaceCharacters(ctx context.Context, userID string, projectID string, shotID string, characterSettingIDs []string) error {
	panic("not implemented")
}
func (s *shotServiceStub) ReplaceItems(ctx context.Context, userID string, projectID string, shotID string, itemSettingIDs []string) error {
	panic("not implemented")
}
func (s *shotServiceStub) Delete(ctx context.Context, userID string, projectID string, shotID string) error {
	panic("not implemented")
}
func (s *shotServiceStub) ListVideos(ctx context.Context, userID string, projectID string, shotID string, limit *int32, offset *int32) ([]service.ShotVideo, error) {
	panic("not implemented")
}
func (s *shotServiceStub) ListAdoptedVideosByProject(ctx context.Context, userID string, projectID string, limit *int32, offset *int32) ([]service.AdoptedShotVideo, error) {
	if s.listAdoptedFn == nil {
		return nil, nil
	}
	return s.listAdoptedFn(ctx, userID, projectID, limit, offset)
}
func (s *shotServiceStub) ListImages(ctx context.Context, userID string, projectID string, shotID string, limit *int32, offset *int32) ([]service.ShotImage, error) {
	panic("not implemented")
}
func (s *shotServiceStub) CreateImageJob(ctx context.Context, userID string, projectID string, shotID string, modelID string, promptOriginal string, promptPolished *string, outputCount *int32, params json.RawMessage) (service.ShotImageJob, error) {
	panic("not implemented")
}
func (s *shotServiceStub) CreateVideoJob(ctx context.Context, userID string, projectID string, shotID string, mode string, modelID string, durationSeconds *int32, firstFrameImageID *string, lastFrameImageID *string, params json.RawMessage) (service.ShotVideoJob, error) {
	panic("not implemented")
}
func (s *shotServiceStub) GetImageJob(ctx context.Context, userID string, projectID string, shotID string, jobID string) (service.ShotImageJob, error) {
	panic("not implemented")
}
func (s *shotServiceStub) GetVideoJob(ctx context.Context, userID string, projectID string, shotID string, jobID string) (service.ShotVideoJob, error) {
	panic("not implemented")
}
func (s *shotServiceStub) DeleteImage(ctx context.Context, userID string, projectID string, shotID string, shotImageID string) error {
	panic("not implemented")
}
func (s *shotServiceStub) AdoptVideo(ctx context.Context, userID string, projectID string, shotID string, shotVideoID string, cover *string) (service.ShotVideo, error) {
	panic("not implemented")
}

func TestListAdoptedVideosByProject_DefaultPagination(t *testing.T) {
	called := false
	svc := &shotServiceStub{
		listAdoptedFn: func(ctx context.Context, userID string, projectID string, limit *int32, offset *int32) ([]service.AdoptedShotVideo, error) {
			called = true
			if userID != "u1" {
				t.Fatalf("userID=%q, want %q", userID, "u1")
			}
			if projectID != "p" {
				t.Fatalf("projectID=%q, want %q", projectID, "p")
			}
			if limit == nil || *limit != 20 {
				t.Fatalf("limit=%v, want 20", limit)
			}
			if offset == nil || *offset != 0 {
				t.Fatalf("offset=%v, want 0", offset)
			}
			return []service.AdoptedShotVideo{}, nil
		},
	}
	h := NewShotHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/p/shots/adopted-videos", nil)
	req.SetPathValue("projectId", "p")
	req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

	rr := httptest.NewRecorder()
	h.ListAdoptedVideosByProject(rr, req)

	if !called {
		t.Fatalf("service ListAdoptedVideosByProject not called")
	}
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d, want %d", rr.Code, http.StatusOK)
	}

	var env response.Envelope[[]AdoptedShotVideoDTO]
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if env.Code != response.CodeSuccess {
		t.Fatalf("code=%d, want %d (success)", env.Code, response.CodeSuccess)
	}
}

func TestListAdoptedVideosByProject_MapsFields(t *testing.T) {
	ts := time.Unix(1700000000, 0).UTC()
	url := "https://example.com/v.mp4"
	jobID := "j1"
	svc := &shotServiceStub{
		listAdoptedFn: func(ctx context.Context, userID string, projectID string, limit *int32, offset *int32) ([]service.AdoptedShotVideo, error) {
			return []service.AdoptedShotVideo{
				{
					EpisodeID:       "e1",
					EpisodeNo:       2,
					ShotID:          "s1",
					ShotSortIndex:   3,
					ShotNo:          ptrI32(99),
					ShotDescription: ptrString("desc"),
					Video: service.ShotVideo{
						ID:        "v1",
						AssetID:   "a1",
						URL:       &url,
						JobID:     &jobID,
						CreatedAt: ts,
					},
				},
			}, nil
		},
	}
	h := NewShotHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/p/shots/adopted-videos?limit=20&offset=0", nil)
	req.SetPathValue("projectId", "p")
	req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

	rr := httptest.NewRecorder()
	h.ListAdoptedVideosByProject(rr, req)

	var env response.Envelope[[]AdoptedShotVideoDTO]
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if env.Code != response.CodeSuccess {
		t.Fatalf("code=%d, want %d (success)", env.Code, response.CodeSuccess)
	}
	if len(env.Data) != 1 {
		t.Fatalf("len(data)=%d, want %d", len(env.Data), 1)
	}
	got := env.Data[0]
	if got.EpisodeID != "e1" || got.EpisodeNo != 2 || got.ShotID != "s1" || got.ShotSortIndex != 3 {
		t.Fatalf("unexpected ids/no/sort: %#v", got)
	}
	if got.Video.ID != "v1" || got.Video.AssetID != "a1" || got.Video.JobID == nil || *got.Video.JobID != "j1" {
		t.Fatalf("unexpected video: %#v", got.Video)
	}
	if got.Video.URL == nil || *got.Video.URL != url {
		t.Fatalf("url=%v, want %q", got.Video.URL, url)
	}
	if got.Video.CreatedAt != ts.Format(time.RFC3339) {
		t.Fatalf("created_at=%q, want %q", got.Video.CreatedAt, ts.Format(time.RFC3339))
	}
}

func TestListAdoptedVideosByProject_Unauthorized(t *testing.T) {
	svc := &shotServiceStub{}
	h := NewShotHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/p/shots/adopted-videos", nil)
	req.SetPathValue("projectId", "p")

	rr := httptest.NewRecorder()
	h.ListAdoptedVideosByProject(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d, want %d", rr.Code, http.StatusUnauthorized)
	}
}

func ptrString(s string) *string { return &s }
func ptrI32(v int32) *int32      { return &v }
