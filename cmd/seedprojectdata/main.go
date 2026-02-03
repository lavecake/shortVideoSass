package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"inspoflow/internal/config"
	"inspoflow/internal/db"
	"inspoflow/internal/service"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type assetSpec struct {
	StorageKey string
	URL        string
	Kind       string
	Source     string
}

type settingSeed struct {
	Key              string
	Type             string
	Name             string
	Description      string
	GenerationPrompt string
	Image            *assetSpec
}

type shotImageSeed struct {
	Asset assetSpec
}

type shotVideoSeed struct {
	Asset assetSpec
	Adopt bool
}

type shotSeed struct {
	SortIndex     int32
	ShotNo        *int32
	Description   string
	Status        string
	SceneKey      string
	CharacterKeys []string
	ItemKeys      []string
	Images        []shotImageSeed
	Video         *shotVideoSeed
}

type episodeSeed struct {
	EpisodeNo int32
	Title     string
	Shots     []shotSeed
}

type seedCounts struct {
	Settings     int
	SettingImgs  int
	Episodes     int
	Shots        int
	ShotImages   int
	ShotVideos   int
	ShotAdopting int
}

func main() {
	var (
		phone       string
		databaseURL string
	)

	flag.StringVar(&phone, "phone", "13800138000", "Target user's phone number (E.164 or 11-digit CN mobile)")
	flag.StringVar(&databaseURL, "database-url", "", "Override DATABASE_URL (otherwise loads from env/.env)")
	flag.Parse()

	normalizedPhone := service.NormalizeCNPhone(phone)
	if strings.TrimSpace(normalizedPhone) == "" {
		fatalf("phone is required")
	}

	cfg := config.FromEnv()
	if strings.TrimSpace(databaseURL) != "" {
		cfg.DatabaseURL = databaseURL
	}
	if strings.TrimSpace(cfg.DatabaseURL) == "" {
		fatalf("DATABASE_URL is empty")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	pool, closePool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		fatalf("open db: %v", err)
	}
	defer closePool()

	tx, err := pool.Begin(ctx)
	if err != nil {
		fatalf("begin tx: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	userID, err := ensureUser(ctx, tx, normalizedPhone)
	if err != nil {
		fatalf("ensure user %s: %v", normalizedPhone, err)
	}

	projectID, projectName, ok, err := firstProject(ctx, tx, userID)
	if err != nil {
		fatalf("find project: %v", err)
	}
	if !ok {
		fatalf("no project found for user %s (owner)", normalizedPhone)
	}

	fmt.Printf("Target user: %s (%s)\n", normalizedPhone, userID)
	fmt.Printf("Target project: %s (%s)\n", projectName, projectID)

	counts, err := seedProject(ctx, tx, userID, projectID)
	if err != nil {
		fatalf("seed project: %v", err)
	}

	if err := tx.Commit(ctx); err != nil {
		fatalf("commit: %v", err)
	}

	fmt.Printf("Seed complete: settings=%d (images=%d), episodes=%d, shots=%d, shot_images=%d, shot_videos=%d (adopted=%d)\n",
		counts.Settings, counts.SettingImgs, counts.Episodes, counts.Shots, counts.ShotImages, counts.ShotVideos, counts.ShotAdopting)
}

func ensureUser(ctx context.Context, tx pgx.Tx, phone string) (string, error) {
	const q = `
INSERT INTO users (phone_e164)
VALUES ($1)
ON CONFLICT (phone_e164) DO UPDATE SET phone_e164 = EXCLUDED.phone_e164
RETURNING id::text
`
	var id string
	if err := tx.QueryRow(ctx, q, phone).Scan(&id); err != nil {
		return "", err
	}
	return id, nil
}

func firstProject(ctx context.Context, tx pgx.Tx, userID string) (id string, name string, ok bool, err error) {
	const q = `
SELECT id::text, name
FROM projects
WHERE owner_user_id = $1::uuid
  AND deleted_at IS NULL
ORDER BY created_at ASC
LIMIT 1
`
	if err = tx.QueryRow(ctx, q, userID).Scan(&id, &name); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", false, nil
		}
		return "", "", false, err
	}
	return id, name, true, nil
}

