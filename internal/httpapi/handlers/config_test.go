package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"inspoflow/internal/httpapi/response"
	"inspoflow/internal/service"
)

type configServiceStub struct {
	listActiveFn func(ctx context.Context) ([]service.Model, error)
}

func (s *configServiceStub) ListActive(ctx context.Context) ([]service.Model, error) {
	if s.listActiveFn != nil {
		return s.listActiveFn(ctx)
	}
	return nil, nil
}

func TestV1Config_IncludesAllProjectStyles(t *testing.T) {
	svc := &configServiceStub{
		listActiveFn: func(ctx context.Context) ([]service.Model, error) {
			return nil, nil
		},
	}
	h := NewConfigHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/config", nil)
	rr := httptest.NewRecorder()
	h.V1Config(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d, want %d", rr.Code, http.StatusOK)
	}

	var env response.Envelope[V1ConfigDTO]
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if env.Code != response.CodeSuccess {
		t.Fatalf("code=%d, want %d (success)", env.Code, response.CodeSuccess)
	}

	assertStyle := func(code string) {
		wantLabel := service.ProjectStyleDisplay[code]
		if wantLabel == "" {
			wantLabel = code
		}
		for _, opt := range env.Data.ProjectStyles {
			if opt.Code == code {
				if opt.Label != wantLabel {
					t.Fatalf("style[%s].label=%q, want %q", code, opt.Label, wantLabel)
				}
				return
			}
		}
		t.Fatalf("missing style option code=%q in response", code)
	}

	for _, code := range service.ProjectStyleCodes {
		assertStyle(code)
	}

	// Regression: ensure the recently added presets are present.
	assertStyle(service.ProjectStyleCodeGF)
	assertStyle(service.ProjectStyleCodeOil)
}

