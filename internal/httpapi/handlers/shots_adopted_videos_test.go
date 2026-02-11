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
	listByEpisodeFn       func(ctx context.Context, userID string, projectID string, episodeID string, query *string, limit *int32, offset *int32) ([]service.Shot, error)
	listAdoptedFn         func(ctx context.Context, userID string, projectID string, query *string, limit *int32, offset *int32) ([]service.AdoptedShotVideo, error)
	countAdoptedFn        func(ctx context.Context, userID string, projectID string, query *string) (int64, error)
	getDetailFn           func(ctx context.Context, userID string, projectID string, shotID string) (service.ShotDetail, error)
	updateDescriptionFn   func(ctx context.Context, userID string, projectID string, shotID string, description *string) (service.Shot, error)
	updateCoverFn         func(ctx context.Context, userID string, projectID string, shotID string, cover *string) (service.Shot, error)
	listImagesFn          func(ctx context.Context, userID string, projectID string, shotID string, limit *int32, offset *int32) ([]service.ShotImage, error)
	countImagesFn         func(ctx context.Context, userID string, projectID string, shotID string) (int64, error)
	attachImageByURLFn    func(ctx context.Context, userID string, projectID string, shotID string, url string) (service.ShotImage, error)
	listActiveJobsFn      func(ctx context.Context, userID string, projectID string, shotID string, limit *int32) ([]service.ShotImageJob, error)
	listVideosFn          func(ctx context.Context, userID string, projectID string, shotID string, limit *int32, offset *int32) ([]service.ShotVideo, error)
	countVideosFn         func(ctx context.Context, userID string, projectID string, shotID string) (int64, error)
	listActiveVideoJobsFn func(ctx context.Context, userID string, projectID string, shotID string, limit *int32) ([]service.ShotVideoJob, error)
	getImageJobFn         func(ctx context.Context, userID string, projectID string, shotID string, jobID string) (service.ShotImageJob, error)
	getVideoJobFn         func(ctx context.Context, userID string, projectID string, shotID string, jobID string) (service.ShotVideoJob, error)
	listImagesByJobFn     func(ctx context.Context, userID string, projectID string, shotID string, jobID string) ([]service.ShotImage, error)
	countByEpisodeFn      func(ctx context.Context, userID string, projectID string, episodeID string, query *string) (int64, error)
	deleteVideoFn         func(ctx context.Context, userID string, projectID string, shotID string, shotVideoID string) error
}

