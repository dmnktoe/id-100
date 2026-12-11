package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/getsentry/sentry-go"
	sentryhttp "github.com/getsentry/sentry-go/http"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	"id-100/internal/config"
	"id-100/internal/database"
	"id-100/internal/handlers"
	appMiddleware "id-100/internal/middleware"
	appSentry "id-100/internal/sentry"
	"id-100/internal/templates"
	"id-100/internal/version"
)

// Server timeouts. Echo's default caps the whole request, body included, at 30 seconds, which
// cuts off full-resolution phone photos on a slow mobile connection.
const (
	readHeaderTimeout = 10 * time.Second
	readTimeout       = 5 * time.Minute
	idleTimeout       = 2 * time.Minute
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

// run starts the server and returns once it has shut down, so the deferred cleanup
// (Sentry flush, database pool) also runs on SIGTERM.
func run() error {
	// Load configuration (validates and caches config values)
	cfg := config.Load()

	// Initialize Sentry
	if err := appSentry.InitWithOptions(appSentry.InitOptions{
		DSN:              cfg.SentryDSN,
		Environment:      cfg.Environment,
		Release:          version.Version,
		TracesSampleRate: 0.1,
	}); err != nil {
		log.Printf("Failed to initialize Sentry error tracking, continuing without it. Please verify SENTRY_DSN configuration: %v", err)
	}
	defer sentry.Flush(2 * time.Second)

	// Initialize database
	database.Init()
	defer database.Close()

	// Initialize session store
	appMiddleware.InitSessionStore(cfg.SessionSecret, cfg.IsProduction)

	e := echo.New()

	e.Use(appMiddleware.RequestLogger())
	e.Use(middleware.Recover())

	// Security headers
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			c.Response().Header().Set("X-Content-Type-Options", "nosniff")
			c.Response().Header().Set("X-Frame-Options", "DENY")
			c.Response().Header().Set("Referrer-Policy", "same-origin")
			return next(c)
		}
	})

	// Add Sentry middleware if configured
	if cfg.SentryDSN != "" {
		e.Use(echo.WrapMiddleware(sentryhttp.New(sentryhttp.Options{
			Repanic: true,
		}).Handle))
	}

	// Load and set up templates
	t := templates.New(cfg)
	e.Renderer = t

	// Register routes
	handlers.RegisterRoutes(e, cfg.BaseURL)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	server := echo.StartConfig{
		Address: ":" + cfg.Port,
		BeforeServeFunc: func(s *http.Server) error {
			s.ReadHeaderTimeout = readHeaderTimeout
			s.ReadTimeout = readTimeout
			s.IdleTimeout = idleTimeout
			return nil
		},
	}

	// Log app version
	log.Printf("Starting server on port %s (version=%s)", cfg.Port, version.Version)
	return server.Start(ctx, e)
}
