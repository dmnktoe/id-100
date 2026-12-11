// Package logger is the one place errors are logged: every call writes a line to the
// process log and reports the error to Sentry when a DSN is configured.
package logger

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/getsentry/sentry-go"
	sentryhttp "github.com/getsentry/sentry-go/http"
	"github.com/labstack/echo/v5"
)

const flushTimeout = 2 * time.Second

type Options struct {
	DSN         string
	Environment string
	Release     string
}

// Init turns on error reporting. Without a DSN the logger only writes to the process log.
func Init(opts Options) error {
	if opts.DSN == "" {
		return nil
	}
	err := sentry.Init(sentry.ClientOptions{
		Dsn:         opts.DSN,
		Environment: opts.Environment,
		Release:     opts.Release,
		Tags:        map[string]string{"layer": "backend", "platform": "go"},
	})
	if err != nil {
		return fmt.Errorf("sentry initialization failed: %w", err)
	}
	return nil
}

func Flush() {
	sentry.Flush(flushTimeout)
}

// Middleware gives every request its own Sentry hub, so a reported error carries the
// request it happened in, and reports panics before Echo's recover middleware handles them.
func Middleware() echo.MiddlewareFunc {
	return echo.WrapMiddleware(sentryhttp.New(sentryhttp.Options{Repanic: true}).Handle)
}

// Error logs a failure that broke the request or task at hand.
func Error(ctx context.Context, msg string, err error, attrs ...slog.Attr) {
	report(ctx, slog.LevelError, sentry.LevelError, msg, err, attrs)
}

// Warn logs a failure the caller recovered from.
func Warn(ctx context.Context, msg string, err error, attrs ...slog.Attr) {
	report(ctx, slog.LevelWarn, sentry.LevelWarning, msg, err, attrs)
}

func report(ctx context.Context, level slog.Level, sentryLevel sentry.Level, msg string, err error, attrs []slog.Attr) {
	if err == nil {
		err = errors.New(msg)
	} else {
		err = fmt.Errorf("%s: %w", msg, err)
	}

	slog.LogAttrs(ctx, level, err.Error(), attrs...)

	hub := sentry.GetHubFromContext(ctx)
	if hub == nil {
		hub = sentry.CurrentHub()
	}
	hub.WithScope(func(scope *sentry.Scope) {
		scope.SetLevel(sentryLevel)
		if len(attrs) > 0 {
			fields := make(sentry.Context, len(attrs))
			for _, attr := range attrs {
				fields[attr.Key] = attr.Value.Resolve().Any()
			}
			scope.SetContext("fields", fields)
		}
		hub.CaptureException(err)
	})
}
