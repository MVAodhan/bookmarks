import type { Bookmark } from '../types';
import BookmarkCard from './BookmarkCard';

interface BookmarkListProps {
  bookmarks: Bookmark[];
  /** Opens the single-bookmark detail route. */
  onOpen: (id: string) => void;
}

export default function BookmarkList({ bookmarks, onOpen }: BookmarkListProps) {
  return (
    <ul className="bookmark-list">
      {bookmarks.map((bookmark) => (
        <BookmarkCard key={bookmark.id} bookmark={bookmark} onOpen={onOpen} />
      ))}
    </ul>
  );
}
