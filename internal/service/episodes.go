package service

import (
	"context"
	"errors"
	"strings"
	"time"
)

type Episode struct {
	ID             string
	EpisodeNo      int32
	Title          *string
	LatestParseJob *ParseJob
	CreatedAt      time.Time
}

type EpisodeRepo interface {
	ListByProject(ctx context.Context, requesterUserID string, projectID string, limit *int32, offset *int32) ([]Episode, bool, error)
	CountByProject(ctx context.Context, requesterUserID string, projectID string) (int64, bool, error)
	Delete(ctx context.Context, requesterUserID string, projectID string, episodeID string) (projectOK bool, episodeOK bool, deleted bool, err error)
	CreateByProject(ctx context.Context, requesterUserID string, projectID string, episodeNo int32, title *string) (Episode, bool, error)
	CreateBatchByProject(ctx context.Context, requesterUserID string, projectID string, episodeNos []int32) (items []Episode, createdCount int64, ok bool, err error)
	UpsertTitleByProjectEpisodeNo(ctx context.Context, requesterUserID string, projectID string, episodeNo int32, title *string) (Episode, bool, error)
	MaxEpisodeNoByProject(ctx context.Context, requesterUserID string, projectID string) (maxEpisodeNo int32, ok bool, err error)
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

func (s *EpisodeService) Create(ctx context.Context, userID string, projectID string, episodeNo int32) (Episode, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return Episode{}, errors.New("project_id is required")
	}
	if episodeNo <= 0 {
		return Episode{}, errors.New("episode_no must be > 0")
	}

	item, ok, err := s.repo.CreateByProject(ctx, userID, projectID, episodeNo, nil)
	if err != nil {
		return Episode{}, err
	}
	if !ok {
		return Episode{}, errors.New("project not found")
	}

	if item.Title != nil {
		t := strings.TrimSpace(*item.Title)
		if t == "" {
			item.Title = nil
		} else {
			item.Title = &t
		}
	}
	return item, nil
}

func (s *EpisodeService) CreateBatch(ctx context.Context, userID string, projectID string, episodeNos []int32) ([]Episode, int64, int64, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return nil, 0, 0, errors.New("project_id is required")
	}
	if len(episodeNos) == 0 {
		return nil, 0, 0, errors.New("episode_nos are required")
	}
	if len(episodeNos) > 100 {
		return nil, 0, 0, errors.New("too many episode_nos (max 100)")
	}

	unique := make([]int32, 0, len(episodeNos))
	seen := make(map[int32]struct{}, len(episodeNos))
	for _, n := range episodeNos {
		if n <= 0 {
			return nil, 0, 0, errors.New("episode_no must be > 0")
		}
		if _, ok := seen[n]; ok {
			continue
		}
		seen[n] = struct{}{}
		unique = append(unique, n)
	}
	if len(unique) == 0 {
		return nil, 0, 0, errors.New("episode_nos are required")
	}

	items, createdCount, ok, err := s.repo.CreateBatchByProject(ctx, userID, projectID, unique)
	if err != nil {
		return nil, 0, 0, err
	}
	if !ok {
		return nil, 0, 0, errors.New("project not found")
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

	skippedCount := int64(len(unique)) - createdCount
	if skippedCount < 0 {
		skippedCount = 0
	}
	return items, createdCount, skippedCount, nil
}

func (s *EpisodeService) LastEpisodeNo(ctx context.Context, userID string, projectID string) (int32, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return 0, errors.New("project_id is required")
	}

	maxNo, ok, err := s.repo.MaxEpisodeNoByProject(ctx, userID, projectID)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, errors.New("project not found")
	}
	if maxNo < 0 {
		maxNo = 0
	}
	return maxNo, nil
}