func seedProject(ctx context.Context, tx pgx.Tx, userID, projectID string) (seedCounts, error) {
	settingIDs := make(map[string]string)
	var counts seedCounts

	for _, s := range seedSettings {
		settingID, err := ensureSetting(ctx, tx, projectID, s)
		if err != nil {
			return counts, fmt.Errorf("insert setting %s: %w", s.Key, err)
		}
		settingIDs[s.Key] = settingID
		counts.Settings++

		if s.Image != nil {
			assetID, err := upsertAsset(ctx, tx, userID, *s.Image)
			if err != nil {
				return counts, fmt.Errorf("upsert setting asset %s: %w", s.Image.StorageKey, err)
			}
			if _, err := ensureSettingImage(ctx, tx, settingID, assetID, s.Image.Source, true); err != nil {
				return counts, fmt.Errorf("attach image to setting %s: %w", s.Key, err)
			}
			counts.SettingImgs++
		}
	}

	for _, ep := range seedEpisodes {
		episodeID, err := ensureEpisode(ctx, tx, projectID, ep)
		if err != nil {
			return counts, fmt.Errorf("insert episode %d: %w", ep.EpisodeNo, err)
		}
		counts.Episodes++

		for _, shot := range ep.Shots {
			var sceneID *string
			if shot.SceneKey != "" {
				id, ok := settingIDs[shot.SceneKey]
				if !ok {
					return counts, fmt.Errorf("scene key %s not found", shot.SceneKey)
				}
				sceneID = &id
			}
			shotID, err := ensureShot(ctx, tx, episodeID, shot)
			if err != nil {
				return counts, fmt.Errorf("insert shot %d/%d: %w", ep.EpisodeNo, shot.SortIndex, err)
			}
			counts.Shots++
			if err := replaceShotScenes(ctx, tx, shotID, sceneID); err != nil {
				return counts, fmt.Errorf("replace shot scenes %d/%d: %w", ep.EpisodeNo, shot.SortIndex, err)
			}

			for _, key := range shot.CharacterKeys {
				settingID, ok := settingIDs[key]
				if !ok {
					return counts, fmt.Errorf("character key %s not found", key)
				}
				if err := ensureShotCharacter(ctx, tx, shotID, settingID); err != nil {
					return counts, fmt.Errorf("link character %s: %w", key, err)
				}
			}
			for _, key := range shot.ItemKeys {
				settingID, ok := settingIDs[key]
				if !ok {
					return counts, fmt.Errorf("item key %s not found", key)
				}
				if err := ensureShotItem(ctx, tx, shotID, settingID); err != nil {
					return counts, fmt.Errorf("link item %s: %w", key, err)
				}
			}

			for _, img := range shot.Images {
				assetID, err := upsertAsset(ctx, tx, userID, img.Asset)
				if err != nil {
					return counts, fmt.Errorf("upsert shot image asset %s: %w", img.Asset.StorageKey, err)
				}
				if _, err := ensureShotImage(ctx, tx, shotID, assetID, img.Asset.Source); err != nil {
					return counts, fmt.Errorf("attach shot image %s: %w", img.Asset.StorageKey, err)
				}
				counts.ShotImages++
			}

			if shot.Video != nil {
				assetID, err := upsertAsset(ctx, tx, userID, shot.Video.Asset)
				if err != nil {
					return counts, fmt.Errorf("upsert shot video asset %s: %w", shot.Video.Asset.StorageKey, err)
				}
				videoID, err := ensureShotVideo(ctx, tx, shotID, assetID)
				if err != nil {
					return counts, fmt.Errorf("attach shot video %s: %w", shot.Video.Asset.StorageKey, err)
				}
				counts.ShotVideos++
				if shot.Video.Adopt {
					if err := adoptVideo(ctx, tx, shotID, videoID); err != nil {
						return counts, fmt.Errorf("adopt shot video %s: %w", shot.Video.Asset.StorageKey, err)
					}
					counts.ShotAdopting++
				}
			}
		}
	}

	return counts, nil
}

func ensureSetting(ctx context.Context, tx pgx.Tx, projectID string, seed settingSeed) (string, error) {
	name := strings.TrimSpace(seed.Name)
	description := strings.TrimSpace(seed.Description)
	prompt := strings.TrimSpace(seed.GenerationPrompt)

	const qSelect = `
SELECT id::text
FROM settings
WHERE project_id = $1::uuid
  AND type = $2::setting_type
  AND name = $3
  AND deleted_at IS NULL
`
	var id string
	err := tx.QueryRow(ctx, qSelect, projectID, seed.Type, name).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}

	const qInsert = `
INSERT INTO settings (project_id, type, name, description, origin, generation_prompt)
VALUES ($1::uuid, $2::setting_type, $3, nullif($4, ''), 'manual'::setting_origin, nullif($5, ''))
RETURNING id::text
`
	if err := tx.QueryRow(ctx, qInsert, projectID, seed.Type, name, description, prompt).Scan(&id); err != nil {
		return "", err
	}
	return id, nil
}

