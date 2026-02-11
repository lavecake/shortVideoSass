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

type settingServiceStub struct {
	listFn           func(ctx context.Context, userID string, projectID string, settingType *string, name *string, includeImages bool, selectedImagesOnly bool, selectedSettingsOnly bool, limit *int32, offset *int32) ([]service.Setting, error)
	getFn            func(ctx context.Context, userID string, projectID string, settingID string) (service.Setting, error)
	getJobFn         func(ctx context.Context, userID string, projectID string, jobID string) (service.SettingGenerationJob, error)
	listJobImgsFn    func(ctx context.Context, userID string, projectID string, jobID string) ([]service.SettingImage, error)
	listImagesFn     func(ctx context.Context, userID string, projectID string, settingID string, selected *bool, limit *int32, offset *int32) ([]service.SettingImage, error)
	countImagesFn    func(ctx context.Context, userID string, projectID string, settingID string, selected *bool) (int64, error)
	listActiveJobsFn func(ctx context.Context, userID string, projectID string, settingID string, limit *int32) ([]service.SettingGenerationJob, error)
	selectImagesFn   func(ctx context.Context, userID string, projectID string, settingID string, settingImageIDs []string) ([]service.SettingImage, error)
	deleteImageFn    func(ctx context.Context, userID string, projectID string, settingID string, settingImageID string) error
}

func (s *settingServiceStub) List(ctx context.Context, userID string, projectID string, settingType *string, name *string, includeImages bool, selectedImagesOnly bool, selectedSettingsOnly bool, limit *int32, offset *int32) ([]service.Setting, error) {
	if s.listFn == nil {
		return nil, nil
	}
	return s.listFn(ctx, userID, projectID, settingType, name, includeImages, selectedImagesOnly, selectedSettingsOnly, limit, offset)
}

func (s *settingServiceStub) Get(ctx context.Context, userID string, projectID string, settingID string) (service.Setting, error) {
	if s.getFn == nil {
		return service.Setting{}, nil
	}
	return s.getFn(ctx, userID, projectID, settingID)
}

func (s *settingServiceStub) Create(ctx context.Context, userID string, projectID string, settingType string, name string, description *string, generationPrompt *string, preferredModelID *string) (service.Setting, error) {
	panic("not implemented")
}

func (s *settingServiceStub) CreateGenerationJob(ctx context.Context, userID string, projectID string, settingID string, modelID string, prompt string, outputCount *int32, params json.RawMessage) (service.SettingGenerationJob, error) {
	panic("not implemented")
}

func (s *settingServiceStub) GetGenerationJob(ctx context.Context, userID string, projectID string, jobID string) (service.SettingGenerationJob, error) {
	if s.getJobFn == nil {
		return service.SettingGenerationJob{}, nil
	}
	return s.getJobFn(ctx, userID, projectID, jobID)
}

func (s *settingServiceStub) ListImagesByGenerationJob(ctx context.Context, userID string, projectID string, jobID string) ([]service.SettingImage, error) {
	if s.listJobImgsFn == nil {
		return nil, nil
	}
	return s.listJobImgsFn(ctx, userID, projectID, jobID)
}

func (s *settingServiceStub) ListActiveGenerationJobsBySetting(ctx context.Context, userID string, projectID string, settingID string, limit *int32) ([]service.SettingGenerationJob, error) {
	if s.listActiveJobsFn == nil {
		return nil, nil
	}
	return s.listActiveJobsFn(ctx, userID, projectID, settingID, limit)
}

func (s *settingServiceStub) ListImages(ctx context.Context, userID string, projectID string, settingID string, selected *bool, limit *int32, offset *int32) ([]service.SettingImage, error) {
	if s.listImagesFn == nil {
		return nil, nil
	}
	return s.listImagesFn(ctx, userID, projectID, settingID, selected, limit, offset)
}

