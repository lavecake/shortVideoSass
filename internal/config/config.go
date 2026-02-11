package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type AlipayConfig struct {
	AppID         string
	PrivateKeyPEM string
	PublicKeyPEM  string
	GatewayURL    string
	NotifyURL     string
	ReturnURL     string

	ReconcileEnabled  bool
	ReconcileInterval time.Duration
	ReconcileLimit    int
}

type Config struct {
	HTTPAddr    string
	PublicURL   string
	DatabaseURL string

	// Credits charged per parse job (script parsing enqueue).
	//
	// 0 means no charge.
	ParseJobCreditsCost int

	// Credits charged per setting generation job enqueue.
	//
	// 0 means no charge.
	SettingGenerationJobCreditsCost int

	// Credits charged per shot image generation job enqueue.
	//
	// 0 means no charge.
	ShotImageJobCreditsCost int

	// Credits charged per shot video generation job enqueue.
	//
	// 0 means no charge.
	ShotVideoJobCreditsCost int

	JWTSecret string
	JWTIssuer string
	JWTTTL    time.Duration

	AutoMigrate bool

	Log LogConfig

	Alipay    AlipayConfig
	AIService AIServiceConfig
	AIGC      AIGCConfig
}

type LogConfig struct {
	Level     string
	Format    string
	AddSource bool
	Service   string
}

type AIServiceConfig struct {
	URL string
}

type AIGCConfig struct {
	BaseURL string
	APIKey  string
	Model   string
}

func FromEnv() Config {
	_ = loadDotEnv(".env")
	httpAddr := getenv("HTTP_ADDR", ":8080")
	publicURL := getenv("PUBLIC_URL", "http://localhost")

	fullPublicURL := fmt.Sprintf("%s%s", strings.TrimSuffix(publicURL, "/"), httpAddr)

	return Config{
		HTTPAddr:                        httpAddr,
		PublicURL:                       fullPublicURL, // http://host.docker.internal:8080 http://localhost:8080
		DatabaseURL:                     os.Getenv("DATABASE_URL"),
		ParseJobCreditsCost:             getenvInt("PARSE_JOB_CREDITS_COST", 0),
		SettingGenerationJobCreditsCost: getenvInt("SETTING_GENERATION_JOB_CREDITS_COST", 0),
		ShotImageJobCreditsCost:         getenvInt("SHOT_IMAGE_JOB_CREDITS_COST", 0),
		ShotVideoJobCreditsCost:         getenvInt("SHOT_VIDEO_JOB_CREDITS_COST", 0),
		JWTSecret:                       os.Getenv("JWT_SECRET"),
		JWTIssuer:                       getenv("JWT_ISSUER", "inspoflow"),
		JWTTTL:                          time.Duration(getenvInt("JWT_TTL_SECONDS", 7*24*3600)) * time.Second,
		AutoMigrate:                     getenvBool("AUTO_MIGRATE", false),
		Log: LogConfig{
			Level:     getenv("LOG_LEVEL", "info"),
			Format:    getenv("LOG_FORMAT", "text"),
			AddSource: getenvBool("LOG_ADD_SOURCE", false),
			Service:   getenv("LOG_SERVICE", "inspoflow-api"),
		},
		Alipay: AlipayConfig{
			AppID:             os.Getenv("ALIPAY_APP_ID"),
			GatewayURL:        getenv("ALIPAY_GATEWAY_URL", "https://openapi.alipay.com/gateway.do"),
			NotifyURL:         os.Getenv("ALIPAY_NOTIFY_URL"),
			ReturnURL:         os.Getenv("ALIPAY_RETURN_URL"),
			PublicKeyPEM:      pemFromEnv("ALIPAY_PUBLIC_KEY_PEM"),
			PrivateKeyPEM:     pemFromEnv("ALIPAY_PRIVATE_KEY_PEM"),
			ReconcileEnabled:  getenvBool("ALIPAY_RECONCILE_ENABLED", false),
			ReconcileInterval: time.Duration(getenvInt("ALIPAY_RECONCILE_INTERVAL_SECONDS", 60)) * time.Second,
			ReconcileLimit:    getenvInt("ALIPAY_RECONCILE_LIMIT", 10),
		},
		AIService: AIServiceConfig{
			URL: getenv("AI_SERVICE_URL", "http://0.0.0.0:8000"),
		},
		AIGC: AIGCConfig{
			BaseURL: getenv("AIGC_BASE_URL", "https://anyaigc.xyz/v1"),
			APIKey:  os.Getenv("AIGC_API_KEY"),
			Model:   getenv("AIGC_MODEL", "gemini-3-flash-preview"),
		},
	}
}

func expandEscapedNewlines(v string) string {
	if v == "" {
		return ""
	}
	return strings.ReplaceAll(v, `\n`, "\n")
}

func pemFromEnv(key string) string {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return ""
	}

	v = expandEscapedNewlines(v)
	if strings.Contains(v, "-----BEGIN") {
		return v
	}

	b, err := os.ReadFile(v)
	if err != nil {
		return v
	}
	return strings.TrimSpace(string(b))
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getenvInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func getenvBool(key string, fallback bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return b
}
