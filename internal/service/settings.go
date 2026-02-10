package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

const (
	SettingTypeCharacter = "character"
	SettingTypeScene     = "scene"
	SettingTypeItem      = "item"
)

type Setting struct {
	ID                       string
	Type                     string
	Name                     string
	Description              *string
	Origin                   string
	GenerationPrompt         *string
	GenerationPromptPolished *string
	PreferredModelID         *string
	PreferredModel           *Model
	SelectedImageID          *string
	SelectedImageAssetID     *string
	SelectedImageURL         *string
	Images                   []SettingImage
	CreatedAt                time.Time
	UpdatedAt                time.Time
}

type SettingImage struct {
	ID         string
	AssetID    *string
	URL        *string
	Source     string
	IsSelected bool
	Status     string
	Error      *string
	CreatedAt  time.Time
}

type SettingGenerationJob struct {
	ID           string
	SettingID    string
	Status       string
	ModelID      *string
	Prompt       string
	OutputCount  int32
	ErrorMessage *string
	CreatedAt    time.Time
}

type SettingRepo interface {
	ListByProject(ctx context.Context, requesterUserID string, projectID string, settingType *string, name *string, includeImages bool, selectedImagesOnly bool, selectedSettingsOnly bool, limit *int32, offset *int32) ([]Setting, bool, error)
	GetByID(ctx context.Context, requesterUserID string, projectID string, settingID string) (Setting, bool, bool, error)
	Create(ctx context.Context, requesterUserID string, projectID string, settingType string, name string, description *string, generationPrompt *string, preferredModelID *string) (Setting, bool, error)
	CreateGenerationJob(ctx context.Context, requesterUserID string, projectID string, settingID string, modelID string, prompt string, outputCount int32, params json.RawMessage) (SettingGenerationJob, bool, bool, error)
	CreateGenerationJobCharged(ctx context.Context, requesterUserID string, projectID string, settingID string, modelID string, prompt string, outputCount int32, params json.RawMessage, creditsCost int) (SettingGenerationJob, bool, bool, error)
	GetGenerationJobByID(ctx context.Context, requesterUserID string, projectID string, jobID string) (SettingGenerationJob, bool, bool, error)
	ListActiveGenerationJobsBySettingID(ctx context.Context, requesterUserID string, projectID string, settingID string, limit *int32) ([]SettingGenerationJob, bool, bool, error)
	ListImagesByGenerationJobID(ctx context.Context, requesterUserID string, projectID string, jobID string) ([]SettingImage, bool, bool, error)
	ListImages(ctx context.Context, requesterUserID string, projectID string, settingID string, selected *bool, limit *int32, offset *int32) ([]SettingImage, bool, bool, error)
	CountImages(ctx context.Context, requesterUserID string, projectID string, settingID string, selected *bool) (int64, bool, bool, error)
	AttachImage(ctx context.Context, requesterUserID string, projectID string, settingID string, assetIDOrURL string, source string, selected bool) (SettingImage, bool, bool, bool, error)
	Update(ctx context.Context, requesterUserID string, projectID string, settingID string, name *string, description *string, generationPrompt *string, generationPromptPolished *string) (Setting, bool, bool, bool, error)
	SelectImage(ctx context.Context, requesterUserID string, projectID string, settingID string, settingImageID string) (SettingImage, bool, bool, bool, error)
	SelectImages(ctx context.Context, requesterUserID string, projectID string, settingID string, settingImageIDs []string) ([]SettingImage, bool, bool, bool, error)
	DeleteImage(ctx context.Context, requesterUserID string, projectID string, settingID string, settingImageID string) (projectOK bool, settingOK bool, imageOK bool, err error)
	Delete(ctx context.Context, requesterUserID string, projectID string, settingID string, expectedType *string) (projectOK bool, settingOK bool, deleted bool, err error)
	Upsert(ctx context.Context, projectID string, settingType string, name string, description *string, prompt *string) (Setting, error)
}

type SettingService struct {
	repo                     SettingRepo
	generationJobCreditsCost int
}

type SettingCreditsConfig struct {
	GenerationJobCreditsCost int
}

func NewSettingService(repo SettingRepo, credits SettingCreditsConfig) *SettingService {
	return &SettingService{repo: repo, generationJobCreditsCost: credits.GenerationJobCreditsCost}
}

