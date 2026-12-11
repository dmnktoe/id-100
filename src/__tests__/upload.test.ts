/**
 * Tests for upload module
 */
import { describe, it, expect, beforeEach, vi, afterEach } from "vitest";
import { initUpload, deleteSessionUpload, endSession } from "../lib/upload";

/** Records what the page sends and lets a test answer like the server */
class FakeXHR {
  static last: FakeXHR;
  method = "";
  url = "";
  headers: Record<string, string> = {};
  body: FormData | null = null;
  status = 0;
  responseText = "";
  upload = new EventTarget();
  private events = new EventTarget();

  constructor() {
    FakeXHR.last = this;
  }
  open(method: string, url: string): void {
    this.method = method;
    this.url = url;
  }
  setRequestHeader(name: string, value: string): void {
    this.headers[name] = value;
  }
  addEventListener(type: string, listener: EventListener): void {
    this.events.addEventListener(type, listener);
  }
  send(body: FormData): void {
    this.body = body;
  }
  progress(loaded: number, total: number): void {
    const event = new Event("progress") as any;
    event.lengthComputable = true;
    event.loaded = loaded;
    event.total = total;
    this.upload.dispatchEvent(event);
  }
  respond(status: number, body: unknown): void {
    this.status = status;
    this.responseText = typeof body === "string" ? body : JSON.stringify(body);
    this.events.dispatchEvent(new Event("load"));
  }
  fail(): void {
    this.events.dispatchEvent(new Event("error"));
  }
}

const UPLOAD_PAGE = `
  <form action="/upload" method="POST" id="uploadForm">
    <select id="deriveInput" name="derive_number">
      <option value="" disabled selected>Bitte wählen...</option>
      <option value="1" data-points="1" data-description="Dokumentiere ein Objekt.">1</option>
      <option value="2" data-points="3" data-description="Miss fünf Bordsteinkanten.">2</option>
      <option value="3" data-points="2" data-description="Schon erledigt." disabled>3</option>
    </select>
    <p id="taskPreview" hidden></p>
    <div id="drop-zone">
      <input type="file" id="fileInput" name="image" />
      <span id="drop-text">Foto aufnehmen oder auswählen</span>
      <img id="preview" hidden />
      <span id="dropFile" hidden></span>
    </div>
    <input type="text" id="commentInput" name="comment" />
    <span id="charCount">0</span>
    <p id="uploadError" hidden></p>
    <div id="uploadProgress" hidden><div id="uploadProgressBar"></div></div>
    <button type="submit" id="submitBtn">Hochladen</button>
  </form>
`;

function selectFile(file: File): void {
  const fileInput = document.getElementById("fileInput") as HTMLInputElement;
  const dataTransfer = new DataTransfer();
  dataTransfer.items.add(file);
  fileInput.files = dataTransfer.files;
  fileInput.dispatchEvent(new Event("change", { bubbles: true }));
}

function submitForm(): Event {
  const form = document.getElementById("uploadForm") as HTMLFormElement;
  const event = new Event("submit", { bubbles: true, cancelable: true });
  form.dispatchEvent(event);
  return event;
}

