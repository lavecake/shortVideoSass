package service

import (
	"context"
	"errors"
	"strings"
	"time"
)

type Episode struct {
	ID        string
	EpisodeNo int32
	Title     *string
	CreatedAt time.Time
}

type EpisodeRepo interface {
	ListByProject(ctx context.Context, requesterUserID string, projectID string, limit *int32, offset *int32) ([]Episode, bool, error)
	CountByProject(ctx context.Context, requesterUserID string, projectID string) (int64, bool, error)
	Delete(ctx context.Context, requesterUserID string, projectID string, episodeID string) (projectOK bool, episodeOK bool, deleted bool, err error)
	Create(ctx context.Context, projectID string, episodeNo int32, title *string) (Episode, error)
	EnsureCreated(ctx context.Context, projectID string, episodeID string) error
}

type EpisodeService struct {
	repo EpisodeRepo
}

func NewEpisodeService(repo EpisodeRepo) *EpisodeService {
	return &EpisodeService{repo: repo}
}

func (s *EpisodeService) List(ctx context.Context, userID string, projectID string, limit *int32, offset *int32) ([]Episode, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return nil, errors.New("project_id is required")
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

	items, ok, err := s.repo.ListByProject(ctx, userID, projectID, limit, offset)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New("project not found")
	}

	for i := range items {
		if items[i].Title != nil {
			t := strings.TrimSpace(*items[i].Title)
			if t == "" {
				items[i].Title = nil
			} else {
				items[i].Title = &t
			}
		}
	}

	return items, nil
}

func (s *EpisodeService) CountByProject(ctx context.Context, userID string, projectID string) (int64, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return 0, errors.New("project_id is required")
	}

	total, ok, err := s.repo.CountByProject(ctx, userID, projectID)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, errors.New("project not found")
	}
	return total, nil
}

func (s *EpisodeService) Delete(ctx context.Context, userID string, projectID string, episodeID string) error {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return errors.New("project_id is required")
	}
	episodeID = strings.TrimSpace(episodeID)
	if episodeID == "" {
		return errors.New("episode_id is required")
	}

	projectOK, episodeOK, deleted, err := s.repo.Delete(ctx, userID, projectID, episodeID)
	if err != nil {
		return err
	}
	if !projectOK {
		return errors.New("project not found")
	}
	if !episodeOK {
		return errors.New("episode not found")
	}
	if !deleted {
		return errors.New("episode not found")
	}
	return nil
}