func (s *settingServiceStub) CountImages(ctx context.Context, userID string, projectID string, settingID string, selected *bool) (int64, error) {
	if s.countImagesFn == nil {
		return 0, nil
	}
	return s.countImagesFn(ctx, userID, projectID, settingID, selected)
}

func (s *settingServiceStub) AttachUnselectedImage(ctx context.Context, userID string, projectID string, settingID string, assetIDOrURL string, source *string) (service.SettingImage, error) {
	panic("not implemented")
}

func (s *settingServiceStub) Update(ctx context.Context, userID string, projectID string, settingID string, name *string, description *string, generationPrompt *string, generationPromptPolished *string) (service.Setting, error) {
	panic("not implemented")
}

func (s *settingServiceStub) SelectImage(ctx context.Context, userID string, projectID string, settingID string, settingImageID string) (service.SettingImage, error) {
	panic("not implemented")
}

func (s *settingServiceStub) SelectImages(ctx context.Context, userID string, projectID string, settingID string, settingImageIDs []string) ([]service.SettingImage, error) {
	if s.selectImagesFn == nil {
		return nil, nil
	}
	return s.selectImagesFn(ctx, userID, projectID, settingID, settingImageIDs)
}

func (s *settingServiceStub) Delete(ctx context.Context, userID string, projectID string, settingID string, expectedType *string) error {
	panic("not implemented")
}

func (s *settingServiceStub) DeleteImage(ctx context.Context, userID string, projectID string, settingID string, settingImageID string) error {
	if s.deleteImageFn == nil {
		return nil
	}
	return s.deleteImageFn(ctx, userID, projectID, settingID, settingImageID)
}

func TestListCharacters_ImagesQueryFlags(t *testing.T) {
	tests := []struct {
		name              string
		imagesQuery       string
		wantIncludeImages bool
		wantSelectedOnly  bool
		wantSettingsOnly  bool
	}{
		{name: "default", imagesQuery: "", wantIncludeImages: false, wantSelectedOnly: false, wantSettingsOnly: false},
		{name: "all", imagesQuery: "all", wantIncludeImages: true, wantSelectedOnly: false, wantSettingsOnly: false},
		{name: "selected", imagesQuery: "selected", wantIncludeImages: true, wantSelectedOnly: true, wantSettingsOnly: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false
			svc := &settingServiceStub{
				listFn: func(ctx context.Context, userID string, projectID string, settingType *string, name *string, includeImages bool, selectedImagesOnly bool, selectedSettingsOnly bool, limit *int32, offset *int32) ([]service.Setting, error) {
					called = true
					if includeImages != tt.wantIncludeImages {
						t.Fatalf("includeImages=%v, want %v", includeImages, tt.wantIncludeImages)
					}
					if selectedImagesOnly != tt.wantSelectedOnly {
						t.Fatalf("selectedImagesOnly=%v, want %v", selectedImagesOnly, tt.wantSelectedOnly)
					}
					if selectedSettingsOnly != tt.wantSettingsOnly {
						t.Fatalf("selectedSettingsOnly=%v, want %v", selectedSettingsOnly, tt.wantSettingsOnly)
					}
					return []service.Setting{}, nil
				},
			}
			h := NewSettingHandler(svc)

			url := "/api/v1/projects/p/characters?limit=20&offset=0"
			if tt.imagesQuery != "" {
				url += "&images=" + tt.imagesQuery
			}
			req := httptest.NewRequest(http.MethodGet, url, nil)
			req.SetPathValue("projectId", "p")
			req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

			rr := httptest.NewRecorder()
			h.ListCharacters(rr, req)

			if !called {
				t.Fatalf("service List not called")
			}
			if rr.Code != http.StatusOK {
				t.Fatalf("status=%d, want %d", rr.Code, http.StatusOK)
			}

			var env response.Envelope[[]SettingDTO]
			if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if env.Code != response.CodeSuccess {
				t.Fatalf("code=%d, want %d (success)", env.Code, response.CodeSuccess)
			}
		})
	}
}

