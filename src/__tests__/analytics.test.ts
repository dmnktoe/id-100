import { describe, it, expect, beforeEach, afterEach, vi } from "vitest";
import { initAnalytics } from "../lib/analytics";

describe("initAnalytics", () => {
  let added: HTMLScriptElement[];

  beforeEach(() => {
    added = [];
    // happy-dom refuses to fetch scripts, so the element is recorded instead of attached
    vi.spyOn(document.head, "appendChild").mockImplementation((node) => {
      added.push(node as unknown as HTMLScriptElement);
      return node;
    });
    document.body.innerHTML = "";
    window.UMAMI_SCRIPT_URL = "https://analytics.example/script.js";
    window.UMAMI_WEBSITE_ID = "site-1";
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("loads Umami right away, without a consent prompt", () => {
    initAnalytics();

    expect(added).toHaveLength(1);
    expect(added[0].src).toBe("https://analytics.example/script.js");
    expect(added[0].dataset.websiteId).toBe("site-1");
    expect(added[0].defer).toBe(true);
    expect(document.body.children).toHaveLength(0);
  });

  it("loads nothing when Umami is not configured", () => {
    window.UMAMI_WEBSITE_ID = "";

    initAnalytics();

    expect(added).toHaveLength(0);
  });
});
