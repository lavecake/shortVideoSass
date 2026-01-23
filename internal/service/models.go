package service

import (
	"context"
	"time"
)

type Model struct {
	ID          string
	Type        string
	Provider    string
	Code        string
	DisplayName string
	IsActive    bool
	CreatedAt   time.Time
}

type ModelRepo interface {
	ListActive(ctx context.Context) ([]Model, error)
}

type ModelService struct {
	repo ModelRepo
}

type noopModelRepo struct{}

func (noopModelRepo) ListActive(ctx context.Context) ([]Model, error) {
	return nil, nil
}

func NewModelService(repo ModelRepo) *ModelService {
	if repo == nil {
		repo = noopModelRepo{}
	}
	return &ModelService{repo: repo}
}

func (s *ModelService) ListActive(ctx context.Context) ([]Model, error) {
	return s.repo.ListActive(ctx)
}