func ensureSettingImage(ctx context.Context, tx pgx.Tx, settingID string, assetID string, source string, selected bool) (string, error) {
	const qSelect = `
SELECT id::text
FROM setting_images
WHERE setting_id = $1::uuid
  AND asset_id = $2::uuid
LIMIT 1
`
	var id string
	err := tx.QueryRow(ctx, qSelect, settingID, assetID).Scan(&id)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}

	if id == "" {
		const qInsert = `
INSERT INTO setting_images (setting_id, asset_id, source, is_selected)
VALUES ($1::uuid, $2::uuid, $3::image_source, $4)
RETURNING id::text
`
		if err := tx.QueryRow(ctx, qInsert, settingID, assetID, source, selected).Scan(&id); err != nil {
			return "", err
		}
	} else if selected {
		const qUpdate = `
UPDATE setting_images
SET is_selected = true
WHERE id = $1::uuid
`
		if _, err := tx.Exec(ctx, qUpdate, id); err != nil {
			return "", err
		}
	}

	if selected {
		const qUnset = `
UPDATE setting_images
SET is_selected = false
WHERE setting_id = $1::uuid
  AND id <> $2::uuid
`
		if _, err := tx.Exec(ctx, qUnset, settingID, id); err != nil {
			return "", err
		}
	}
	return id, nil
}

func ensureEpisode(ctx context.Context, tx pgx.Tx, projectID string, seed episodeSeed) (string, error) {
	title := strings.TrimSpace(seed.Title)
	const q = `
INSERT INTO episodes (project_id, episode_no, title)
VALUES ($1::uuid, $2, nullif($3, ''))
ON CONFLICT (project_id, episode_no) DO UPDATE
SET title = EXCLUDED.title
RETURNING id::text
`
	var id string
	if err := tx.QueryRow(ctx, q, projectID, seed.EpisodeNo, title).Scan(&id); err != nil {
		return "", err
	}
	return id, nil
}

func ensureShot(ctx context.Context, tx pgx.Tx, episodeID string, seed shotSeed) (string, error) {
	description := strings.TrimSpace(seed.Description)

	const q = `
INSERT INTO shots (episode_id, sort_index, shot_no, description, status)
VALUES ($1::uuid, $2, $3, nullif($4, ''), $5::shot_status)
ON CONFLICT (episode_id, sort_index) DO UPDATE
SET shot_no = EXCLUDED.shot_no,
    description = EXCLUDED.description,
    status = EXCLUDED.status,
    updated_at = now()
RETURNING id::text
`
	var id string
	if err := tx.QueryRow(ctx, q, episodeID, seed.SortIndex, seed.ShotNo, description, seed.Status).Scan(&id); err != nil {
		return "", err
	}
	return id, nil
}

func replaceShotScenes(ctx context.Context, tx pgx.Tx, shotID string, sceneID *string) error {
	const qDelete = `
DELETE FROM shot_scenes
WHERE shot_id = $1::uuid
`
	if _, err := tx.Exec(ctx, qDelete, shotID); err != nil {
		return err
	}
	if sceneID == nil {
		return nil
	}

	const qInsert = `
INSERT INTO shot_scenes (shot_id, setting_id)
VALUES ($1::uuid, $2::uuid)
ON CONFLICT DO NOTHING
`
	_, err := tx.Exec(ctx, qInsert, shotID, *sceneID)
	return err
}

func ensureShotCharacter(ctx context.Context, tx pgx.Tx, shotID, settingID string) error {
	const q = `
INSERT INTO shot_characters (shot_id, setting_id)
VALUES ($1::uuid, $2::uuid)
ON CONFLICT DO NOTHING
`
	_, err := tx.Exec(ctx, q, shotID, settingID)
	return err
}

func ensureShotItem(ctx context.Context, tx pgx.Tx, shotID, settingID string) error {
	const q = `
INSERT INTO shot_items (shot_id, setting_id)
VALUES ($1::uuid, $2::uuid)
ON CONFLICT DO NOTHING
`
	_, err := tx.Exec(ctx, q, shotID, settingID)
	return err
}

