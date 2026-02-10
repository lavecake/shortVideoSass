package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

type Shot struct {
	ID                       string
	SortIndex                int32
	ShotNo                   *int32
	Description              *string
	Cover                    *string
	Status                   string
	Duration                 *float64
	PromptVideo              *string
	PromptVideoPolished      *string
	PromptFirstFrame         *string
	PromptFirstFramePolished *string
	PromptLastFrame          *string
	ImageCount               int64
	VideoCount               int64
	CreatedAt                time.Time
	UpdatedAt                time.Time
}

type ShotRepo interface {
	ListByEpisode(ctx context.Context, requesterUserID string, projectID string, episodeID string, query *string, limit *int32, offset *int32) ([]Shot, bool, bool, error)
	CountByEpisode(ctx context.Context, requesterUserID string, projectID string, episodeID string, query *string) (int64, bool, bool, error)
	CreateByEpisode(ctx context.Context, requesterUserID string, projectID string, episodeID string, description *string, duration *float64, promptVideo, promptFirstFrame, promptLastFrame *string) (Shot, bool, bool, error)
	ReorderByEpisode(ctx context.Context, requesterUserID string, projectID string, episodeID string, shotIDs []string) (projectOK bool, episodeOK bool, err error)
	GetDetail(ctx context.Context, requesterUserID string, projectID string, shotID string) (ShotDetail, bool, bool, error)
	UpdateDescription(ctx context.Context, requesterUserID string, projectID string, shotID string, description *string) (Shot, bool, bool, error)
	UpdateCover(ctx context.Context, requesterUserID string, projectID string, shotID string, cover *string) (Shot, bool, bool, error)
	UpdatePolishedPrompts(ctx context.Context, requesterUserID string, projectID string, shotID string, promptVideoPolished *string, promptFirstFramePolished *string) (Shot, bool, bool, error)
	ListScenes(ctx context.Context, requesterUserID string, projectID string, shotID string, limit *int32, offset *int32) ([]Setting, bool, bool, error)
	ListCharacters(ctx context.Context, requesterUserID string, projectID string, shotID string, limit *int32, offset *int32) ([]Setting, bool, bool, error)
	ListItems(ctx context.Context, requesterUserID string, projectID string, shotID string, limit *int32, offset *int32) ([]Setting, bool, bool, error)
	ReplaceScenes(ctx context.Context, requesterUserID string, projectID string, shotID string, sceneSettingIDs []string) (projectOK bool, shotOK bool, err error)
	ReplaceCharacters(ctx context.Context, requesterUserID string, projectID string, shotID string, characterSettingIDs []string) (projectOK bool, shotOK bool, err error)
	ReplaceItems(ctx context.Context, requesterUserID string, projectID string, shotID string, itemSettingIDs []string) (projectOK bool, shotOK bool, err error)
	Delete(ctx context.Context, requesterUserID string, projectID string, shotID string) (projectOK bool, shotOK bool, deleted bool, err error)
	DeleteByEpisodeID(ctx context.Context, projectID string, episodeID string) error
	InsertRelativeByEpisode(ctx context.Context, requesterUserID string, projectID string, episodeID string, anchorShotID string, position string, description *string) (Shot, bool, bool, error)
	ListVideos(ctx context.Context, requesterUserID string, projectID string, shotID string, limit *int32, offset *int32) ([]ShotVideo, bool, bool, error)
	CountVideos(ctx context.Context, requesterUserID string, projectID string, shotID string) (int64, bool, bool, error)
	ListAdoptedVideosByProject(ctx context.Context, requesterUserID string, projectID string, query *string, limit *int32, offset *int32) ([]AdoptedShotVideo, bool, error)
	CountAdoptedVideosByProject(ctx context.Context, requesterUserID string, projectID string, query *string) (int64, bool, error)
	ListImages(ctx context.Context, requesterUserID string, projectID string, shotID string, limit *int32, offset *int32) ([]ShotImage, bool, bool, error)
	CountImages(ctx context.Context, requesterUserID string, projectID string, shotID string) (int64, bool, bool, error)
	AttachUploadedImageByURL(ctx context.Context, requesterUserID string, projectID string, shotID string, url string) (ShotImage, bool, bool, error)
	ListActiveImageJobsByShotID(ctx context.Context, requesterUserID string, projectID string, shotID string, limit *int32) ([]ShotImageJob, bool, bool, error)
	ListActiveVideoJobsByShotID(ctx context.Context, requesterUserID string, projectID string, shotID string, limit *int32) ([]ShotVideoJob, bool, bool, error)
	ListImagesByJobID(ctx context.Context, requesterUserID string, projectID string, shotID string, jobID string) ([]ShotImage, bool, bool, error)
	CreateImageJob(ctx context.Context, requesterUserID string, projectID string, shotID string, modelID string, promptOriginal string, promptPolished *string, outputCount int32, params json.RawMessage) (ShotImageJob, bool, bool, error)
	CreateImageJobCharged(ctx context.Context, requesterUserID string, projectID string, shotID string, modelID string, promptOriginal string, promptPolished *string, outputCount int32, params json.RawMessage, creditsCost int) (ShotImageJob, bool, bool, error)
	CreateVideoJob(ctx context.Context, requesterUserID string, projectID string, shotID string, mode string, modelID string, durationSeconds *int32, firstFrameImageID *string, lastFrameImageID *string, params json.RawMessage) (ShotVideoJob, bool, bool, bool, bool, error)
	CreateVideoJobCharged(ctx context.Context, requesterUserID string, projectID string, shotID string, mode string, modelID string, durationSeconds *int32, firstFrameImageID *string, lastFrameImageID *string, params json.RawMessage, creditsCost int) (ShotVideoJob, bool, bool, bool, bool, error)
	GetImageJobByID(ctx context.Context, requesterUserID string, projectID string, shotID string, jobID string) (ShotImageJob, bool, bool, bool, error)
	GetVideoJobByID(ctx context.Context, requesterUserID string, projectID string, shotID string, jobID string) (ShotVideoJob, bool, bool, bool, error)
	DeleteImage(ctx context.Context, requesterUserID string, projectID string, shotID string, shotImageID string) (projectOK bool, shotOK bool, imageOK bool, err error)
	DeleteVideo(ctx context.Context, requesterUserID string, projectID string, shotID string, shotVideoID string) (projectOK bool, shotOK bool, videoOK bool, err error)
	AdoptVideo(ctx context.Context, requesterUserID string, projectID string, shotID string, shotVideoID string, cover *string) (ShotVideo, bool, bool, bool, error)
	Create(ctx context.Context, episodeID string, sortIndex int32, shotNo *int32, description *string, duration *float64, promptVideo, promptFirstFrame, promptLastFrame *string) (Shot, error)
}

