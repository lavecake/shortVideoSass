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
	ProjectStyleCodeAnimeIsekai    = "anime_isekai"
	ProjectStyleCodeFantasyCartoon = "fantasy_cartoon"
	ProjectStyleCodeCNXianxia      = "cn_xianxia"
	ProjectStyleCodeGC             = "gc"
)

var ProjectStyleCodes = []string{
	ProjectStyleCodeAnimeIsekai,
	ProjectStyleCodeFantasyCartoon,
	ProjectStyleCodeCNXianxia,
	ProjectStyleCodeGC,
}

var ProjectStyleDisplay = map[string]string{
	ProjectStyleCodeAnimeIsekai:    "日漫异世界风格",
	ProjectStyleCodeFantasyCartoon: "奇幻卡通风格",
	ProjectStyleCodeCNXianxia:      "国漫仙侠风格",
	ProjectStyleCodeGC:             "GC风格",
}
