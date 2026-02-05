package service

import (
	"context"
	"errors"
	"strings"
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
	GetByID(ctx context.Context, id string) (Model, bool, error)
	ListActive(ctx context.Context) ([]Model, error)
}

type ModelService struct {
	repo ModelRepo
}

type noopModelRepo struct{}

func (noopModelRepo) GetByID(ctx context.Context, id string) (Model, bool, error) {
	return Model{}, false, nil
}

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

func (s *ModelService) GetByID(ctx context.Context, id string) (Model, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return Model{}, errors.New("model_id is required")
	}

	m, ok, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return Model{}, err
	}
	if !ok {
		return Model{}, errors.New("model not found")
	}
	return m, nil
}
