export function getErrorMessage(err: unknown): string {
  return err instanceof Error ? err.message : "Unbekannter Fehler";
}

/**
 * Read the JSON body of an API response.
 * Error responses are not always JSON (a plain-text 404/500, an HTML page from the token
 * middleware), so a body that does not parse yields an empty object instead of an exception
 * whose parser message would be shown to the user.
 */
export async function readJson<T extends object>(response: Response): Promise<Partial<T>> {
  try {
    return (await response.json()) as Partial<T>;
  } catch {
    return {};
  }
}