type ShotService struct {
	repo                ShotRepo
	imageJobCreditsCost int
	videoJobCreditsCost int
}

type ShotCreditsConfig struct {
	ImageJobCreditsCost int
	VideoJobCreditsCost int
}

func NewShotService(repo ShotRepo, credits ShotCreditsConfig) *ShotService {
	return &ShotService{
		repo:                repo,
		imageJobCreditsCost: credits.ImageJobCreditsCost,
		videoJobCreditsCost: credits.VideoJobCreditsCost,
	}
}

type ShotDetail struct {
	Shot       ShotDetailShot
	Scenes     []Setting
	Characters []Setting
	Items      []Setting
}

type ShotDetailShot struct {
	ID                       string
	EpisodeID                string
	SortIndex                int32
	ShotNo                   *int32
	Description              *string
	Cover                    *string
	Status                   string
	Duration                 *float64
	PromptVideo              *string
	PromptVideoPolished      *string
	PromptFirstFrame         *string
	PromptFirstFramePolished *string
	PromptLastFrame          *string
	AdoptedVideoID           *string
	AdoptedVideo             *ShotVideo
	CreatedAt                time.Time
	UpdatedAt                time.Time
}

type ShotVideo struct {
	ID        string
	AssetID   *string
	URL       *string
	JobID     *string
	Status    string
	Error     *string
	CreatedAt time.Time
}

type AdoptedShotVideo struct {
	EpisodeID       string
	EpisodeNo       int32
	ShotID          string
	ShotSortIndex   int32
	ShotNo          *int32
	ShotDescription *string
	Scenes          []Setting
	Characters      []Setting
	Items           []Setting
	Video           ShotVideo
}

type ShotImage struct {
	ID        string
	AssetID   *string
	URL       *string
	Source    string
	JobID     *string
	Status    string
	Error     *string
	CreatedAt time.Time
}

type ShotImageJob struct {
	ID             string
	Status         string
	ModelID        *string
	PromptOriginal string
	PromptPolished *string
	OutputCount    int32
	ErrorMessage   *string
	CreatedAt      time.Time
}

type ShotVideoJob struct {
	ID                string
	Status            string
	Mode              string
	ModelID           *string
	DurationSeconds   *int32
	FirstFrameImageID *string
	LastFrameImageID  *string
	ErrorMessage      *string
	CreatedAt         time.Time
}

func (s *ShotService) ListByEpisode(ctx context.Context, userID string, projectID string, episodeID string, query *string, limit *int32, offset *int32) ([]Shot, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return nil, errors.New("project_id is required")
	}
	episodeID = strings.TrimSpace(episodeID)
	if episodeID == "" {
		return nil, errors.New("episode_id is required")
	}
	if query != nil {
		q := strings.TrimSpace(*query)
		if q == "" {
			query = nil
		} else {
			if len([]rune(q)) > 100 {
				return nil, errors.New("query must be <= 100 characters")
			}
			query = &q
		}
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

	items, projectOK, episodeOK, err := s.repo.ListByEpisode(ctx, userID, projectID, episodeID, query, limit, offset)
	if err != nil {
		return nil, err
	}
	if !projectOK {
		return nil, errors.New("project not found")
	}
	if !episodeOK {
		return nil, errors.New("episode not found")
	}

	for i := range items {
		if items[i].Description != nil {
			d := strings.TrimSpace(*items[i].Description)
			if d == "" {
				items[i].Description = nil
			} else {
				items[i].Description = &d
			}
		}
	}

	return items, nil
}

func (s *ShotService) CountByEpisode(ctx context.Context, userID string, projectID string, episodeID string, query *string) (int64, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return 0, errors.New("project_id is required")
	}
	episodeID = strings.TrimSpace(episodeID)
	if episodeID == "" {
		return 0, errors.New("episode_id is required")
	}
	if query != nil {
		q := strings.TrimSpace(*query)
		if q == "" {
			query = nil
		} else {
			if len([]rune(q)) > 100 {
				return 0, errors.New("query must be <= 100 characters")
			}
			query = &q
		}
	}

	total, projectOK, episodeOK, err := s.repo.CountByEpisode(ctx, userID, projectID, episodeID, query)
	if err != nil {
		return 0, err
	}
	if !projectOK {
		return 0, errors.New("project not found")
	}
	if !episodeOK {
		return 0, errors.New("episode not found")
	}
	return total, nil
}

