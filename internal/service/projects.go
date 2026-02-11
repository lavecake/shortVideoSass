package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"
)

type Project struct {
	ID          string
	Name        string
	AspectRatio string
	StyleCode   string
	CoverURL    *string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type ProjectTeamMember struct {
	UserID    string
	Name      string
	Phone     string
	Role      string
	Remark    string
	CreatedAt time.Time
}

type ParseJob struct {
	ID           string
	ProjectID    string
	ScriptURL    string
	EpisodeID    string
	StyleCode    string
	ChargedUserID *string
	ChargedCredits *int
	Status       string
	ErrorMessage *string
	CreatedAt    time.Time
	StartedAt    *time.Time
	FinishedAt   *time.Time
	UpdatedAt    *time.Time
}

type ProjectRepo interface {
	ListByOwner(ctx context.Context, ownerUserID string, query *string, limit *int32, offset *int32) ([]Project, error)
	Create(ctx context.Context, ownerUserID string, name string, aspectRatio string, styleCode string, coverURL *string) (Project, error)
	GetByIDAndOwner(ctx context.Context, ownerUserID string, projectID string) (Project, bool, error)
	Update(ctx context.Context, ownerUserID string, projectID string, name *string, aspectRatio *string, styleCode *string, coverURL *string) (Project, bool, error)
	SoftDelete(ctx context.Context, ownerUserID string, projectID string) (bool, error)
	ListTeamMembers(ctx context.Context, requesterUserID string, projectID string) ([]ProjectTeamMember, bool, error)
	AddTeamMember(ctx context.Context, requesterUserID string, projectID string, name string, phoneE164 string, remark *string) (ProjectTeamMember, bool, error)
	UpdateTeamMember(ctx context.Context, requesterUserID string, projectID string, memberUserID string, name *string, remark *string) (ProjectTeamMember, bool, bool, error)
	DeleteTeamMember(ctx context.Context, requesterUserID string, projectID string, memberUserID string) (bool, bool, error)

	CreateParseJob(ctx context.Context, projectID, scriptURL string, episodeID string, styleCode string) (ParseJob, error)
	CreateParseJobCharged(ctx context.Context, requesterUserID string, projectID string, scriptURL string, episodeID string, styleCode string, creditsCost int) (ParseJob, error)
	ListParseJobsByProject(ctx context.Context, requesterUserID string, projectID string, limit *int32, offset *int32) (items []ParseJob, ok bool, err error)
	CountParseJobsByProject(ctx context.Context, requesterUserID string, projectID string) (total int64, ok bool, err error)
	GetParseJobByID(ctx context.Context, requesterUserID string, projectID string, jobID string) (item ParseJob, projectOK bool, jobOK bool, err error)
	ListParseJobsByIDs(ctx context.Context, requesterUserID string, projectID string, jobIDs []string) (items []ParseJob, ok bool, err error)
}

type ProjectService struct {
	repo        ProjectRepo
	settingRepo SettingRepo
	episodeRepo EpisodeRepo
	shotRepo    ShotRepo

	parseJobCreditsCost int
}

func NewProjectService(repo ProjectRepo, settingRepo SettingRepo, episodeRepo EpisodeRepo, shotRepo ShotRepo, parseJobCreditsCost int) *ProjectService {
	return &ProjectService{
		repo:        repo,
		settingRepo: settingRepo,
		episodeRepo: episodeRepo,
		shotRepo:    shotRepo,
		parseJobCreditsCost: parseJobCreditsCost,
	}
}

func (s *ProjectService) List(ctx context.Context, userID string, query *string, limit *int32, offset *int32) ([]Project, error) {
	if query != nil {
		q := strings.TrimSpace(*query)
		if q == "" {
			query = nil
		} else {
			if len([]rune(q)) > 100 {
				return nil, errors.New("query must be <= 100 characters")
			}
			q = escapeLikePattern(q)
			query = &q
		}
	}
	return s.repo.ListByOwner(ctx, userID, query, limit, offset)
}

func (s *ProjectService) Create(ctx context.Context, userID, name, aspectRatio, styleCode string, coverURL *string) (Project, error) {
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

	normalizedCoverURL, err := normalizeOptionalHTTPSURL(coverURL)
	if err != nil {
		return Project{}, err
	}

	return s.repo.Create(ctx, userID, name, aspect, styleCode, normalizedCoverURL)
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

func (s *ProjectService) Update(ctx context.Context, userID string, projectID string, name *string, aspectRatio *string, styleCode *string, coverURL *string) (Project, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return Project{}, errors.New("project_id is required")
	}
	if name == nil && aspectRatio == nil && styleCode == nil && coverURL == nil {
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

	if coverURL != nil {
		v := strings.TrimSpace(*coverURL)
		if v == "" {
			return Project{}, errors.New("cover_url cannot be empty")
		}
		*coverURL = v

		normalizedCoverURL, err := normalizeOptionalHTTPSURL(coverURL)
		if err != nil {
			return Project{}, err
		}
		coverURL = normalizedCoverURL
	}

	p, ok, err := s.repo.Update(ctx, userID, projectID, name, aspectRatio, styleCode, coverURL)
	if err != nil {
		return Project{}, err
	}
	if !ok {
		return Project{}, errors.New("project not found")
	}
	return p, nil
}

func normalizeOptionalHTTPSURL(raw *string) (*string, error) {
	return normalizeOptionalHTTPSURLForField(raw, "cover_url")
}

func normalizeOptionalHTTPSURLForField(raw *string, field string) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	v := strings.TrimSpace(*raw)
	if v == "" {
		return nil, nil
	}
	if len(v) > 2048 {
		return nil, errors.New(field + " is too long")
	}
	u, err := url.Parse(v)
	if err != nil {
		return nil, errors.New(field + " must be a valid URL")
	}
	if u.Scheme != "https" {
		return nil, errors.New(field + " must use https")
	}
	if u.Host == "" {
		return nil, errors.New(field + " must include host")
	}
	return &v, nil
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

func (s *ProjectService) ListTeamMembers(ctx context.Context, userID string, projectID string) ([]ProjectTeamMember, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return nil, errors.New("project_id is required")
	}
	items, ok, err := s.repo.ListTeamMembers(ctx, userID, projectID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New("project not found")
	}
	return items, nil
}

func (s *ProjectService) AddTeamMember(ctx context.Context, userID string, projectID string, name string, phone string, remark *string) (ProjectTeamMember, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return ProjectTeamMember{}, errors.New("project_id is required")
	}

	name = strings.TrimSpace(name)
	if name == "" {
		return ProjectTeamMember{}, errors.New("name is required")
	}
	if len([]rune(name)) > 50 {
		return ProjectTeamMember{}, errors.New("name must be <= 50 characters")
	}

	phoneE164 := NormalizeCNPhone(phone)
	if phoneE164 == "" {
		return ProjectTeamMember{}, errors.New("phone is required")
	}

	if remark != nil {
		r := strings.TrimSpace(*remark)
		if r == "" {
			remark = nil
		} else {
			*remark = r
		}
	}

	item, ok, err := s.repo.AddTeamMember(ctx, userID, projectID, name, phoneE164, remark)
	if err != nil {
		return ProjectTeamMember{}, err
	}
	if !ok {
		return ProjectTeamMember{}, errors.New("project not found")
	}
	return item, nil
}