func TestGetSettingDetail_ImagesOmittedWhenEmpty(t *testing.T) {
	ts := time.Unix(1700000000, 0).UTC()
	getCalled := false
	svc := &settingServiceStub{
		getFn: func(ctx context.Context, userID string, projectID string, settingID string) (service.Setting, error) {
			getCalled = true
			if userID != "u1" || projectID != "p1" || settingID != "s1" {
				t.Fatalf("Get args userID=%q projectID=%q settingID=%q", userID, projectID, settingID)
			}
			return service.Setting{
				ID:        "s1",
				Type:      "character",
				Name:      "Alice",
				Origin:    "manual",
				CreatedAt: ts,
				UpdatedAt: ts,
				Images:    nil,
			}, nil
		},
	}
	h := NewSettingHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/p1/settings/s1", nil)
	req.SetPathValue("projectId", "p1")
	req.SetPathValue("settingId", "s1")
	req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

	rr := httptest.NewRecorder()
	h.Get(rr, req)

	if !getCalled {
		t.Fatalf("service Get not called")
	}
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d, want %d", rr.Code, http.StatusOK)
	}

	var env response.Envelope[map[string]any]
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if env.Code != response.CodeSuccess {
		t.Fatalf("code=%d, want %d (success)", env.Code, response.CodeSuccess)
	}
	if _, ok := env.Data["images"]; ok {
		t.Fatalf("images should be omitted when empty")
	}
}

func TestGetSettingDetail_ImagesPresentWhenNonEmpty(t *testing.T) {
	ts := time.Unix(1700000000, 0).UTC()
	url1 := "https://example.com/1.png"
	url2 := "https://example.com/2.png"

	svc := &settingServiceStub{
		getFn: func(ctx context.Context, userID string, projectID string, settingID string) (service.Setting, error) {
			return service.Setting{
				ID:        "s1",
				Type:      "character",
				Name:      "Alice",
				Origin:    "manual",
				CreatedAt: ts,
				UpdatedAt: ts,
				Images: []service.SettingImage{
					{ID: "img1", AssetID: ptr("a1"), URL: &url1, Source: "generated", IsSelected: true, Status: "succeeded", CreatedAt: ts},
					{ID: "img2", AssetID: ptr("a2"), URL: &url2, Source: "generated", IsSelected: false, Status: "succeeded", CreatedAt: ts},
				},
			}, nil
		},
	}
	h := NewSettingHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/p1/settings/s1", nil)
	req.SetPathValue("projectId", "p1")
	req.SetPathValue("settingId", "s1")
	req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

	rr := httptest.NewRecorder()
	h.Get(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d, want %d", rr.Code, http.StatusOK)
	}

	var env response.Envelope[map[string]any]
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if env.Code != response.CodeSuccess {
		t.Fatalf("code=%d, want %d (success)", env.Code, response.CodeSuccess)
	}
	imgs, ok := env.Data["images"].([]any)
	if !ok {
		t.Fatalf("images type=%T, want array", env.Data["images"])
	}
	if len(imgs) != 2 {
		t.Fatalf("images len=%d, want 2", len(imgs))
	}
}

