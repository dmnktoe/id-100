package database

import (
	"context"
	"database/sql"
	"log"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	"id-100/internal/logger"
)

// DB is the database connection pool
var DB *pgxpool.Pool

// Init initializes the database connection and runs migrations
func Init() {
	connStr := os.Getenv("DATABASE_URL")

	var err error
	DB, err = pgxpool.New(context.Background(), connStr)
	if err != nil {
		log.Fatal(err)
	}

	// Run migrations from migration files
	runMigrations()
}

// Close closes the database connection
func Close() {
	if DB != nil {
		DB.Close()
	}
}

// GetFooterStats fetches the numbers shown in the footer of every page. On an error the
// footer shows zeros instead of failing the page.
func GetFooterStats() (totalDeriven, totalContribs, activeUsers, totalCities int, lastActivity sql.NullTime) {
	err := DB.QueryRow(context.Background(), `
		SELECT (SELECT COUNT(*) FROM deriven),
		       COUNT(*),
		       COUNT(DISTINCT NULLIF(user_name, '')),
		       COUNT(DISTINCT NULLIF(user_city, '')),
		       MAX(created_at)
		FROM contributions`).Scan(&totalDeriven, &totalContribs, &activeUsers, &totalCities, &lastActivity)
	if err != nil {
		logger.Warn(context.Background(), "fetch footer stats", err)
	}

	return
}
