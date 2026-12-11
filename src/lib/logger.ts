/**
 * The one place the frontend logs errors: every call writes to the console and reports the
 * error to Sentry when a DSN is configured. Mirrors internal/logger on the server.
 */

import * as Sentry from "@sentry/browser";

export type LogFields = Readonly<Record<string, string | number | boolean | null>>;

type Level = "error" | "warning";

export function initLogger(): void {
  const dsn = window.SENTRY_DSN;
  if (!dsn || window.ENVIRONMENT === "development") return;

  Sentry.init({
    dsn,
    environment: window.ENVIRONMENT || "production",
    release: window.APP_VERSION,
    initialScope: { tags: { layer: "frontend", platform: "browser" } },
  });
}

function describe(cause: unknown): string {
  return cause instanceof Error ? cause.message : String(cause);
}

function report(level: Level, message: string, cause?: unknown, fields?: LogFields): void {
  const error =
    cause === undefined
      ? new Error(message)
      : new Error(`${message}: ${describe(cause)}`, { cause });

  const write = level === "error" ? console.error : console.warn;
  write(error, ...(fields ? [fields] : []));

  Sentry.withScope((scope) => {
    scope.setLevel(level);
    if (fields) scope.setContext("fields", { ...fields });
    Sentry.captureException(error);
  });
}

export const logger = {
  /** A failure that broke what the user was doing. */
  error(message: string, cause?: unknown, fields?: LogFields): void {
    report("error", message, cause, fields);
  },
  /** A failure the page recovered from. */
  warn(message: string, cause?: unknown, fields?: LogFields): void {
    report("warning", message, cause, fields);
  },
};
