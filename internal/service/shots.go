package service

import (
	"context"
	"errors"
	"strings"
	"time"
)

type Shot struct {
	ID             string
	SortIndex      int32
	ShotNo         *int32
	Description    *string
	Status         string
	SceneSettingID *string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type ShotRepo interface {
	ListByEpisode(ctx context.Context, requesterUserID string, projectID string, episodeID string, limit *int32, offset *int32) ([]Shot, bool, bool, error)
	GetDetail(ctx context.Context, requesterUserID string, projectID string, shotID string) (ShotDetail, bool, bool, error)
	ListVideos(ctx context.Context, requesterUserID string, projectID string, shotID string, limit *int32, offset *int32) ([]ShotVideo, bool, bool, error)
	ListImages(ctx context.Context, requesterUserID string, projectID string, shotID string, limit *int32, offset *int32) ([]ShotImage, bool, bool, error)
	DeleteImage(ctx context.Context, requesterUserID string, projectID string, shotID string, shotImageID string) (projectOK bool, shotOK bool, imageOK bool, err error)
	AdoptVideo(ctx context.Context, requesterUserID string, projectID string, shotID string, shotVideoID string) (ShotVideo, bool, bool, bool, error)
}

type ShotService struct {
	repo ShotRepo
}

func NewShotService(repo ShotRepo) *ShotService {
	return &ShotService{repo: repo}
}

type ShotDetail struct {
	Shot       ShotDetailShot
	Scene      *Setting
	Characters []Setting
	Items      []Setting
}

type ShotDetailShot struct {
	ID             string
	EpisodeID       string
	SortIndex      int32
	ShotNo         *int32
	Description    *string
	Status         string
	SceneSettingID *string
	AdoptedVideoID *string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type ShotVideo struct {
	ID        string
	AssetID   string
	URL       *string
	JobID     *string
	CreatedAt time.Time
}

type ShotImage struct {
	ID        string
	AssetID   string
	URL       *string
	Source    string
	JobID     *string
	CreatedAt time.Time
}

func (s *ShotService) ListByEpisode(ctx context.Context, userID string, projectID string, episodeID string, limit *int32, offset *int32) ([]Shot, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return nil, errors.New("project_id is required")
	}
	episodeID = strings.TrimSpace(episodeID)
	if episodeID == "" {
		return nil, errors.New("episode_id is required")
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

	items, projectOK, episodeOK, err := s.repo.ListByEpisode(ctx, userID, projectID, episodeID, limit, offset)
	if err != nil {
		return nil, err
	}
	if !projectOK {
		return nil, errors.New("project not found")
	}
	if !episodeOK {
		return nil, errors.New("episode not found")
	}

	for i := range items {
		if items[i].Description != nil {
			d := strings.TrimSpace(*items[i].Description)
			if d == "" {
				items[i].Description = nil
			} else {
				items[i].Description = &d
			}
		}
	}

	return items, nil
}

func (s *ShotService) GetDetail(ctx context.Context, userID string, projectID string, shotID string) (ShotDetail, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return ShotDetail{}, errors.New("project_id is required")
	}
	shotID = strings.TrimSpace(shotID)
	if shotID == "" {
		return ShotDetail{}, errors.New("shot_id is required")
	}

	detail, projectOK, shotOK, err := s.repo.GetDetail(ctx, userID, projectID, shotID)
	if err != nil {
		return ShotDetail{}, err
	}
	if !projectOK {
		return ShotDetail{}, errors.New("project not found")
	}
	if !shotOK {
		return ShotDetail{}, errors.New("shot not found")
	}

	if detail.Shot.Description != nil {
		d := strings.TrimSpace(*detail.Shot.Description)
		if d == "" {
			detail.Shot.Description = nil
		} else {
			detail.Shot.Description = &d
		}
	}

	if detail.Scene != nil {
		detail.Scene.Name = strings.TrimSpace(detail.Scene.Name)
		if detail.Scene.Description != nil {
			d := strings.TrimSpace(*detail.Scene.Description)
			if d == "" {
				detail.Scene.Description = nil
			} else {
				detail.Scene.Description = &d
			}
		}
	}
	for i := range detail.Characters {
		detail.Characters[i].Name = strings.TrimSpace(detail.Characters[i].Name)
		if detail.Characters[i].Description != nil {
			d := strings.TrimSpace(*detail.Characters[i].Description)
			if d == "" {
				detail.Characters[i].Description = nil
			} else {
				detail.Characters[i].Description = &d
			}
		}
	}
	for i := range detail.Items {
		detail.Items[i].Name = strings.TrimSpace(detail.Items[i].Name)
		if detail.Items[i].Description != nil {
			d := strings.TrimSpace(*detail.Items[i].Description)
			if d == "" {
				detail.Items[i].Description = nil
			} else {
				detail.Items[i].Description = &d
			}
		}
	}

	return detail, nil
}

func (s *ShotService) ListVideos(ctx context.Context, userID string, projectID string, shotID string, limit *int32, offset *int32) ([]ShotVideo, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return nil, errors.New("project_id is required")
	}
	shotID = strings.TrimSpace(shotID)
	if shotID == "" {
		return nil, errors.New("shot_id is required")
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

	items, projectOK, shotOK, err := s.repo.ListVideos(ctx, userID, projectID, shotID, limit, offset)
	if err != nil {
		return nil, err
	}
	if !projectOK {
		return nil, errors.New("project not found")
	}
	if !shotOK {
		return nil, errors.New("shot not found")
	}
	return items, nil
}

func (s *ShotService) ListImages(ctx context.Context, userID string, projectID string, shotID string, limit *int32, offset *int32) ([]ShotImage, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return nil, errors.New("project_id is required")
	}
	shotID = strings.TrimSpace(shotID)
	if shotID == "" {
		return nil, errors.New("shot_id is required")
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

	items, projectOK, shotOK, err := s.repo.ListImages(ctx, userID, projectID, shotID, limit, offset)
	if err != nil {
		return nil, err
	}
	if !projectOK {
		return nil, errors.New("project not found")
	}
	if !shotOK {
		return nil, errors.New("shot not found")
	}
	return items, nil
}

func (s *ShotService) DeleteImage(ctx context.Context, userID string, projectID string, shotID string, shotImageID string) error {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return errors.New("project_id is required")
	}
	shotID = strings.TrimSpace(shotID)
	if shotID == "" {
		return errors.New("shot_id is required")
	}
	shotImageID = strings.TrimSpace(shotImageID)
	if shotImageID == "" {
		return errors.New("shot_image_id is required")
	}

	projectOK, shotOK, imageOK, err := s.repo.DeleteImage(ctx, userID, projectID, shotID, shotImageID)
	if err != nil {
		return err
	}
	if !projectOK {
		return errors.New("project not found")
	}
	if !shotOK {
		return errors.New("shot not found")
	}
	if !imageOK {
		return errors.New("shot image not found")
	}
	return nil
}

func (s *ShotService) AdoptVideo(ctx context.Context, userID string, projectID string, shotID string, shotVideoID string) (ShotVideo, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return ShotVideo{}, errors.New("project_id is required")
	}
	shotID = strings.TrimSpace(shotID)
	if shotID == "" {
		return ShotVideo{}, errors.New("shot_id is required")
	}
	shotVideoID = strings.TrimSpace(shotVideoID)
	if shotVideoID == "" {
		return ShotVideo{}, errors.New("shot_video_id is required")
	}

	video, projectOK, shotOK, videoOK, err := s.repo.AdoptVideo(ctx, userID, projectID, shotID, shotVideoID)
	if err != nil {
		return ShotVideo{}, err
	}
	if !projectOK {
		return ShotVideo{}, errors.New("project not found")
	}
	if !shotOK {
		return ShotVideo{}, errors.New("shot not found")
	}
	if !videoOK {
		return ShotVideo{}, errors.New("shot video not found")
	}
	return video, nil
}