func (s *ProjectService) DeleteTeamMember(ctx context.Context, userID string, projectID string, memberUserID string) error {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return errors.New("project_id is required")
	}
	memberUserID = strings.TrimSpace(memberUserID)
	if memberUserID == "" {
		return errors.New("member_user_id is required")
	}

	ok, deleted, err := s.repo.DeleteTeamMember(ctx, userID, projectID, memberUserID)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("project not found")
	}
	if !deleted {
		return errors.New("member not found")
	}
	return nil
}

func (s *ProjectService) UpdateTeamMember(ctx context.Context, userID string, projectID string, memberUserID string, name *string, remark *string) (ProjectTeamMember, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return ProjectTeamMember{}, errors.New("project_id is required")
	}
	memberUserID = strings.TrimSpace(memberUserID)
	if memberUserID == "" {
		return ProjectTeamMember{}, errors.New("member_user_id is required")
	}
	if name == nil && remark == nil {
		return ProjectTeamMember{}, errors.New("no fields to update")
	}

	if name != nil {
		n := strings.TrimSpace(*name)
		if n == "" {
			return ProjectTeamMember{}, errors.New("name cannot be empty")
		}
		if len([]rune(n)) > 50 {
			return ProjectTeamMember{}, errors.New("name must be <= 50 characters")
		}
		*name = n
	}

	if remark != nil {
		r := strings.TrimSpace(*remark)
		*remark = r
	}

	item, ok, updated, err := s.repo.UpdateTeamMember(ctx, userID, projectID, memberUserID, name, remark)
	if err != nil {
		return ProjectTeamMember{}, err
	}
	if !ok {
		return ProjectTeamMember{}, errors.New("project not found")
	}
	if !updated {
		return ProjectTeamMember{}, errors.New("member not found")
	}
	return item, nil
}

