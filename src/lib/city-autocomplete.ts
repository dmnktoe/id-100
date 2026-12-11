import { Meilisearch } from "meilisearch";
import { logger } from "./logger";

interface CityHit {
  name: string;
}

/**
 * How the current text of the city field came about. Only a city from the list is accepted.
 * - typing: the player is still writing, a suggestion has to be picked
 * - selected: the text is one of the suggested cities
 * - no-match: the search knows no such place
 * - unavailable: the search cannot be reached
 */
type CityState = "typing" | "selected" | "no-match" | "unavailable";

const MIN_NAME_LENGTH = 2;
const MIN_CITY_LENGTH = 2;
const SEARCH_DELAY_MS = 300;

const HINTS: Record<CityState, string> = {
  typing: "Beginne zu tippen und wähle deinen Ort aus der Liste.",
  selected: "Beginne zu tippen und wähle deinen Ort aus der Liste.",
  "no-match":
    "Kein passender Ort gefunden. Prüfe die Schreibweise oder nimm den nächstgrößeren Ort.",
  unavailable: "Die Ortssuche ist gerade nicht erreichbar. Bitte versuche es gleich noch einmal.",
};

const SUBMIT_ERRORS: Record<Exclude<CityState, "selected">, string> = {
  typing: "Bitte wähle deinen Ort aus der Liste.",
  "no-match": "Diesen Ort kennen wir nicht. Bitte wähle einen Ort aus der Liste.",
  unavailable: "Die Ortssuche ist gerade nicht erreichbar. Bitte versuche es gleich noch einmal.",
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

function cityError(input: HTMLInputElement): string {
  if (cityState === "selected") return "";
  if (!input.value.trim()) return "Bitte gib deinen Ort ein.";
  return SUBMIT_ERRORS[cityState];
}

function setCityState(input: HTMLInputElement, state: CityState): void {
  cityState = state;
  input.classList.toggle("city-selected", state === "selected");

  const hint = document.getElementById("playerCityHint");
  if (hint) hint.textContent = HINTS[state];
  if (state === "selected") showFieldError("playerCityError", "");
}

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

    cancelPendingSearch();
    if (suggestions.includes(query)) {
      setCityState(input, "selected");
      hideDropdown(input, dropdown);
      return;
    }
    setCityState(input, searchFailed ? "unavailable" : "typing");

    if (query.length < MIN_CITY_LENGTH) {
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

  // A city that comes back with a rejected form is checked against the list again
  const prefilled = input.value.trim();
  if (prefilled.length >= MIN_CITY_LENGTH) {
    searchCities(prefilled, input, dropdown).then(() => {
      if (document.activeElement !== input) hideDropdown(input, dropdown);
    });
  }
}

/**
 * Drops the search that is scheduled or on its way. Its answer belongs to an older text and
 * would otherwise undo a city that has been chosen in the meantime.
 */
function cancelPendingSearch(): void {
  if (debounceTimer) clearTimeout(debounceTimer);
  debounceTimer = undefined;
  searchSequence++;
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
  setCityState(input, names.includes(input.value.trim()) ? "selected" : "typing");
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
  cancelPendingSearch();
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

/** The button stays enabled: on submit every missing entry is named next to its field. */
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
    const cityProblem = cityInput ? cityError(cityInput) : "";
    if (cityInput && cityProblem) {
      problems.push([cityInput, "playerCityError", cityProblem]);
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
