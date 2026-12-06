import { useEffect } from 'react';
import { Browser } from '@wailsio/runtime';
import { CloseIcon } from './icons';

const GITHUB_URL = 'https://github.com/MariaLetta/free-gophers-pack';

interface AboutDialogProps {
  open: boolean;
  onClose: () => void;
}

export default function AboutDialog({ open, onClose }: AboutDialogProps) {
  useEffect(() => {
    if (!open) return;
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [open, onClose]);

  if (!open) return null;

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
        aria-labelledby="about-title"
      >
        <header className="dialog-header">
          <h2 className="dialog-title" id="about-title">
            About
          </h2>
          <button type="button" className="icon-btn" aria-label="Close" title="Close" onClick={onClose}>
            <CloseIcon size={16} />
          </button>
        </header>

        <div className="dialog-body about-body">
          <img className="about-icon" src="/app-icon.png" alt="Go Lama app icon" />
          <p className="about-credit">
            App icon by <strong>Maria Letta</strong> — Free Gophers Pack (CC0 1.0).
          </p>
          <a
            className="about-link"
            href={GITHUB_URL}
            onClick={(event) => {
              event.preventDefault();
              void Browser.OpenURL(GITHUB_URL);
            }}
          >
            github.com/MariaLetta/free-gophers-pack
          </a>
        </div>
      </div>
    </div>
  );
}
