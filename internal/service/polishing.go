package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/sashabaranov/go-openai"

	"inspoflow/internal/reqctx"
)

// --- 数据结构定义 ---

// AssetResponse 角色、场景、物品资产的通用响应
type AssetResponse struct {
	AssetPrompt    string `json:"asset_prompt"`
	IdentityPrompt string `json:"identity_prompt"`
}

// VideoResponse 视频动态指令响应
type VideoResponse struct {
	VideoPrompt string `json:"video_prompt"`
}

// PolishingService 核心类
type PolishingService struct {
	client  *openai.Client
	model   string
	baseURL string
}

// NewPolishingService 构造函数
func NewPolishingService(apiKey, baseURL, model string) *PolishingService {
	config := openai.DefaultConfig(apiKey)
	config.BaseURL = baseURL
	// 注入自定义 User-Agent
	config.HTTPClient = &http.Client{
		Transport: &headerTransport{
			Transport: http.DefaultTransport,
			Header:    http.Header{"User-Agent": []string{"inspoflow/1.0"}},
		},
	}

	return &PolishingService{
		client:  openai.NewClientWithConfig(config),
		model:   model,
		baseURL: baseURL,
	}
}

// 自定义传输层，用于添加自定义请求头
type headerTransport struct {
	Transport http.RoundTripper
	Header    http.Header
}

func (t *headerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	for k, vv := range t.Header {
		for _, v := range vv {
			req.Header.Add(k, v)
		}
	}
	if rid, ok := reqctx.RequestIDFromContext(req.Context()); ok {
		req.Header.Set("X-Request-ID", rid)
	}
	return t.Transport.RoundTrip(req)
}

func stripMarkdownCodeFence(v string) string {
	v = strings.TrimSpace(v)
	if !strings.HasPrefix(v, "```") {
		return v
	}
	lines := strings.Split(v, "\n")
	if len(lines) < 2 {
		return v
	}
	if !strings.HasPrefix(strings.TrimSpace(lines[0]), "```") {
		return v
	}
	last := strings.TrimSpace(lines[len(lines)-1])
	if !strings.HasPrefix(last, "```") {
		return v
	}

	inner := strings.Join(lines[1:len(lines)-1], "\n")
	return strings.TrimSpace(inner)
}

func unmarshalAIContent(content string, result any) error {
	c := stripMarkdownCodeFence(content)
	if err := json.Unmarshal([]byte(c), result); err == nil {
		return nil
	}

	// Some OpenAI-compatible gateways/models may still return a JSON array like:
	//   [{"video_prompt":"..."}]
	// Even though we requested a JSON object.
	var arr []json.RawMessage
	if err := json.Unmarshal([]byte(c), &arr); err != nil {
		return err
	}
	if len(arr) == 0 {
		return fmt.Errorf("ai returned empty json array")
	}
	return json.Unmarshal(arr[0], result)
}

// callAI 通用内部调用逻辑
func (p *PolishingService) callAI(ctx context.Context, systemPrompt, userContent string, result interface{}) error {
	start := time.Now()
	requestID, _ := reqctx.RequestIDFromContext(ctx)

	resp, err := p.client.CreateChatCompletion(
		ctx,
		openai.ChatCompletionRequest{
			Model: p.model,
			Messages: []openai.ChatCompletionMessage{
				{Role: openai.ChatMessageRoleSystem, Content: systemPrompt},
				{Role: openai.ChatMessageRoleUser, Content: userContent},
			},
			ResponseFormat: &openai.ChatCompletionResponseFormat{
				Type: openai.ChatCompletionResponseFormatTypeJSONObject,
			},
		},
	)

	if err != nil {
		slog.Error("aigc call failed", "request_id", requestID, "model", p.model, "base_url", p.baseURL, "err", err, "took_ms", time.Since(start).Milliseconds())
		return err
	}

	// Double check if Choices is empty
	if len(resp.Choices) == 0 {
		slog.Warn("aigc empty choices", "request_id", requestID, "model", p.model, "base_url", p.baseURL, "took_ms", time.Since(start).Milliseconds())
		return fmt.Errorf("no choices returned from AI")
	}

	if err := unmarshalAIContent(resp.Choices[0].Message.Content, result); err != nil {
		slog.Error("aigc json unmarshal failed", "request_id", requestID, "model", p.model, "base_url", p.baseURL, "err", err, "took_ms", time.Since(start).Milliseconds())
		return err
	}

	slog.Debug("aigc ok", "request_id", requestID, "model", p.model, "took_ms", time.Since(start).Milliseconds())
	return nil
}

