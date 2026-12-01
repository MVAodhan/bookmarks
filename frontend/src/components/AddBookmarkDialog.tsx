import { useEffect, useMemo, useRef, useState } from 'react';
import type { FormEvent } from 'react';
import { BookmarkService } from '../../bindings/changeme';
import { parseTags } from '../lib/tags';
import type { BookmarkRecord } from '../types';
import { ChevronDownIcon, CloseIcon } from './icons';

interface AddBookmarkDialogProps {
  open: boolean;
  /** Selectable collection names ("Unsorted" is always offered first). */
  collections: string[];
  onClose: () => void;
  onAdded: (bookmark: BookmarkRecord) => void;
}

export default function AddBookmarkDialog({
  open,
  collections,
  onClose,
  onAdded,
}: AddBookmarkDialogProps) {
  const [title, setTitle] = useState('');
  const [url, setUrl] = useState('');
  const [tagsInput, setTagsInput] = useState('');
  const [collection, setCollection] = useState('Unsorted');
  // Optional additional fields, tucked away behind the expander.
  const [description, setDescription] = useState('');
  const [note, setNote] = useState('');
  const [coverUrl, setCoverUrl] = useState('');
  const [highlights, setHighlights] = useState('');
  const [favorite, setFavorite] = useState(false);
  const [showAdditional, setShowAdditional] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const urlRef = useRef<HTMLInputElement>(null);

  // Live preview of the tags that will be saved.
  const tags = useMemo(() => parseTags(tagsInput), [tagsInput]);

  // How many additional fields have content, shown on the expander.
  const additionalCount = useMemo(
    () =>
      [description, note, coverUrl, highlights].filter(
        (value) => value.trim() !== '',
      ).length + (favorite ? 1 : 0),
    [description, note, coverUrl, highlights, favorite],
  );

  useEffect(() => {
    if (!open) return;
    setTitle('');
    setUrl('');
    setTagsInput('');
    setCollection('Unsorted');
    setDescription('');
    setNote('');
    setCoverUrl('');
    setHighlights('');
    setFavorite(false);
    setShowAdditional(false);
    setError(null);
    setSubmitting(false);
    // Let the dialog mount before grabbing focus.
    const focusTimer = setTimeout(() => urlRef.current?.focus(), 0);
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKeyDown);
    return () => {
      clearTimeout(focusTimer);
      window.removeEventListener('keydown', onKeyDown);
    };
  }, [open, onClose]);

  if (!open) return null;

  const collectionOptions = ['Unsorted', ...collections.filter((name) => name !== 'Unsorted')];

  const handleSubmit = async (event: FormEvent) => {
    event.preventDefault();
    if (submitting) return;

    let cleanURL = url.trim();
    if (!cleanURL) {
      setError('Please enter a URL.');
      return;
    }
    if (!/^[a-z][a-z0-9+.-]*:\/\//i.test(cleanURL)) {
      cleanURL = `https://${cleanURL}`;
    }
    try {
      new URL(cleanURL);
    } catch {
      setError('Please enter a valid URL.');
      return;
    }

    setSubmitting(true);
    setError(null);
    try {
      const created = await BookmarkService.AddBookmark({
        title: title.trim(),
        url: cleanURL,
        tags,
        collection,
        description: description.trim() || null,
        note: note.trim() || null,
        coverUrl: coverUrl.trim() || null,
        highlights: highlights.trim() || null,
        favorite: favorite || null,
      });
      if (!created) throw new Error('Adding the bookmark failed.');
      onAdded({ ...created, tags: created.tags ?? [] });
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div
      className="dialog-overlay"
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) onClose();
      }}
    >
      <div className="dialog" role="dialog" aria-modal="true" aria-labelledby="add-bookmark-title">
        <header className="dialog-header">
          <h2 className="dialog-title" id="add-bookmark-title">
            Add Bookmark
          </h2>
          <button type="button" className="icon-btn" aria-label="Close" title="Close" onClick={onClose}>
            <CloseIcon size={16} />
          </button>
        </header>

        <form className="dialog-body" onSubmit={handleSubmit}>
          <label className="field">
            <span className="field-label">URL</span>
            <input
              ref={urlRef}
              className="field-input"
              type="text"
              placeholder="https://example.com"
              value={url}
              onChange={(event) => setUrl(event.target.value)}
              spellCheck={false}
              autoComplete="off"
            />
          </label>

          <label className="field">
            <span className="field-label">Title</span>
            <input
              className="field-input"
              type="text"
              placeholder="Page title"
              value={title}
              onChange={(event) => setTitle(event.target.value)}
              autoComplete="off"
            />
          </label>

          <div className="field">
            <label className="field-label" htmlFor="bookmark-tags">
              Tags
            </label>
            <input
              id="bookmark-tags"
              className="field-input"
              type="text"
              placeholder="go, tutorials, ai…"
              value={tagsInput}
              onChange={(event) => setTagsInput(event.target.value)}
              spellCheck={false}
              autoComplete="off"
            />
            <span className="field-hint">Separate tags with commas or spaces.</span>
            {tags.length > 0 && (
              <div className="tag-preview">
                {tags.map((tag) => (
                  <span key={tag} className="tag">
                    #{tag}
                  </span>
                ))}
              </div>
            )}
          </div>

          <label className="field">
            <span className="field-label">Collection</span>
            <select
              className="field-select"
              value={collection}
              onChange={(event) => setCollection(event.target.value)}
            >
              {collectionOptions.map((name) => (
                <option key={name} value={name}>
                  {name}
                </option>
              ))}
            </select>
          </label>

          <button
            type="button"
            className="dialog-toggle"
            aria-expanded={showAdditional}
            onClick={() => setShowAdditional((value) => !value)}
          >
            <ChevronDownIcon size={14} className={showAdditional ? 'chevron is-open' : 'chevron'} />
            Additional fields
            {additionalCount > 0 && <span className="toggle-count">{additionalCount}</span>}
          </button>

          {showAdditional && (
            <>
              <label className="field">
                <span className="field-label">Description</span>
                <textarea
                  className="field-textarea"
                  rows={2}
                  placeholder="Short summary shown under the title"
                  value={description}
                  onChange={(event) => setDescription(event.target.value)}
                />
              </label>

              <label className="field">
                <span className="field-label">Note</span>
                <textarea
                  className="field-textarea"
                  rows={2}
                  placeholder="Your own notes"
                  value={note}
                  onChange={(event) => setNote(event.target.value)}
                />
              </label>

              <label className="field">
                <span className="field-label">Cover image URL</span>
                <input
                  className="field-input"
                  type="text"
                  placeholder="https://example.com/cover.png"
                  value={coverUrl}
                  onChange={(event) => setCoverUrl(event.target.value)}
                  spellCheck={false}
                  autoComplete="off"
                />
              </label>

              <label className="field">
                <span className="field-label">Highlights</span>
                <textarea
                  className="field-textarea"
                  rows={2}
                  placeholder="Quotes and passages worth keeping"
                  value={highlights}
                  onChange={(event) => setHighlights(event.target.value)}
                />
              </label>

              <label className="field field-checkbox">
                <input
                  type="checkbox"
                  checked={favorite}
                  onChange={(event) => setFavorite(event.target.checked)}
                />
                <span className="field-label">Favorite</span>
              </label>
            </>
          )}

          {error && (
            <p className="dialog-error" role="alert">
              {error}
            </p>
          )}

          <footer className="dialog-footer">
            <button type="button" className="btn-ghost" onClick={onClose}>
              Cancel
            </button>
            <button type="submit" className="btn-primary" disabled={submitting}>
              {submitting ? 'Adding…' : 'Add Bookmark'}
            </button>
          </footer>
        </form>
      </div>
    </div>
  );
}
