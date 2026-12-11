/**
 * Upload page functionality
 * Handles the task preview, image selection, the upload itself and session management
 */

import { getErrorMessage, readJson } from "./utils";

interface ApiResult {
  message: string;
  error: string;
  redirect: string;
}

/** Largest file the page sends. The server rejects request bodies above 32 MiB. */
const MAX_FILE_BYTES = 30 * 1024 * 1024;

const UPLOADED_URL = "/upload?uploaded=1";
const SUBMIT_LABEL = "Hochladen";

const MESSAGE_NOT_AN_IMAGE = "Diese Datei ist kein Bild. Bitte wähle ein Foto aus.";
const MESSAGE_TOO_LARGE = "Das Bild ist zu groß (maximal 30 MB). Bitte wähle ein kleineres Bild.";
const MESSAGE_OFFLINE =
  "Keine Verbindung zum Server. Bitte prüfe deine Internetverbindung und versuche es erneut.";
const MESSAGE_FAILED = "Der Upload ist fehlgeschlagen. Bitte versuche es erneut.";

/**
 * Show why a request of the upload page failed.
 * A 403 means the bag session is gone (ended, reset or deactivated): the reload shows the
 * server's page that tells the player what to do.
 */
function reportFailure(response: Response, data: Partial<ApiResult>): void {
  alert("Fehler: " + (data.error || "Unbekannter Fehler"));
  if (response.status === 403) {
    location.reload();
  }
}

/**
 * Initialize upload page functionality
 */
export function initUpload(): void {
  forgetUploadedParam();

  const form = document.getElementById("uploadForm") as HTMLFormElement | null;
  if (!form) {
    return; // Not on the upload page, or the upload limit is reached
  }

  initTaskPreview();
  initImagePicker();
  initCommentCounter();

  form.addEventListener("submit", (e: Event) => {
    e.preventDefault();
    submitUpload(form);
  });
}

/**
 * Show the text and points of the selected task below the task list
 */
function initTaskPreview(): void {
  const select = document.getElementById("deriveInput") as HTMLSelectElement | null;
  const preview = document.getElementById("taskPreview") as HTMLElement | null;
  if (!select) return;

  // A task opened via ?number= may already be done: don't leave a disabled option selected
  const selected = select.options[select.selectedIndex];
  if (selected && selected.disabled && selected.value !== "") {
    select.value = "";
  }

  if (!preview) return;
  const update = () => showTask(select, preview);
  select.addEventListener("change", update);
  update();
}

function showTask(select: HTMLSelectElement, preview: HTMLElement): void {
  const option = select.options[select.selectedIndex];
  const description = option?.dataset.description;
  if (!option || !option.value || !description) {
    preview.hidden = true;
    return;
  }

  const points = Number(option.dataset.points) || 0;
  const heading = document.createElement("strong");
  heading.textContent = `ID ${option.value} · ${points} ${points === 1 ? "Punkt" : "Punkte"}`;

  preview.replaceChildren(heading, document.createElement("br"), description);
  preview.hidden = false;
}

/**
 * The file input covers the whole drop zone, so tapping, dropping and keyboard use are handled
 * by the browser. This adds the preview and rejects files the server would refuse anyway.
 */
function initImagePicker(): void {
  const zone = document.getElementById("drop-zone") as HTMLElement | null;
  const input = document.getElementById("fileInput") as HTMLInputElement | null;
  if (!zone || !input) return;

  ["dragenter", "dragover"].forEach((type) =>
    zone.addEventListener(type, () => zone.classList.add("active"))
  );
  ["dragleave", "drop"].forEach((type) =>
    zone.addEventListener(type, () => zone.classList.remove("active"))
  );

  input.addEventListener("change", () => {
    const file = input.files?.[0];
    const problem = file ? fileProblem(file) : "";
    if (problem) {
      input.value = "";
    }
    showSelectedImage(problem ? undefined : file);
    showError(problem);
  });
}

/**
 * Returns why a file cannot be uploaded, or an empty string
 */
function fileProblem(file: File): string {
  // Some phones report no type for photos, so only a clearly different type is refused
  if (file.type && !file.type.startsWith("image/")) {
    return MESSAGE_NOT_AN_IMAGE;
  }
  if (file.size > MAX_FILE_BYTES) {
    return MESSAGE_TOO_LARGE;
  }
  return "";
}

let previewUrl = "";

function showSelectedImage(file: File | undefined): void {
  const preview = document.getElementById("preview") as HTMLImageElement | null;
  const text = document.getElementById("drop-text") as HTMLElement | null;
  const label = document.getElementById("dropFile") as HTMLElement | null;

  if (previewUrl) {
    URL.revokeObjectURL(previewUrl);
    previewUrl = "";
  }

  if (text) text.hidden = Boolean(file);
  if (label) {
    label.textContent = file
      ? `${file.name} · ${formatSize(file.size)} – tippen, um ein anderes Bild zu wählen`
      : "";
    label.hidden = !file;
  }
  if (!preview) return;

  if (!file) {
    preview.removeAttribute("src");
    preview.hidden = true;
    return;
  }

  // Not every format can be displayed (HEIC outside Safari). The file stays selected and the
  // server decides whether it can read it.
  preview.onerror = () => {
    preview.hidden = true;
  };
  previewUrl = URL.createObjectURL(file);
  preview.src = previewUrl;
  preview.hidden = false;
}

function formatSize(bytes: number): string {
  if (bytes < 1024 * 1024) {
    return `${Math.max(1, Math.round(bytes / 1024))} KB`;
  }
  return `${(bytes / (1024 * 1024)).toFixed(1).replace(".", ",")} MB`;
}