func (s *ProjectService) ParseScript(ctx context.Context, userID string, projectID string, scriptURL string, episodeNo int32, title *string, styleCode string) (ParseJob, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return ParseJob{}, errors.New("project_id is required")
	}
	if episodeNo <= 0 {
		return ParseJob{}, errors.New("episode_no must be > 0")
	}
	if title != nil {
		t := strings.TrimSpace(*title)
		if t == "" {
			title = nil
		} else {
			title = &t
		}
	}

	start := time.Now()
	slog.Info(
		"parse script started",
		"user_id", strings.TrimSpace(userID),
		"project_id", projectID,
		"episode_no", episodeNo,
		"style_code", styleCode,
		"has_title", title != nil,
		"script_url", redactURLForLog(scriptURL),
	)

	// 0. Verify project ownership/existence
	_, ok, err := s.repo.GetByIDAndOwner(ctx, userID, projectID)
	if err != nil {
		slog.Error("parse script failed", "stage", "check_project", "project_id", projectID, "err", err, "took_ms", time.Since(start).Milliseconds())
		return ParseJob{}, fmt.Errorf("check project: %w", err)
	}
	if !ok {
		slog.Warn("parse script rejected", "stage", "check_project", "project_id", projectID, "reason", "not_found_or_denied", "took_ms", time.Since(start).Milliseconds())
		return ParseJob{}, errors.New("project not found or permission denied")
	}

	// 1. Ensure episode exists (idempotent by (project_id, episode_no))
	eps, _, episodeOK, err := s.episodeRepo.CreateBatchByProject(ctx, userID, projectID, []int32{episodeNo})
	if err != nil {
		slog.Error("parse script failed", "stage", "ensure_episode", "project_id", projectID, "episode_no", episodeNo, "err", err, "took_ms", time.Since(start).Milliseconds())
		return ParseJob{}, fmt.Errorf("ensure episode: %w", err)
	}
	if !episodeOK || len(eps) == 0 {
		slog.Warn("parse script rejected", "stage", "ensure_episode", "project_id", projectID, "episode_no", episodeNo, "reason", "not_found_or_denied", "took_ms", time.Since(start).Milliseconds())
		return ParseJob{}, errors.New("project not found or permission denied")
	}
	episodeID := eps[0].ID

	// 1.5. Update episode title if provided.
	if title != nil {
		if _, ok, err := s.episodeRepo.UpsertTitleByProjectEpisodeNo(ctx, userID, projectID, episodeNo, title); err != nil {
			slog.Error("parse script failed", "stage", "set_episode_title", "project_id", projectID, "episode_no", episodeNo, "err", err, "took_ms", time.Since(start).Milliseconds())
			return ParseJob{}, fmt.Errorf("set episode title: %w", err)
		} else if !ok {
			slog.Warn("parse script rejected", "stage", "set_episode_title", "project_id", projectID, "episode_no", episodeNo, "reason", "not_found_or_denied", "took_ms", time.Since(start).Milliseconds())
			return ParseJob{}, errors.New("project not found or permission denied")
		}
	}

	// 1. Create Parse Job
	var job ParseJob
	if s.parseJobCreditsCost > 0 {
		job, err = s.repo.CreateParseJobCharged(ctx, userID, projectID, scriptURL, episodeID, styleCode, s.parseJobCreditsCost)
	} else {
		job, err = s.repo.CreateParseJob(ctx, projectID, scriptURL, episodeID, styleCode)
	}
	if err != nil {
		slog.Error("parse script failed", "stage", "create_job", "project_id", projectID, "err", err, "took_ms", time.Since(start).Milliseconds())
		return ParseJob{}, fmt.Errorf("create job: %w", err)
	}
	slog.Info("parse script scheduled", "project_id", projectID, "job_id", job.ID, "took_ms", time.Since(start).Milliseconds())
	return job, nil
}

func (s *ProjectService) ListParseJobs(ctx context.Context, userID string, projectID string, limit *int32, offset *int32) ([]ParseJob, error) {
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

	items, ok, err := s.repo.ListParseJobsByProject(ctx, userID, projectID, limit, offset)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New("project not found")
	}
	return items, nil
}

func (s *ProjectService) CountParseJobs(ctx context.Context, userID string, projectID string) (int64, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return 0, errors.New("project_id is required")
	}
	total, ok, err := s.repo.CountParseJobsByProject(ctx, userID, projectID)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, errors.New("project not found")
	}
	return total, nil
}

func (s *ProjectService) GetParseJobs(ctx context.Context, userID string, projectID string, jobIDs []string) ([]ParseJob, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return nil, errors.New("project_id is required")
	}
	if len(jobIDs) == 0 {
		return nil, errors.New("job_ids are required")
	}
	if len(jobIDs) > 100 {
		return nil, errors.New("too many job_ids (max 100)")
	}
	for i := range jobIDs {
		jobIDs[i] = strings.TrimSpace(jobIDs[i])
		if jobIDs[i] == "" {
			return nil, errors.New("job_id is required")
		}
	}

	items, ok, err := s.repo.ListParseJobsByIDs(ctx, userID, projectID, jobIDs)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New("project not found")
	}
	if len(items) != len(jobIDs) {
		return nil, errors.New("job not found")
	}
	return items, nil
}

func redactURLForLog(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	u.RawQuery = ""
	u.Fragment = ""
	return u.String()
}
