package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// minOTPHashKeyLength keeps the HMAC key at least as long as the SHA-256 output.
const minOTPHashKeyLength = 32

const DefaultServiceName = "uniezz-api"

type UsosCredentials struct {
	BaseURL        string
	ConsumerKey    string
	ConsumerSecret string
}

type Config struct {
	Port                string
	Env                 string
	DatabaseURL         string
	BackendPublicURL    string
	AppWebURL           string
	AppMobileScheme     string
	UsosConfigs         map[string]UsosCredentials
	CORSAllowedOrigins  []string
	ResendAPIKey        string
	MailFrom            string
	OTPEmailTemplateID  string
	CampaignMailFrom    string
	ResendWebhookSecret string
	OTPHashKey          string
	OTPTestEmails       []string
	FAQPublisherEmails  []string
	ExpoAccessToken     string

	ServiceName  string
	PostHogToken string
	PostHogHost  string
	// PostHogPersonalAPIKey only reads: the admin panel gets its activity from the request log with it.
	PostHogPersonalAPIKey string
	PostHogProjectID      string

	TelegramBotToken           string
	TelegramChatID             string
	TelegramAlertsThreadID     int
	TelegramNewcomersThreadID  int
	TelegramModerationThreadID int

	ApifyToken string

	GoogleTranslateAPIKey string

	GoogleClientIDs []string
	AppleClientID   string
	AppleTeamID     string
	AppleKeyID      string
	ApplePrivateKey string

	S3Region          string
	S3Bucket          string
	S3AccessKeyID     string
	S3SecretAccessKey string
	S3Endpoint        string
	S3PublicEndpoint  string
	S3ForcePathStyle  bool
	MediaPublicURL    string

	JobWorkers      int
	JobPollInterval time.Duration
}

