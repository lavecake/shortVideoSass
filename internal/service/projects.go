package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"inspoflow/internal/pkg/ai"
)

type Project struct {
	ID           string
	Name         string
	AspectRatio  string
	StyleCode    string
	CoverURL     *string
	ScriptStatus string
	CreatedAt    time.Time
	UpdatedAt    time.Time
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
	ID        string
	ProjectID string
	ScriptURL string
	EpisodeID string
	StyleCode string
	Status    string
	CreatedAt time.Time
}

type ProjectRepo interface {
	ListByOwner(ctx context.Context, ownerUserID string, query *string, limit *int32, offset *int32) ([]Project, error)
	Create(ctx context.Context, ownerUserID string, name string, aspectRatio string, styleCode string, coverURL *string) (Project, error)
	GetByIDAndOwner(ctx context.Context, ownerUserID string, projectID string) (Project, bool, error)
	Update(ctx context.Context, ownerUserID string, projectID string, name *string, aspectRatio *string, styleCode *string, coverURL *string) (Project, bool, error)
	// UpdateScriptStatus updates the script analysis status of a project.
	UpdateScriptStatus(ctx context.Context, ownerUserID string, projectID string, status string) error
	SoftDelete(ctx context.Context, ownerUserID string, projectID string) (bool, error)
	ListTeamMembers(ctx context.Context, requesterUserID string, projectID string) ([]ProjectTeamMember, bool, error)
	AddTeamMember(ctx context.Context, requesterUserID string, projectID string, name string, phoneE164 string, remark *string) (ProjectTeamMember, bool, error)
	UpdateTeamMember(ctx context.Context, requesterUserID string, projectID string, memberUserID string, name *string, remark *string) (ProjectTeamMember, bool, bool, error)
	DeleteTeamMember(ctx context.Context, requesterUserID string, projectID string, memberUserID string) (bool, bool, error)

	CreateParseJob(ctx context.Context, projectID, scriptURL string, episodeID string, styleCode string) (ParseJob, error)
	GetQueuedParseJobs(ctx context.Context, limit int) ([]ParseJob, error)
	UpdateParseJobStatus(ctx context.Context, jobID string, status string, errMsg *string) error
	GetParseJob(ctx context.Context, jobID string) (ParseJob, bool, error)
	GetProjectOwnerID(ctx context.Context, projectID string) (string, error)
}

type ProjectService struct {
	repo        ProjectRepo
	settingRepo SettingRepo
	episodeRepo EpisodeRepo
	shotRepo    ShotRepo
	ai          *ai.Client
}