describe("initUpload", () => {
  beforeEach(() => {
    document.body.innerHTML = UPLOAD_PAGE;
    global.fetch = vi.fn();
    window.alert = vi.fn();
    vi.stubGlobal("XMLHttpRequest", FakeXHR);
    URL.createObjectURL = vi.fn(() => "blob:preview");
    URL.revokeObjectURL = vi.fn();
    // Mock location
    delete (window as any).location;
    window.location = {
      ...window.location,
      search: "",
      pathname: "/upload",
      href: "",
      reload: vi.fn(),
    } as any;
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("should initialize without errors when elements are missing", () => {
    document.body.innerHTML = "<div></div>";
    expect(() => initUpload()).not.toThrow();
  });

  it("should show the text and points of the selected task", () => {
    initUpload();

    const select = document.getElementById("deriveInput") as HTMLSelectElement;
    const preview = document.getElementById("taskPreview") as HTMLElement;
    expect(preview.hidden).toBe(true);

    select.value = "2";
    select.dispatchEvent(new Event("change", { bubbles: true }));
    expect(preview.hidden).toBe(false);
    expect(preview.textContent).toBe("ID 2 · 3 PunkteMiss fünf Bordsteinkanten.");

    select.value = "1";
    select.dispatchEvent(new Event("change", { bubbles: true }));
    expect(preview.textContent).toContain("ID 1 · 1 Punkt");
    expect(preview.textContent).not.toContain("Punkte");
  });

  it("should not keep an already uploaded task selected", () => {
    const select = document.getElementById("deriveInput") as HTMLSelectElement;
    select.value = "3";

    initUpload();

    expect(select.value).toBe("");
    expect((document.getElementById("taskPreview") as HTMLElement).hidden).toBe(true);
  });

  it("should highlight the drop zone while a file is dragged over it", () => {
    initUpload();
    const dropZone = document.getElementById("drop-zone") as HTMLElement;

    dropZone.dispatchEvent(new DragEvent("dragover", { bubbles: true, cancelable: true }));
    expect(dropZone.classList.contains("active")).toBe(true);

    dropZone.dispatchEvent(new DragEvent("dragleave", { bubbles: true }));
    expect(dropZone.classList.contains("active")).toBe(false);
  });

  it("should show a preview and the file name of the selected image", () => {
    initUpload();

    selectFile(new File(["test"], "foto.png", { type: "image/png" }));

    const preview = document.getElementById("preview") as HTMLImageElement;
    expect(preview.hidden).toBe(false);
    expect(preview.getAttribute("src")).toBe("blob:preview");
    expect((document.getElementById("drop-text") as HTMLElement).hidden).toBe(true);
    expect((document.getElementById("dropFile") as HTMLElement).textContent).toContain("foto.png");
    expect((document.getElementById("uploadError") as HTMLElement).hidden).toBe(true);
  });

  it("should refuse a file that is not an image", () => {
    initUpload();

    selectFile(new File(["%PDF"], "scan.pdf", { type: "application/pdf" }));

    const error = document.getElementById("uploadError") as HTMLElement;
    expect(error.hidden).toBe(false);
    expect(error.textContent).toContain("kein Bild");
    expect((document.getElementById("preview") as HTMLImageElement).hidden).toBe(true);
    expect((document.getElementById("fileInput") as HTMLInputElement).value).toBe("");
  });

  it("should refuse an image the server would reject as too large", () => {
    initUpload();

    const huge = new File(["x"], "riesig.jpg", { type: "image/jpeg" });
    Object.defineProperty(huge, "size", { value: 31 * 1024 * 1024 });
    selectFile(huge);

    expect((document.getElementById("uploadError") as HTMLElement).textContent).toContain(
      "zu groß"
    );
  });

  it("should update character count for comment input", () => {
    initUpload();

    const commentInput = document.getElementById("commentInput") as HTMLInputElement;
    commentInput.value = "Test comment";
    commentInput.dispatchEvent(new Event("input", { bubbles: true }));

    expect((document.getElementById("charCount") as HTMLElement).textContent).toBe("12");
  });

  it("should send the form in the background and show the progress", () => {
    initUpload();

    const event = submitForm();
    expect(event.defaultPrevented).toBe(true);

    const xhr = FakeXHR.last;
    expect(xhr.method).toBe("POST");
    expect(xhr.url).toBe("/upload");
    expect(xhr.headers["Accept"]).toBe("application/json");
    expect(xhr.body).toBeInstanceOf(FormData);

    const submitBtn = document.getElementById("submitBtn") as HTMLButtonElement;
    const progress = document.getElementById("uploadProgress") as HTMLElement;
    const bar = document.getElementById("uploadProgressBar") as HTMLElement;
    expect(submitBtn.disabled).toBe(true);
    expect(progress.hidden).toBe(false);

    xhr.progress(42, 100);
    expect(bar.style.width).toBe("42%");
    expect(submitBtn.innerText).toBe("Wird hochgeladen … 42 %");
    expect(progress.getAttribute("aria-valuenow")).toBe("42");

    xhr.progress(100, 100);
    expect(submitBtn.innerText).toBe("Wird verarbeitet …");
  });

  it("should not send the form twice while an upload is running", () => {
    initUpload();

    submitForm();
    const first = FakeXHR.last;
    submitForm();

    expect(FakeXHR.last).toBe(first);
  });

  it("should go to the confirmation after a successful upload", () => {
    initUpload();
    submitForm();

    FakeXHR.last.respond(200, { redirect: "/upload?uploaded=1" });

    expect(window.location.href).toBe("/upload?uploaded=1");
  });

  it("should show the server's reason inside the form when an upload fails", () => {
    initUpload();
    submitForm();

    FakeXHR.last.respond(409, { error: "Für diese Aufgabe hast du bereits ein Bild hochgeladen." });

    const error = document.getElementById("uploadError") as HTMLElement;
    const submitBtn = document.getElementById("submitBtn") as HTMLButtonElement;
    expect(error.hidden).toBe(false);
    expect(error.textContent).toBe("Für diese Aufgabe hast du bereits ein Bild hochgeladen.");
    expect(submitBtn.disabled).toBe(false);
    expect(submitBtn.innerText).toBe("Hochladen");
    expect((document.getElementById("uploadProgress") as HTMLElement).hidden).toBe(true);
    expect(window.location.href).toBe("");

    // The player can try again right away
    submitForm();
    expect(error.hidden).toBe(true);
    FakeXHR.last.respond(200, {});
    expect(window.location.href).toBe("/upload?uploaded=1");
  });

  it("should explain a body the server refuses as too large", () => {
    initUpload();
    submitForm();

    FakeXHR.last.respond(413, { message: "Request Entity Too Large" });

    expect((document.getElementById("uploadError") as HTMLElement).textContent).toContain(
      "zu groß"
    );
  });

  it("should show a general message when the answer is not JSON", () => {
    initUpload();
    submitForm();

    FakeXHR.last.respond(502, "<html>Bad Gateway</html>");

    expect((document.getElementById("uploadError") as HTMLElement).textContent).toBe(
      "Der Upload ist fehlgeschlagen. Bitte versuche es erneut."
    );
  });

  it("should reload to the server's page when the session is gone", () => {
    initUpload();
    submitForm();

    FakeXHR.last.respond(403, "<html>Zugang verweigert</html>");

    expect(window.location.reload).toHaveBeenCalled();
  });

  it("should tell the player when the connection fails", () => {
    initUpload();
    submitForm();

    FakeXHR.last.fail();

    const error = document.getElementById("uploadError") as HTMLElement;
    expect(error.textContent).toContain("Keine Verbindung");
    expect((document.getElementById("submitBtn") as HTMLButtonElement).disabled).toBe(false);
  });

  it("should remove the confirmation parameter from the address", () => {
    window.location.search = "?uploaded=1&number=5";
    const replaceState = vi.spyOn(history, "replaceState").mockImplementation(() => {});

    initUpload();

    expect(replaceState).toHaveBeenCalledWith(null, "", "/upload?number=5");
  });
});

describe("deleteSessionUpload", () => {
  beforeEach(() => {
    global.fetch = vi.fn();
    window.alert = vi.fn();
    window.confirm = vi.fn(() => true);
    delete (window as any).location;
    window.location = {
      ...window.location,
      search: "",
      reload: vi.fn(),
    } as any;
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("should delete session upload when confirmed", async () => {
    const mockFetch = vi.fn().mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({ status: "deleted" }),
    });
    global.fetch = mockFetch;

    const btn = document.createElement("button");

    await deleteSessionUpload(1, btn);

    expect(window.confirm).toHaveBeenCalledWith(
      "Upload wirklich löschen? Diese Aktion kann nicht rückgängig gemacht werden."
    );
    // The session cookie authenticates the request, the token never appears in a URL
    expect(mockFetch).toHaveBeenCalledWith("/upload/contributions/1/delete", { method: "POST" });
    expect(window.location.reload).toHaveBeenCalled();
  });

  it("should not delete when cancelled", async () => {
    window.confirm = vi.fn(() => false);
    const mockFetch = vi.fn();
    global.fetch = mockFetch;

    const btn = document.createElement("button");

    await deleteSessionUpload(1, btn);

    expect(mockFetch).not.toHaveBeenCalled();
  });

  it("should show error when deletion fails", async () => {
    const mockFetch = vi.fn().mockResolvedValue({
      ok: false,
      json: () => Promise.resolve({ error: "Not authorized" }),
    });
    global.fetch = mockFetch;

    const btn = document.createElement("button");

    await deleteSessionUpload(1, btn);

    expect(window.alert).toHaveBeenCalledWith("Fehler: Not authorized");
    expect(window.location.reload).not.toHaveBeenCalled();
  });

  it("should reload to the server's page when the session is gone", async () => {
    // The token middleware answers a rejected session with an HTML page, not JSON
    const mockFetch = vi.fn().mockResolvedValue({
      ok: false,
      status: 403,
      json: () => Promise.reject(new SyntaxError("Unexpected token '<'")),
    });
    global.fetch = mockFetch;

    await deleteSessionUpload(1, document.createElement("button"));

    expect(window.alert).toHaveBeenCalledWith("Fehler: Unbekannter Fehler");
    expect(window.location.reload).toHaveBeenCalled();
  });

  it("should handle network error", async () => {
    const mockFetch = vi.fn().mockRejectedValue(new Error("Network error"));
    global.fetch = mockFetch;

    const btn = document.createElement("button");

    await deleteSessionUpload(1, btn);

    expect(window.alert).toHaveBeenCalledWith("Fehler: Network error");
  });
});

describe("endSession", () => {
  beforeEach(() => {
    global.fetch = vi.fn();
    window.alert = vi.fn();
    window.confirm = vi.fn(() => true);
    delete (window as any).location;
    window.location = {
      ...window.location,
      search: "",
      href: "",
      reload: vi.fn(),
    } as any;
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("should end session when confirmed", async () => {
    const mockFetch = vi.fn().mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({ message: "Session ended" }),
    });
    global.fetch = mockFetch;

    await endSession();

    expect(window.confirm).toHaveBeenCalledWith(
      "Session wirklich beenden? Das Werkzeug wird zurückgesetzt und kann an den nächsten Spieler weitergegeben werden."
    );
    expect(mockFetch).toHaveBeenCalledWith("/upload/end-session", { method: "POST" });
    expect(window.alert).toHaveBeenCalledWith("Session ended");
    expect(window.location.href).toBe("/");
  });

  it("should not end session when cancelled", async () => {
    window.confirm = vi.fn(() => false);
    const mockFetch = vi.fn();
    global.fetch = mockFetch;

    await endSession();

    expect(mockFetch).not.toHaveBeenCalled();
  });

  it("should show error when ending session fails", async () => {
    const mockFetch = vi.fn().mockResolvedValue({
      ok: false,
      json: () => Promise.resolve({ error: "Session not found" }),
    });
    global.fetch = mockFetch;

    await endSession();

    expect(window.alert).toHaveBeenCalledWith("Fehler: Session not found");
    expect(window.location.href).toBe("");
  });

  it("should not report success when the response is not JSON", async () => {
    const mockFetch = vi.fn().mockResolvedValue({
      ok: false,
      status: 500,
      json: () => Promise.reject(new SyntaxError("Unexpected token 'D'")),
    });
    global.fetch = mockFetch;

    await endSession();

    expect(window.alert).toHaveBeenCalledWith("Fehler: Unbekannter Fehler");
    expect(window.location.href).toBe("");
  });

  it("should handle network error", async () => {
    const mockFetch = vi.fn().mockRejectedValue(new Error("Network error"));
    global.fetch = mockFetch;

    await endSession();

    expect(window.alert).toHaveBeenCalledWith("Fehler: Network error");
  });
});