func (s *SettingService) List(ctx context.Context, userID string, projectID string, settingType *string, name *string, includeImages bool, selectedImagesOnly bool, selectedSettingsOnly bool, limit *int32, offset *int32) ([]Setting, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return nil, errors.New("project_id is required")
	}

	if settingType != nil {
		t := strings.TrimSpace(*settingType)
		if t == "" {
			settingType = nil
		} else {
			switch t {
			case SettingTypeCharacter, SettingTypeScene, SettingTypeItem:
			default:
				return nil, errors.New("invalid setting type")
			}
			settingType = &t
		}
	}

	if name != nil {
		n := strings.TrimSpace(*name)
		if n == "" {
			name = nil
		} else if len([]rune(n)) > 200 {
			return nil, errors.New("name is too long")
		} else {
			name = &n
		}
	}

	if limit != nil && *limit > 20 {
		return nil, errors.New("limit must be <= 20")
	}
	if limit != nil && *limit <= 0 {
		return nil, errors.New("limit must be > 0")
	}
	if offset != nil && *offset < 0 {
		return nil, errors.New("offset must be >= 0")
	}

	items, ok, err := s.repo.ListByProject(ctx, userID, projectID, settingType, name, includeImages, selectedImagesOnly, selectedSettingsOnly, limit, offset)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New("project not found")
	}

	for i := range items {
		items[i].Name = strings.TrimSpace(items[i].Name)

		if items[i].Description != nil {
			d := strings.TrimSpace(*items[i].Description)
			if d == "" {
				items[i].Description = nil
			} else {
				items[i].Description = &d
			}
		}

		if items[i].GenerationPrompt != nil {
			p := strings.TrimSpace(*items[i].GenerationPrompt)
			if p == "" {
				items[i].GenerationPrompt = nil
			} else {
				items[i].GenerationPrompt = &p
			}
		}
	}

	return items, nil
}

func (s *SettingService) Get(ctx context.Context, userID string, projectID string, settingID string) (Setting, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return Setting{}, errors.New("project_id is required")
	}
	settingID = strings.TrimSpace(settingID)
	if settingID == "" {
		return Setting{}, errors.New("setting_id is required")
	}

	item, projectOK, settingOK, err := s.repo.GetByID(ctx, userID, projectID, settingID)
	if err != nil {
		return Setting{}, err
	}
	if !projectOK {
		return Setting{}, errors.New("project not found")
	}
	if !settingOK {
		return Setting{}, errors.New("setting not found")
	}

	item.Name = strings.TrimSpace(item.Name)
	if item.Description != nil {
		d := strings.TrimSpace(*item.Description)
		if d == "" {
			item.Description = nil
		} else {
			item.Description = &d
		}
	}
	if item.GenerationPrompt != nil {
		p := strings.TrimSpace(*item.GenerationPrompt)
		if p == "" {
			item.GenerationPrompt = nil
		} else {
			item.GenerationPrompt = &p
		}
	}

	return item, nil
}

func (s *SettingService) Create(ctx context.Context, userID string, projectID string, settingType string, name string, description *string, generationPrompt *string, preferredModelID *string) (Setting, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return Setting{}, errors.New("project_id is required")
	}

	settingType = strings.TrimSpace(settingType)
	switch settingType {
	case SettingTypeCharacter, SettingTypeScene, SettingTypeItem:
	default:
		return Setting{}, errors.New("invalid setting type")
	}

	name = strings.TrimSpace(name)
	if name == "" {
		return Setting{}, errors.New("name is required")
	}
	if description != nil {
		d := strings.TrimSpace(*description)
		if d == "" {
			description = nil
		} else {
			description = &d
		}
	}

	if generationPrompt != nil {
		p := strings.TrimSpace(*generationPrompt)
		if p == "" {
			generationPrompt = nil
		} else {
			generationPrompt = &p
		}
	}

	if preferredModelID != nil {
		m := strings.TrimSpace(*preferredModelID)
		if m == "" {
			preferredModelID = nil
		} else {
			preferredModelID = &m
		}
	}

	item, ok, err := s.repo.Create(ctx, userID, projectID, settingType, name, description, generationPrompt, preferredModelID)
	if err != nil {
		return Setting{}, err
	}
	if !ok {
		return Setting{}, errors.New("project not found")
	}

	item.Name = strings.TrimSpace(item.Name)
	if item.Description != nil {
		d := strings.TrimSpace(*item.Description)
		if d == "" {
			item.Description = nil
		} else {
			item.Description = &d
		}
	}
	if item.GenerationPrompt != nil {
		p := strings.TrimSpace(*item.GenerationPrompt)
		if p == "" {
			item.GenerationPrompt = nil
		} else {
			item.GenerationPrompt = &p
		}
	}

	return item, nil
}

