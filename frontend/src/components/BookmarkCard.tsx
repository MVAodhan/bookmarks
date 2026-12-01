import { useState } from 'react';
import type { Bookmark } from '../types';
import { thumbFor } from '../lib/display';
import { ExternalLinkIcon, FolderIcon } from './icons';

interface BookmarkCardProps {
  bookmark: Bookmark;
  /** Opens the single-bookmark detail route. */
  onOpen: (id: string) => void;
}

export default function BookmarkCard({ bookmark, onOpen }: BookmarkCardProps) {
  // Fall back to a deterministic gradient derived from the domain.
  const thumb = bookmark.thumb ?? thumbFor(bookmark.domain);
  const [coverFailed, setCoverFailed] = useState(false);
  const showCover = bookmark.coverUrl !== undefined && bookmark.coverUrl !== '' && !coverFailed;
  return (
    <li className="bookmark-card" onClick={() => onOpen(bookmark.id)}>
      <span
        className="thumb"
        style={{ background: `linear-gradient(135deg, ${thumb.from}, ${thumb.to})`, color: thumb.color }}
        aria-hidden="true"
      >
        {showCover ? (
          <img
            className="thumb-img"
            src={bookmark.coverUrl}
            alt=""
            loading="lazy"
            onError={() => setCoverFailed(true)}
          />
        ) : (
          thumb.label
        )}
      </span>

      <div className="card-body">
        <div className="card-title-row">
          <button type="button" className="card-title">
            {bookmark.title}
          </button>
          <a
            className="card-open"
            href={bookmark.url}
            target="_blank"
            rel="noreferrer"
            aria-label="Open site"
            title="Open site"
            onClick={(event) => event.stopPropagation()}
          >
            <ExternalLinkIcon size={13} />
          </a>
        </div>

        {bookmark.description && <p className="card-desc">{bookmark.description}</p>}

        {bookmark.tags.length > 0 && (
          <div className="card-tags">
            {bookmark.tags.map((tag) => (
              <span key={tag} className="tag">
                #{tag}
              </span>
            ))}
          </div>
        )}

        <div className="card-meta">
          {bookmark.favorite && (
            <span className="meta-favorite" title="Favorite">★</span>
          )}
          <span className="meta-collection">
            <FolderIcon size={13} />
            {bookmark.collection}
          </span>
          <span className="meta-sep" aria-hidden="true">
            ·
          </span>
          <span>{bookmark.domain}</span>
          <span className="meta-sep" aria-hidden="true">
            ·
          </span>
          <span>{bookmark.date}</span>
        </div>
      </div>
    </li>
  );
}