func ensureShotImage(ctx context.Context, tx pgx.Tx, shotID, assetID string, source string) (string, error) {
	const qSelect = `
SELECT id::text
FROM shot_images
WHERE shot_id = $1::uuid
  AND asset_id = $2::uuid
LIMIT 1
`
	var id string
	err := tx.QueryRow(ctx, qSelect, shotID, assetID).Scan(&id)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if id != "" {
		return id, nil
	}

	const qInsert = `
INSERT INTO shot_images (shot_id, asset_id, source)
VALUES ($1::uuid, $2::uuid, $3::image_source)
RETURNING id::text
`
	if err := tx.QueryRow(ctx, qInsert, shotID, assetID, source).Scan(&id); err != nil {
		return "", err
	}
	return id, nil
}

func ensureShotVideo(ctx context.Context, tx pgx.Tx, shotID, assetID string) (string, error) {
	const qSelect = `
SELECT id::text
FROM shot_videos
WHERE shot_id = $1::uuid
  AND asset_id = $2::uuid
LIMIT 1
`
	var id string
	err := tx.QueryRow(ctx, qSelect, shotID, assetID).Scan(&id)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if id != "" {
		return id, nil
	}

	const qInsert = `
INSERT INTO shot_videos (shot_id, asset_id, job_id)
VALUES ($1::uuid, $2::uuid, NULL)
RETURNING id::text
`
	if err := tx.QueryRow(ctx, qInsert, shotID, assetID).Scan(&id); err != nil {
		return "", err
	}
	return id, nil
}

func adoptVideo(ctx context.Context, tx pgx.Tx, shotID, videoID string) error {
	const q = `
UPDATE shots
SET adopted_video_id = $1::uuid,
    status = 'done'::shot_status,
    updated_at = now()
WHERE id = $2::uuid
`
	_, err := tx.Exec(ctx, q, videoID, shotID)
	return err
}

func upsertAsset(ctx context.Context, tx pgx.Tx, ownerUserID string, spec assetSpec) (string, error) {
	const q = `
INSERT INTO assets (owner_user_id, kind, storage_key, url)
VALUES ($1::uuid, $2::asset_kind, $3, $4)
ON CONFLICT (storage_key) DO UPDATE
SET owner_user_id = EXCLUDED.owner_user_id,
    url = EXCLUDED.url
RETURNING id::text, kind::text
`
	var id string
	var existingKind string
	if err := tx.QueryRow(ctx, q, ownerUserID, spec.Kind, spec.StorageKey, spec.URL).Scan(&id, &existingKind); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return "", fmt.Errorf("invalid asset kind %q: %w", spec.Kind, err)
		}
		return "", err
	}
	if existingKind != spec.Kind {
		return "", fmt.Errorf("asset %s already exists with kind %s", spec.StorageKey, existingKind)
	}
	return id, nil
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "error: "+format+"\n", args...)
	os.Exit(1)
}

func int32ptr(v int32) *int32 {
	return &v
}

var seedSettings = []settingSeed{
	{
		Key:              "scene-neon-alley",
		Type:             "scene",
		Name:             "霓虹巷口",
		Description:      "雨夜的霓虹灯在积水里反射，巷子尽头是密集的广告屏。",
		GenerationPrompt: "rainy neon alley with holographic billboards, cinematic cyberpunk lighting",
		Image: &assetSpec{
			StorageKey: "demo/setting/scene-neon-alley.jpg",
			URL:        "https://images.unsplash.com/photo-1526738549149-8e07eca6c147?auto=format&fit=crop&w=1200&q=80",
			Kind:       "setting_image",
			Source:     "reference",
		},
	},
	{
		Key:              "scene-safehouse",
		Type:             "scene",
		Name:             "高架下的安全屋",
		Description:      "昏暗的安全屋堆满线路板与临时床铺，高架桥的灯光从窗缝漏进来。",
		GenerationPrompt: "makeshift safehouse under overpass, warm desk lamp, scattered circuit boards",
		Image: &assetSpec{
			StorageKey: "demo/setting/scene-safehouse.jpg",
			URL:        "https://images.unsplash.com/photo-1489515217757-5fd1be406fef?auto=format&fit=crop&w=1200&q=80",
			Kind:       "setting_image",
			Source:     "reference",
		},
	},
	{
		Key:              "char-li-qi",
		Type:             "character",
		Name:             "李琪",
		Description:      "沉默的地下黑客，擅长侵入城市管网。",
		GenerationPrompt: "asian female hacker with hood, neon interface reflecting on face, cyberpunk",
		Image: &assetSpec{
			StorageKey: "demo/setting/char-li-qi.jpg",
			URL:        "https://images.unsplash.com/photo-1521572163474-6864f9cf17ab?auto=format&fit=crop&w=900&q=80",
			Kind:       "setting_image",
			Source:     "reference",
		},
	},
	{
		Key:              "char-drone",
		Type:             "character",
		Name:             "侦察无人机",
		Description:      "轻巧的伴飞无人机，装备多光谱摄像头。",
		GenerationPrompt: "sleek scouting drone with glowing sensors, hovering in rain",
		Image: &assetSpec{
			StorageKey: "demo/setting/char-drone.jpg",
			URL:        "https://images.unsplash.com/photo-1508612761958-e931bcee1e1d?auto=format&fit=crop&w=900&q=80",
			Kind:       "setting_image",
			Source:     "reference",
		},
	},
	{
		Key:              "item-datashard",
		Type:             "item",
		Name:             "数据碎片",
		Description:      "记录幕后交易的存储卡，外壳被烧焦。",
		GenerationPrompt: "burnt memory card holding secret data, sci-fi prop",
		Image: &assetSpec{
			StorageKey: "demo/setting/item-datashard.jpg",
			URL:        "https://images.unsplash.com/photo-1518770660439-4636190af475?auto=format&fit=crop&w=900&q=80",
			Kind:       "setting_image",
			Source:     "reference",
		},
	},
}

