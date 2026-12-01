import type { ReactNode } from 'react';

interface NavItemProps {
  icon: ReactNode;
  label: string;
  count?: number;
  active?: boolean;
  onClick: () => void;
  /** Optional tooltip, useful for truncated labels. */
  title?: string;
}

export default function NavItem({ icon, label, count, active = false, onClick, title }: NavItemProps) {
  return (
    <button
      type="button"
      className={active ? 'nav-item active' : 'nav-item'}
      onClick={onClick}
      title={title ?? label}
      aria-current={active ? 'page' : undefined}
    >
      <span className="nav-icon">{icon}</span>
      <span className="nav-label">{label}</span>
      {count !== undefined && <span className="nav-count">{count}</span>}
    </button>
  );
}
