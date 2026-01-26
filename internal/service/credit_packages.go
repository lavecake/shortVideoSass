package service

import (
	"context"
	"time"
)

type CreditPackage struct {
	ID        string
	Credits   int
	PriceYuan int
	SortIndex int
	IsActive  bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

type CreditPackageRepo interface {
	ListActive(ctx context.Context) ([]CreditPackage, error)
}

type CreditPackageService struct {
	repo CreditPackageRepo
}

type noopCreditPackageRepo struct{}

func (noopCreditPackageRepo) ListActive(ctx context.Context) ([]CreditPackage, error) {
	return nil, nil
}

func NewCreditPackageService(repo CreditPackageRepo) *CreditPackageService {
	if repo == nil {
		repo = noopCreditPackageRepo{}
	}
	return &CreditPackageService{repo: repo}
}

func (s *CreditPackageService) ListActive(ctx context.Context) ([]CreditPackage, error) {
	return s.repo.ListActive(ctx)
}

