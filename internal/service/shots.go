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
}

type ShotService struct {
	repo ShotRepo
}

func NewShotService(repo ShotRepo) *ShotService {
	return &ShotService{repo: repo}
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