func (s *ShotService) CreateByEpisode(ctx context.Context, userID string, projectID string, episodeID string, description *string) (Shot, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return Shot{}, errors.New("project_id is required")
	}
	episodeID = strings.TrimSpace(episodeID)
	if episodeID == "" {
		return Shot{}, errors.New("episode_id is required")
	}

	if description != nil {
		d := strings.TrimSpace(*description)
		if d == "" {
			description = nil
		} else {
			description = &d
		}
	}

	out, projectOK, episodeOK, err := s.repo.CreateByEpisode(ctx, userID, projectID, episodeID, description, nil, nil, nil, nil)
	if err != nil {
		return Shot{}, err
	}
	if !projectOK {
		return Shot{}, errors.New("project not found")
	}
	if !episodeOK {
		return Shot{}, errors.New("episode not found")
	}

	if out.Description != nil {
		d := strings.TrimSpace(*out.Description)
		if d == "" {
			out.Description = nil
		} else {
			out.Description = &d
		}
	}
	return out, nil
}

func (s *ShotService) CountVideos(ctx context.Context, userID string, projectID string, shotID string) (int64, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return 0, errors.New("project_id is required")
	}
	shotID = strings.TrimSpace(shotID)
	if shotID == "" {
		return 0, errors.New("shot_id is required")
	}

	total, projectOK, shotOK, err := s.repo.CountVideos(ctx, userID, projectID, shotID)
	if err != nil {
		return 0, err
	}
	if !projectOK {
		return 0, errors.New("project not found")
	}
	if !shotOK {
		return 0, errors.New("shot not found")
	}
	return total, nil
}

func (s *ShotService) CountImages(ctx context.Context, userID string, projectID string, shotID string) (int64, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return 0, errors.New("project_id is required")
	}
	shotID = strings.TrimSpace(shotID)
	if shotID == "" {
		return 0, errors.New("shot_id is required")
	}

	total, projectOK, shotOK, err := s.repo.CountImages(ctx, userID, projectID, shotID)
	if err != nil {
		return 0, err
	}
	if !projectOK {
		return 0, errors.New("project not found")
	}
	if !shotOK {
		return 0, errors.New("shot not found")
	}
	return total, nil
}

func (s *ShotService) CountAdoptedVideosByProject(ctx context.Context, userID string, projectID string, query *string) (int64, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return 0, errors.New("project_id is required")
	}
	if query != nil {
		q := strings.TrimSpace(*query)
		if q == "" {
			query = nil
		} else {
			if len([]rune(q)) > 100 {
				return 0, errors.New("query must be <= 100 characters")
			}
			q = escapeLikePattern(q)
			query = &q
		}
	}

	total, ok, err := s.repo.CountAdoptedVideosByProject(ctx, userID, projectID, query)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, errors.New("project not found")
	}
	return total, nil
}

func (s *ShotService) UpdateDescription(ctx context.Context, userID string, projectID string, shotID string, description *string) (Shot, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return Shot{}, errors.New("project_id is required")
	}
	shotID = strings.TrimSpace(shotID)
	if shotID == "" {
		return Shot{}, errors.New("shot_id is required")
	}

	if description != nil {
		d := strings.TrimSpace(*description)
		if d == "" {
			description = nil
		} else {
			description = &d
		}
	}

	out, projectOK, shotOK, err := s.repo.UpdateDescription(ctx, userID, projectID, shotID, description)
	if err != nil {
		return Shot{}, err
	}
	if !projectOK {
		return Shot{}, errors.New("project not found")
	}
	if !shotOK {
		return Shot{}, errors.New("shot not found")
	}

	if out.Description != nil {
		d := strings.TrimSpace(*out.Description)
		if d == "" {
			out.Description = nil
		} else {
			out.Description = &d
		}
	}
	return out, nil
}

func (s *ShotService) UpdateCover(ctx context.Context, userID string, projectID string, shotID string, cover *string) (Shot, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return Shot{}, errors.New("project_id is required")
	}
	shotID = strings.TrimSpace(shotID)
	if shotID == "" {
		return Shot{}, errors.New("shot_id is required")
	}

	if cover != nil {
		c := strings.TrimSpace(*cover)
		cover = &c
	}

	normalizedCover, err := normalizeOptionalHTTPSURLForField(cover, "cover")
	if err != nil {
		return Shot{}, err
	}
	cover = normalizedCover

	out, projectOK, shotOK, err := s.repo.UpdateCover(ctx, userID, projectID, shotID, cover)
	if err != nil {
		return Shot{}, err
	}
	if !projectOK {
		return Shot{}, errors.New("project not found")
	}
	if !shotOK {
		return Shot{}, errors.New("shot not found")
	}

	if out.Cover != nil {
		c := strings.TrimSpace(*out.Cover)
		if c == "" {
			out.Cover = nil
		} else {
			out.Cover = &c
		}
	}
	return out, nil
}

func (s *ShotService) UpdatePolishedPrompts(ctx context.Context, userID string, projectID string, shotID string, promptVideoPolished *string, promptFirstFramePolished *string) (Shot, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return Shot{}, errors.New("project_id is required")
	}
	shotID = strings.TrimSpace(shotID)
	if shotID == "" {
		return Shot{}, errors.New("shot_id is required")
	}
	if promptVideoPolished == nil && promptFirstFramePolished == nil {
		return Shot{}, errors.New("no fields to update")
	}

	if promptVideoPolished != nil {
		p := strings.TrimSpace(*promptVideoPolished)
		*promptVideoPolished = p
	}
	if promptFirstFramePolished != nil {
		p := strings.TrimSpace(*promptFirstFramePolished)
		*promptFirstFramePolished = p
	}

	out, projectOK, shotOK, err := s.repo.UpdatePolishedPrompts(ctx, userID, projectID, shotID, promptVideoPolished, promptFirstFramePolished)
	if err != nil {
		return Shot{}, err
	}
	if !projectOK {
		return Shot{}, errors.New("project not found")
	}
	if !shotOK {
		return Shot{}, errors.New("shot not found")
	}

	if out.PromptVideoPolished != nil {
		p := strings.TrimSpace(*out.PromptVideoPolished)
		if p == "" {
			out.PromptVideoPolished = nil
		} else {
			out.PromptVideoPolished = &p
		}
	}
	if out.PromptFirstFramePolished != nil {
		p := strings.TrimSpace(*out.PromptFirstFramePolished)
		if p == "" {
			out.PromptFirstFramePolished = nil
		} else {
			out.PromptFirstFramePolished = &p
		}
	}
	return out, nil
}

