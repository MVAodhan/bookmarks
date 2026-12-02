import { useEffect, useMemo, useRef, useState } from 'react';
import type { FormEvent } from 'react';
import { BookmarkService } from '../../bindings/changeme';
import { copyText } from '../lib/clipboard';
import { formatDate, thumbFor } from '../lib/display';
import { parseTags } from '../lib/tags';
import type { BookmarkRecord } from '../types';
import { ArrowLeftIcon, CheckIcon, CopyIcon, ExternalLinkIcon, TrashIcon } from './icons';

interface BookmarkDetailProps {
  id: string;
  /** Selectable collection names ("Unsorted" is always offered first). */
  collections: string[];
  onBack: () => void;
  /** Called after a successful save so the app can refresh its lists. */
  onSaved: () => void;
  /** Called after a successful delete; the bookmark no longer exists. */
  onDelete: () => void;
}

export default function BookmarkDetail({
  id,
  collections,
  onBack,
  onSaved,
  onDelete,
}: BookmarkDetailProps) {
  const [record, setRecord] = useState<BookmarkRecord | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [title, setTitle] = useState('');
  const [url, setUrl] = useState('');
  const [description, setDescription] = useState('');
  const [note, setNote] = useState('');
  const [coverUrl, setCoverUrl] = useState('');
  const [highlights, setHighlights] = useState('');
  const [favorite, setFavorite] = useState(false);
  const [collection, setCollection] = useState('Unsorted');
  const [tagsInput, setTagsInput] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);
  const [copied, setCopied] = useState(false);
  const [confirmingDelete, setConfirmingDelete] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const copiedTimer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const savedTimer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const confirmTimer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);

  const tags = useMemo(() => parseTags(tagsInput), [tagsInput]);

  // Load the bookmark whenever the route points at a new id.
  useEffect(() => {
    let cancelled = false;
    setRecord(null);
    setLoadError(null);
    setSaved(false);
    setCopied(false);
    setConfirmingDelete(false);

    const numericId = Number(id);
    if (!Number.isFinite(numericId)) {
      setLoadError('Invalid bookmark id.');
      return;
    }
    BookmarkService.GetBookmark(numericId)
      .then((data) => {
        if (cancelled) return;
        if (!data) throw new Error('Bookmark not found.');
        const normalized: BookmarkRecord = { ...data, tags: data.tags ?? [] };
        setRecord(normalized);
        setTitle(normalized.title);
        setUrl(normalized.url);
        setDescription(normalized.description);
        setNote(normalized.note);
        setCoverUrl(normalized.coverUrl);
        setHighlights(normalized.highlights);
        setFavorite(normalized.favorite);
        setCollection(normalized.collection);
        setTagsInput(normalized.tags.join(', '));
      })
      .catch((err) => {
        if (!cancelled) setLoadError(err instanceof Error ? err.message : String(err));
      });
    return () => {
      cancelled = true;
    };
  }, [id]);

  // Clear any pending feedback timers on unmount.
  useEffect(
    () => () => {
      clearTimeout(copiedTimer.current);
      clearTimeout(savedTimer.current);
      clearTimeout(confirmTimer.current);
    },
    [],
  );

  const handleCopy = async () => {
    if (await copyText(url.trim())) {
      setCopied(true);
      clearTimeout(copiedTimer.current);
      copiedTimer.current = setTimeout(() => setCopied(false), 2000);
    }
  };

  const handleDelete = async () => {
    if (deleting) return;
    // Two-step confirm: the first click arms the button, the second deletes.
    if (!confirmingDelete) {
      setConfirmingDelete(true);
      clearTimeout(confirmTimer.current);
      confirmTimer.current = setTimeout(() => setConfirmingDelete(false), 4000);
      return;
    }
    setDeleting(true);
    setError(null);
    try {
      await BookmarkService.DeleteBookmark(Number(id));
      clearTimeout(confirmTimer.current);
      onDelete();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
      setConfirmingDelete(false);
    } finally {
      setDeleting(false);
    }
  };

  const handleSubmit = async (event: FormEvent) => {
    event.preventDefault();
    if (saving || !record) return;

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

    setSaving(true);
    setError(null);
    try {
      const updated = await BookmarkService.UpdateBookmark(Number(id), {
        title: title.trim(),
        url: cleanURL,
        description: description.trim(),
        note: note.trim(),
        coverUrl: coverUrl.trim(),
        highlights: highlights.trim(),
        favorite,
        collection,
        tags,
      });
      if (!updated) throw new Error('Saving the bookmark failed.');
      setRecord({ ...updated, tags: updated.tags ?? [] });
      onSaved();
      setSaved(true);
      clearTimeout(savedTimer.current);
      savedTimer.current = setTimeout(() => setSaved(false), 2000);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setSaving(false);
    }
  };

  if (loadError) {
    return (
      <div className="detail">
        <div className="detail-top">
          <button type="button" className="btn-ghost" onClick={onBack}>
            <ArrowLeftIcon size={14} />
            Back
          </button>
        </div>
        <p className="detail-loading">{loadError}</p>
      </div>
    );
  }

  if (!record) {
    return (
      <div className="detail">
        <p className="detail-loading">Loading…</p>
      </div>
    );
  }

  const thumb = thumbFor(record.domain);
  // Preview the edited cover URL when present, otherwise the stored one.
  const effectiveCover = coverUrl.trim() || record.coverUrl;
  const showCover = effectiveCover !== '';
  const collectionOptions = ['Unsorted', ...collections.filter((name) => name !== 'Unsorted')];

  return (
    <div className="detail">
      <div className="detail-top">
        <button type="button" className="btn-ghost" onClick={onBack}>
          <ArrowLeftIcon size={14} />
          Back
        </button>
        <div className="detail-actions">
          <button type="button" className="btn-ghost" onClick={handleCopy} title="Copy URL">
            {copied ? <CheckIcon size={14} /> : <CopyIcon size={14} />}
            {copied ? 'Copied' : 'Copy URL'}
          </button>
          <a
            className="icon-btn"
            href={record.url}
            target="_blank"
            rel="noreferrer"
            aria-label="Open site"
            title="Open site"
          >
            <ExternalLinkIcon size={15} />
          </a>
          <button
            type="button"
            className={confirmingDelete ? 'btn-danger confirm' : 'btn-danger'}
            onClick={handleDelete}
            disabled={deleting}
            title="Delete bookmark"
          >
            <TrashIcon size={14} />
            {deleting ? 'Deleting…' : confirmingDelete ? 'Confirm delete' : 'Delete'}
          </button>
        </div>
      </div>

      <form className="detail-form" onSubmit={handleSubmit}>
        <div className="detail-heading">
          <span
            className="thumb"
            style={{ background: `linear-gradient(135deg, ${thumb.from}, ${thumb.to})`, color: thumb.color }}
            aria-hidden="true"
          >
            {showCover ? (
              <img className="thumb-img" src={effectiveCover} alt="" loading="lazy" />
            ) : (
              thumb.label
            )}
          </span>
          <div className="detail-heading-body">
            <label className="field">
              <span className="field-label">Title</span>
              <input
                className="field-input detail-title-input"
                type="text"
                value={title}
                onChange={(event) => setTitle(event.target.value)}
                autoComplete="off"
              />
            </label>
            <div className="card-meta">
              <span>{record.domain}</span>
              <span className="meta-sep" aria-hidden="true">
                ·
              </span>
              <span>{formatDate(record.createdAt)}</span>
              {favorite && (
                <span className="meta-favorite" title="Favorite">
                  ★
                </span>
              )}
            </div>
          </div>
        </div>

        <label className="field">
          <span className="field-label">URL</span>
          <input
            className="field-input"
            type="text"
            value={url}
            onChange={(event) => setUrl(event.target.value)}
            spellCheck={false}
            autoComplete="off"
          />
        </label>

        <div className="field">
          <label className="field-label" htmlFor="detail-tags">
            Tags
          </label>
          <input
            id="detail-tags"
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
            rows={3}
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

        {error && (
          <p className="dialog-error" role="alert">
            {error}
          </p>
        )}

        <footer className="detail-footer">
          <button type="submit" className="btn-primary" disabled={saving}>
            {saving ? 'Saving…' : saved ? 'Saved' : 'Save changes'}
          </button>
        </footer>
      </form>
    </div>
  );
}
