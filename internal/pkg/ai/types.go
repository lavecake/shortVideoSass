package ai

// ProcessRequest represents the playload for calling POST /api/v1/process
type ProcessRequest struct {
	Text           string `json:"text"`
	EpisodeTitle   string `json:"episode_title,omitempty"`
	Genre          string `json:"genre,omitempty"`      // default: anime
	ShotStyle      string `json:"shot_style,omitempty"` // faithful or creative
	IncludePrompts bool   `json:"include_prompts"`      // default: true
}

// ProcessAsyncRequest represents the payload for calling POST /api/v1/process/async
type ProcessAsyncRequest struct {
	Text              string `json:"text"`
	EpisodeTitle      string `json:"episode_title"`
	Genre             string `json:"genre"`
	ShotStyle         string `json:"shot_style"`
	LLMProvider       string `json:"llm_provider"`
	ThinkingLevel     string `json:"thinking_level"`
	IncludePrompts    bool   `json:"include_prompts"`
	IncludeViewerJSON bool   `json:"include_viewer_json"`
	TaskID            string `json:"task_id"`
	CallbackURL       string `json:"callback_url"`
}

// ProcessResponse represents the full response from the AI service.
type ProcessResponse struct {
	RunID      string                 `json:"run_id"`
	CreatedAt  string                 `json:"created_at"`
	Entities   map[string]Entity      `json:"entities"`
	Shots      []Shot                 `json:"shots"`
	Prompts    *PromptsResponse       `json:"prompts,omitempty"`
	Statistics map[string]int         `json:"statistics"`
	ViewerJSON map[string]interface{} `json:"viewer_json,omitempty"`
}

// Entity represents a character, scene, or prop.
type Entity struct {
	ID      string                 `json:"id"`
	Type    string                 `json:"type"` // character, scene, prop
	Name    string                 `json:"name"`
	Aliases []string               `json:"aliases"`
	Brief   string                 `json:"brief"`
	Extra   map[string]interface{} `json:"extra"`
}

// Shot represents a single storyboard shot.
type Shot struct {
	ID                string   `json:"id"`
	Sequence          int      `json:"sequence"`
	SceneHeading      string   `json:"scene_heading"`
	VisualDescription string   `json:"visual_description"`
	Dialogue          string   `json:"dialogue"`
	EntityRefs        []string `json:"entity_refs"`
	Duration          float64  `json:"duration"`
	EvidenceExcerpt   string   `json:"evidence_excerpt"`
}

// PromptsResponse contains the AI painting prompts.
type PromptsResponse struct {
	Genre          string                  `json:"genre"`
	GeneratedAt    string                  `json:"generated_at"`
	NegativePrompt string                  `json:"negative_prompt"`
	Entities       map[string]EntityPrompt `json:"entities"`
	Shots          map[string]ShotPrompt   `json:"shots"`
}

type EntityPrompt struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Type           string   `json:"type"`
	AssetPrompts   []string `json:"asset_prompts"`
	IdentityPrompt string   `json:"identity_prompt"`
}

type ShotPrompt struct {
	ID          string  `json:"id"`
	FirstFrame  string  `json:"first_frame"`
	LastFrame   string  `json:"last_frame"`
	VideoPrompt string  `json:"video_prompt"`
	Duration    float64 `json:"duration"`
}
