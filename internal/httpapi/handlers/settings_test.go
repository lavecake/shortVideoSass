package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"inspoflow/internal/httpapi/middleware"
	"inspoflow/internal/httpapi/response"
	"inspoflow/internal/service"
)

type settingServiceStub struct {
	listFn func(ctx context.Context, userID string, projectID string, settingType *string, name *string, includeImages bool, selectedImagesOnly bool, selectedSettingsOnly bool, limit *int32, offset *int32) ([]service.Setting, error)
}

func (s *settingServiceStub) List(ctx context.Context, userID string, projectID string, settingType *string, name *string, includeImages bool, selectedImagesOnly bool, selectedSettingsOnly bool, limit *int32, offset *int32) ([]service.Setting, error) {
	if s.listFn == nil {
		return nil, nil
	}
	return s.listFn(ctx, userID, projectID, settingType, name, includeImages, selectedImagesOnly, selectedSettingsOnly, limit, offset)
}

func (s *settingServiceStub) Create(ctx context.Context, userID string, projectID string, settingType string, name string, description *string, prompt string, modelID string, outputCount *int32, params json.RawMessage) (service.Setting, service.SettingGenerationJob, error) {
	panic("not implemented")
}

func (s *settingServiceStub) GetGenerationJob(ctx context.Context, userID string, projectID string, jobID string) (service.SettingGenerationJob, error) {
	panic("not implemented")
}

func (s *settingServiceStub) ListImages(ctx context.Context, userID string, projectID string, settingID string, selected *bool, limit *int32, offset *int32) ([]service.SettingImage, error) {
	panic("not implemented")
}

func (s *settingServiceStub) AttachUnselectedImage(ctx context.Context, userID string, projectID string, settingID string, assetIDOrURL string, source *string) (service.SettingImage, error) {
	panic("not implemented")
}

func (s *settingServiceStub) Update(ctx context.Context, userID string, projectID string, settingID string, name *string, description *string, generationPrompt *string) (service.Setting, error) {
	panic("not implemented")
}

func (s *settingServiceStub) SelectImage(ctx context.Context, userID string, projectID string, settingID string, settingImageID string) (service.SettingImage, error) {
	panic("not implemented")
}

func (s *settingServiceStub) Delete(ctx context.Context, userID string, projectID string, settingID string, expectedType *string) error {
	panic("not implemented")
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
