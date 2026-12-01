import { useEffect, useRef, useState } from 'react';
import type { FormEvent } from 'react';
import { BookmarkService } from '../../bindings/changeme';
import type { ImportResult } from '../../bindings/changeme/models.js';
import { CloseIcon } from './icons';

interface ImportCsvDialogProps {
  open: boolean;
  onClose: () => void;
  /** Called after a successful import so the app can refresh its lists. */
  onImported: (result: ImportResult) => void;
}

export default function ImportCsvDialog({ open, onClose, onImported }: ImportCsvDialogProps) {
  const [path, setPath] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [importing, setImporting] = useState(false);
  const [result, setResult] = useState<ImportResult | null>(null);
  const pathRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (!open) return;
    setPath('');
    setError(null);
    setImporting(false);
    setResult(null);
    // Let the dialog mount before grabbing focus.
    const focusTimer = setTimeout(() => pathRef.current?.focus(), 0);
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
    if (importing) return;

    // "Done" after a finished import simply closes the dialog.
    if (result) {
      onClose();
      return;
    }

    const trimmed = path.trim();
    if (!trimmed) {
      setError('Please enter the path to a CSV file.');
      return;
    }

    setImporting(true);
    setError(null);
    try {
      const imported = await BookmarkService.ImportCSV(trimmed);
      if (!imported) throw new Error('The import failed.');
      setResult(imported);
      onImported(imported);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setImporting(false);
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
        aria-labelledby="import-csv-title"
      >
        <header className="dialog-header">
          <h2 className="dialog-title" id="import-csv-title">
            Import CSV
          </h2>
          <button type="button" className="icon-btn" aria-label="Close" title="Close" onClick={onClose}>
            <CloseIcon size={16} />
          </button>
        </header>

        <form className="dialog-body" onSubmit={handleSubmit}>
          <label className="field">
            <span className="field-label">File path</span>
            <input
              ref={pathRef}
              className="field-input"
              type="text"
              placeholder="~/bookmarks.csv"
              value={path}
              onChange={(event) => setPath(event.target.value)}
              spellCheck={false}
              autoComplete="off"
            />
            <span className="field-hint">
              Columns are matched by name; only “url” is required. Bookmarks already saved are
              skipped.
            </span>
          </label>

          {result && (
            <p className="dialog-success" role="status">
              Imported {result.imported} of {result.total} bookmark
              {result.total === 1 ? '' : 's'}
              {result.skipped > 0 && ` — ${result.skipped} skipped (already saved or no URL)`}.
            </p>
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
            <button type="submit" className="btn-primary" disabled={importing}>
              {importing ? 'Importing…' : result ? 'Done' : 'Import'}
            </button>
          </footer>
        </form>
      </div>
    </div>
  );
}
