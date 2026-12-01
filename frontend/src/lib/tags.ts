/**
 * Parses a tags input string into a clean, de-duplicated tag list.
 * Tags may be separated by commas, whitespace, or a mix of both, and may
 * optionally start with "#".
 */
export function parseTags(input: string): string[] {
  const tags: string[] = [];
  for (const part of input.split(/[,\s]+/)) {
    const tag = part.trim().replace(/^#+/, '').toLowerCase();
    if (tag && !tags.includes(tag)) {
      tags.push(tag);
    }
  }
  return tags;
}
