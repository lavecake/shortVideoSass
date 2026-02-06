package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"inspoflow/internal/httpapi/middleware"
	"inspoflow/internal/httpapi/response"
	"inspoflow/internal/service"
)

type projectServiceStub struct {
	listFn func(ctx context.Context, userID string, query *string, limit *int32, offset *int32) ([]service.Project, error)
}

func (s *projectServiceStub) List(ctx context.Context, userID string, query *string, limit *int32, offset *int32) ([]service.Project, error) {
	if s.listFn == nil {
		return nil, nil
	}
	return s.listFn(ctx, userID, query, limit, offset)
}

func (s *projectServiceStub) Create(ctx context.Context, userID string, name string, aspectRatio string, styleCode string, coverURL *string) (service.Project, error) {
	panic("not implemented")
}

func (s *projectServiceStub) Get(ctx context.Context, userID string, projectID string) (service.Project, error) {
	panic("not implemented")
}

func (s *projectServiceStub) Update(ctx context.Context, userID string, projectID string, name *string, aspectRatio *string, styleCode *string, coverURL *string) (service.Project, error) {
	panic("not implemented")
}

func (s *projectServiceStub) Delete(ctx context.Context, userID string, projectID string) error {
	panic("not implemented")
}

func (s *projectServiceStub) ListTeamMembers(ctx context.Context, userID string, projectID string) ([]service.ProjectTeamMember, error) {
	panic("not implemented")
}

func (s *projectServiceStub) AddTeamMember(ctx context.Context, userID string, projectID string, name string, phone string, remark *string) (service.ProjectTeamMember, error) {
	panic("not implemented")
}

func (s *projectServiceStub) UpdateTeamMember(ctx context.Context, userID string, projectID string, memberUserID string, name *string, remark *string) (service.ProjectTeamMember, error) {
	panic("not implemented")
}

func (s *projectServiceStub) DeleteTeamMember(ctx context.Context, userID string, projectID string, memberUserID string) error {
	panic("not implemented")
}

func (s *projectServiceStub) ParseScript(ctx context.Context, userID string, projectID string, scriptURL string, episodeNo int32, title *string, styleCode string) (service.ParseJob, error) {
	panic("not implemented")
}

func (s *projectServiceStub) ListParseJobs(ctx context.Context, userID string, projectID string, limit *int32, offset *int32) ([]service.ParseJob, error) {
	panic("not implemented")
}

func (s *projectServiceStub) CountParseJobs(ctx context.Context, userID string, projectID string) (int64, error) {
	panic("not implemented")
}

func (s *projectServiceStub) GetParseJobs(ctx context.Context, userID string, projectID string, jobIDs []string) ([]service.ParseJob, error) {
	panic("not implemented")
}

func TestProjectsList_ReturnsUnderlyingErrorMessage(t *testing.T) {
	svc := &projectServiceStub{
		listFn: func(ctx context.Context, userID string, query *string, limit *int32, offset *int32) ([]service.Project, error) {
			return nil, errors.New("db exploded")
		},
	}
	h := NewProjectHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects?limit=20&offset=0", nil)
	req = req.WithContext(middleware.WithUserID(req.Context(), "u1"))

	rr := httptest.NewRecorder()
	h.List(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d, want %d", rr.Code, http.StatusOK)
	}

	var env response.Envelope[any]
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if env.Code != response.CodeBusinessError {
		t.Fatalf("code=%d, want %d", env.Code, response.CodeBusinessError)
	}
	if env.Message != "db exploded" {
		t.Fatalf("message=%q, want %q", env.Message, "db exploded")
	}
}
