import type { Collection, NavCounts } from '../types';
import NavItem from './NavItem';
import { CloudIcon, FolderIcon, PlusIcon } from './icons';

interface SidebarProps {
  activeView: string;
  counts: NavCounts;
  collections: Collection[];
  onSelect: (view: string) => void;
  onAddCollection: () => void;
}

export default function Sidebar({
  activeView,
  counts,
  collections,
  onSelect,
  onAddCollection,
}: SidebarProps) {
  return (
    <aside className="sidebar">
      <div className="sidebar-header">
        <button
          type="button"
          className="icon-btn"
          aria-label="New collection"
          title="New collection"
          onClick={onAddCollection}
        >
          <PlusIcon size={16} />
        </button>
      </div>

      <nav className="sidebar-scroll" aria-label="Bookmark views">
        <NavItem
          icon={<CloudIcon size={15} />}
          label="All bookmarks"
          count={counts.all}
          active={activeView === 'all'}
          onClick={() => onSelect('all')}
        />

        <div className="section-label">Collections</div>
        {collections.map((collection) => (
          <NavItem
            key={collection.name}
            icon={<FolderIcon size={15} />}
            label={collection.name}
            count={collection.count}
            active={activeView === collection.name}
            onClick={() => onSelect(collection.name)}
            title={collection.name}
          />
        ))}
      </nav>
    </aside>
  );
}
