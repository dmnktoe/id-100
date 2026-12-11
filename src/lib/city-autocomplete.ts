/**
 * Name entry form: city autocomplete backed by Meilisearch and validation of the form
 */

import { Meilisearch } from "meilisearch";
import { logger } from "./logger";

interface CityHit {
  name: string;
}

/**
 * How the current text of the city field came about.
 * - typing: the player is still writing, a suggestion has to be picked
 * - selected: the text is one of the suggested cities
 * - no-match: the search knows no such place, the text is accepted as written
 * - unavailable: the search cannot be reached, the text is accepted as written
 */
type CityState = "typing" | "selected" | "no-match" | "unavailable";

const MIN_NAME_LENGTH = 2;
const MIN_CITY_LENGTH = 2;
const SEARCH_DELAY_MS = 300;

const HINTS: Record<CityState, string> = {
  typing: "Beginne zu tippen und wähle deinen Ort aus der Liste.",
  selected: "Beginne zu tippen und wähle deinen Ort aus der Liste.",
  "no-match": "Kein passender Ort gefunden. Deine Eingabe wird so übernommen.",
  unavailable: "Die Ortssuche ist gerade nicht erreichbar. Trage deinen Ort bitte von Hand ein.",
};

let client: Meilisearch | null = null;
let debounceTimer: number | undefined;
let cityState: CityState = "typing";
let searchFailed = false;
let suggestions: string[] = [];
let highlighted = -1;
// Counts the searches so that a slow answer to an older query cannot replace a newer one
let searchSequence = 0;

/**
 * Reset module state (useful for testing)
 */
export function resetState(): void {
  if (debounceTimer) clearTimeout(debounceTimer);
  debounceTimer = undefined;
  cityState = "typing";
  searchFailed = false;
  suggestions = [];
  highlighted = -1;
  searchSequence = 0;
}

function searchClient(): Meilisearch {
  if (!client) {
    client = new Meilisearch({
      host: window.GEOCODING_API_URL || "http://localhost:8081",
      apiKey: window.MEILI_SEARCH_KEY || "",
    });
  }
  return client;
}

function cityIsValid(input: HTMLInputElement): boolean {
  if (cityState === "selected") return true;
  if (cityState === "typing") return false;
  return input.value.trim().length >= MIN_CITY_LENGTH;
}

function setCityState(input: HTMLInputElement, state: CityState): void {
  cityState = state;
  input.classList.toggle("city-selected", state === "selected");

  const hint = document.getElementById("playerCityHint");
  if (hint) hint.textContent = HINTS[state];
  if (cityIsValid(input)) showFieldError("playerCityError", "");
}

/**
 * Initialize city autocomplete functionality
 */
export function initCityAutocomplete(): void {
  const input = document.getElementById("playerCity") as HTMLInputElement | null;
  if (!input) {
    return;
  }

  const dropdown = document.createElement("div");
  dropdown.id = "city-dropdown";
  dropdown.className = "city-dropdown";
  dropdown.style.display = "none";
  dropdown.setAttribute("role", "listbox");
  input.insertAdjacentElement("afterend", dropdown);

  input.setAttribute("role", "combobox");
  input.setAttribute("aria-autocomplete", "list");
  input.setAttribute("aria-controls", dropdown.id);
  input.setAttribute("aria-expanded", "false");

  // Keep the focus in the field while a suggestion is tapped, otherwise the list would close
  // on blur before the tap arrives
  dropdown.addEventListener("mousedown", (e) => e.preventDefault());

  input.addEventListener("input", () => {
    const query = input.value.trim();

    if (suggestions.includes(query)) {
      setCityState(input, "selected");
      hideDropdown(input, dropdown);
      return;
    }
    setCityState(input, searchFailed ? "unavailable" : "typing");

    if (debounceTimer) clearTimeout(debounceTimer);
    if (query.length < MIN_CITY_LENGTH) {
      searchSequence++;
      hideDropdown(input, dropdown);
      return;
    }
    debounceTimer = window.setTimeout(() => searchCities(query, input, dropdown), SEARCH_DELAY_MS);
  });

  input.addEventListener("keydown", (e) => {
    if (dropdown.style.display === "block") {
      handleKeyboard(e, input, dropdown);
    }
  });

  input.addEventListener("blur", () => hideDropdown(input, dropdown));
}

async function searchCities(
  query: string,
  input: HTMLInputElement,
  dropdown: HTMLDivElement
): Promise<void> {
  const sequence = ++searchSequence;
  let names: string[];

  try {
    const result = await searchClient()
      .index("cities")
      .search<CityHit>(query, { limit: 10, attributesToRetrieve: ["name"] });
    names = [...new Set(result.hits.map((hit) => hit.name).filter(Boolean))];
  } catch (error) {
    logger.warn("search cities", error);
    if (sequence !== searchSequence) return;
    // Without the search nobody could pick a city, so the name form must not depend on it
    searchFailed = true;
    suggestions = [];
    setCityState(input, "unavailable");
    hideDropdown(input, dropdown);
    return;
  }

  if (sequence !== searchSequence) return;
  searchFailed = false;
  suggestions = names;

  if (names.length === 0) {
    setCityState(input, "no-match");
    hideDropdown(input, dropdown);
    return;
  }
  setCityState(input, names.includes(query) ? "selected" : "typing");
  showDropdown(input, dropdown);
}