func NewProjectService(repo ProjectRepo, settingRepo SettingRepo, episodeRepo EpisodeRepo, shotRepo ShotRepo, aiClient *ai.Client) *ProjectService {
	return &ProjectService{
		repo:        repo,
		settingRepo: settingRepo,
		episodeRepo: episodeRepo,
		shotRepo:    shotRepo,
		ai:          aiClient,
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

func escapeLikePattern(s string) string {
	// Escape characters that have special meaning in LIKE/ILIKE patterns.
	// We use `ESCAPE '\'` in SQL, so a single backslash escapes `%` and `_`.
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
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

func (s *ProjectService) ParseScript(ctx context.Context, userID string, projectID string, scriptURL string, episodeID string, styleCode string) error {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return errors.New("project_id is required")
	}
	if episodeID == "" {
		return errors.New("episode_id is required")
	}

	start := time.Now()
	slog.Info(
		"parse script started",
		"user_id", strings.TrimSpace(userID),
		"project_id", projectID,
		"episode_id", episodeID,
		"style_code", styleCode,
		"script_url", redactURLForLog(scriptURL),
	)

	// 0. Verify project ownership/existence
	_, ok, err := s.repo.GetByIDAndOwner(ctx, userID, projectID)
	if err != nil {
		slog.Error("parse script failed", "stage", "check_project", "project_id", projectID, "err", err, "took_ms", time.Since(start).Milliseconds())
		return fmt.Errorf("check project: %w", err)
	}
	if !ok {
		slog.Warn("parse script rejected", "stage", "check_project", "project_id", projectID, "reason", "not_found_or_denied", "took_ms", time.Since(start).Milliseconds())
		return errors.New("project not found or permission denied")
	}

	// 1. Create Parse Job
	_, err = s.repo.CreateParseJob(ctx, projectID, scriptURL, episodeID, styleCode)
	if err != nil {
		slog.Error("parse script failed", "stage", "create_job", "project_id", projectID, "err", err, "took_ms", time.Since(start).Milliseconds())
		return fmt.Errorf("create job: %w", err)
	}
	slog.Info("parse script scheduled", "project_id", projectID, "job_id", "TODO", "took_ms", time.Since(start).Milliseconds())
	return nil
}

func (s *ProjectService) processParseResult(ctx context.Context, userID string, projectID string, episodeID string, resp *ai.ProcessResponse) error {
	start := time.Now()

	// 2. Save Entities (Settings)
	entityIDMap := make(map[string]string)
	for key, ent := range resp.Entities {
		var settingType string
		switch strings.ToLower(ent.Type) {
		case "character":
			settingType = "character"
		case "scene":
			settingType = "scene"
		case "prop", "item":
			settingType = "item"
		default:
			continue
		}

		var prompt *string
		if resp.Prompts != nil {
			if p, ok := resp.Prompts.Entities[key]; ok {
				if len(p.AssetPrompts) > 0 {
					first := p.AssetPrompts[0]
					if first != "" {
						prompt = &first
					}
				}
			}
		}

		sEnt, err := s.settingRepo.Upsert(ctx, projectID, settingType, ent.Name, &ent.Brief, prompt)
		if err != nil {
			_ = s.repo.UpdateScriptStatus(ctx, userID, projectID, "failed")
			slog.Error("parse script failed", "stage", "save_entity", "project_id", projectID, "entity_name", ent.Name, "err", err, "took_ms", time.Since(start).Milliseconds())
			return fmt.Errorf("save entity %s: %w", ent.Name, err)
		}
		entityIDMap[key] = sEnt.ID
	}

	// 3. Upsert Episode
	if err := s.episodeRepo.EnsureCreated(ctx, projectID, episodeID); err != nil {
		slog.Error("parse script failed", "stage", "ensure_episode", "project_id", projectID, "episode_id", episodeID, "err", err)
		return fmt.Errorf("ensure episode: %w", err)
	}

	// 4. Delete existing shots for this episode
	if err := s.shotRepo.DeleteByEpisodeID(ctx, projectID, episodeID); err != nil {
		slog.Error("parse script failed", "stage", "delete_shots", "project_id", projectID, "episode_id", episodeID, "err", err)
		return fmt.Errorf("delete shots: %w", err)
	}

	// 5. Create Shots
	for _, shot := range resp.Shots {
		var promptVideo, promptFirstFrame, promptLastFrame *string
		var duration *float64

		if resp.Prompts != nil && resp.Prompts.Shots != nil {
			if p, ok := resp.Prompts.Shots[shot.ID]; ok {
				if p.VideoPrompt != "" {
					promptVideo = &p.VideoPrompt
				}
				if p.FirstFrame != "" {
					promptFirstFrame = &p.FirstFrame
				}
				if p.LastFrame != "" {
					promptLastFrame = &p.LastFrame
				}
				d := p.Duration
				duration = &d
			}
		}

		if duration == nil {
			d := shot.Duration
			duration = &d
		}

		desc := shot.VisualDescription
		if shot.Dialogue != "" {
			desc += "\n\nDialogue: " + shot.Dialogue
		}

		// Use s.shotRepo.Create (Line 58 in service/shots.go)
		created, err := s.shotRepo.Create(ctx, episodeID, int32(shot.Sequence), nil, &desc, duration, promptVideo, promptFirstFrame, promptLastFrame)
		if err != nil {
			_ = s.repo.UpdateScriptStatus(ctx, userID, projectID, "failed")
			slog.Error("parse script failed", "stage", "create_shot", "project_id", projectID, "episode_id", episodeID, "shot_id", shot.ID, "err", err, "took_ms", time.Since(start).Milliseconds())
			return fmt.Errorf("create shot %s: %w", shot.ID, err)
		}

		// Link Entities
		var sceneIDs []string
		var charIDs []string
		var itemIDs []string

		for _, ref := range shot.EntityRefs {
			if dbID, ok := entityIDMap[ref]; ok {
				if ent, ok := resp.Entities[ref]; ok {
					switch strings.ToLower(ent.Type) {
					case "character":
						charIDs = append(charIDs, dbID)
					case "scene":
						sceneIDs = append(sceneIDs, dbID)
					case "prop", "item":
						itemIDs = append(itemIDs, dbID)
					}
				}
			}
		}

		if len(sceneIDs) > 0 {
			_, _, _ = s.shotRepo.ReplaceScenes(ctx, userID, projectID, created.ID, sceneIDs)
		}
		if len(charIDs) > 0 {
			_, _, _ = s.shotRepo.ReplaceCharacters(ctx, userID, projectID, created.ID, charIDs)
		}
		if len(itemIDs) > 0 {
			_, _, _ = s.shotRepo.ReplaceItems(ctx, userID, projectID, created.ID, itemIDs)
		}
	}

	slog.Info("parse script callback processed", "project_id", projectID, "episode_id", episodeID, "shots_count", len(resp.Shots), "took_ms", time.Since(start).Milliseconds())
	return nil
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

func (s *ProjectService) ProcessPendingParseJobs(ctx context.Context, callbackBaseURL string) error {
	jobs, err := s.repo.GetQueuedParseJobs(ctx, 10) // batch size 10
	if err != nil {
		return err
	}
	if len(jobs) == 0 {
		return nil
	}

	for _, job := range jobs {
		// Update to running
		if err := s.repo.UpdateParseJobStatus(ctx, job.ID, "running", nil); err != nil {
			slog.Error("failed to update job status running", "job_id", job.ID, "err", err)
			continue
		}

		// Call AI
		req := ai.ProcessAsyncRequest{
			Text:              job.ScriptURL,
			EpisodeTitle:      job.EpisodeID, // Use EpisodeID as title/identifier
			Genre:             job.StyleCode,
			ShotStyle:         "faithful",
			LLMProvider:       "openrouter",
			ThinkingLevel:     "minimal",
			IncludePrompts:    true,
			IncludeViewerJSON: false,
			TaskID:            job.ID,
			CallbackURL:       callbackBaseURL + "/api/v1/projects/parse/callback",
		}
		if req.Genre == "" {
			req.Genre = "anime"
		}

		if err := s.ai.ProcessScriptAsync(ctx, req); err != nil {
			msg := err.Error()
			_ = s.repo.UpdateParseJobStatus(ctx, job.ID, "failed", &msg)
			slog.Error("failed to call ai async", "job_id", job.ID, "err", err)
			continue
		}
	}
	return nil
}

func (s *ProjectService) HandleParseCallback(ctx context.Context, taskID string, status string, errMsg string, result *ai.ProcessResponse) error {
	job, ok, err := s.repo.GetParseJob(ctx, taskID)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("job not found: %s", taskID)
	}

	if status != "completed" && status != "succeeded" {
		msg := errMsg
		if msg == "" {
			msg = fmt.Sprintf("ai reported status: %s", status)
		}
		// Mark failed.
		return s.repo.UpdateParseJobStatus(ctx, taskID, "failed", &msg)
	}

	// Process result
	ownerID, err := s.repo.GetProjectOwnerID(ctx, job.ProjectID)
	if err != nil {
		msg := fmt.Sprintf("failed to get project owner: %v", err)
		_ = s.repo.UpdateParseJobStatus(ctx, taskID, "failed", &msg)
		return err
	}

	// We must parse the result even if result is nil?
	// If status succeeded, result should be present.
	if result == nil {
		msg := "succeeded but result is nil"
		_ = s.repo.UpdateParseJobStatus(ctx, taskID, "failed", &msg)
		return errors.New(msg)
	}

	if err := s.processParseResult(ctx, ownerID, job.ProjectID, job.EpisodeID, result); err != nil {
		msg := err.Error()
		return s.repo.UpdateParseJobStatus(ctx, taskID, "failed", &msg)
	}

	return s.repo.UpdateParseJobStatus(ctx, taskID, "succeeded", nil)
}
