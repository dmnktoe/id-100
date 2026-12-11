package logger

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/getsentry/sentry-go"
)

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return &buf
}

func contextWithTransport(t *testing.T) (context.Context, *sentry.MockTransport) {
	t.Helper()
	transport := &sentry.MockTransport{}
	client, err := sentry.NewClient(sentry.ClientOptions{
		Dsn:       "https://public@example.invalid/1",
		Transport: transport,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	hub := sentry.NewHub(client, sentry.NewScope())
	return sentry.SetHubOnContext(context.Background(), hub), transport
}

func TestErrorWritesALogLineAndReportsTheError(t *testing.T) {
	logged := captureLog(t)
	ctx, transport := contextWithTransport(t)
	cause := errors.New("connection refused")

	Error(ctx, "store image", cause, slog.Int("token_id", 7))

	line := logged.String()
	for _, want := range []string{"level=ERROR", "store image: connection refused", "token_id=7"} {
		if !strings.Contains(line, want) {
			t.Errorf("log line %q does not contain %q", line, want)
		}
	}

	events := transport.Events()
	if len(events) != 1 {
		t.Fatalf("reported %d events, want 1", len(events))
	}
	event := events[0]
	if event.Level != sentry.LevelError {
		t.Errorf("level = %q, want %q", event.Level, sentry.LevelError)
	}
	if got := event.Contexts["fields"]["token_id"]; got != int64(7) {
		t.Errorf("fields.token_id = %v (%T), want 7", got, got)
	}
	last := event.Exception[len(event.Exception)-1]
	if last.Value != "store image: connection refused" {
		t.Errorf("exception value = %q", last.Value)
	}
}

func TestWarnReportsAtWarningLevel(t *testing.T) {
	logged := captureLog(t)
	ctx, transport := contextWithTransport(t)

	Warn(ctx, "remove image", errors.New("not found"))

	if !strings.Contains(logged.String(), "level=WARN") {
		t.Errorf("log line %q is not a warning", logged.String())
	}
	events := transport.Events()
	if len(events) != 1 || events[0].Level != sentry.LevelWarning {
		t.Fatalf("events = %+v, want one warning", events)
	}
}

func TestErrorWithoutAnErrorValueReportsTheMessage(t *testing.T) {
	captureLog(t)
	ctx, transport := contextWithTransport(t)

	Error(ctx, "admin credentials are not configured", nil)

	events := transport.Events()
	if len(events) != 1 {
		t.Fatalf("reported %d events, want 1", len(events))
	}
	if got := events[0].Exception[0].Value; got != "admin credentials are not configured" {
		t.Errorf("exception value = %q", got)
	}
}

func TestLoggingWorksWithoutSentry(t *testing.T) {
	logged := captureLog(t)

	Error(context.Background(), "query failed", errors.New("timeout"))

	if !strings.Contains(logged.String(), "query failed: timeout") {
		t.Errorf("log line %q is missing the error", logged.String())
	}
}

func TestInitWithoutDSNIsANoOp(t *testing.T) {
	if err := Init(Options{}); err != nil {
		t.Fatalf("Init: %v", err)
	}
}
