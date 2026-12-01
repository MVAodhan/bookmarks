import type { ReactNode } from 'react';

interface ListHeaderProps {
  icon: ReactNode;
  title: string;
}

export default function ListHeader({ icon, title }: ListHeaderProps) {
  return (
    <header className="list-header">
      <span className="header-icon">{icon}</span>
      <h1 className="list-title">{title}</h1>
    </header>
  );
}