func (s *SettingService) CreateGenerationJob(ctx context.Context, userID string, projectID string, settingID string, modelID string, prompt string, outputCount *int32, params json.RawMessage) (SettingGenerationJob, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return SettingGenerationJob{}, errors.New("project_id is required")
	}
	settingID = strings.TrimSpace(settingID)
	if settingID == "" {
		return SettingGenerationJob{}, errors.New("setting_id is required")
	}

	modelID = strings.TrimSpace(modelID)
	if modelID == "" {
		return SettingGenerationJob{}, errors.New("model_id is required")
	}

	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return SettingGenerationJob{}, errors.New("prompt is required")
	}

	oc := int32(1)
	if outputCount != nil {
		oc = *outputCount
	}
	if oc <= 0 {
		return SettingGenerationJob{}, errors.New("output_count must be > 0")
	}

	if len(params) == 0 {
		params = nil
	}

	var (
		job       SettingGenerationJob
		projectOK bool
		settingOK bool
		err       error
	)
	if s.generationJobCreditsCost > 0 {
		job, projectOK, settingOK, err = s.repo.CreateGenerationJobCharged(ctx, userID, projectID, settingID, modelID, prompt, oc, params, s.generationJobCreditsCost)
	} else {
		job, projectOK, settingOK, err = s.repo.CreateGenerationJob(ctx, userID, projectID, settingID, modelID, prompt, oc, params)
	}
	if err != nil {
		return SettingGenerationJob{}, err
	}
	if !projectOK {
		return SettingGenerationJob{}, errors.New("project not found")
	}
	if !settingOK {
		return SettingGenerationJob{}, errors.New("setting not found")
	}

	job.Prompt = strings.TrimSpace(job.Prompt)
	if job.ErrorMessage != nil {
		m := strings.TrimSpace(*job.ErrorMessage)
		if m == "" {
			job.ErrorMessage = nil
		} else {
			job.ErrorMessage = &m
		}
	}
	return job, nil
}

func (s *SettingService) GetGenerationJob(ctx context.Context, userID string, projectID string, jobID string) (SettingGenerationJob, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return SettingGenerationJob{}, errors.New("project_id is required")
	}
	jobID = strings.TrimSpace(jobID)
	if jobID == "" {
		return SettingGenerationJob{}, errors.New("job_id is required")
	}

	job, projectOK, jobOK, err := s.repo.GetGenerationJobByID(ctx, userID, projectID, jobID)
	if err != nil {
		return SettingGenerationJob{}, err
	}
	if !projectOK {
		return SettingGenerationJob{}, errors.New("project not found")
	}
	if !jobOK {
		return SettingGenerationJob{}, errors.New("setting generation job not found")
	}

	job.Prompt = strings.TrimSpace(job.Prompt)
	return job, nil
}

func (s *SettingService) ListActiveGenerationJobsBySetting(ctx context.Context, userID string, projectID string, settingID string, limit *int32) ([]SettingGenerationJob, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return nil, errors.New("project_id is required")
	}
	settingID = strings.TrimSpace(settingID)
	if settingID == "" {
		return nil, errors.New("setting_id is required")
	}
	if limit != nil && *limit > 20 {
		return nil, errors.New("limit must be <= 20")
	}
	if limit != nil && *limit <= 0 {
		return nil, errors.New("limit must be > 0")
	}

	items, projectOK, settingOK, err := s.repo.ListActiveGenerationJobsBySettingID(ctx, userID, projectID, settingID, limit)
	if err != nil {
		return nil, err
	}
	if !projectOK {
		return nil, errors.New("project not found")
	}
	if !settingOK {
		return nil, errors.New("setting not found")
	}

	for i := range items {
		items[i].Prompt = strings.TrimSpace(items[i].Prompt)
		if items[i].ErrorMessage != nil {
			m := strings.TrimSpace(*items[i].ErrorMessage)
			if m == "" {
				items[i].ErrorMessage = nil
			} else {
				items[i].ErrorMessage = &m
			}
		}
	}
	return items, nil
}

