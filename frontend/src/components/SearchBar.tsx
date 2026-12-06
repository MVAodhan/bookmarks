import { forwardRef } from 'react';
import { useEffect, useRef, useState } from 'react';
import { ChevronDownIcon, DownloadIcon, InfoIcon, PlusIcon, SearchIcon, SparklesIcon } from './icons';

interface SearchBarProps {
  query: string;
  onQueryChange: (query: string) => void;
  onAddBookmark: () => void;
  onAddBookmarkAI: () => void;
  onImportCSV: () => void;
  onAbout: () => void;
}

const SearchBar = forwardRef<HTMLInputElement, SearchBarProps>(function SearchBar(
  { query, onQueryChange, onAddBookmark, onAddBookmarkAI, onImportCSV, onAbout },
  ref,
) {
  const [menuOpen, setMenuOpen] = useState(false);
  const menuRef = useRef<HTMLDivElement>(null);

  // Close the menu when clicking anywhere outside of it.
  useEffect(() => {
    if (!menuOpen) return;
    const onMouseDown = (event: MouseEvent) => {
      if (menuRef.current && !menuRef.current.contains(event.target as Node)) {
        setMenuOpen(false);
      }
    };
    window.addEventListener('mousedown', onMouseDown);
    return () => window.removeEventListener('mousedown', onMouseDown);
  }, [menuOpen]);

  const runAction = (action: () => void) => {
    setMenuOpen(false);
    action();
  };

  return (
    <div className="main-top">
      <div className="searchbar">
        <SearchIcon size={15} className="search-icon" />
        <input
          ref={ref}
          type="text"
          placeholder="Search"
          aria-label="Search bookmarks"
          value={query}
          onChange={(e) => onQueryChange(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Escape') onQueryChange('');
          }}
          spellCheck={false}
          autoComplete="off"
        />
        <kbd className="kbd">⌘.</kbd>
      </div>

      <div className="split-btn">
        <button type="button" aria-label="Add bookmark" title="Add bookmark" onClick={onAddBookmark}>
          <PlusIcon size={16} />
        </button>
        <span className="divider" aria-hidden="true" />
        <button
          type="button"
          aria-label="More ways to add"
          title="More ways to add"
          aria-expanded={menuOpen}
          onClick={() => setMenuOpen((value) => !value)}
        >
          <ChevronDownIcon size={14} />
        </button>

        {menuOpen && (
          <div className="split-menu" ref={menuRef} role="menu">
            <button type="button" role="menuitem" onClick={() => runAction(onAddBookmark)}>
              <PlusIcon size={14} />
              Add bookmark…
            </button>
            <button type="button" role="menuitem" onClick={() => runAction(onAddBookmarkAI)}>
              <SparklesIcon size={14} className="menu-ai-icon" />
              Add bookmark with AI…
            </button>
            <button type="button" role="menuitem" onClick={() => runAction(onImportCSV)}>
              <DownloadIcon size={14} />
              Import CSV…
            </button>
            <button type="button" role="menuitem" onClick={() => runAction(onAbout)}>
              <InfoIcon size={14} />
              About
            </button>
          </div>
        )}
      </div>
    </div>
  );
});

export default SearchBar;