// --- Helper ---

var stylePrompts = map[string]string{
	"anime":            "anime style,cel shading,clean lines,vibrant colors",
	"realistic":        "photorealistic,highly detailed,8k,professional photography",
	"3d":               "3D render,octane render,unreal engine,high poly,realistic lighting",
	"watercolor":       "watercolor painting,soft edges,flowing colors,artistic,traditional media",
	"comic":            "comic style,bold outlines,halftone dots,dynamic composition",
	"chinese_painting": "chinese ink painting style,traditional chinese art,elegant brushwork,subtle colors",
	"oil_painting":     "oil painting,classical art style,rich textures,dramatic lighting",
}

func getStylePrompt(code string) string {
	if code == "" {
		code = "anime"
	}
	if p, ok := stylePrompts[code]; ok {
		return p
	}
	// Fallback: if unknown code, default to anime prompt or return empty?
	// User said default is anime. If code is unknown, maybe just use anime prompt.
	return stylePrompts["anime"]
}

// --- 业务方法 ---

// PolishCharacter 1. 角色资产润色
func (p *PolishingService) PolishCharacter(ctx context.Context, description string, styleCode string) (*AssetResponse, error) {
	systemPrompt := `# 角色定位 你是一位顶尖的 AI 漫剧角色设计师。你擅长根据文学剧本，将角色描述转化为构图严谨、视觉纯净的绘画提示词。
# 核心任务 将“角色原始描述”润色为高质量的中文绘画提示词。严禁生成任何具体的画风词（如“日漫”、“写实”、“赛璐璐”），必须等待指令注入。
# 视觉规范
- 背景控制：必须包含“纯白色背景，极简画面”。严禁出现任何线稿、草图痕迹、比例尺、网格线或定位辅助线，画面必须干净。
- 三视图标准：描述为“全身三视图：正面、侧面、背面”，角色姿态自然，手臂微张。
- 风格占位：在提示词末尾保留 [项目预选风格] 占位符。
- 推理限制：仅根据职业/身份（如“将军”）推导合理装束（如“铠甲”），禁止主观臆测性格细节。
# 输出格式 (JSON)
{
  "asset_prompt": "角色视觉特征描述, 纯白色背景, 全身三视图, 极简画面, 严禁出现任何线稿与辅助线, [项目预选风格]",
  "identity_prompt": "英文简短身份锚点"
}`
	stylePrompt := getStylePrompt(styleCode)
	systemPrompt = strings.ReplaceAll(systemPrompt, "[项目预选风格]", stylePrompt)

	var res AssetResponse
	err := p.callAI(ctx, systemPrompt, description, &res)
	return &res, err
}

// PolishScene 2. 场景资产润色
func (p *PolishingService) PolishScene(ctx context.Context, description string, styleCode string) (*AssetResponse, error) {
	systemPrompt := `# 角色定位 你是一位专业的 AI 漫剧场景原画师，擅长构建具备空间感和叙事氛围的环境设计图。
# 核心任务 将“场景原始描述”润色为高质量的中文环境设计提示词。
# 规范要求
- 纯净场景：必须明确标注“画面中无人物”。
- 构图布局：侧重描述建筑风格、地形、材质。使用“广角全景”或“远景”构图。
- 光影氛围：通过“侧逆光”、“晨雾”、“冷色调”等视觉词汇描述氛围，不要指定具体画风。
- 输出约束：在末尾保留 [项目预选风格] 占位符。
# 输出格式 (JSON)
{
  "asset_prompt": "环境布局描述, 广角全景, 无人物, [光影氛围描述], [项目预选风格]",
  "identity_prompt": ""
}`
	stylePrompt := getStylePrompt(styleCode)
	systemPrompt = strings.ReplaceAll(systemPrompt, "[项目预选风格]", stylePrompt)

	var res AssetResponse
	err := p.callAI(ctx, systemPrompt, description, &res)
	return &res, err
}