func (s *ShotService) ReorderByEpisode(ctx context.Context, userID string, projectID string, episodeID string, shotIDs []string) error {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return errors.New("project_id is required")
	}
	episodeID = strings.TrimSpace(episodeID)
	if episodeID == "" {
		return errors.New("episode_id is required")
	}
	if len(shotIDs) == 0 {
		return errors.New("shot_ids are required")
	}

	seen := make(map[string]struct{}, len(shotIDs))
	for i := range shotIDs {
		shotIDs[i] = strings.TrimSpace(shotIDs[i])
		if shotIDs[i] == "" {
			return errors.New("invalid shot_ids")
		}
		if _, ok := seen[shotIDs[i]]; ok {
			return errors.New("duplicate shot_id")
		}
		seen[shotIDs[i]] = struct{}{}
	}

	projectOK, episodeOK, err := s.repo.ReorderByEpisode(ctx, userID, projectID, episodeID, shotIDs)
	if err != nil {
		return err
	}
	if !projectOK {
		return errors.New("project not found")
	}
	if !episodeOK {
		return errors.New("episode not found")
	}
	return nil
}

func (s *ShotService) GetDetail(ctx context.Context, userID string, projectID string, shotID string) (ShotDetail, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return ShotDetail{}, errors.New("project_id is required")
	}
	shotID = strings.TrimSpace(shotID)
	if shotID == "" {
		return ShotDetail{}, errors.New("shot_id is required")
	}

	detail, projectOK, shotOK, err := s.repo.GetDetail(ctx, userID, projectID, shotID)
	if err != nil {
		return ShotDetail{}, err
	}
	if !projectOK {
		return ShotDetail{}, errors.New("project not found")
	}
	if !shotOK {
		return ShotDetail{}, errors.New("shot not found")
	}

	if detail.Shot.Description != nil {
		d := strings.TrimSpace(*detail.Shot.Description)
		if d == "" {
			detail.Shot.Description = nil
		} else {
			detail.Shot.Description = &d
		}
	}

	for i := range detail.Characters {
		detail.Characters[i].Name = strings.TrimSpace(detail.Characters[i].Name)
		if detail.Characters[i].Description != nil {
			d := strings.TrimSpace(*detail.Characters[i].Description)
			if d == "" {
				detail.Characters[i].Description = nil
			} else {
				detail.Characters[i].Description = &d
			}
		}
	}
	for i := range detail.Items {
		detail.Items[i].Name = strings.TrimSpace(detail.Items[i].Name)
		if detail.Items[i].Description != nil {
			d := strings.TrimSpace(*detail.Items[i].Description)
			if d == "" {
				detail.Items[i].Description = nil
			} else {
				detail.Items[i].Description = &d
			}
		}
	}

	return detail, nil
}

func (s *ShotService) ListScenes(ctx context.Context, userID string, projectID string, shotID string, limit *int32, offset *int32) ([]Setting, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return nil, errors.New("project_id is required")
	}
	shotID = strings.TrimSpace(shotID)
	if shotID == "" {
		return nil, errors.New("shot_id is required")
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

	items, projectOK, shotOK, err := s.repo.ListScenes(ctx, userID, projectID, shotID, limit, offset)
	if err != nil {
		return nil, err
	}
	if !projectOK {
		return nil, errors.New("project not found")
	}
	if !shotOK {
		return nil, errors.New("shot not found")
	}

	for i := range items {
		items[i].Name = strings.TrimSpace(items[i].Name)
		if items[i].Description != nil {
			d := strings.TrimSpace(*items[i].Description)
			if d == "" {
				items[i].Description = nil
			} else {
				items[i].Description = &d
			}
		}
	}
	return items, nil
}

func (s *ShotService) ListCharacters(ctx context.Context, userID string, projectID string, shotID string, limit *int32, offset *int32) ([]Setting, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return nil, errors.New("project_id is required")
	}
	shotID = strings.TrimSpace(shotID)
	if shotID == "" {
		return nil, errors.New("shot_id is required")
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

	items, projectOK, shotOK, err := s.repo.ListCharacters(ctx, userID, projectID, shotID, limit, offset)
	if err != nil {
		return nil, err
	}
	if !projectOK {
		return nil, errors.New("project not found")
	}
	if !shotOK {
		return nil, errors.New("shot not found")
	}

	for i := range items {
		items[i].Name = strings.TrimSpace(items[i].Name)
		if items[i].Description != nil {
			d := strings.TrimSpace(*items[i].Description)
			if d == "" {
				items[i].Description = nil
			} else {
				items[i].Description = &d
			}
		}
	}
	return items, nil
}

