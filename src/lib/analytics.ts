/**
 * Umami sets no cookies and stores nothing on the device, so it loads without a consent prompt.
 */
export function initAnalytics(): void {
  const scriptUrl = window.UMAMI_SCRIPT_URL;
  const websiteId = window.UMAMI_WEBSITE_ID;
  if (!scriptUrl || !websiteId) return;

  const script = document.createElement("script");
  script.defer = true;
  script.src = scriptUrl;
  script.dataset.websiteId = websiteId;
  document.head.appendChild(script);
}
