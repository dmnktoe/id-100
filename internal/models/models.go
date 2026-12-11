package models

import "time"

type Derive struct {
	ID           int    `json:"id"`
	Number       int    `json:"number"`
	Title        string `json:"title"`
	Description  string `json:"description"`
	ImageUrl     string `json:"image_url"`
	ImageLqip    string `json:"image_lqip"`
	ContribCount int    `json:"contrib_count"`
	Points       int    `json:"points"`
	// PointsTier maps points to 1..3 for styling purposes
	PointsTier int `json:"points_tier"`
}

type Contribution struct {
	ImageUrl    string
	ImageLqip   string
	UserName    string
	UserCity    string
	UserComment string
	CreatedAt   time.Time
}

type FooterStats struct {
	TotalDeriven       int
	TotalContributions int
	ActiveUsers        int
	TotalCities        int
	LastActivity       time.Time
}

type TokenInfo struct {
	ID                int       `json:"id"`
	Token             string    `json:"token"`
	BagName           string    `json:"bag_name"`
	CurrentPlayer     string    `json:"current_player"`
	CurrentPlayerCity string    `json:"current_player_city"`
	IsActive          bool      `json:"is_active"`
	MaxUploads        int       `json:"max_uploads"`
	TotalUploads      int       `json:"total_uploads"`
	TotalSessions     int       `json:"total_sessions"`
	SessionStartedAt  time.Time `json:"session_started_at"`
	CreatedAt         time.Time `json:"created_at"`
	Remaining         int       `json:"remaining"`
}

type RecentContrib struct {
	ID           int
	ImageUrl     string
	PlayerName   string
	DeriveNumber int
}

type BagRequest struct {
	ID        int
	Email     string
	CreatedAt time.Time
	Handled   bool
}

type PageNumber struct {
	Number    int
	IsCurrent bool
	IsDots    bool
}
