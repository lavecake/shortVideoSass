package handlers

import (
	"context"
	"net/http"
	"time"

	"inspoflow/internal/httpapi/response"
	"inspoflow/internal/service"
)

type CreditPackageService interface {
	ListActive(ctx context.Context) ([]service.CreditPackage, error)
}

type CreditPackageHandler struct {
	svc CreditPackageService
}

func NewCreditPackageHandler(svc CreditPackageService) *CreditPackageHandler {
	return &CreditPackageHandler{svc: svc}
}

type CreditPackageDTO struct {
	ID        string `json:"id"`
	Credits   int    `json:"credits"`
	PriceYuan int    `json:"price_yuan"`
	SortIndex int    `json:"sort_index"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

func (h *CreditPackageHandler) V1ListActive(w http.ResponseWriter, r *http.Request) {
	packages, err := h.svc.ListActive(r.Context())
	if err != nil {
		response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
		return
	}

	out := make([]CreditPackageDTO, 0, len(packages))
	for _, p := range packages {
		out = append(out, CreditPackageDTO{
			ID:        p.ID,
			Credits:   p.Credits,
			PriceYuan: p.PriceYuan,
			SortIndex: p.SortIndex,
			CreatedAt: p.CreatedAt.UTC().Format(time.RFC3339),
			UpdatedAt: p.UpdatedAt.UTC().Format(time.RFC3339),
		})
	}

	response.OK(w, out)
}