function initCommentCounter(): void {
  const commentInput = document.getElementById("commentInput") as HTMLInputElement | null;
  const charCount = document.getElementById("charCount") as HTMLElement | null;
  if (!commentInput || !charCount) return;

  commentInput.addEventListener("input", () => {
    charCount.textContent = commentInput.value.length.toString();
  });
}

let uploading = false;

/**
 * Send the form in the background so the player sees the progress of a large photo and, if
 * something goes wrong, the reason inside the form with everything still filled in.
 */
function submitUpload(form: HTMLFormElement): void {
  if (uploading) return;

  const file = (document.getElementById("fileInput") as HTMLInputElement | null)?.files?.[0];
  const problem = file ? fileProblem(file) : "";
  if (problem) {
    showError(problem);
    return;
  }

  showError("");
  setUploading(true);
  setProgress(0);

  const xhr = new XMLHttpRequest();
  xhr.open("POST", form.getAttribute("action") || "/upload");
  xhr.setRequestHeader("Accept", "application/json");

  xhr.upload.addEventListener("progress", (e: ProgressEvent) => {
    if (e.lengthComputable && e.total > 0) {
      setProgress(e.loaded / e.total);
    }
  });
  xhr.addEventListener("load", () => finishUpload(xhr.status, parseResult(xhr.responseText)));
  xhr.addEventListener("error", () => failUpload(MESSAGE_OFFLINE));
  xhr.addEventListener("abort", () => failUpload(MESSAGE_FAILED));

  xhr.send(new FormData(form));
}

function parseResult(body: string): Partial<ApiResult> {
  try {
    const data: unknown = JSON.parse(body);
    return data && typeof data === "object" ? (data as Partial<ApiResult>) : {};
  } catch {
    return {};
  }
}

function finishUpload(status: number, data: Partial<ApiResult>): void {
  if (status >= 200 && status < 300) {
    location.href = data.redirect || UPLOADED_URL;
    return;
  }
  if (status === 403) {
    // The session is gone or the limit is reached: the server's page explains what to do
    location.reload();
    return;
  }
  if (status === 413) {
    failUpload(MESSAGE_TOO_LARGE);
    return;
  }
  failUpload(data.error || MESSAGE_FAILED);
}

function failUpload(message: string): void {
  setUploading(false);
  showError(message);
}

function setUploading(active: boolean): void {
  uploading = active;

  const button = document.getElementById("submitBtn") as HTMLButtonElement | null;
  if (button) {
    button.disabled = active;
    if (!active) button.innerText = SUBMIT_LABEL;
  }
  const progress = document.getElementById("uploadProgress") as HTMLElement | null;
  if (progress) progress.hidden = !active;
}

/**
 * @param fraction - Share of the request body that has been sent, from 0 to 1
 */
function setProgress(fraction: number): void {
  const percent = Math.min(100, Math.round(fraction * 100));

  const progress = document.getElementById("uploadProgress") as HTMLElement | null;
  const bar = document.getElementById("uploadProgressBar") as HTMLElement | null;
  if (progress) progress.setAttribute("aria-valuenow", String(percent));
  if (bar) bar.style.width = `${percent}%`;

  const button = document.getElementById("submitBtn") as HTMLButtonElement | null;
  if (button) {
    // Once everything is sent the server still converts and stores the image
    button.innerText = percent >= 100 ? "Wird verarbeitet …" : `Wird hochgeladen … ${percent} %`;
  }
}

function showError(message: string): void {
  const box = document.getElementById("uploadError") as HTMLElement | null;
  if (!box) return;
  box.textContent = message;
  box.hidden = message === "";
  if (message) {
    box.scrollIntoView?.({ block: "nearest", behavior: "smooth" });
  }
}

/**
 * After an upload the server shows a confirmation for ?uploaded=1. The parameter is removed
 * from the address so a reload does not confirm the same upload again.
 */
function forgetUploadedParam(): void {
  const params = new URLSearchParams(location.search);
  if (!params.has("uploaded")) return;

  params.delete("uploaded");
  const query = params.toString();
  history.replaceState(null, "", location.pathname + (query ? "?" + query : ""));
}

/**
 * Delete a session upload
 */
export async function deleteSessionUpload(id: number, _btn: HTMLElement): Promise<void> {
  if (!confirm("Upload wirklich löschen? Diese Aktion kann nicht rückgängig gemacht werden."))
    return;

  try {
    const response = await fetch(`/upload/contributions/${id}/delete`, { method: "POST" });
    const data = await readJson<ApiResult>(response);

    if (response.ok) {
      // Reload page to update uploaded numbers and points
      location.reload();
    } else {
      reportFailure(response, data);
    }
  } catch (err) {
    alert("Fehler: " + getErrorMessage(err));
  }
}

/**
 * End session - return bag for next player
 */
export async function endSession(): Promise<void> {
  if (
    !confirm(
      "Session wirklich beenden? Das Werkzeug wird zurückgesetzt und kann an den nächsten Spieler weitergegeben werden."
    )
  )
    return;

  try {
    const response = await fetch("/upload/end-session", { method: "POST" });
    const data = await readJson<ApiResult>(response);

    if (response.ok) {
      alert(data.message || "Session beendet");
      // This device is done with the bag: the next player scans the QR code
      location.href = "/";
    } else {
      reportFailure(response, data);
    }
  } catch (err) {
    alert("Fehler: " + getErrorMessage(err));
  }
}

// Export functions to global window object for inline onclick handlers
if (typeof window !== "undefined") {
  (window as any).deleteSessionUpload = deleteSessionUpload;
  (window as any).endSession = endSession;
}
