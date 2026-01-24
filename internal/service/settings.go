package service

import (
	"context"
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
	ID                   string
	Type                 string
	Name                 string
	Description          *string
	Origin               string
	GenerationPrompt     *string
	PreferredModelID     *string
	PreferredModel       *Model
	SelectedImageID      *string
	SelectedImageAssetID *string
	SelectedImageURL     *string
	Images               []SettingImage
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

type SettingImage struct {
	ID         string
	AssetID    string
	URL        *string
	Source     string
	IsSelected bool
	CreatedAt  time.Time
}

type SettingRepo interface {
	ListByProject(ctx context.Context, requesterUserID string, projectID string, settingType *string, includeImages bool, limit *int32, offset *int32) ([]Setting, bool, error)
	SelectImage(ctx context.Context, requesterUserID string, projectID string, settingID string, settingImageID string) (SettingImage, bool, bool, bool, error)
	Delete(ctx context.Context, requesterUserID string, projectID string, settingID string, expectedType *string) (projectOK bool, settingOK bool, deleted bool, err error)
}

type SettingService struct {
	repo SettingRepo
}

func NewSettingService(repo SettingRepo) *SettingService {
	return &SettingService{repo: repo}
}

func (s *SettingService) List(ctx context.Context, userID string, projectID string, settingType *string, includeImages bool, limit *int32, offset *int32) ([]Setting, error) {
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

	if limit != nil && *limit > 20 {
		return nil, errors.New("limit must be <= 20")
	}
	if limit != nil && *limit <= 0 {
		return nil, errors.New("limit must be > 0")
	}
	if offset != nil && *offset < 0 {
		return nil, errors.New("offset must be >= 0")
	}

	items, ok, err := s.repo.ListByProject(ctx, userID, projectID, settingType, includeImages, limit, offset)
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

func (s *SettingService) SelectImage(ctx context.Context, userID string, projectID string, settingID string, settingImageID string) (SettingImage, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return SettingImage{}, errors.New("project_id is required")
	}
	settingID = strings.TrimSpace(settingID)
	if settingID == "" {
		return SettingImage{}, errors.New("setting_id is required")
	}
	settingImageID = strings.TrimSpace(settingImageID)
	if settingImageID == "" {
		return SettingImage{}, errors.New("setting_image_id is required")
	}

	img, projectOK, settingOK, imageOK, err := s.repo.SelectImage(ctx, userID, projectID, settingID, settingImageID)
	if err != nil {
		return SettingImage{}, err
	}
	if !projectOK {
		return SettingImage{}, errors.New("project not found")
	}
	if !settingOK {
		return SettingImage{}, errors.New("setting not found")
	}
	if !imageOK {
		return SettingImage{}, errors.New("setting image not found")
	}
	return img, nil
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