func (s *ShotService) ListItems(ctx context.Context, userID string, projectID string, shotID string, limit *int32, offset *int32) ([]Setting, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return nil, errors.New("project_id is required")
	}
	shotID = strings.TrimSpace(shotID)
	if shotID == "" {
		return nil, errors.New("shot_id is required")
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

	items, projectOK, shotOK, err := s.repo.ListItems(ctx, userID, projectID, shotID, limit, offset)
	if err != nil {
		return nil, err
	}
	if !projectOK {
		return nil, errors.New("project not found")
	}
	if !shotOK {
		return nil, errors.New("shot not found")
	}

	for i := range items {
		items[i].Name = strings.TrimSpace(items[i].Name)
		if items[i].Description != nil {
			d := strings.TrimSpace(*items[i].Description)
			if d == "" {
				items[i].Description = nil
			} else {
				items[i].Description = &d
			}
		}
	}
	return items, nil
}

func (s *ShotService) ReplaceScenes(ctx context.Context, userID string, projectID string, shotID string, sceneSettingIDs []string) error {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return errors.New("project_id is required")
	}
	shotID = strings.TrimSpace(shotID)
	if shotID == "" {
		return errors.New("shot_id is required")
	}

	seen := make(map[string]struct{}, len(sceneSettingIDs))
	outIDs := make([]string, 0, len(sceneSettingIDs))
	for _, id := range sceneSettingIDs {
		id = strings.TrimSpace(id)
		if id == "" {
			return errors.New("invalid setting_ids")
		}
		if _, ok := seen[id]; ok {
			return errors.New("duplicate setting_id")
		}
		seen[id] = struct{}{}
		outIDs = append(outIDs, id)
	}

	projectOK, shotOK, err := s.repo.ReplaceScenes(ctx, userID, projectID, shotID, outIDs)
	if err != nil {
		return err
	}
	if !projectOK {
		return errors.New("project not found")
	}
	if !shotOK {
		return errors.New("shot not found")
	}
	return nil
}

func (s *ShotService) ReplaceCharacters(ctx context.Context, userID string, projectID string, shotID string, characterSettingIDs []string) error {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return errors.New("project_id is required")
	}
	shotID = strings.TrimSpace(shotID)
	if shotID == "" {
		return errors.New("shot_id is required")
	}

	seen := make(map[string]struct{}, len(characterSettingIDs))
	outIDs := make([]string, 0, len(characterSettingIDs))
	for _, id := range characterSettingIDs {
		id = strings.TrimSpace(id)
		if id == "" {
			return errors.New("invalid setting_ids")
		}
		if _, ok := seen[id]; ok {
			return errors.New("duplicate setting_id")
		}
		seen[id] = struct{}{}
		outIDs = append(outIDs, id)
	}

	projectOK, shotOK, err := s.repo.ReplaceCharacters(ctx, userID, projectID, shotID, outIDs)
	if err != nil {
		return err
	}
	if !projectOK {
		return errors.New("project not found")
	}
	if !shotOK {
		return errors.New("shot not found")
	}
	return nil
}

func (s *ShotService) ReplaceItems(ctx context.Context, userID string, projectID string, shotID string, itemSettingIDs []string) error {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return errors.New("project_id is required")
	}
	shotID = strings.TrimSpace(shotID)
	if shotID == "" {
		return errors.New("shot_id is required")
	}

	seen := make(map[string]struct{}, len(itemSettingIDs))
	outIDs := make([]string, 0, len(itemSettingIDs))
	for _, id := range itemSettingIDs {
		id = strings.TrimSpace(id)
		if id == "" {
			return errors.New("invalid setting_ids")
		}
		if _, ok := seen[id]; ok {
			return errors.New("duplicate setting_id")
		}
		seen[id] = struct{}{}
		outIDs = append(outIDs, id)
	}

	projectOK, shotOK, err := s.repo.ReplaceItems(ctx, userID, projectID, shotID, outIDs)
	if err != nil {
		return err
	}
	if !projectOK {
		return errors.New("project not found")
	}
	if !shotOK {
		return errors.New("shot not found")
	}
	return nil
}

func (s *ShotService) Delete(ctx context.Context, userID string, projectID string, shotID string) error {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return errors.New("project_id is required")
	}
	shotID = strings.TrimSpace(shotID)
	if shotID == "" {
		return errors.New("shot_id is required")
	}

	projectOK, shotOK, deleted, err := s.repo.Delete(ctx, userID, projectID, shotID)
	if err != nil {
		return err
	}
	if !projectOK {
		return errors.New("project not found")
	}
	if !shotOK {
		return errors.New("shot not found")
	}
	if !deleted {
		return errors.New("shot not found")
	}
	return nil
}

func (s *ShotService) InsertRelativeByEpisode(ctx context.Context, userID string, projectID string, episodeID string, anchorShotID string, position string, description *string) (Shot, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return Shot{}, errors.New("project_id is required")
	}
	episodeID = strings.TrimSpace(episodeID)
	if episodeID == "" {
		return Shot{}, errors.New("episode_id is required")
	}
	anchorShotID = strings.TrimSpace(anchorShotID)
	if anchorShotID == "" {
		return Shot{}, errors.New("shot_id is required")
	}

	position = strings.ToLower(strings.TrimSpace(position))
	switch position {
	case "before", "after":
	default:
		return Shot{}, errors.New("invalid position")
	}

	if description != nil {
		d := strings.TrimSpace(*description)
		if d == "" {
			description = nil
		} else {
			description = &d
		}
	}

	item, projectOK, shotOK, err := s.repo.InsertRelativeByEpisode(ctx, userID, projectID, episodeID, anchorShotID, position, description)
	if err != nil {
		return Shot{}, err
	}
	if !projectOK {
		return Shot{}, errors.New("project not found")
	}
	if !shotOK {
		return Shot{}, errors.New("shot not found")
	}

	if item.Description != nil {
		d := strings.TrimSpace(*item.Description)
		if d == "" {
			item.Description = nil
		} else {
			item.Description = &d
		}
	}
	return item, nil
}

