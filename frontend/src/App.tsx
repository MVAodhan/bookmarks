import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import type { ReactNode } from 'react';
import { BookmarkService } from '../bindings/changeme';
import Sidebar from './components/Sidebar';
import SearchBar from './components/SearchBar';
import ListHeader from './components/ListHeader';
import BookmarkList from './components/BookmarkList';
import EmptyState from './components/EmptyState';
import AboutDialog from './components/AboutDialog';
import AddBookmarkDialog from './components/AddBookmarkDialog';
import AddCollectionDialog from './components/AddCollectionDialog';
import ImportCsvDialog from './components/ImportCsvDialog';
import BookmarkDetail from './components/BookmarkDetail';
import { CloudIcon, FolderIcon } from './components/icons';
import { toBookmark } from './lib/display';
import { useHashRoute } from './lib/router';
import type { BuiltinView, Bookmark, Collection } from './types';

const builtinViews: Record<BuiltinView, { title: string; icon: ReactNode }> = {
  all: { title: 'All bookmarks', icon: <CloudIcon size={18} /> },
};

function App() {
  const [view, setView] = useState<string>('all');
  const [query, setQuery] = useState('');
  // null until the initial load from the database completes.
  const [bookmarks, setBookmarks] = useState<Bookmark[] | null>(null);
  const [collections, setCollections] = useState<Collection[]>([]);
  const [bookmarkDialogOpen, setBookmarkDialogOpen] = useState(false);
  const [bookmarkDialogAI, setBookmarkDialogAI] = useState(false);
  const [collectionDialogOpen, setCollectionDialogOpen] = useState(false);
  const [importDialogOpen, setImportDialogOpen] = useState(false);
  const [aboutDialogOpen, setAboutDialogOpen] = useState(false);
  const searchRef = useRef<HTMLInputElement>(null);
  const [route, navigate] = useHashRoute();

  const refreshBookmarks = useCallback(() => {
    BookmarkService.ListBookmarks()
      .then((records) =>
        setBookmarks(
          (records ?? [])
            .filter((record) => record !== null)
            .map(toBookmark),
        ),
      )
      .catch((err) => {
        console.error('Failed to load bookmarks:', err);
        setBookmarks([]);
      });
  }, []);

  const refreshCollections = useCallback(() => {
    BookmarkService.ListCollections()
      .then((rows) =>
        setCollections(
          (rows ?? [])
            .filter((row) => row !== null)
            .map((row) => ({ name: row.name, count: row.count })),
        ),
      )
      .catch((err) => {
        console.error('Failed to load collections:', err);
        setCollections([]);
      });
  }, []);

  useEffect(() => {
    refreshBookmarks();
    refreshCollections();
  }, [refreshBookmarks, refreshCollections]);

  // ⌘. / Ctrl+. focuses search, matching the shortcut hint in the field.
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key === '.') {
        e.preventDefault();
        searchRef.current?.focus();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, []);

  const header = useMemo(() => {
    if (view in builtinViews) return builtinViews[view as BuiltinView];
    return { title: view, icon: <FolderIcon size={18} /> };
  }, [view]);

  const visible = useMemo(() => {
    const all = bookmarks ?? [];
    // A collection view is keyed by the collection's name.
    const list = view === 'all' ? all : all.filter((b) => b.collection === view);

    const q = query.trim().toLowerCase();
    if (!q) return list;
    return list.filter(
      (b) =>
        b.title.toLowerCase().includes(q) ||
        (b.description ?? '').toLowerCase().includes(q) ||
        b.domain.toLowerCase().includes(q) ||
        b.tags.some((t) => t.toLowerCase().includes(q)),
    );
  }, [bookmarks, view, query]);

  const collectionNames = useMemo(() => collections.map((c) => c.name), []);

  // Selecting a sidebar entry always returns to the list view.
  const handleSelectView = useCallback(
    (next: string) => {
      setView(next);
      navigate({ name: 'list' });
    },
    [navigate],
  );

  const openBookmark = useCallback(
    (id: string) => {
      navigate({ name: 'bookmark', id });
    },
    [navigate],
  );

  return (
    <div className="app">
      <Sidebar
        activeView={view}
        counts={{ all: bookmarks?.length ?? 0 }}
        collections={collections}
        onSelect={handleSelectView}
        onAddCollection={() => setCollectionDialogOpen(true)}
      />

      <main className="main">
        {route.name === 'bookmark' ? (
          <BookmarkDetail
            key={route.id}
            id={route.id}
            collections={collectionNames}
            onBack={() => navigate({ name: 'list' })}
            onSaved={refreshBookmarks}
            onDelete={() => {
              refreshBookmarks();
              refreshCollections();
              navigate({ name: 'list' });
            }}
          />
        ) : (
          <>
            <SearchBar
              ref={searchRef}
              query={query}
              onQueryChange={setQuery}
              onAddBookmark={() => {
                setBookmarkDialogAI(false);
                setBookmarkDialogOpen(true);
              }}
              onAddBookmarkAI={() => {
                setBookmarkDialogAI(true);
                setBookmarkDialogOpen(true);
              }}
              onImportCSV={() => setImportDialogOpen(true)}
              onAbout={() => setAboutDialogOpen(true)}
            />
            <ListHeader icon={header.icon} title={header.title} />

            {bookmarks !== null &&
              (visible.length > 0 ? (
                <BookmarkList bookmarks={visible} onOpen={openBookmark} />
              ) : (
                <EmptyState
                  icon={header.icon}
                  title={query ? `No results for “${query}”` : `Nothing in ${header.title}`}
                  hint={query ? 'Try a different search term.' : 'Bookmarks you add will show up here.'}
                />
              ))}
          </>
        )}
      </main>

      <AddBookmarkDialog
        open={bookmarkDialogOpen}
        collections={collectionNames}
        aiMode={bookmarkDialogAI}
        onClose={() => setBookmarkDialogOpen(false)}
        onAdded={refreshBookmarks}
      />
      <AddCollectionDialog
        open={collectionDialogOpen}
        onClose={() => setCollectionDialogOpen(false)}
        onCreated={refreshCollections}
      />
      <ImportCsvDialog
        open={importDialogOpen}
        onClose={() => setImportDialogOpen(false)}
        onImported={() => {
          refreshBookmarks();
          refreshCollections();
        }}
      />
      <AboutDialog open={aboutDialogOpen} onClose={() => setAboutDialogOpen(false)} />
    </div>
  );
}

export default App;