func TestListSettingImages_DefaultReturnsArray(t *testing.T) {
	ts := time.Unix(1700000000, 0).UTC()
	url1 := "https://example.com/1.png"

	svc := &settingServiceStub{
		listImagesFn: func(ctx context.Context, userID string, projectID string, settingID string, selected *bool, limit *int32, offset *int32) ([]service.SettingImage, error) {
			if userID != "u1" || projectID != "p1" || settingID != "s1" {
				t.Fatalf("ListImages args userID=%q projectID=%q settingID=%q", userID, projectID, settingID)
			}
			if selected != nil {
				t.Fatalf("selected=%v, want nil", *selected)
			}
			if limit == nil || *limit != 20 {
				t.Fatalf("limit=%v, want 20", limit)
			}
			if offset == nil || *offset != 0 {
				t.Fatalf("offset=%v, want 0", offset)
			}
			return []service.SettingImage{
				{ID: "i1", AssetID: ptr("a1"), URL: &url1, Source: "generated", IsSelected: false, Status: "succeeded", CreatedAt: ts},
			}, nil
		},
		countImagesFn: func(ctx context.Context, userID string, projectID string, settingID string, selected *bool) (int64, error) {
			if userID != "u1" || projectID != "p1" || settingID != "s1" {
				t.Fatalf("CountImages args userID=%q projectID=%q settingID=%q", userID, projectID, settingID)
			}
			if selected != nil {
				t.Fatalf("selected=%v, want nil", *selected)
			}
			return 1, nil
		},
	}
	h := NewSettingHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/p1/settings/s1/images?limit=20&offset=0", nil)
	req.SetPathValue("projectId", "p1")
	req.SetPathValue("settingId", "s1")
	req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

	rr := httptest.NewRecorder()
	h.ListImages(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d, want %d", rr.Code, http.StatusOK)
	}

	var env response.Envelope[Paginated[SettingImageDTO]]
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if env.Code != response.CodeSuccess {
		t.Fatalf("code=%d, want %d (success)", env.Code, response.CodeSuccess)
	}
	if env.Data.Total != 1 {
		t.Fatalf("total=%d, want 1", env.Data.Total)
	}
	if len(env.Data.Items) != 1 {
		t.Fatalf("len(items)=%d, want 1", len(env.Data.Items))
	}
		if env.Data.Items[0].ID != "i1" || env.Data.Items[0].AssetID == nil || *env.Data.Items[0].AssetID != "a1" || env.Data.Items[0].URL == nil || *env.Data.Items[0].URL != url1 {
			t.Fatalf("unexpected image: %#v", env.Data.Items[0])
		}
	}

func TestListSettingImages_AllIncludesGeneratingJobs(t *testing.T) {
	ts := time.Unix(1700000000, 0).UTC()
	url1 := "https://example.com/1.png"
	url2 := "https://example.com/2.png"

	svc := &settingServiceStub{
		listImagesFn: func(ctx context.Context, userID string, projectID string, settingID string, selected *bool, limit *int32, offset *int32) ([]service.SettingImage, error) {
			return []service.SettingImage{
				{ID: "i1", AssetID: ptr("a1"), URL: &url1, Source: "generated", IsSelected: false, Status: "succeeded", CreatedAt: ts},
			}, nil
		},
		countImagesFn: func(ctx context.Context, userID string, projectID string, settingID string, selected *bool) (int64, error) {
			return 1, nil
		},
		listActiveJobsFn: func(ctx context.Context, userID string, projectID string, settingID string, limit *int32) ([]service.SettingGenerationJob, error) {
			if userID != "u1" || projectID != "p1" || settingID != "s1" {
				t.Fatalf("ListActiveGenerationJobsBySetting args userID=%q projectID=%q settingID=%q", userID, projectID, settingID)
			}
			return []service.SettingGenerationJob{
				{ID: "j1", SettingID: "s1", Status: "running", ModelID: nil, Prompt: "prompt", OutputCount: 2, CreatedAt: ts},
			}, nil
		},
		listJobImgsFn: func(ctx context.Context, userID string, projectID string, jobID string) ([]service.SettingImage, error) {
			if jobID != "j1" {
				t.Fatalf("jobID=%q, want %q", jobID, "j1")
			}
			return []service.SettingImage{
				{ID: "i2", AssetID: ptr("a2"), URL: &url2, Source: "generated", IsSelected: false, Status: "succeeded", CreatedAt: ts},
			}, nil
		},
	}
	h := NewSettingHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/p1/settings/s1/images?limit=20&offset=0&all=true", nil)
	req.SetPathValue("projectId", "p1")
	req.SetPathValue("settingId", "s1")
	req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

	rr := httptest.NewRecorder()
	h.ListImages(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d, want %d", rr.Code, http.StatusOK)
	}

	var env response.Envelope[SettingImagesAllDTO]
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if env.Code != response.CodeSuccess {
		t.Fatalf("code=%d, want %d (success)", env.Code, response.CodeSuccess)
	}
	if env.Data.Total != 1 {
		t.Fatalf("total=%d, want 1", env.Data.Total)
	}
	if len(env.Data.Items) != 1 {
		t.Fatalf("len(items)=%d, want 1", len(env.Data.Items))
	}
	if len(env.Data.GeneratingJobs) != 1 {
		t.Fatalf("len(generating_jobs)=%d, want 1", len(env.Data.GeneratingJobs))
	}
	if env.Data.GeneratingJobs[0].ID != "j1" || env.Data.GeneratingJobs[0].Status != "running" {
		t.Fatalf("unexpected job: %#v", env.Data.GeneratingJobs[0])
	}
	if env.Data.GeneratingJobs[0].ImagesURL == nil || len(env.Data.GeneratingJobs[0].ImagesURL) != 1 || env.Data.GeneratingJobs[0].ImagesURL[0] != url2 {
		t.Fatalf("unexpected images_url: %v", env.Data.GeneratingJobs[0].ImagesURL)
	}
}