func (s *ShotService) ListVideos(ctx context.Context, userID string, projectID string, shotID string, limit *int32, offset *int32) ([]ShotVideo, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return nil, errors.New("project_id is required")
	}
	shotID = strings.TrimSpace(shotID)
	if shotID == "" {
		return nil, errors.New("shot_id is required")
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

	items, projectOK, shotOK, err := s.repo.ListVideos(ctx, userID, projectID, shotID, limit, offset)
	if err != nil {
		return nil, err
	}
	if !projectOK {
		return nil, errors.New("project not found")
	}
	if !shotOK {
		return nil, errors.New("shot not found")
	}
	return items, nil
}

func (s *ShotService) ListActiveVideoJobsByShot(ctx context.Context, userID string, projectID string, shotID string, limit *int32) ([]ShotVideoJob, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return nil, errors.New("project_id is required")
	}
	shotID = strings.TrimSpace(shotID)
	if shotID == "" {
		return nil, errors.New("shot_id is required")
	}
	if limit != nil && *limit > 20 {
		return nil, errors.New("limit must be <= 20")
	}
	if limit != nil && *limit <= 0 {
		return nil, errors.New("limit must be > 0")
	}

	items, projectOK, shotOK, err := s.repo.ListActiveVideoJobsByShotID(ctx, userID, projectID, shotID, limit)
	if err != nil {
		return nil, err
	}
	if !projectOK {
		return nil, errors.New("project not found")
	}
	if !shotOK {
		return nil, errors.New("shot not found")
	}

	for i := range items {
		if items[i].ErrorMessage != nil {
			m := strings.TrimSpace(*items[i].ErrorMessage)
			if m == "" {
				items[i].ErrorMessage = nil
			} else {
				items[i].ErrorMessage = &m
			}
		}
	}

	return items, nil
}

func (s *ShotService) ListAdoptedVideosByProject(ctx context.Context, userID string, projectID string, query *string, limit *int32, offset *int32) ([]AdoptedShotVideo, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return nil, errors.New("project_id is required")
	}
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
	if limit != nil && *limit > 20 {
		return nil, errors.New("limit must be <= 20")
	}
	if limit != nil && *limit <= 0 {
		return nil, errors.New("limit must be > 0")
	}
	if offset != nil && *offset < 0 {
		return nil, errors.New("offset must be >= 0")
	}

	items, projectOK, err := s.repo.ListAdoptedVideosByProject(ctx, userID, projectID, query, limit, offset)
	if err != nil {
		return nil, err
	}
	if !projectOK {
		return nil, errors.New("project not found")
	}
	return items, nil
}

func (s *ShotService) ListImages(ctx context.Context, userID string, projectID string, shotID string, limit *int32, offset *int32) ([]ShotImage, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return nil, errors.New("project_id is required")
	}
	shotID = strings.TrimSpace(shotID)
	if shotID == "" {
		return nil, errors.New("shot_id is required")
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

	items, projectOK, shotOK, err := s.repo.ListImages(ctx, userID, projectID, shotID, limit, offset)
	if err != nil {
		return nil, err
	}
	if !projectOK {
		return nil, errors.New("project not found")
	}
	if !shotOK {
		return nil, errors.New("shot not found")
	}
	return items, nil
}

func (s *ShotService) AttachImageByURL(ctx context.Context, userID string, projectID string, shotID string, url string) (ShotImage, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return ShotImage{}, errors.New("project_id is required")
	}
	shotID = strings.TrimSpace(shotID)
	if shotID == "" {
		return ShotImage{}, errors.New("shot_id is required")
	}
	url = strings.TrimSpace(url)
	if url == "" {
		return ShotImage{}, errors.New("url is required")
	}
	if !(strings.HasPrefix(url, "http://") || strings.HasPrefix(url, "https://")) {
		return ShotImage{}, errors.New("invalid url")
	}

	img, projectOK, shotOK, err := s.repo.AttachUploadedImageByURL(ctx, userID, projectID, shotID, url)
	if err != nil {
		return ShotImage{}, err
	}
	if !projectOK {
		return ShotImage{}, errors.New("project not found")
	}
	if !shotOK {
		return ShotImage{}, errors.New("shot not found")
	}
	return img, nil
}

func (s *ShotService) ListActiveImageJobsByShot(ctx context.Context, userID string, projectID string, shotID string, limit *int32) ([]ShotImageJob, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return nil, errors.New("project_id is required")
	}
	shotID = strings.TrimSpace(shotID)
	if shotID == "" {
		return nil, errors.New("shot_id is required")
	}
	if limit != nil && *limit > 20 {
		return nil, errors.New("limit must be <= 20")
	}
	if limit != nil && *limit <= 0 {
		return nil, errors.New("limit must be > 0")
	}

	items, projectOK, shotOK, err := s.repo.ListActiveImageJobsByShotID(ctx, userID, projectID, shotID, limit)
	if err != nil {
		return nil, err
	}
	if !projectOK {
		return nil, errors.New("project not found")
	}
	if !shotOK {
		return nil, errors.New("shot not found")
	}

	for i := range items {
		items[i].PromptOriginal = strings.TrimSpace(items[i].PromptOriginal)
		if items[i].PromptPolished != nil {
			p := strings.TrimSpace(*items[i].PromptPolished)
			if p == "" {
				items[i].PromptPolished = nil
			} else {
				items[i].PromptPolished = &p
			}
		}
		if items[i].ErrorMessage != nil {
			m := strings.TrimSpace(*items[i].ErrorMessage)
			if m == "" {
				items[i].ErrorMessage = nil
			} else {
				items[i].ErrorMessage = &m
			}
		}
	}

	return items, nil
}

