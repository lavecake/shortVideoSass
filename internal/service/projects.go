package service

import (
	"context"
	"errors"
	"strings"
	"time"
)

type Project struct {
	ID          string
	Name        string
	AspectRatio string
	StyleCode   string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type ProjectRepo interface {
	ListByOwner(ctx context.Context, ownerUserID string, limit *int32, offset *int32) ([]Project, error)
	Create(ctx context.Context, ownerUserID string, name string, aspectRatio string, styleCode string) (Project, error)
	GetByIDAndOwner(ctx context.Context, ownerUserID string, projectID string) (Project, bool, error)
	Update(ctx context.Context, ownerUserID string, projectID string, name *string, aspectRatio *string, styleCode *string) (Project, bool, error)
	SoftDelete(ctx context.Context, ownerUserID string, projectID string) (bool, error)
}

type ProjectService struct {
	repo ProjectRepo
}

func NewProjectService(repo ProjectRepo) *ProjectService {
	return &ProjectService{repo: repo}
}

func (s *ProjectService) List(ctx context.Context, userID string, limit *int32, offset *int32) ([]Project, error) {
	return s.repo.ListByOwner(ctx, userID, limit, offset)
}

func (s *ProjectService) Create(ctx context.Context, userID, name, aspectRatio, styleCode string) (Project, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Project{}, errors.New("name is required")
	}
	if len([]rune(name)) > 30 {
		return Project{}, errors.New("name must be <= 30 characters")
	}

	aspect := strings.TrimSpace(aspectRatio)
	if aspect == "" {
		aspect = ProjectAspectRatioDefault
	}

	return s.repo.Create(ctx, userID, name, aspect, styleCode)
}

func (s *ProjectService) Get(ctx context.Context, userID string, projectID string) (Project, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return Project{}, errors.New("project_id is required")
	}
	p, ok, err := s.repo.GetByIDAndOwner(ctx, userID, projectID)
	if err != nil {
		return Project{}, err
	}
	if !ok {
		return Project{}, errors.New("project not found")
	}
	return p, nil
}

func (s *ProjectService) Update(ctx context.Context, userID string, projectID string, name *string, aspectRatio *string, styleCode *string) (Project, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return Project{}, errors.New("project_id is required")
	}
	if name == nil && aspectRatio == nil && styleCode == nil {
		return Project{}, errors.New("no fields to update")
	}
	if name != nil {
		n := strings.TrimSpace(*name)
		if n == "" {
			return Project{}, errors.New("name cannot be empty")
		}
		if len([]rune(n)) > 30 {
			return Project{}, errors.New("name must be <= 30 characters")
		}
		*name = n
	}
	if aspectRatio != nil {
		a := strings.TrimSpace(*aspectRatio)
		if a == "" {
			return Project{}, errors.New("aspect_ratio cannot be empty")
		}
		*aspectRatio = a
	}
	if styleCode != nil {
		s := strings.TrimSpace(*styleCode)
		*styleCode = s
	}

	p, ok, err := s.repo.Update(ctx, userID, projectID, name, aspectRatio, styleCode)
	if err != nil {
		return Project{}, err
	}
	if !ok {
		return Project{}, errors.New("project not found")
	}
	return p, nil
}

func (s *ProjectService) Delete(ctx context.Context, userID string, projectID string) error {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return errors.New("project_id is required")
	}
	ok, err := s.repo.SoftDelete(ctx, userID, projectID)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("project not found")
	}
	return nil
}