func TestPutSelectedImage_AllowsMultiple(t *testing.T) {
	tests := []struct {
		name string
		body any
		want []string
		ok   bool
	}{
		{
			name: "multiple_setting_image_ids",
			body: map[string]any{"setting_image_ids": []string{"img1", "img2"}},
			want: []string{"img1", "img2"},
			ok:   true,
		},
		{
			name: "reject_missing_array_field",
			body: map[string]any{"setting_image_id": "img1"},
			want: nil,
			ok:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false
			svc := &settingServiceStub{
				selectImagesFn: func(ctx context.Context, userID string, projectID string, settingID string, settingImageIDs []string) ([]service.SettingImage, error) {
					called = true
					if !tt.ok {
						t.Fatalf("SelectImages should not be called for invalid request")
					}
					if userID != "u1" || projectID != "p1" || settingID != "s1" {
						t.Fatalf("unexpected ids userID=%q projectID=%q settingID=%q", userID, projectID, settingID)
					}
					if len(settingImageIDs) != len(tt.want) {
						t.Fatalf("settingImageIDs len=%d, want %d", len(settingImageIDs), len(tt.want))
					}
					for i := range tt.want {
						if settingImageIDs[i] != tt.want[i] {
							t.Fatalf("settingImageIDs[%d]=%q, want %q", i, settingImageIDs[i], tt.want[i])
						}
					}
					return []service.SettingImage{
						{ID: "img1", AssetID: ptr("a1"), Source: "generated", IsSelected: true, Status: "succeeded"},
						{ID: "img2", AssetID: ptr("a2"), Source: "generated", IsSelected: true, Status: "succeeded"},
					}[:len(tt.want)], nil
				},
			}
			h := NewSettingHandler(svc)

			raw, _ := json.Marshal(tt.body)
			req := httptest.NewRequest(http.MethodPut, "/api/v1/projects/p1/settings/s1/selected-image", bytes.NewReader(raw))
			req.SetPathValue("projectId", "p1")
			req.SetPathValue("settingId", "s1")
			req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

			rr := httptest.NewRecorder()
			h.PutSelectedImage(rr, req)

			if rr.Code != http.StatusOK {
				t.Fatalf("status=%d, want %d", rr.Code, http.StatusOK)
			}

			if tt.ok {
				if !called {
					t.Fatalf("service SelectImages not called")
				}
				var env response.Envelope[[]SettingImageDTO]
				if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
					t.Fatalf("decode response: %v", err)
				}
				if env.Code != response.CodeSuccess {
					t.Fatalf("code=%d, want %d (success)", env.Code, response.CodeSuccess)
				}
				if len(env.Data) != len(tt.want) {
					t.Fatalf("data len=%d, want %d", len(env.Data), len(tt.want))
				}
			} else {
				if called {
					t.Fatalf("service SelectImages should not be called")
				}
				var env response.Envelope[any]
				if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
					t.Fatalf("decode response: %v", err)
				}
				if env.Code != response.CodeBusinessError {
					t.Fatalf("code=%d, want %d (business error)", env.Code, response.CodeBusinessError)
				}
			}
		})
	}
}

