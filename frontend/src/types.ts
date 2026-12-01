export interface Thumb {
  /** Short label rendered inside the placeholder thumbnail. */
  label: string;
  /** Gradient start/end colors for the placeholder thumbnail. */
  from: string;
  to: string;
  /** Label color (defaults to white). */
  color?: string;
}

export interface Bookmark {
  id: string;
  title: string;
  description?: string;
  note?: string;
  coverUrl?: string;
  highlights?: string;
  favorite?: boolean;
  url: string;
  domain: string;
  tags: string[];
  /** Collection name this bookmark belongs to ("Unsorted" when uncategorized). */
  collection: string;
  /** Display date, e.g. "28 Nov". */
  date: string;
  /** Placeholder thumbnail; derived from the domain when not set. */
  thumb?: Thumb;
}

/** Shape of a bookmark record as returned by the Go BookmarkService. */
export interface BookmarkRecord {
  id: number;
  title: string;
  url: string;
  description: string;
  note: string;
  coverUrl: string;
  highlights: string;
  favorite: boolean;
  domain: string;
  tags: string[];
  collection: string;
  createdAt: string;
}

/** A collection as returned by the Go BookmarkService. */
export interface Collection {
  name: string;
  count: number;
}

export type BuiltinView = 'all';

export interface NavCounts {
  all: number;
}
