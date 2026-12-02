export const MAX_JOKE_PREVIEW_LENGTH = 400;

/** Truncate display-only joke previews without changing the stored or editable text. */
export function truncateJokePreview(text: string): string {
  const characters = Array.from(text);
  if (characters.length <= MAX_JOKE_PREVIEW_LENGTH) return text;
  return `${characters.slice(0, MAX_JOKE_PREVIEW_LENGTH - 1).join('').trimEnd()}…`;
}