func TestDeleteSettingImage(t *testing.T) {
	t.Run("missing_image_id", func(t *testing.T) {
		called := false
		svc := &settingServiceStub{
			deleteImageFn: func(ctx context.Context, userID string, projectID string, settingID string, settingImageID string) error {
				called = true
				return nil
			},
		}
		h := NewSettingHandler(svc)

		req := httptest.NewRequest(http.MethodDelete, "/api/v1/projects/p1/settings/s1/images/", nil)
		req.SetPathValue("projectId", "p1")
		req.SetPathValue("settingId", "s1")
		req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

		rr := httptest.NewRecorder()
		h.DeleteImage(rr, req)

		if called {
			t.Fatalf("service DeleteImage should not be called")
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
	})

	t.Run("ok", func(t *testing.T) {
		called := false
		svc := &settingServiceStub{
			deleteImageFn: func(ctx context.Context, userID string, projectID string, settingID string, settingImageID string) error {
				called = true
				if userID != "u1" || projectID != "p1" || settingID != "s1" || settingImageID != "img1" {
					t.Fatalf("unexpected ids userID=%q projectID=%q settingID=%q settingImageID=%q", userID, projectID, settingID, settingImageID)
				}
				return nil
			},
		}
		h := NewSettingHandler(svc)

		req := httptest.NewRequest(http.MethodDelete, "/api/v1/projects/p1/settings/s1/images/img1", nil)
		req.SetPathValue("projectId", "p1")
		req.SetPathValue("settingId", "s1")
		req.SetPathValue("imageId", "img1")
		req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

		rr := httptest.NewRecorder()
		h.DeleteImage(rr, req)

		if rr.Code != http.StatusOK {
			t.Fatalf("status=%d, want %d", rr.Code, http.StatusOK)
		}
		if !called {
			t.Fatalf("service DeleteImage not called")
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

	t.Run("selected_image_not_allowed", func(t *testing.T) {
		called := false
		svc := &settingServiceStub{
			deleteImageFn: func(ctx context.Context, userID string, projectID string, settingID string, settingImageID string) error {
				called = true
				return service.ErrDeleteSelectedSettingImageNotAllowed
			},
		}
		h := NewSettingHandler(svc)

		req := httptest.NewRequest(http.MethodDelete, "/api/v1/projects/p1/settings/s1/images/img1", nil)
		req.SetPathValue("projectId", "p1")
		req.SetPathValue("settingId", "s1")
		req.SetPathValue("imageId", "img1")
		req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

		rr := httptest.NewRecorder()
		h.DeleteImage(rr, req)

		if rr.Code != http.StatusOK {
			t.Fatalf("status=%d, want %d", rr.Code, http.StatusOK)
		}
		if !called {
			t.Fatalf("service DeleteImage not called")
		}
		var env response.Envelope[any]
		if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if env.Code != response.CodeNotAllowed {
			t.Fatalf("code=%d, want %d (not allowed)", env.Code, response.CodeNotAllowed)
		}
		if env.Message != service.ErrDeleteSelectedSettingImageNotAllowed.Error() {
			t.Fatalf("message=%q, want %q", env.Message, service.ErrDeleteSelectedSettingImageNotAllowed.Error())
		}
	})
}
