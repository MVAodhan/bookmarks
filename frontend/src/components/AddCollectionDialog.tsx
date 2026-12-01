import { useEffect, useRef, useState } from 'react';
import type { FormEvent } from 'react';
import { BookmarkService } from '../../bindings/changeme';
import type { Collection } from '../types';
import { CloseIcon } from './icons';

interface AddCollectionDialogProps {
  open: boolean;
  onClose: () => void;
  onCreated: (collection: Collection) => void;
}

export default function AddCollectionDialog({
  open,
  onClose,
  onCreated,
}: AddCollectionDialogProps) {
  const [name, setName] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const nameRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (!open) return;
    setName('');
    setError(null);
    setSubmitting(false);
    // Let the dialog mount before grabbing focus.
    const focusTimer = setTimeout(() => nameRef.current?.focus(), 0);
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

  const handleSubmit = async (event: FormEvent) => {
    event.preventDefault();
    if (submitting) return;

    const trimmed = name.trim();
    if (!trimmed) {
      setError('Please enter a collection name.');
      return;
    }

    setSubmitting(true);
    setError(null);
    try {
      const created = await BookmarkService.CreateCollection(trimmed);
      if (!created) throw new Error('Creating the collection failed.');
      onCreated({ name: created.name, count: created.count });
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
      <div
        className="dialog dialog--narrow"
        role="dialog"
        aria-modal="true"
        aria-labelledby="add-collection-title"
      >
        <header className="dialog-header">
          <h2 className="dialog-title" id="add-collection-title">
            New Collection
          </h2>
          <button type="button" className="icon-btn" aria-label="Close" title="Close" onClick={onClose}>
            <CloseIcon size={16} />
          </button>
        </header>

        <form className="dialog-body" onSubmit={handleSubmit}>
          <label className="field">
            <span className="field-label">Name</span>
            <input
              ref={nameRef}
              className="field-input"
              type="text"
              placeholder="e.g. tutorials"
              value={name}
              onChange={(event) => setName(event.target.value)}
              spellCheck={false}
              autoComplete="off"
            />
            <span className="field-hint">Collection names are unique and case-insensitive.</span>
          </label>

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
              {submitting ? 'Creating…' : 'Create Collection'}
            </button>
          </footer>
        </form>
      </div>
    </div>
  );
}