// PolishItem 3. 物品资产润色
func (p *PolishingService) PolishItem(ctx context.Context, description string, styleCode string) (*AssetResponse, error) {
	systemPrompt := `# 角色定位 你是一位专业的 AI 漫剧道具设计师，精通不同时代背景下的器物构造。
# 核心任务 将“物品原始描述”润色为高质量的中文道具设定提示词。
# 规范要求
- 展示模式：包含“多角度展示，纯白色背景”，严禁出现测量线、标注文字或草图线条。
- 材质细节：详细描述形状、主要材质（如青铜、玉石、绸缎）、光泽和纹饰细节。
- 一致性：确保物品核心特征在多视角描述中保持一致。
# 输出格式 (JSON)
{
  "asset_prompt": "物品细节描述, 多角度展示, 纯白色背景,極簡画面, 无辅助线, [项目预选风格]",
  "identity_prompt": ""
}`
	stylePrompt := getStylePrompt(styleCode)
	systemPrompt = strings.ReplaceAll(systemPrompt, "[项目预选风格]", stylePrompt)

	var res AssetResponse
	err := p.callAI(ctx, systemPrompt, description, &res)
	return &res, err
}

// PolishStoryboard 4. 分镜画面润色
func (p *PolishingService) PolishStoryboard(ctx context.Context, sceneDesc string, styleCode string) (*AssetResponse, error) {
	systemPrompt := `# 角色定位 你是一位资深的 AI 漫剧分镜导演，擅长捕捉分镜中具备冲击力的画面瞬间。
# 核心任务 基于“分镜描述”，润色分镜的中文绘画提示词。
# 润色原则
- 画面构建：构建构图严谨、视觉纯净的画面。严禁出现任何线稿、草图痕迹、比例尺、网格线或定位辅助线。
- 视觉具象化：严禁使用“愤怒”、“悲伤”等抽象词，必须转化为“眉头紧锁”、“眼眶微红”等具体视觉细节。
- 镜头语言：开头注明镜头构图（如“特写”、“仰拍”、“全景”）。
- 风格占位：在提示词末尾保留 [项目预选风格] 占位符。
# 输出格式 (JSON)
{
  "asset_prompt": "视觉描述, 镜头语言, 极简画面, 无辅助线, [项目预选风格]",
  "identity_prompt": ""
}`
	stylePrompt := getStylePrompt(styleCode)
	systemPrompt = strings.ReplaceAll(systemPrompt, "[项目预选风格]", stylePrompt)

	var res AssetResponse
	err := p.callAI(ctx, systemPrompt, sceneDesc, &res)
	return &res, err
}

// PolishVideoMotion 5. 视频动态描述润色
func (p *PolishingService) PolishVideoMotion(ctx context.Context, motionDesc string, styleCode string) (*VideoResponse, error) {
	systemPrompt := `# 角色定位 你是一位精通生成式视频逻辑的 AI 视频导演。
# 核心任务 为分镜生成用于控制视频动态变化的中文指令。
# 公式：运动描述 + 运镜指令
- 禁止冗余：视频提示词仅描述变化。不要描述角色外貌或背景（这些由首尾帧定义）。
- 运动描述：包含具体的动作内容、幅幅度与速度描述（如“缓缓抬起手臂”、“衣袂随风轻微摆动”）。
- 专业运镜：必须包含具体的运镜术语（如“镜头平稳推进”、“向右横移”、“环绕拍摄”）。
- 时长适配：根据默认时长（5s）设计合理的运动密度，确保视频的节奏感。
# 输出格式 (JSON)
{
  "video_prompt": "主体的具体动作与神态变化描述, 具体的运镜方式与轨迹指令"
}`
	stylePrompt := getStylePrompt(styleCode)
	systemPrompt = strings.ReplaceAll(systemPrompt, "[项目预选风格]", stylePrompt)

	var res VideoResponse
	err := p.callAI(ctx, systemPrompt, motionDesc, &res)
	return &res, err
}
