/**
 * A post's tags as they are typed: one field, separated by commas. Each is tidied as the server
 * keeps it, lowercase with its spaces single, so what is shown after a save is what was meant.
 */
export function tagsOf(text: string): string[] {
  const out: string[] = [];
  for (const part of text.split(",")) {
    const tag = part.trim().replace(/\s+/g, " ").toLowerCase();
    if (tag && !out.includes(tag)) out.push(tag);
  }
  return out;
}

/** Tags written back into the field, as they would be typed. */
export const tagsText = (tags: string[]) => tags.join(", ");

/**
 * Usernames as they are typed into one field: separated by commas or spaces, with an @ or
 * without, and kept as the server keeps them, in lowercase and once each.
 */
export function usernamesOf(text: string): string[] {
  const out: string[] = [];
  for (const part of text.split(/[\s,]+/)) {
    const name = part.replace(/^@/, "").toLowerCase();
    if (name && !out.includes(name)) out.push(name);
  }
  return out;
}
