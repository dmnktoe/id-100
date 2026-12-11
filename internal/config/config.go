package config

import (
	"log"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	BaseURL       string
	SessionSecret string
	IsProduction  bool
	Environment   string // "production" or "development"
	Port          string
	AdminUsername string
	AdminPassword string
	SentryDSN     string // SentryDSN is the Data Source Name for Sentry error tracking
}

func Load() *Config {
	godotenv.Load()

	isProduction := IsProduction()

	sessionSecret := os.Getenv("SESSION_SECRET")
	if sessionSecret == "" {
		if isProduction {
			log.Fatal("SESSION_SECRET must be set in production. Generate one with: openssl rand -base64 32")
		}
		log.Println("WARNING: Using insecure default SESSION_SECRET. Set SESSION_SECRET environment variable.")
		sessionSecret = "id-100-secret-key-change-in-production"
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	return &Config{
		BaseURL:       GetBaseURL(),
		SessionSecret: sessionSecret,
		IsProduction:  isProduction,
		Environment:   GetEnvironment(),
		Port:          port,
		AdminUsername: os.Getenv("ADMIN_USERNAME"),
		AdminPassword: os.Getenv("ADMIN_PASSWORD"),
		SentryDSN:     GetSentryDSN(),
	}
}

func GetBaseURL() string {
	baseURL := os.Getenv("BASE_URL")
	if baseURL == "" {
		baseURL = "http://localhost:8080"
	}
	return baseURL
}

func GetSentryDSN() string {
	return os.Getenv("SENTRY_DSN")
}

func IsProduction() bool {
	return os.Getenv("ENVIRONMENT") == "production"
}

func GetEnvironment() string {
	env := os.Getenv("ENVIRONMENT")
	if env == "" {
		return "development"
	}
	return env
}

func GetUmamiScriptURL() string {
	return os.Getenv("UMAMI_SCRIPT_URL")
}

func GetUmamiWebsiteID() string {
	return os.Getenv("UMAMI_WEBSITE_ID")
}
