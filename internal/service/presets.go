package service

// Project aspect ratio codes (stored in DB as `project_aspect_ratio` enum).
// Display ratios:
// - r9_16  => 9:16
// - r16_9  => 16:9
// - r3_4   => 3:4
// - r4_3   => 4:3
// - r1_1   => 1:1
const (
	ProjectAspectRatioR9_16   = "r9_16"
	ProjectAspectRatioR16_9   = "r16_9"
	ProjectAspectRatioR3_4    = "r3_4"
	ProjectAspectRatioR4_3    = "r4_3"
	ProjectAspectRatioR1_1    = "r1_1"
	ProjectAspectRatioDefault = ProjectAspectRatioR9_16
)

var ProjectAspectRatios = []string{
	ProjectAspectRatioR9_16,
	ProjectAspectRatioR16_9,
	ProjectAspectRatioR3_4,
	ProjectAspectRatioR4_3,
	ProjectAspectRatioR1_1,
}

var ProjectAspectRatioDisplay = map[string]string{
	ProjectAspectRatioR9_16: "9:16",
	ProjectAspectRatioR16_9: "16:9",
	ProjectAspectRatioR3_4:  "3:4",
	ProjectAspectRatioR4_3:  "4:3",
	ProjectAspectRatioR1_1:  "1:1",
}

// Project style presets (stored in DB as `style_code`).
// Use stable codes for storage / API, and map to display names at the edge (UI, docs, etc.).
const (
	ProjectStyleCodeAnime          = "anime"
	ProjectStyleCodeAnimeIsekai    = "realistic"
	ProjectStyleCodeFantasyCartoon = "3d"
	ProjectStyleCodeCNXianxia      = "watercolor"
	ProjectStyleCodeGC             = "comic"
	ProjectStyleCodeGF             = "chinese_painting"
	ProjectStyleCodeOil            = "oil_painting"
)

var ProjectStyleCodes = []string{
	ProjectStyleCodeAnime,
	ProjectStyleCodeAnimeIsekai,
	ProjectStyleCodeFantasyCartoon,
	ProjectStyleCodeCNXianxia,
	ProjectStyleCodeGC,
	ProjectStyleCodeGF,
	ProjectStyleCodeOil,
}

var ProjectStyleDisplay = map[string]string{
	ProjectStyleCodeAnime:          "动画风格",
	ProjectStyleCodeAnimeIsekai:    "写实风格",
	ProjectStyleCodeFantasyCartoon: "3D 渲染风格",
	ProjectStyleCodeCNXianxia:      "水彩风格",
	ProjectStyleCodeGC:             "漫画风格",
	ProjectStyleCodeGF:             "国风/古风",
	ProjectStyleCodeOil:            "油画风格",
}