func (s *SettingService) ListImagesByGenerationJob(ctx context.Context, userID string, projectID string, jobID string) ([]SettingImage, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return nil, errors.New("project_id is required")
	}
	jobID = strings.TrimSpace(jobID)
	if jobID == "" {
		return nil, errors.New("job_id is required")
	}

	items, projectOK, jobOK, err := s.repo.ListImagesByGenerationJobID(ctx, userID, projectID, jobID)
	if err != nil {
		return nil, err
	}
	if !projectOK {
		return nil, errors.New("project not found")
	}
	if !jobOK {
		return nil, errors.New("setting generation job not found")
	}
	return items, nil
}

func (s *SettingService) ListImages(ctx context.Context, userID string, projectID string, settingID string, selected *bool, limit *int32, offset *int32) ([]SettingImage, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return nil, errors.New("project_id is required")
	}
	settingID = strings.TrimSpace(settingID)
	if settingID == "" {
		return nil, errors.New("setting_id is required")
	}
	if limit != nil && *limit > 20 {
		return nil, errors.New("limit must be <= 20")
	}
	if limit != nil && *limit <= 0 {
		return nil, errors.New("limit must be > 0")
	}
	if offset != nil && *offset < 0 {
		return nil, errors.New("offset must be >= 0")
	}

	items, projectOK, settingOK, err := s.repo.ListImages(ctx, userID, projectID, settingID, selected, limit, offset)
	if err != nil {
		return nil, err
	}
	if !projectOK {
		return nil, errors.New("project not found")
	}
	if !settingOK {
		return nil, errors.New("setting not found")
	}

	return items, nil
}

func (s *SettingService) CountImages(ctx context.Context, userID string, projectID string, settingID string, selected *bool) (int64, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return 0, errors.New("project_id is required")
	}
	settingID = strings.TrimSpace(settingID)
	if settingID == "" {
		return 0, errors.New("setting_id is required")
	}

	total, projectOK, settingOK, err := s.repo.CountImages(ctx, userID, projectID, settingID, selected)
	if err != nil {
		return 0, err
	}
	if !projectOK {
		return 0, errors.New("project not found")
	}
	if !settingOK {
		return 0, errors.New("setting not found")
	}
	return total, nil
}

func (s *SettingService) AttachUnselectedImage(ctx context.Context, userID string, projectID string, settingID string, assetIDOrURL string, source *string) (SettingImage, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return SettingImage{}, errors.New("project_id is required")
	}
	settingID = strings.TrimSpace(settingID)
	if settingID == "" {
		return SettingImage{}, errors.New("setting_id is required")
	}
	assetIDOrURL = strings.TrimSpace(assetIDOrURL)
	if assetIDOrURL == "" {
		return SettingImage{}, errors.New("asset_id is required")
	}

	src := "uploaded"
	if source != nil {
		v := strings.TrimSpace(*source)
		if v != "" {
			src = v
		}
	}
	switch src {
	case "uploaded", "reference":
	default:
		return SettingImage{}, errors.New("invalid source")
	}

	img, projectOK, settingOK, assetOK, err := s.repo.AttachImage(ctx, userID, projectID, settingID, assetIDOrURL, src, false)
	if err != nil {
		return SettingImage{}, err
	}
	if !projectOK {
		return SettingImage{}, errors.New("project not found")
	}
	if !settingOK {
		return SettingImage{}, errors.New("setting not found")
	}
	if !assetOK {
		return SettingImage{}, errors.New("asset not found")
	}
	return img, nil
}

func (s *SettingService) Update(ctx context.Context, userID string, projectID string, settingID string, name *string, description *string, generationPrompt *string, generationPromptPolished *string) (Setting, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return Setting{}, errors.New("project_id is required")
	}
	settingID = strings.TrimSpace(settingID)
	if settingID == "" {
		return Setting{}, errors.New("setting_id is required")
	}
	if name == nil && description == nil && generationPrompt == nil && generationPromptPolished == nil {
		return Setting{}, errors.New("no fields to update")
	}

	if name != nil {
		n := strings.TrimSpace(*name)
		if n == "" {
			return Setting{}, errors.New("name cannot be empty")
		}
		if len([]rune(n)) > 200 {
			return Setting{}, errors.New("name is too long")
		}
		*name = n
	}
	if description != nil {
		d := strings.TrimSpace(*description)
		*description = d
	}
	if generationPrompt != nil {
		p := strings.TrimSpace(*generationPrompt)
		*generationPrompt = p
	}
	if generationPromptPolished != nil {
		p := strings.TrimSpace(*generationPromptPolished)
		*generationPromptPolished = p
	}

	item, projectOK, settingOK, updated, err := s.repo.Update(ctx, userID, projectID, settingID, name, description, generationPrompt, generationPromptPolished)
	if err != nil {
		return Setting{}, err
	}
	if !projectOK {
		return Setting{}, errors.New("project not found")
	}
	if !settingOK || !updated {
		return Setting{}, errors.New("setting not found")
	}

	item.Name = strings.TrimSpace(item.Name)
	if item.Description != nil {
		d := strings.TrimSpace(*item.Description)
		if d == "" {
			item.Description = nil
		} else {
			item.Description = &d
		}
	}
	if item.GenerationPrompt != nil {
		p := strings.TrimSpace(*item.GenerationPrompt)
		if p == "" {
			item.GenerationPrompt = nil
		} else {
			item.GenerationPrompt = &p
		}
	}
	if item.GenerationPromptPolished != nil {
		p := strings.TrimSpace(*item.GenerationPromptPolished)
		if p == "" {
			item.GenerationPromptPolished = nil
		} else {
			item.GenerationPromptPolished = &p
		}
	}

	return item, nil
}

