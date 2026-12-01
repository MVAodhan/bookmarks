import type { Bookmark, BookmarkRecord, Thumb } from '../types';

// Helpers for presenting bookmark records in the UI.

// Gradient palettes cycled through for derived thumbnails.
const PALETTES: Array<[from: string, to: string, color: string]> = [
  ['#1d3557', '#101c2c', '#8ab4f8'],
  ['#2b2f36', '#15171b', '#f0c14b'],
  ['#f2a33c', '#d96f1f', '#3a2410'],
  ['#2a2118', '#15100a', '#e0a43c'],
  ['#0f4c4c', '#0a2e2e', '#6fd6c8'],
  ['#3b2f63', '#221b3d', '#c9b8ff'],
  ['#5a1f1f', '#2d1010', '#ff9d9d'],
  ['#1f3d2b', '#12241a', '#8fd6a8'],
  ['#3d2b1f', '#241a12', '#e8b48a'],
  ['#2b3644', '#171d24', '#9db8d6'],
];

function hashString(value: string): number {
  let hash = 0;
  for (let i = 0; i < value.length; i += 1) {
    hash = (hash * 31 + value.charCodeAt(i)) | 0;
  }
  return Math.abs(hash);
}

/** Derives a stable placeholder thumbnail from a domain (or any seed string). */
export function thumbFor(seed: string): Thumb {
  const [from, to, color] = PALETTES[hashString(seed) % PALETTES.length];
  const letters = seed.replace(/^www\./, '').replace(/[^a-z0-9]/gi, '');
  return { label: (letters.slice(0, 2) || '?').toLowerCase(), from, to, color };
}

/** Formats an ISO timestamp as a short display date, e.g. "28 Nov". */
export function formatDate(iso: string): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return '';
  return date.toLocaleDateString('en-GB', { day: 'numeric', month: 'short' });
}

/** Maps a bookmark record from the backend to the UI bookmark shape. */
export function toBookmark(record: Omit<BookmarkRecord, 'tags'> & { tags: string[] | null }): Bookmark {
  return {
    id: String(record.id),
    title: record.title,
    description: record.description,
    note: record.note,
    coverUrl: record.coverUrl,
    highlights: record.highlights,
    favorite: record.favorite,
    url: record.url,
    domain: record.domain,
    tags: record.tags ?? [],
    collection: record.collection,
    date: formatDate(record.createdAt),
    thumb: thumbFor(record.domain),
  };
}