func (s *shotServiceStub) ListByEpisode(ctx context.Context, userID string, projectID string, episodeID string, query *string, limit *int32, offset *int32) ([]service.Shot, error) {
	if s.listByEpisodeFn == nil {
		return nil, nil
	}
	return s.listByEpisodeFn(ctx, userID, projectID, episodeID, query, limit, offset)
}
func (s *shotServiceStub) CountByEpisode(ctx context.Context, userID string, projectID string, episodeID string, query *string) (int64, error) {
	if s.countByEpisodeFn == nil {
		return 0, nil
	}
	return s.countByEpisodeFn(ctx, userID, projectID, episodeID, query)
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
func (s *shotServiceStub) ListAdoptedVideosByProject(ctx context.Context, userID string, projectID string, query *string, limit *int32, offset *int32) ([]service.AdoptedShotVideo, error) {
	if s.listAdoptedFn == nil {
		return nil, nil
	}
	return s.listAdoptedFn(ctx, userID, projectID, query, limit, offset)
}
func (s *shotServiceStub) CountAdoptedVideosByProject(ctx context.Context, userID string, projectID string, query *string) (int64, error) {
	if s.countAdoptedFn == nil {
		return 0, nil
	}
	return s.countAdoptedFn(ctx, userID, projectID, query)
}
func (s *shotServiceStub) ListVideos(ctx context.Context, userID string, projectID string, shotID string, limit *int32, offset *int32) ([]service.ShotVideo, error) {
	if s.listVideosFn == nil {
		return nil, nil
	}
	return s.listVideosFn(ctx, userID, projectID, shotID, limit, offset)
}
func (s *shotServiceStub) CountVideos(ctx context.Context, userID string, projectID string, shotID string) (int64, error) {
	if s.countVideosFn == nil {
		return 0, nil
	}
	return s.countVideosFn(ctx, userID, projectID, shotID)
}
func (s *shotServiceStub) ListActiveVideoJobsByShot(ctx context.Context, userID string, projectID string, shotID string, limit *int32) ([]service.ShotVideoJob, error) {
	if s.listActiveVideoJobsFn == nil {
		return nil, nil
	}
	return s.listActiveVideoJobsFn(ctx, userID, projectID, shotID, limit)
}
func (s *shotServiceStub) ListImages(ctx context.Context, userID string, projectID string, shotID string, limit *int32, offset *int32) ([]service.ShotImage, error) {
	if s.listImagesFn == nil {
		return nil, nil
	}
	return s.listImagesFn(ctx, userID, projectID, shotID, limit, offset)
}
func (s *shotServiceStub) CountImages(ctx context.Context, userID string, projectID string, shotID string) (int64, error) {
	if s.countImagesFn == nil {
		return 0, nil
	}
	return s.countImagesFn(ctx, userID, projectID, shotID)
}
func (s *shotServiceStub) AttachImageByURL(ctx context.Context, userID string, projectID string, shotID string, url string) (service.ShotImage, error) {
	if s.attachImageByURLFn == nil {
		return service.ShotImage{}, nil
	}
	return s.attachImageByURLFn(ctx, userID, projectID, shotID, url)
}
func (s *shotServiceStub) ListActiveImageJobsByShot(ctx context.Context, userID string, projectID string, shotID string, limit *int32) ([]service.ShotImageJob, error) {
	if s.listActiveJobsFn == nil {
		return nil, nil
	}
	return s.listActiveJobsFn(ctx, userID, projectID, shotID, limit)
}
func (s *shotServiceStub) ListImagesByJob(ctx context.Context, userID string, projectID string, shotID string, jobID string) ([]service.ShotImage, error) {
	if s.listImagesByJobFn == nil {
		return nil, nil
	}
	return s.listImagesByJobFn(ctx, userID, projectID, shotID, jobID)
}
func (s *shotServiceStub) CreateImageJob(ctx context.Context, userID string, projectID string, shotID string, modelID string, promptOriginal string, promptPolished *string, outputCount *int32, params json.RawMessage) (service.ShotImageJob, error) {
	panic("not implemented")
}
func (s *shotServiceStub) CreateVideoJob(ctx context.Context, userID string, projectID string, shotID string, mode string, modelID string, durationSeconds *int32, firstFrameImageID *string, lastFrameImageID *string, params json.RawMessage) (service.ShotVideoJob, error) {
	panic("not implemented")
}
func (s *shotServiceStub) GetImageJob(ctx context.Context, userID string, projectID string, shotID string, jobID string) (service.ShotImageJob, error) {
	if s.getImageJobFn == nil {
		return service.ShotImageJob{}, nil
	}
	return s.getImageJobFn(ctx, userID, projectID, shotID, jobID)
}
func (s *shotServiceStub) GetVideoJob(ctx context.Context, userID string, projectID string, shotID string, jobID string) (service.ShotVideoJob, error) {
	if s.getVideoJobFn == nil {
		return service.ShotVideoJob{}, nil
	}
	return s.getVideoJobFn(ctx, userID, projectID, shotID, jobID)
}
func (s *shotServiceStub) DeleteImage(ctx context.Context, userID string, projectID string, shotID string, shotImageID string) error {
	panic("not implemented")
}
func (s *shotServiceStub) DeleteVideo(ctx context.Context, userID string, projectID string, shotID string, shotVideoID string) error {
	if s.deleteVideoFn == nil {
		return nil
	}
	return s.deleteVideoFn(ctx, userID, projectID, shotID, shotVideoID)
}
func (s *shotServiceStub) AdoptVideo(ctx context.Context, userID string, projectID string, shotID string, shotVideoID string, cover *string) (service.ShotVideo, error) {
	panic("not implemented")
}

func TestListAdoptedVideosByProject_DefaultPagination(t *testing.T) {
	called := false
	svc := &shotServiceStub{
		listAdoptedFn: func(ctx context.Context, userID string, projectID string, query *string, limit *int32, offset *int32) ([]service.AdoptedShotVideo, error) {
			called = true
			if userID != "u1" {
				t.Fatalf("userID=%q, want %q", userID, "u1")
			}
			if projectID != "p" {
				t.Fatalf("projectID=%q, want %q", projectID, "p")
			}
			if query != nil {
				t.Fatalf("query=%v, want nil", query)
			}
			if limit == nil || *limit != 20 {
				t.Fatalf("limit=%v, want 20", limit)
			}
			if offset == nil || *offset != 0 {
				t.Fatalf("offset=%v, want 0", offset)
			}
			return []service.AdoptedShotVideo{}, nil
		},
		countAdoptedFn: func(ctx context.Context, userID string, projectID string, query *string) (int64, error) {
			if userID != "u1" {
				t.Fatalf("userID=%q, want %q", userID, "u1")
			}
			if projectID != "p" {
				t.Fatalf("projectID=%q, want %q", projectID, "p")
			}
			if query != nil {
				t.Fatalf("query=%v, want nil", query)
			}
			return 0, nil
		},
	}
	h := NewShotHandler(svc, nil)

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

	var env response.Envelope[Paginated[AdoptedShotVideoDTO]]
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
	modelID := "m1"
	st := time.Unix(1700000100, 0).UTC()
	mt := time.Unix(1700000200, 0).UTC()
	svc := &shotServiceStub{
		listAdoptedFn: func(ctx context.Context, userID string, projectID string, query *string, limit *int32, offset *int32) ([]service.AdoptedShotVideo, error) {
			if query != nil {
				t.Fatalf("query=%v, want nil", query)
			}
			return []service.AdoptedShotVideo{
				{
					EpisodeID:       "e1",
					EpisodeNo:       2,
					ShotID:          "s1",
					ShotSortIndex:   3,
					ShotNo:          ptrI32(99),
					ShotDescription: ptrString("desc"),
					Scenes: []service.Setting{
						{
							ID:        "sc1",
							Type:      service.SettingTypeScene,
							Name:      "Park",
							Origin:    "manual",
							CreatedAt: st,
							UpdatedAt: st,
						},
					},
					Characters: []service.Setting{
						{
							ID:        "c1",
							Type:      service.SettingTypeCharacter,
							Name:      "Alice",
							Origin:    "manual",
							CreatedAt: st,
							UpdatedAt: st,
						},
					},
					Items: []service.Setting{
						{
							ID:        "i1",
							Type:      service.SettingTypeItem,
							Name:      "Sword",
							Origin:    "manual",
							CreatedAt: st,
							UpdatedAt: st,
						},
					},
					Video: service.ShotVideo{
						ID:        "v1",
						AssetID:   ptrString("a1"),
						URL:       &url,
						JobID:     &jobID,
						Status:    "succeeded",
						CreatedAt: ts,
					},
				},
			}, nil
		},
		getVideoJobFn: func(ctx context.Context, userID string, projectID string, shotID string, jobID string) (service.ShotVideoJob, error) {
			if userID != "u1" {
				t.Fatalf("userID=%q, want %q", userID, "u1")
			}
			if projectID != "p" {
				t.Fatalf("projectID=%q, want %q", projectID, "p")
			}
			if shotID != "s1" {
				t.Fatalf("shotID=%q, want %q", shotID, "s1")
			}
			if jobID != "j1" {
				t.Fatalf("jobID=%q, want %q", jobID, "j1")
			}
			return service.ShotVideoJob{
				ID:        "j1",
				Status:    "succeeded",
				Mode:      "image_to_video",
				ModelID:   &modelID,
				CreatedAt: time.Unix(1700000300, 0).UTC(),
			}, nil
		},
		countAdoptedFn: func(ctx context.Context, userID string, projectID string, query *string) (int64, error) {
			if query != nil {
				t.Fatalf("query=%v, want nil", query)
			}
			return 1, nil
		},
	}
	models := &modelServiceStub{
		getByIDFn: func(ctx context.Context, gotModelID string) (service.Model, error) {
			if gotModelID != "m1" {
				t.Fatalf("modelID=%q, want %q", gotModelID, "m1")
			}
			return service.Model{
				ID:          "m1",
				Type:        "videos",
				Provider:    "p",
				Code:        "c",
				DisplayName: "My Model",
				IsActive:    true,
				CreatedAt:   mt,
			}, nil
		},
	}
	h := NewShotHandler(svc, models)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/p/shots/adopted-videos?limit=20&offset=0", nil)
	req.SetPathValue("projectId", "p")
	req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

	rr := httptest.NewRecorder()
	h.ListAdoptedVideosByProject(rr, req)

	var env response.Envelope[Paginated[AdoptedShotVideoDTO]]
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if env.Code != response.CodeSuccess {
		t.Fatalf("code=%d, want %d (success)", env.Code, response.CodeSuccess)
	}
	if env.Data.Total != 1 {
		t.Fatalf("total=%d, want %d", env.Data.Total, 1)
	}
	if len(env.Data.Items) != 1 {
		t.Fatalf("len(items)=%d, want %d", len(env.Data.Items), 1)
	}
	got := env.Data.Items[0]
	if got.EpisodeID != "e1" || got.EpisodeNo != 2 || got.ShotID != "s1" || got.ShotSortIndex != 3 {
		t.Fatalf("unexpected ids/no/sort: %#v", got)
	}
	if got.ShotNo == nil || *got.ShotNo != 99 {
		t.Fatalf("shot_no=%v, want %d", got.ShotNo, 99)
	}
	if got.ShotDescription == nil || *got.ShotDescription != "desc" {
		t.Fatalf("shot_description=%v, want %q", got.ShotDescription, "desc")
	}
	if got.Video.ID != "v1" || got.Video.AssetID == nil || *got.Video.AssetID != "a1" || got.Video.JobID == nil || *got.Video.JobID != "j1" {
		t.Fatalf("unexpected video: %#v", got.Video)
	}
	if got.Video.URL == nil || *got.Video.URL != url {
		t.Fatalf("url=%v, want %q", got.Video.URL, url)
	}
	if got.Video.CreatedAt != ts.Format(time.RFC3339) {
		t.Fatalf("created_at=%q, want %q", got.Video.CreatedAt, ts.Format(time.RFC3339))
	}
	if got.VideoJob == nil {
		t.Fatalf("video_job is nil, want non-nil")
	}
	if got.VideoJob.ID != "j1" || got.VideoJob.Status != "succeeded" || got.VideoJob.Mode != "image_to_video" {
		t.Fatalf("unexpected video_job: %#v", got.VideoJob)
	}
	if got.VideoJob.ModelID == nil || *got.VideoJob.ModelID != "m1" {
		t.Fatalf("video_job.model_id=%v, want %q", got.VideoJob.ModelID, "m1")
	}
	if got.VideoJob.Model == nil || got.VideoJob.Model.ID != "m1" || got.VideoJob.Model.Type != "videos" || got.VideoJob.Model.DisplayName != "My Model" {
		t.Fatalf("unexpected video_job.model: %#v", got.VideoJob.Model)
	}
	if got.VideoJob.Model.CreatedAt != mt.Format(time.RFC3339) {
		t.Fatalf("video_job.model.created_at=%q, want %q", got.VideoJob.Model.CreatedAt, mt.Format(time.RFC3339))
	}
	if got.VideoJob.SelfURL != "/api/v1/projects/p/shots/s1/video-jobs/j1" {
		t.Fatalf("video_job.self_url=%q, want %q", got.VideoJob.SelfURL, "/api/v1/projects/p/shots/s1/video-jobs/j1")
	}
	if got.VideoJob.VideosURL != "/api/v1/projects/p/shots/s1/videos" {
		t.Fatalf("video_job.videos_url=%q, want %q", got.VideoJob.VideosURL, "/api/v1/projects/p/shots/s1/videos")
	}
	if len(got.Scenes) != 1 || got.Scenes[0].ID != "sc1" || got.Scenes[0].Type != service.SettingTypeScene || got.Scenes[0].Name != "Park" {
		t.Fatalf("unexpected scenes: %#v", got.Scenes)
	}
	if len(got.Characters) != 1 || got.Characters[0].ID != "c1" || got.Characters[0].Type != service.SettingTypeCharacter || got.Characters[0].Name != "Alice" {
		t.Fatalf("unexpected characters: %#v", got.Characters)
	}
	if len(got.Items) != 1 || got.Items[0].ID != "i1" || got.Items[0].Type != service.SettingTypeItem || got.Items[0].Name != "Sword" {
		t.Fatalf("unexpected items: %#v", got.Items)
	}
}

func TestListAdoptedVideosByProject_Unauthorized(t *testing.T) {
	svc := &shotServiceStub{}
	h := NewShotHandler(svc, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/p/shots/adopted-videos", nil)
	req.SetPathValue("projectId", "p")

	rr := httptest.NewRecorder()
	h.ListAdoptedVideosByProject(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d, want %d", rr.Code, http.StatusUnauthorized)
	}
}

func TestListAdoptedVideosByProject_QueryParam(t *testing.T) {
	called := false
	svc := &shotServiceStub{
		listAdoptedFn: func(ctx context.Context, userID string, projectID string, query *string, limit *int32, offset *int32) ([]service.AdoptedShotVideo, error) {
			called = true
			if query == nil || *query != "Alice" {
				t.Fatalf("query=%v, want %q", query, "Alice")
			}
			return []service.AdoptedShotVideo{}, nil
		},
		countAdoptedFn: func(ctx context.Context, userID string, projectID string, query *string) (int64, error) {
			if query == nil || *query != "Alice" {
				t.Fatalf("query=%v, want %q", query, "Alice")
			}
			return 0, nil
		},
	}
	h := NewShotHandler(svc, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/p/shots/adopted-videos?q=Alice", nil)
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
}

func ptrString(s string) *string { return &s }
func ptrI32(v int32) *int32      { return &v }
