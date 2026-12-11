package config

import "os"

const (
	DefaultGeocodingURL = "http://localhost:8081"
)

func GetGeocodingURL() string {
	geocodingURL := os.Getenv("GEOCODING_API_URL")
	if geocodingURL == "" {
		geocodingURL = DefaultGeocodingURL
	}
	return geocodingURL
}

// GetMeiliSearchKey returns the Meilisearch search key (for frontend/read-only access)
func GetMeiliSearchKey() string {
	return os.Getenv("MEILI_SEARCH_KEY")
}
