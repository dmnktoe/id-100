import { describe, it, expect, beforeEach, afterEach, vi } from "vitest";

const scope = { setLevel: vi.fn(), setContext: vi.fn() };
const sentry = vi.hoisted(() => ({
  init: vi.fn(),
  captureException: vi.fn(),
  withScope: vi.fn(),
}));
vi.mock("@sentry/browser", () => sentry);

import { initLogger, logger } from "../lib/logger";

describe("logger", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    sentry.withScope.mockImplementation((run: (s: typeof scope) => void) => run(scope));
    vi.spyOn(console, "error").mockImplementation(() => {});
    vi.spyOn(console, "warn").mockImplementation(() => {});
    window.SENTRY_DSN = "https://public@sentry.example/1";
    window.ENVIRONMENT = "production";
    window.APP_VERSION = "1.2.3";
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  describe("initLogger", () => {
    it("reports errors only: no tracing and no session replay", () => {
      initLogger();

      expect(sentry.init).toHaveBeenCalledTimes(1);
      const options = sentry.init.mock.calls[0][0];
      expect(options).toMatchObject({
        dsn: "https://public@sentry.example/1",
        environment: "production",
        release: "1.2.3",
      });
      expect(options).not.toHaveProperty("integrations");
      expect(options).not.toHaveProperty("tracesSampleRate");
      expect(options).not.toHaveProperty("replaysSessionSampleRate");
      expect(options).not.toHaveProperty("replaysOnErrorSampleRate");
    });

    it("stays off without a DSN", () => {
      window.SENTRY_DSN = "";

      initLogger();

      expect(sentry.init).not.toHaveBeenCalled();
    });

    it("stays off in development", () => {
      window.ENVIRONMENT = "development";

      initLogger();

      expect(sentry.init).not.toHaveBeenCalled();
    });
  });

  it("writes an error to the console and reports it with its cause and fields", () => {
    const cause = new TypeError("Failed to fetch");

    logger.error("send bag request", cause, { status: 502 });

    const reported = sentry.captureException.mock.calls[0][0] as Error;
    expect(reported.message).toBe("send bag request: Failed to fetch");
    expect(reported.cause).toBe(cause);
    expect(scope.setLevel).toHaveBeenCalledWith("error");
    expect(scope.setContext).toHaveBeenCalledWith("fields", { status: 502 });
    expect(console.error).toHaveBeenCalledWith(reported, { status: 502 });
  });

  it("reports a warning at warning level", () => {
    logger.warn("search cities", "timeout");

    const reported = sentry.captureException.mock.calls[0][0] as Error;
    expect(reported.message).toBe("search cities: timeout");
    expect(scope.setLevel).toHaveBeenCalledWith("warning");
    expect(scope.setContext).not.toHaveBeenCalled();
    expect(console.warn).toHaveBeenCalledWith(reported);
    expect(console.error).not.toHaveBeenCalled();
  });

  it("reports a message that has no underlying error", () => {
    logger.error("upload form is missing");

    const reported = sentry.captureException.mock.calls[0][0] as Error;
    expect(reported.message).toBe("upload form is missing");
  });
});
