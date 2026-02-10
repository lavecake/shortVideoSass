package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"inspoflow/internal/httpapi/middleware"
	"inspoflow/internal/httpapi/response"
	"inspoflow/internal/service"
)

type polisherStub struct {
	polishCharacterFn  func(ctx context.Context, description string, styleCode string) (*service.AssetResponse, error)
	polishStoryboardFn func(ctx context.Context, sceneDesc string, styleCode string) (*service.AssetResponse, error)
	polishVideoFn      func(ctx context.Context, motionDesc string, styleCode string) (*service.VideoResponse, error)
}

func (p *polisherStub) PolishCharacter(ctx context.Context, description string, styleCode string) (*service.AssetResponse, error) {
	if p.polishCharacterFn == nil {
		return nil, nil
	}
	return p.polishCharacterFn(ctx, description, styleCode)
}

func (p *polisherStub) PolishScene(ctx context.Context, description string, styleCode string) (*service.AssetResponse, error) {
	panic("not implemented")
}

func (p *polisherStub) PolishItem(ctx context.Context, description string, styleCode string) (*service.AssetResponse, error) {
	panic("not implemented")
}

func (p *polisherStub) PolishStoryboard(ctx context.Context, sceneDesc string, styleCode string) (*service.AssetResponse, error) {
	if p.polishStoryboardFn == nil {
		return nil, nil
	}
	return p.polishStoryboardFn(ctx, sceneDesc, styleCode)
}

func (p *polisherStub) PolishVideoMotion(ctx context.Context, motionDesc string, styleCode string) (*service.VideoResponse, error) {
	if p.polishVideoFn == nil {
		return nil, nil
	}
	return p.polishVideoFn(ctx, motionDesc, styleCode)
}

type settingUpdaterStub struct {
	updateFn func(ctx context.Context, userID string, projectID string, settingID string, name *string, description *string, generationPrompt *string, generationPromptPolished *string) (service.Setting, error)
}

func (s *settingUpdaterStub) Update(ctx context.Context, userID string, projectID string, settingID string, name *string, description *string, generationPrompt *string, generationPromptPolished *string) (service.Setting, error) {
	if s.updateFn == nil {
		return service.Setting{}, nil
	}
	return s.updateFn(ctx, userID, projectID, settingID, name, description, generationPrompt, generationPromptPolished)
}