func Load() (*Config, error) {
	s3ForcePathStyle, err := strconv.ParseBool(getEnv("S3_FORCE_PATH_STYLE", "false"))
	if err != nil {
		return nil, fmt.Errorf("invalid S3_FORCE_PATH_STYLE: %w", err)
	}

	jobWorkers, err := strconv.Atoi(getEnv("JOB_WORKERS", "1"))
	if err != nil || jobWorkers < 1 {
		return nil, fmt.Errorf("JOB_WORKERS must be a positive integer")
	}

	jobPollInterval, err := time.ParseDuration(getEnv("JOB_POLL_INTERVAL", "30s"))
	if err != nil || jobPollInterval < time.Second {
		return nil, fmt.Errorf("JOB_POLL_INTERVAL must be a duration of at least 1s, e.g. 30s or 5m")
	}

	cfg := &Config{
		Port:                  getEnv("PORT", "8080"),
		Env:                   getEnv("ENV", "development"),
		DatabaseURL:           os.Getenv("DATABASE_URL"),
		BackendPublicURL:      getEnv("BACKEND_PUBLIC_URL", "http://localhost:8080"),
		AppWebURL:             getEnv("APP_WEB_URL", "http://localhost:3000"),
		AppMobileScheme:       getEnv("APP_MOBILE_SCHEME", "uniezz://auth/callback"),
		ResendAPIKey:          os.Getenv("RESEND_API_KEY"),
		ExpoAccessToken:       os.Getenv("EXPO_ACCESS_TOKEN"),
		MailFrom:              getEnv("MAIL_FROM", "Uniezz <no-reply@mail.uniezz.pl>"),
		OTPEmailTemplateID:    os.Getenv("OTP_EMAIL_TEMPLATE_ID"),
		CampaignMailFrom:      os.Getenv("CAMPAIGN_MAIL_FROM"),
		ResendWebhookSecret:   os.Getenv("RESEND_WEBHOOK_SECRET"),
		OTPHashKey:            os.Getenv("OTP_HASH_KEY"),
		ServiceName:           getEnv("OTEL_SERVICE_NAME", DefaultServiceName),
		PostHogToken:          os.Getenv("POSTHOG_PROJECT_TOKEN"),
		PostHogHost:           getEnv("POSTHOG_HOST", "https://eu.i.posthog.com"),
		PostHogPersonalAPIKey: os.Getenv("POSTHOG_PERSONAL_API_KEY"),
		PostHogProjectID:      getEnv("POSTHOG_PROJECT_ID", "368644"),
		TelegramBotToken:      os.Getenv("TELEGRAM_BOT_TOKEN"),
		TelegramChatID:        os.Getenv("TELEGRAM_CHAT_ID"),
		ApifyToken:            os.Getenv("APIFY_TOKEN"),
		GoogleTranslateAPIKey: os.Getenv("GOOGLE_TRANSLATE_API_KEY"),
		AppleClientID:         os.Getenv("APPLE_CLIENT_ID"),
		AppleTeamID:           os.Getenv("APPLE_TEAM_ID"),
		AppleKeyID:            os.Getenv("APPLE_KEY_ID"),
		ApplePrivateKey:       os.Getenv("APPLE_PRIVATE_KEY"),
		S3Region:              getEnv("S3_REGION", "us-east-1"),
		S3Bucket:              getEnv("S3_BUCKET", "uniezz-media"),
		S3AccessKeyID:         os.Getenv("S3_ACCESS_KEY_ID"),
		S3SecretAccessKey:     os.Getenv("S3_SECRET_ACCESS_KEY"),
		S3Endpoint:            os.Getenv("S3_ENDPOINT"),
		S3PublicEndpoint:      os.Getenv("S3_PUBLIC_ENDPOINT"),
		S3ForcePathStyle:      s3ForcePathStyle,
		MediaPublicURL:        os.Getenv("MEDIA_PUBLIC_URL"),
		JobWorkers:            jobWorkers,
		JobPollInterval:       jobPollInterval,
		UsosConfigs: map[string]UsosCredentials{
			"umcs": {
				BaseURL:        "https://apps.umcs.pl",
				ConsumerKey:    os.Getenv("UMCS_USOS_CONSUMER_KEY"),
				ConsumerSecret: os.Getenv("UMCS_USOS_CONSUMER_SECRET"),
			},
			"umlub": {
				BaseURL:        "https://usosapps.umlub.pl",
				ConsumerKey:    os.Getenv("UMLUB_USOS_CONSUMER_KEY"),
				ConsumerSecret: os.Getenv("UMLUB_USOS_CONSUMER_SECRET"),
			},
		},
	}

	if cfg.DatabaseURL == "" {
		return nil, fmt.Errorf("DATABASE_URL environment variable is required")
	}

	if cfg.ResendAPIKey == "" {
		return nil, fmt.Errorf("RESEND_API_KEY environment variable is required")
	}

	if cfg.OTPEmailTemplateID == "" {
		return nil, fmt.Errorf("OTP_EMAIL_TEMPLATE_ID environment variable is required")
	}

	if len(cfg.OTPHashKey) < minOTPHashKeyLength {
		return nil, fmt.Errorf("OTP_HASH_KEY environment variable must be at least %d characters", minOTPHashKeyLength)
	}

	if cfg.S3AccessKeyID == "" || cfg.S3SecretAccessKey == "" {
		return nil, fmt.Errorf("S3_ACCESS_KEY_ID and S3_SECRET_ACCESS_KEY environment variables are required")
	}

	threads, err := parseThreads(os.Getenv("TELEGRAM_THREAD_ID"))
	if err != nil {
		return nil, err
	}
	cfg.TelegramAlertsThreadID = threads["alerts"]
	cfg.TelegramNewcomersThreadID = threads["newcomers"]
	cfg.TelegramModerationThreadID = threads["moderation"]

	cfg.CORSAllowedOrigins = splitOrigins(getEnv("CORS_ALLOWED_ORIGINS", cfg.AppWebURL))

	cfg.OTPTestEmails = splitEmails(os.Getenv("OTP_TEST_EMAILS"))
	cfg.FAQPublisherEmails = splitEmails(os.Getenv("FAQ_PUBLISHER_EMAILS"))
	cfg.GoogleClientIDs = splitOrigins(os.Getenv("GOOGLE_CLIENT_IDS"))
	if cfg.Env == "production" && len(cfg.OTPTestEmails) > 0 {
		return nil, fmt.Errorf("OTP_TEST_EMAILS must not be set in production")
	}

	return cfg, nil
}

func getEnv(key, defaultValue string) string {
	if value, exists := os.LookupEnv(key); exists && value != "" {
		return value
	}

	return defaultValue
}

func splitOrigins(s string) []string {
	var origins []string
	for origin := range strings.SplitSeq(s, ",") {
		origin = strings.TrimSuffix(strings.TrimSpace(origin), "/")
		if origin != "" {
			origins = append(origins, origin)
		}
	}
	return origins
}

func splitEmails(s string) []string {
	var emails []string
	for email := range strings.SplitSeq(s, ",") {
		email = strings.ToLower(strings.TrimSpace(email))
		if email != "" {
			emails = append(emails, email)
		}
	}
	return emails
}

func parseThreads(s string) (map[string]int, error) {
	threads := map[string]int{}
	for pair := range strings.SplitSeq(s, ",") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		name, value, ok := strings.Cut(pair, ":")
		id, err := strconv.Atoi(strings.TrimSpace(value))
		if !ok || strings.TrimSpace(name) == "" || err != nil || id <= 0 {
			return nil, fmt.Errorf("TELEGRAM_THREAD_ID must be name:id pairs separated by commas, e.g. alerts:825,newcomers:825")
		}
		threads[strings.TrimSpace(name)] = id
	}
	return threads, nil
}