func (s *SettingService) SelectImage(ctx context.Context, userID string, projectID string, settingID string, settingImageID string) (SettingImage, error) {
	imgs, err := s.SelectImages(ctx, userID, projectID, settingID, []string{settingImageID})
	if err != nil {
		return SettingImage{}, err
	}
	return imgs[0], nil
}

func (s *SettingService) SelectImages(ctx context.Context, userID string, projectID string, settingID string, settingImageIDs []string) ([]SettingImage, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return nil, errors.New("project_id is required")
	}
	settingID = strings.TrimSpace(settingID)
	if settingID == "" {
		return nil, errors.New("setting_id is required")
	}
	if len(settingImageIDs) == 0 {
		return nil, errors.New("setting_image_ids are required")
	}

	seen := make(map[string]struct{}, len(settingImageIDs))
	for i := range settingImageIDs {
		settingImageIDs[i] = strings.TrimSpace(settingImageIDs[i])
		if settingImageIDs[i] == "" {
			return nil, errors.New("invalid setting_image_ids")
		}
		if _, ok := seen[settingImageIDs[i]]; ok {
			return nil, errors.New("duplicate setting_image_id")
		}
		seen[settingImageIDs[i]] = struct{}{}
	}

	imgs, projectOK, settingOK, imageOK, err := s.repo.SelectImages(ctx, userID, projectID, settingID, settingImageIDs)
	if err != nil {
		return nil, err
	}
	if !projectOK {
		return nil, errors.New("project not found")
	}
	if !settingOK {
		return nil, errors.New("setting not found")
	}
	if !imageOK {
		return nil, errors.New("setting image not found")
	}
	return imgs, nil
}

func (s *SettingService) DeleteImage(ctx context.Context, userID string, projectID string, settingID string, settingImageID string) error {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return errors.New("project_id is required")
	}
	settingID = strings.TrimSpace(settingID)
	if settingID == "" {
		return errors.New("setting_id is required")
	}
	settingImageID = strings.TrimSpace(settingImageID)
	if settingImageID == "" {
		return errors.New("setting_image_id is required")
	}

	projectOK, settingOK, imageOK, err := s.repo.DeleteImage(ctx, userID, projectID, settingID, settingImageID)
	if err != nil {
		return err
	}
	if !projectOK {
		return errors.New("project not found")
	}
	if !settingOK {
		return errors.New("setting not found")
	}
	if !imageOK {
		return errors.New("setting image not found")
	}
	return nil
}

func (s *SettingService) Delete(ctx context.Context, userID string, projectID string, settingID string, expectedType *string) error {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return errors.New("project_id is required")
	}
	settingID = strings.TrimSpace(settingID)
	if settingID == "" {
		return errors.New("setting_id is required")
	}
	if expectedType != nil {
		t := strings.TrimSpace(*expectedType)
		if t == "" {
			expectedType = nil
		} else {
			switch t {
			case SettingTypeCharacter, SettingTypeScene, SettingTypeItem:
			default:
				return errors.New("invalid setting type")
			}
			expectedType = &t
		}
	}

	projectOK, settingOK, deleted, err := s.repo.Delete(ctx, userID, projectID, settingID, expectedType)
	if err != nil {
		return err
	}
	if !projectOK {
		return errors.New("project not found")
	}
	if !settingOK {
		return errors.New("setting not found")
	}
	if !deleted {
		return errors.New("setting not found")
	}
	return nil
}