func TestPolishCharacter_UpdatesSettingPromptPolishedWhenIDsProvided(t *testing.T) {
	updateCalled := false
	p := &polisherStub{
		polishCharacterFn: func(ctx context.Context, description string, styleCode string) (*service.AssetResponse, error) {
			if strings.TrimSpace(description) != "desc" {
				t.Fatalf("description=%q", description)
			}
			if styleCode != "anime" {
				t.Fatalf("styleCode=%q", styleCode)
			}
			return &service.AssetResponse{
				AssetPrompt:    "  polished prompt  ",
				IdentityPrompt: "id",
			}, nil
		},
	}
	s := &settingUpdaterStub{
		updateFn: func(ctx context.Context, userID string, projectID string, settingID string, name *string, description *string, generationPrompt *string, generationPromptPolished *string) (service.Setting, error) {
			updateCalled = true
			if userID != "u1" || projectID != "p1" || settingID != "st1" {
				t.Fatalf("Update args userID=%q projectID=%q settingID=%q", userID, projectID, settingID)
			}
			if name != nil || description != nil || generationPrompt != nil {
				t.Fatalf("unexpected update fields: name=%v description=%v generationPrompt=%v", name, description, generationPrompt)
			}
			if generationPromptPolished == nil || *generationPromptPolished != "polished prompt" {
				t.Fatalf("generationPromptPolished=%v", generationPromptPolished)
			}
			return service.Setting{}, nil
		},
	}

	h := NewPolishingHandler(p, s, nil)

	body := `{"description":"desc","style_code":"anime","project_id":"p1","setting_id":"st1"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/polish/character", strings.NewReader(body))
	req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

	rr := httptest.NewRecorder()
	h.PolishCharacter(rr, req)

	if !updateCalled {
		t.Fatalf("expected Update to be called")
	}
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d, want %d", rr.Code, http.StatusOK)
	}

	var env response.Envelope[service.AssetResponse]
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if env.Code != response.CodeSuccess {
		t.Fatalf("code=%d, want %d (success)", env.Code, response.CodeSuccess)
	}
	if env.Data.AssetPrompt == "" {
		t.Fatalf("missing asset_prompt")
	}
}

func TestPolishCharacter_BadRequestWhenOnlySettingIDProvided(t *testing.T) {
	p := &polisherStub{
		polishCharacterFn: func(ctx context.Context, description string, styleCode string) (*service.AssetResponse, error) {
			return &service.AssetResponse{AssetPrompt: "polished", IdentityPrompt: ""}, nil
		},
	}
	h := NewPolishingHandler(p, &settingUpdaterStub{}, nil)

	body := `{"description":"desc","setting_id":"st1"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/polish/character", strings.NewReader(body))
	req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

	rr := httptest.NewRecorder()
	h.PolishCharacter(rr, req)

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
}

type shotUpdaterStub struct {
	updatePolishedFn func(ctx context.Context, userID string, projectID string, shotID string, promptVideoPolished *string, promptFirstFramePolished *string) (service.Shot, error)
}

func (s *shotUpdaterStub) UpdatePolishedPrompts(ctx context.Context, userID string, projectID string, shotID string, promptVideoPolished *string, promptFirstFramePolished *string) (service.Shot, error) {
	if s.updatePolishedFn == nil {
		return service.Shot{}, nil
	}
	return s.updatePolishedFn(ctx, userID, projectID, shotID, promptVideoPolished, promptFirstFramePolished)
}

func TestPolishStoryboard_SavesPromptFirstFramePolished(t *testing.T) {
	updateCalled := false
	p := &polisherStub{
		polishStoryboardFn: func(ctx context.Context, sceneDesc string, styleCode string) (*service.AssetResponse, error) {
			if strings.TrimSpace(sceneDesc) != "scene" {
				t.Fatalf("sceneDesc=%q", sceneDesc)
			}
			if styleCode != "anime" {
				t.Fatalf("styleCode=%q", styleCode)
			}
			return &service.AssetResponse{AssetPrompt: " polished first frame ", IdentityPrompt: ""}, nil
		},
	}
	shots := &shotUpdaterStub{
		updatePolishedFn: func(ctx context.Context, userID string, projectID string, shotID string, promptVideoPolished *string, promptFirstFramePolished *string) (service.Shot, error) {
			updateCalled = true
			if userID != "u1" || projectID != "p1" || shotID != "s1" {
				t.Fatalf("UpdatePolishedPrompts args userID=%q projectID=%q shotID=%q", userID, projectID, shotID)
			}
			if promptVideoPolished != nil {
				t.Fatalf("unexpected promptVideoPolished=%v", promptVideoPolished)
			}
			if promptFirstFramePolished == nil || *promptFirstFramePolished != "polished first frame" {
				t.Fatalf("promptFirstFramePolished=%v", promptFirstFramePolished)
			}
			return service.Shot{}, nil
		},
	}
	h := NewPolishingHandler(p, nil, shots)

	body := `{"scene_description":"scene","style_code":"anime","project_id":"p1","shot_id":"s1"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/polish/storyboard", strings.NewReader(body))
	req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

	rr := httptest.NewRecorder()
	h.PolishStoryboard(rr, req)

	if !updateCalled {
		t.Fatalf("expected UpdatePolishedPrompts to be called")
	}
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d, want %d", rr.Code, http.StatusOK)
	}
}

func TestPolishVideo_SavesPromptVideoPolished(t *testing.T) {
	updateCalled := false
	p := &polisherStub{
		polishVideoFn: func(ctx context.Context, motionDesc string, styleCode string) (*service.VideoResponse, error) {
			if strings.TrimSpace(motionDesc) != "motion" {
				t.Fatalf("motionDesc=%q", motionDesc)
			}
			if styleCode != "anime" {
				t.Fatalf("styleCode=%q", styleCode)
			}
			return &service.VideoResponse{VideoPrompt: " polished video "}, nil
		},
	}
	shots := &shotUpdaterStub{
		updatePolishedFn: func(ctx context.Context, userID string, projectID string, shotID string, promptVideoPolished *string, promptFirstFramePolished *string) (service.Shot, error) {
			updateCalled = true
			if userID != "u1" || projectID != "p1" || shotID != "s1" {
				t.Fatalf("UpdatePolishedPrompts args userID=%q projectID=%q shotID=%q", userID, projectID, shotID)
			}
			if promptVideoPolished == nil || *promptVideoPolished != "polished video" {
				t.Fatalf("promptVideoPolished=%v", promptVideoPolished)
			}
			if promptFirstFramePolished != nil {
				t.Fatalf("unexpected promptFirstFramePolished=%v", promptFirstFramePolished)
			}
			return service.Shot{}, nil
		},
	}
	h := NewPolishingHandler(p, nil, shots)

	body := `{"motion_description":"motion","style_code":"anime","project_id":"p1","shot_id":"s1"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/polish/video", strings.NewReader(body))
	req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

	rr := httptest.NewRecorder()
	h.PolishVideo(rr, req)

	if !updateCalled {
		t.Fatalf("expected UpdatePolishedPrompts to be called")
	}
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d, want %d", rr.Code, http.StatusOK)
	}
}