var seedEpisodes = []episodeSeed{
	{
		EpisodeNo: 1,
		Title:     "试播集 · 霓虹雨夜",
		Shots: []shotSeed{
			{
				SortIndex:   10,
				ShotNo:      int32ptr(1),
				Description: "李琪靠在霓虹巷口的雨棚下，通过侦察无人机观察护卫巡逻。",
				Status:      "done",
				SceneKey:    "scene-neon-alley",
				CharacterKeys: []string{
					"char-li-qi",
					"char-drone",
				},
				Images: []shotImageSeed{
					{
						Asset: assetSpec{
							StorageKey: "demo/shots/alley-survey/frame-01.jpg",
							URL:        "https://images.unsplash.com/photo-1500530855697-b586d89ba3ee?auto=format&fit=crop&w=1200&q=80",
							Kind:       "shot_generated_image",
							Source:     "generated",
						},
					},
					{
						Asset: assetSpec{
							StorageKey: "demo/shots/alley-survey/frame-02.jpg",
							URL:        "https://images.unsplash.com/photo-1469474968028-56623f02e42e?auto=format&fit=crop&w=1200&q=80",
							Kind:       "shot_generated_image",
							Source:     "generated",
						},
					},
				},
				Video: &shotVideoSeed{
					Asset: assetSpec{
						StorageKey: "demo/shots/alley-survey/video-01.mp4",
						URL:        "https://samplelib.com/lib/preview/mp4/sample-5s.mp4",
						Kind:       "shot_generated_video",
						Source:     "generated",
					},
					Adopt: true,
				},
			},
			{
				SortIndex:   20,
				ShotNo:      int32ptr(2),
				Description: "无人机穿梭高架与霓虹招牌之间，扫描一条离开巷子的线路。",
				Status:      "in_progress",
				SceneKey:    "scene-neon-alley",
				CharacterKeys: []string{
					"char-drone",
				},
				Images: []shotImageSeed{
					{
						Asset: assetSpec{
							StorageKey: "demo/shots/alley-run/frame-01.jpg",
							URL:        "https://images.unsplash.com/photo-1504384308090-c894fdcc538d?auto=format&fit=crop&w=1200&q=80",
							Kind:       "shot_generated_image",
							Source:     "generated",
						},
					},
				},
			},
			{
				SortIndex:   30,
				ShotNo:      int32ptr(3),
				Description: "李琪抵达安全屋，晾干外套，取出数据碎片准备解密。",
				Status:      "not_started",
				SceneKey:    "scene-safehouse",
				CharacterKeys: []string{
					"char-li-qi",
				},
				ItemKeys: []string{
					"item-datashard",
				},
				Images: []shotImageSeed{
					{
						Asset: assetSpec{
							StorageKey: "demo/shots/safehouse-unpack/frame-01.jpg",
							URL:        "https://images.unsplash.com/photo-1498050108023-c5249f4df085?auto=format&fit=crop&w=1200&q=80",
							Kind:       "shot_generated_image",
							Source:     "generated",
						},
					},
				},
			},
		},
	},
}
