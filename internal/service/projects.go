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

func (s *ProjectService) ParseScript(ctx context.Context, userID string, projectID string, scriptURL string, episodeNo int32, styleCode string) error {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return errors.New("project_id is required")
	}
	if episodeNo <= 0 {
		return errors.New("episode_no must be > 0")
	}

	start := time.Now()
	slog.Info(
		"parse script started",
		"user_id", strings.TrimSpace(userID),
		"project_id", projectID,
		"episode_no", episodeNo,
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

	// 1. Call AI Service
	aiStyle := styleCode
	if aiStyle == "" {
		aiStyle = "anime"
	}
	resp, err := s.ai.ProcessScriptFromURL(ctx, scriptURL, aiStyle)
	if err != nil {
		_ = s.repo.UpdateScriptStatus(ctx, userID, projectID, "failed")
		slog.Error("parse script failed", "stage", "ai_process", "project_id", projectID, "err", err, "took_ms", time.Since(start).Milliseconds())
		return fmt.Errorf("ai process: %w", err)
	}

	// 2. Save Entities (Settings)
	// Map from AI Entity ID (e.g. CHAR_001) to Database UUID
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
			// Skip unknown types or map to item?
			continue
		}

		// Use the AI name as the unique key for upsert (ProjectID + Type + Name)
		// Assuming ent.Name is populated.

		// Prompt?
		var prompt *string
		if resp.Prompts != nil {
			if p, ok := resp.Prompts.Entities[key]; ok {
				// Construct a prompt string from asset prompts + identity
				// User Request: generation_prompt field only saves the first data of the asset_prompts list.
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

	// 3. Create Episode
	// We assume EpisodeNo is passed from request
	ep, err := s.episodeRepo.Create(ctx, projectID, episodeNo, nil)
	if err != nil {
		// If duplicate episode no, maybe fetch existing?
		// For MVP, if it fails, we might error out or we should perhaps List and Get.
		// Since simple Create might fail on unique constraint.
		// For now, let's assume clean slate or we can ignore unique error if we find it.
		// Better: List matching episode or handle error.
		// Let's defer to a simple implementation: try create, if error, list and pick first.

		// Attempt to list to see if it exists
		existing, ok, listErr := s.episodeRepo.ListByProject(ctx, userID, projectID, nil, nil)
		if listErr == nil && ok && len(existing) > 0 {
			// Use the first one or find episode matching No
			found := false
			for _, e := range existing {
				if e.EpisodeNo == episodeNo {
					ep = e
					found = true
					break
				}
			}
			if !found {
				// Should have been created? return original error
				_ = s.repo.UpdateScriptStatus(ctx, userID, projectID, "failed")
				slog.Error("parse script failed", "stage", "create_episode", "project_id", projectID, "episode_no", episodeNo, "err", err, "took_ms", time.Since(start).Milliseconds())
				return fmt.Errorf("create episode: %w", err)
			}
		} else {
			_ = s.repo.UpdateScriptStatus(ctx, userID, projectID, "failed")
			slog.Error("parse script failed", "stage", "create_episode", "project_id", projectID, "episode_no", episodeNo, "err", err, "took_ms", time.Since(start).Milliseconds())
			return fmt.Errorf("create episode: %w", err)
		}
	}

	// 4. Save Shots
	// 4.1. Clean up existing shots for this episode to avoid collision on re-parse
	if err := s.shotRepo.DeleteByEpisodeID(ctx, ep.ID); err != nil {
		_ = s.repo.UpdateScriptStatus(ctx, userID, projectID, "failed")
		slog.Error("parse script failed", "stage", "cleanup_shots", "project_id", projectID, "episode_id", ep.ID, "err", err, "took_ms", time.Since(start).Milliseconds())
		return fmt.Errorf("cleanup shots: %w", err)
	}

	// Loop through shots
	for _, shot := range resp.Shots {
		sceneSettingIDs := make([]string, 0, 2)
		characterSettingIDs := make([]string, 0, 2)
		itemSettingIDs := make([]string, 0, 2)

		// Find entity refs
		for _, refKey := range shot.EntityRefs {
			if dbID, ok := entityIDMap[refKey]; ok {
				if ent, ok := resp.Entities[refKey]; ok {
					switch strings.ToLower(ent.Type) {
					case "scene":
						sceneSettingIDs = append(sceneSettingIDs, dbID)
					case "character":
						characterSettingIDs = append(characterSettingIDs, dbID)
					case "prop", "item":
						itemSettingIDs = append(itemSettingIDs, dbID)
					}
				}
			}
		}

		// Look up prompts if available
		var duration *float64
		var promptVideo, promptFirstFrame, promptLastFrame *string

		if resp.Prompts != nil && resp.Prompts.Shots != nil {
			if p, ok := resp.Prompts.Shots[shot.ID]; ok {
				d := p.Duration
				duration = &d

				if p.VideoPrompt != "" {
					promptVideo = &p.VideoPrompt
				}
				if p.FirstFrame != "" {
					promptFirstFrame = &p.FirstFrame
				}
				if p.LastFrame != "" {
					promptLastFrame = &p.LastFrame
				}
			} else {
				// Fallback: use duration from shot if available (ParseScript response also has duration in shot object)
				d := shot.Duration
				duration = &d
			}
		} else {
			// Fallback: use duration from shot
			d := shot.Duration
			duration = &d
		}

		desc := shot.VisualDescription
		if shot.Dialogue != "" {
			desc += "\n\nDialogue: " + shot.Dialogue
		}

		created, err := s.shotRepo.Create(ctx, ep.ID, int32(shot.Sequence), nil, &desc, duration, promptVideo, promptFirstFrame, promptLastFrame)
		if err != nil {
			_ = s.repo.UpdateScriptStatus(ctx, userID, projectID, "failed")
			slog.Error("parse script failed", "stage", "create_shot", "project_id", projectID, "episode_id", ep.ID, "shot_seq", shot.Sequence, "err", err, "took_ms", time.Since(start).Milliseconds())
			return fmt.Errorf("create shot %d: %w", shot.Sequence, err)
		}

		// Attach scenes (0..n) for this shot.
		if _, _, err := s.shotRepo.ReplaceScenes(ctx, userID, projectID, created.ID, sceneSettingIDs); err != nil {
			_ = s.repo.UpdateScriptStatus(ctx, userID, projectID, "failed")
			slog.Error("parse script failed", "stage", "attach_shot_scenes", "project_id", projectID, "episode_id", ep.ID, "shot_id", created.ID, "err", err, "took_ms", time.Since(start).Milliseconds())
			return fmt.Errorf("attach shot scenes %d: %w", shot.Sequence, err)
		}

		// Attach characters (0..n) for this shot.
		if _, _, err := s.shotRepo.ReplaceCharacters(ctx, userID, projectID, created.ID, characterSettingIDs); err != nil {
			_ = s.repo.UpdateScriptStatus(ctx, userID, projectID, "failed")
			slog.Error("parse script failed", "stage", "attach_shot_characters", "project_id", projectID, "episode_id", ep.ID, "shot_id", created.ID, "err", err, "took_ms", time.Since(start).Milliseconds())
			return fmt.Errorf("attach shot characters %d: %w", shot.Sequence, err)
		}

		// Attach items (0..n) for this shot.
		if _, _, err := s.shotRepo.ReplaceItems(ctx, userID, projectID, created.ID, itemSettingIDs); err != nil {
			_ = s.repo.UpdateScriptStatus(ctx, userID, projectID, "failed")
			slog.Error("parse script failed", "stage", "attach_shot_items", "project_id", projectID, "episode_id", ep.ID, "shot_id", created.ID, "err", err, "took_ms", time.Since(start).Milliseconds())
			return fmt.Errorf("attach shot items %d: %w", shot.Sequence, err)
		}
	}

	if err := s.repo.UpdateScriptStatus(ctx, userID, projectID, "parsed"); err != nil {
		// Just log error? MVP: return error but the parsing effectively succeeded.
		slog.Error("parse script status update failed", "project_id", projectID, "err", err, "took_ms", time.Since(start).Milliseconds())
		return fmt.Errorf("update status: %w", err)
	}

	slog.Info(
		"parse script done",
		"project_id", projectID,
		"episode_id", ep.ID,
		"entities", len(resp.Entities),
		"shots", len(resp.Shots),
		"took_ms", time.Since(start).Milliseconds(),
	)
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