func (s *ShotService) ListImagesByJob(ctx context.Context, userID string, projectID string, shotID string, jobID string) ([]ShotImage, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return nil, errors.New("project_id is required")
	}
	shotID = strings.TrimSpace(shotID)
	if shotID == "" {
		return nil, errors.New("shot_id is required")
	}
	jobID = strings.TrimSpace(jobID)
	if jobID == "" {
		return nil, errors.New("job_id is required")
	}

	items, projectOK, shotOK, err := s.repo.ListImagesByJobID(ctx, userID, projectID, shotID, jobID)
	if err != nil {
		return nil, err
	}
	if !projectOK {
		return nil, errors.New("project not found")
	}
	if !shotOK {
		return nil, errors.New("shot not found")
	}
	return items, nil
}

func (s *ShotService) CreateImageJob(ctx context.Context, userID string, projectID string, shotID string, modelID string, promptOriginal string, promptPolished *string, outputCount *int32, params json.RawMessage) (ShotImageJob, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return ShotImageJob{}, errors.New("project_id is required")
	}
	shotID = strings.TrimSpace(shotID)
	if shotID == "" {
		return ShotImageJob{}, errors.New("shot_id is required")
	}

	modelID = strings.TrimSpace(modelID)
	if modelID == "" {
		return ShotImageJob{}, errors.New("model_id is required")
	}

	promptOriginal = strings.TrimSpace(promptOriginal)
	if promptOriginal == "" {
		return ShotImageJob{}, errors.New("prompt is required")
	}

	if promptPolished != nil {
		p := strings.TrimSpace(*promptPolished)
		if p == "" {
			promptPolished = nil
		} else {
			promptPolished = &p
		}
	}

	oc := int32(1)
	if outputCount != nil {
		oc = *outputCount
	}
	if oc <= 0 {
		return ShotImageJob{}, errors.New("output_count must be > 0")
	}

	var (
		job       ShotImageJob
		projectOK bool
		shotOK    bool
		err       error
	)
	if s.imageJobCreditsCost > 0 {
		job, projectOK, shotOK, err = s.repo.CreateImageJobCharged(ctx, userID, projectID, shotID, modelID, promptOriginal, promptPolished, oc, params, s.imageJobCreditsCost)
	} else {
		job, projectOK, shotOK, err = s.repo.CreateImageJob(ctx, userID, projectID, shotID, modelID, promptOriginal, promptPolished, oc, params)
	}
	if err != nil {
		return ShotImageJob{}, err
	}
	if !projectOK {
		return ShotImageJob{}, errors.New("project not found")
	}
	if !shotOK {
		return ShotImageJob{}, errors.New("shot not found")
	}

	job.PromptOriginal = strings.TrimSpace(job.PromptOriginal)
	if job.PromptPolished != nil {
		p := strings.TrimSpace(*job.PromptPolished)
		if p == "" {
			job.PromptPolished = nil
		} else {
			job.PromptPolished = &p
		}
	}
	if job.ErrorMessage != nil {
		m := strings.TrimSpace(*job.ErrorMessage)
		if m == "" {
			job.ErrorMessage = nil
		} else {
			job.ErrorMessage = &m
		}
	}
	return job, nil
}

func (s *ShotService) CreateVideoJob(ctx context.Context, userID string, projectID string, shotID string, mode string, modelID string, durationSeconds *int32, firstFrameImageID *string, lastFrameImageID *string, params json.RawMessage) (ShotVideoJob, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return ShotVideoJob{}, errors.New("project_id is required")
	}
	shotID = strings.TrimSpace(shotID)
	if shotID == "" {
		return ShotVideoJob{}, errors.New("shot_id is required")
	}

	mode = strings.TrimSpace(mode)
	switch mode {
	case "image_to_video", "first_last_frame", "other":
	default:
		return ShotVideoJob{}, errors.New("invalid mode")
	}

	modelID = strings.TrimSpace(modelID)
	if modelID == "" {
		return ShotVideoJob{}, errors.New("model_id is required")
	}

	if durationSeconds != nil && *durationSeconds <= 0 {
		return ShotVideoJob{}, errors.New("duration_seconds must be > 0")
	}

	if firstFrameImageID != nil {
		v := strings.TrimSpace(*firstFrameImageID)
		if v == "" {
			firstFrameImageID = nil
		} else {
			firstFrameImageID = &v
		}
	}
	if lastFrameImageID != nil {
		v := strings.TrimSpace(*lastFrameImageID)
		if v == "" {
			lastFrameImageID = nil
		} else {
			lastFrameImageID = &v
		}
	}

	switch mode {
	case "image_to_video":
		if firstFrameImageID == nil {
			return ShotVideoJob{}, errors.New("first_frame_image_id is required")
		}
	case "first_last_frame":
		if firstFrameImageID == nil {
			return ShotVideoJob{}, errors.New("first_frame_image_id is required")
		}
		if lastFrameImageID == nil {
			return ShotVideoJob{}, errors.New("last_frame_image_id is required")
		}
	}

	var (
		job       ShotVideoJob
		projectOK bool
		shotOK    bool
		firstOK   bool
		lastOK    bool
		err       error
	)
	if s.videoJobCreditsCost > 0 {
		job, projectOK, shotOK, firstOK, lastOK, err = s.repo.CreateVideoJobCharged(ctx, userID, projectID, shotID, mode, modelID, durationSeconds, firstFrameImageID, lastFrameImageID, params, s.videoJobCreditsCost)
	} else {
		job, projectOK, shotOK, firstOK, lastOK, err = s.repo.CreateVideoJob(ctx, userID, projectID, shotID, mode, modelID, durationSeconds, firstFrameImageID, lastFrameImageID, params)
	}
	if err != nil {
		return ShotVideoJob{}, err
	}
	if !projectOK {
		return ShotVideoJob{}, errors.New("project not found")
	}
	if !shotOK {
		return ShotVideoJob{}, errors.New("shot not found")
	}
	if !firstOK {
		return ShotVideoJob{}, errors.New("first frame image not found")
	}
	if !lastOK {
		return ShotVideoJob{}, errors.New("last frame image not found")
	}
	return job, nil
}

