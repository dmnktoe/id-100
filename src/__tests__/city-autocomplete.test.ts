import { describe, it, expect, beforeEach, afterEach, vi } from "vitest";
import { initCityAutocomplete, initFormValidation, resetState } from "../lib/city-autocomplete";

const mockCities = ["Berlin", "Bernau", "München", "Hamburg", "Köln", "Frankfurt am Main"];

// Replaced per test to simulate an outage or slow answers
const search = vi.hoisted(() => vi.fn());

vi.mock("meilisearch", () => ({
  Meilisearch: vi.fn().mockImplementation(function () {
    return { index: vi.fn(() => ({ search })) };
  }),
}));

function hitsFor(query: string) {
  const hits = mockCities
    .filter((name) => name.toLowerCase().includes(query.toLowerCase()))
    .map((name) => ({ name }));
  return { hits, estimatedTotalHits: hits.length };
}

const DEBOUNCE_MS = 350;
const wait = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));

describe("name entry form", () => {
  let container: HTMLDivElement;
  let form: HTMLFormElement;
  let nameInput: HTMLInputElement;
  let cityInput: HTMLInputElement;
  let privacyCheckbox: HTMLInputElement;

  const dropdown = () => document.querySelector(".city-dropdown") as HTMLDivElement;
  const items = () => Array.from(dropdown().querySelectorAll<HTMLElement>(".city-dropdown-item"));
  const errorText = (id: string) => {
    const box = document.getElementById(id) as HTMLElement;
    return box.hidden ? "" : box.textContent;
  };

  async function typeCity(value: string): Promise<void> {
    cityInput.value = value;
    cityInput.dispatchEvent(new Event("input", { bubbles: true }));
    await wait(DEBOUNCE_MS);
  }

  function submit(): Event {
    const event = new Event("submit", { bubbles: true, cancelable: true });
    form.dispatchEvent(event);
    return event;
  }

  beforeEach(() => {
    container = document.createElement("div");
    container.innerHTML = `
      <form id="nameForm" novalidate>
        <input type="text" id="playerName" name="player_name" />
        <p id="playerNameError" hidden></p>
        <input type="text" id="playerCity" name="player_city" />
        <small id="playerCityHint">Beginne zu tippen und wähle deinen Ort aus der Liste.</small>
        <p id="playerCityError" hidden></p>
        <input type="checkbox" id="privacyCheckbox" name="agree_privacy" />
        <p id="privacyError" hidden></p>
        <button type="submit" id="submitBtn" class="submit-btn">Weiter zum Upload</button>
      </form>
    `;
    document.body.appendChild(container);
    form = document.getElementById("nameForm") as HTMLFormElement;
    nameInput = document.getElementById("playerName") as HTMLInputElement;
    cityInput = document.getElementById("playerCity") as HTMLInputElement;
    privacyCheckbox = document.getElementById("privacyCheckbox") as HTMLInputElement;

    (window as any).GEOCODING_API_URL = "http://localhost:8081";
    search.mockReset();
    search.mockImplementation(async (query: string) => hitsFor(query));
    vi.spyOn(console, "error").mockImplementation(() => {});
    vi.spyOn(console, "warn").mockImplementation(() => {});

    resetState();
    initCityAutocomplete();
    initFormValidation();
  });

  afterEach(() => {
    document.body.removeChild(container);
    vi.restoreAllMocks();
  });

  it("should create a hidden suggestion list next to the city field", () => {
    expect(dropdown()).toBeTruthy();
    expect(dropdown().style.display).toBe("none");
    expect(cityInput.getAttribute("aria-expanded")).toBe("false");
  });

  it("should suggest cities once two characters are typed", async () => {
    await typeCity("B");
    expect(dropdown().style.display).toBe("none");
    expect(search).not.toHaveBeenCalled();

    await typeCity("Be");
    expect(dropdown().style.display).toBe("block");
    expect(items().map((item) => item.textContent)).toEqual(["Berlin", "Bernau"]);
    expect(cityInput.getAttribute("aria-expanded")).toBe("true");
  });

  it("should take over the suggestion that is clicked", async () => {
    await typeCity("Ber");
    items()[1].click();

    expect(cityInput.value).toBe("Bernau");
    expect(cityInput.classList.contains("city-selected")).toBe(true);
    expect(dropdown().style.display).toBe("none");
  });

  it("should select with the keyboard and not send the form on Enter", async () => {
    await typeCity("Ber");

    cityInput.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowDown", bubbles: true }));
    cityInput.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowDown", bubbles: true }));
    expect(items()[1].classList.contains("highlighted")).toBe(true);

    const enter = new KeyboardEvent("keydown", { key: "Enter", bubbles: true, cancelable: true });
    cityInput.dispatchEvent(enter);

    expect(enter.defaultPrevented).toBe(true);
    expect(cityInput.value).toBe("Bernau");
  });

  it("should keep the button usable and send a complete form", async () => {
    const submitBtn = document.getElementById("submitBtn") as HTMLButtonElement;
    expect(submitBtn.disabled).toBe(false);

    nameInput.value = "Max Mustermann";
    await typeCity("Ber");
    items()[0].click();
    privacyCheckbox.checked = true;

    expect(submit().defaultPrevented).toBe(false);
  });

  it("should name every missing entry next to its field", () => {
    const event = submit();

    expect(event.defaultPrevented).toBe(true);
    expect(errorText("playerNameError")).toContain("Namen");
    expect(errorText("playerCityError")).toBe("Bitte gib deinen Ort ein.");
    expect(errorText("privacyError")).toContain("Datenschutzerklärung");
    expect(document.activeElement).toBe(nameInput);
  });

  it("should clear a message once its entry is fixed", () => {
    submit();

    nameInput.value = "Max";
    nameInput.dispatchEvent(new Event("input", { bubbles: true }));
    privacyCheckbox.checked = true;
    privacyCheckbox.dispatchEvent(new Event("change", { bubbles: true }));

    expect(errorText("playerNameError")).toBe("");
    expect(errorText("privacyError")).toBe("");
    expect(errorText("playerCityError")).not.toBe("");
  });

  it("should ask for a city from the list while suggestions exist", async () => {
    nameInput.value = "Max Mustermann";
    privacyCheckbox.checked = true;
    await typeCity("Ber");

    expect(submit().defaultPrevented).toBe(true);
    expect(errorText("playerCityError")).toBe("Bitte wähle deinen Ort aus der Liste.");
  });

  it("should accept a city typed exactly like a suggestion", async () => {
    nameInput.value = "Max Mustermann";
    privacyCheckbox.checked = true;
    await typeCity("Berlin");

    expect(cityInput.classList.contains("city-selected")).toBe(true);
    expect(submit().defaultPrevented).toBe(false);
  });

  it("should refuse a place the search does not know", async () => {
    nameInput.value = "Max Mustermann";
    privacyCheckbox.checked = true;
    await typeCity("Kleinkleckersdorf");

    expect((document.getElementById("playerCityHint") as HTMLElement).textContent).toContain(
      "Kein passender Ort"
    );
    expect(submit().defaultPrevented).toBe(true);
    expect(errorText("playerCityError")).toContain("Diesen Ort kennen wir nicht");
  });

  it("should not accept a typed city while the search cannot be reached", async () => {
    search.mockRejectedValue(new Error("network down"));
    nameInput.value = "Max Mustermann";
    privacyCheckbox.checked = true;
    await typeCity("Kassel");

    expect((document.getElementById("playerCityHint") as HTMLElement).textContent).toContain(
      "nicht erreichbar"
    );
    expect(dropdown().style.display).toBe("none");
    expect(submit().defaultPrevented).toBe(true);
    expect(errorText("playerCityError")).toContain("nicht erreichbar");
  });

  it("should accept the city again once the search is back", async () => {
    search.mockRejectedValueOnce(new Error("network down"));
    nameInput.value = "Max Mustermann";
    privacyCheckbox.checked = true;
    await typeCity("Hamb");
    expect(submit().defaultPrevented).toBe(true);

    await typeCity("Hamburg");

    expect(submit().defaultPrevented).toBe(false);
  });

  it("should keep a picked city when the search for the text typed before it answers late", async () => {
    nameInput.value = "Max Mustermann";
    privacyCheckbox.checked = true;
    await typeCity("Ber");

    cityInput.value = "Bern";
    cityInput.dispatchEvent(new Event("input", { bubbles: true }));
    items()[1].click();
    await wait(DEBOUNCE_MS);

    expect(cityInput.value).toBe("Bernau");
    expect(cityInput.classList.contains("city-selected")).toBe(true);
    expect(dropdown().style.display).toBe("none");
    expect(submit().defaultPrevented).toBe(false);
  });

  it("should keep a city typed in full when the search for its beginning answers late", async () => {
    nameInput.value = "Max Mustermann";
    privacyCheckbox.checked = true;
    await typeCity("Ber");

    cityInput.value = "Berli";
    cityInput.dispatchEvent(new Event("input", { bubbles: true }));
    cityInput.value = "Berlin";
    cityInput.dispatchEvent(new Event("input", { bubbles: true }));
    await wait(DEBOUNCE_MS);

    expect(cityInput.classList.contains("city-selected")).toBe(true);
    expect(submit().defaultPrevented).toBe(false);
  });

  it("should check a city that comes back with a rejected form against the list", async () => {
    nameInput.value = "Max Mustermann";
    privacyCheckbox.checked = true;
    document.querySelector(".city-dropdown")?.remove();
    cityInput.value = "Berlin";

    resetState();
    initCityAutocomplete();
    await wait(0);

    expect(cityInput.classList.contains("city-selected")).toBe(true);
    expect(dropdown().style.display).toBe("none");
  });

  it("should ignore the answer to an older query", async () => {
    let answerOld: (value: unknown) => void = () => {};
    search.mockImplementationOnce(() => new Promise((resolve) => (answerOld = resolve)));

    await typeCity("Ham");
    await typeCity("Kö");
    expect(items().map((item) => item.textContent)).toEqual(["Köln"]);

    answerOld(hitsFor("Ham"));
    await wait(0);

    expect(items().map((item) => item.textContent)).toEqual(["Köln"]);
  });
});