function showDropdown(input: HTMLInputElement, dropdown: HTMLDivElement): void {
  highlighted = -1;
  dropdown.replaceChildren(
    ...suggestions.map((city, index) => {
      const item = document.createElement("div");
      item.id = `city-option-${index}`;
      item.className = "city-dropdown-item";
      item.setAttribute("role", "option");
      item.textContent = city;
      item.addEventListener("click", () => selectCity(input, dropdown, city));
      return item;
    })
  );

  const rect = input.getBoundingClientRect();
  dropdown.style.position = "absolute";
  dropdown.style.top = `${rect.bottom + window.scrollY}px`;
  dropdown.style.left = `${rect.left + window.scrollX}px`;
  dropdown.style.width = `${rect.width}px`;
  dropdown.style.display = "block";
  input.setAttribute("aria-expanded", "true");
}

function hideDropdown(input: HTMLInputElement, dropdown: HTMLDivElement): void {
  dropdown.style.display = "none";
  highlighted = -1;
  input.setAttribute("aria-expanded", "false");
  input.removeAttribute("aria-activedescendant");
}

function selectCity(input: HTMLInputElement, dropdown: HTMLDivElement, city: string): void {
  input.value = city;
  setCityState(input, "selected");
  hideDropdown(input, dropdown);
}

function handleKeyboard(e: KeyboardEvent, input: HTMLInputElement, dropdown: HTMLDivElement): void {
  if (e.key === "ArrowDown" || e.key === "ArrowUp") {
    e.preventDefault();
    const step = e.key === "ArrowDown" ? 1 : -1;
    highlighted = Math.max(-1, Math.min(highlighted + step, suggestions.length - 1));
    updateHighlight(input, dropdown);
  } else if (e.key === "Enter") {
    // Enter picks from the open list instead of sending a form whose city is not chosen yet
    e.preventDefault();
    const city = suggestions[Math.max(highlighted, 0)];
    if (city) selectCity(input, dropdown, city);
  } else if (e.key === "Escape") {
    hideDropdown(input, dropdown);
  }
}

function updateHighlight(input: HTMLInputElement, dropdown: HTMLDivElement): void {
  Array.from(dropdown.children).forEach((item, index) => {
    const active = index === highlighted;
    item.classList.toggle("highlighted", active);
    item.setAttribute("aria-selected", String(active));
    if (active) {
      input.setAttribute("aria-activedescendant", item.id);
      item.scrollIntoView?.({ block: "nearest" });
    }
  });
  if (highlighted < 0) input.removeAttribute("aria-activedescendant");
}

function showFieldError(id: string, message: string): void {
  const box = document.getElementById(id);
  if (!box) return;
  box.textContent = message;
  box.hidden = message === "";
}

/**
 * Initialize form validation for name entry page.
 * The button stays enabled: on submit every missing entry is named next to its field.
 */
export function initFormValidation(): void {
  const form = document.getElementById("nameForm") as HTMLFormElement | null;
  const nameInput = document.getElementById("playerName") as HTMLInputElement | null;
  const privacyCheckbox = document.getElementById("privacyCheckbox") as HTMLInputElement | null;
  if (!form || !nameInput || !privacyCheckbox) {
    return;
  }
  const cityInput = document.getElementById("playerCity") as HTMLInputElement | null;

  const nameIsValid = () => nameInput.value.trim().length >= MIN_NAME_LENGTH;

  nameInput.addEventListener("input", () => {
    if (nameIsValid()) showFieldError("playerNameError", "");
  });
  privacyCheckbox.addEventListener("change", () => {
    if (privacyCheckbox.checked) showFieldError("privacyError", "");
  });

  form.addEventListener("submit", (e) => {
    const problems: [HTMLInputElement, string, string][] = [];

    if (!nameIsValid()) {
      problems.push([
        nameInput,
        "playerNameError",
        `Bitte gib deinen Namen ein (mindestens ${MIN_NAME_LENGTH} Zeichen).`,
      ]);
    }
    if (cityInput && !cityIsValid(cityInput)) {
      const message = cityInput.value.trim()
        ? "Bitte wähle deinen Ort aus der Liste."
        : "Bitte gib deinen Ort ein.";
      problems.push([cityInput, "playerCityError", message]);
    }
    if (!privacyCheckbox.checked) {
      problems.push([privacyCheckbox, "privacyError", "Bitte bestätige die Datenschutzerklärung."]);
    }

    if (problems.length === 0) {
      return;
    }
    e.preventDefault();
    problems.forEach(([, errorId, message]) => showFieldError(errorId, message));
    problems[0][0].focus();
  });
}