func (s *ShotService) GetImageJob(ctx context.Context, userID string, projectID string, shotID string, jobID string) (ShotImageJob, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return ShotImageJob{}, errors.New("project_id is required")
	}
	shotID = strings.TrimSpace(shotID)
	if shotID == "" {
		return ShotImageJob{}, errors.New("shot_id is required")
	}
	jobID = strings.TrimSpace(jobID)
	if jobID == "" {
		return ShotImageJob{}, errors.New("job_id is required")
	}

	job, projectOK, shotOK, jobOK, err := s.repo.GetImageJobByID(ctx, userID, projectID, shotID, jobID)
	if err != nil {
		return ShotImageJob{}, err
	}
	if !projectOK {
		return ShotImageJob{}, errors.New("project not found")
	}
	if !shotOK {
		return ShotImageJob{}, errors.New("shot not found")
	}
	if !jobOK {
		return ShotImageJob{}, errors.New("shot image job not found")
	}

	job.PromptOriginal = strings.TrimSpace(job.PromptOriginal)
	if job.PromptPolished != nil {
		p := strings.TrimSpace(*job.PromptPolished)
		if p == "" {
			job.PromptPolished = nil
		} else {
			job.PromptPolished = &p
		}
	}
	return job, nil
}

func (s *ShotService) GetVideoJob(ctx context.Context, userID string, projectID string, shotID string, jobID string) (ShotVideoJob, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return ShotVideoJob{}, errors.New("project_id is required")
	}
	shotID = strings.TrimSpace(shotID)
	if shotID == "" {
		return ShotVideoJob{}, errors.New("shot_id is required")
	}
	jobID = strings.TrimSpace(jobID)
	if jobID == "" {
		return ShotVideoJob{}, errors.New("job_id is required")
	}

	job, projectOK, shotOK, jobOK, err := s.repo.GetVideoJobByID(ctx, userID, projectID, shotID, jobID)
	if err != nil {
		return ShotVideoJob{}, err
	}
	if !projectOK {
		return ShotVideoJob{}, errors.New("project not found")
	}
	if !shotOK {
		return ShotVideoJob{}, errors.New("shot not found")
	}
	if !jobOK {
		return ShotVideoJob{}, errors.New("shot video job not found")
	}
	if job.ErrorMessage != nil {
		m := strings.TrimSpace(*job.ErrorMessage)
		if m == "" {
			job.ErrorMessage = nil
		} else {
			job.ErrorMessage = &m
		}
	}
	return job, nil
}

func (s *ShotService) DeleteImage(ctx context.Context, userID string, projectID string, shotID string, shotImageID string) error {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return errors.New("project_id is required")
	}
	shotID = strings.TrimSpace(shotID)
	if shotID == "" {
		return errors.New("shot_id is required")
	}
	shotImageID = strings.TrimSpace(shotImageID)
	if shotImageID == "" {
		return errors.New("shot_image_id is required")
	}

	projectOK, shotOK, imageOK, err := s.repo.DeleteImage(ctx, userID, projectID, shotID, shotImageID)
	if err != nil {
		return err
	}
	if !projectOK {
		return errors.New("project not found")
	}
	if !shotOK {
		return errors.New("shot not found")
	}
	if !imageOK {
		return errors.New("shot image not found")
	}
	return nil
}

func (s *ShotService) DeleteVideo(ctx context.Context, userID string, projectID string, shotID string, shotVideoID string) error {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return errors.New("project_id is required")
	}
	shotID = strings.TrimSpace(shotID)
	if shotID == "" {
		return errors.New("shot_id is required")
	}
	shotVideoID = strings.TrimSpace(shotVideoID)
	if shotVideoID == "" {
		return errors.New("shot_video_id is required")
	}

	projectOK, shotOK, videoOK, err := s.repo.DeleteVideo(ctx, userID, projectID, shotID, shotVideoID)
	if err != nil {
		return err
	}
	if !projectOK {
		return errors.New("project not found")
	}
	if !shotOK {
		return errors.New("shot not found")
	}
	if !videoOK {
		return errors.New("shot video not found")
	}
	return nil
}

func (s *ShotService) AdoptVideo(ctx context.Context, userID string, projectID string, shotID string, shotVideoID string, cover *string) (ShotVideo, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return ShotVideo{}, errors.New("project_id is required")
	}
	shotID = strings.TrimSpace(shotID)
	if shotID == "" {
		return ShotVideo{}, errors.New("shot_id is required")
	}
	shotVideoID = strings.TrimSpace(shotVideoID)
	if shotVideoID == "" {
		return ShotVideo{}, errors.New("shot_video_id is required")
	}

	if cover != nil {
		c := strings.TrimSpace(*cover)
		cover = &c
	}

	video, projectOK, shotOK, videoOK, err := s.repo.AdoptVideo(ctx, userID, projectID, shotID, shotVideoID, cover)
	if err != nil {
		return ShotVideo{}, err
	}
	if !projectOK {
		return ShotVideo{}, errors.New("project not found")
	}
	if !shotOK {
		return ShotVideo{}, errors.New("shot not found")
	}
	if !videoOK {
		return ShotVideo{}, errors.New("shot video not found")
	}
	return video, nil
}
