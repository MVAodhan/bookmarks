import { useCallback, useState } from 'react';
import { useEffect } from 'react';

/**
 * Minimal hash-based routing for the app:
 *   "#/"                 → list view
 *   "#/bookmark/<id>"    → single bookmark detail
 */
export type Route = { name: 'list' } | { name: 'bookmark'; id: string };

export function parseHash(hash: string): Route {
  const match = /^#\/bookmark\/(.+)$/.exec(hash);
  if (match) {
    return { name: 'bookmark', id: decodeURIComponent(match[1]) };
  }
  return { name: 'list' };
}

export function routeToHash(route: Route): string {
  return route.name === 'bookmark' ? `#/bookmark/${encodeURIComponent(route.id)}` : '#/';
}

/** Tracks the current route and returns a navigate function. */
export function useHashRoute(): [Route, (route: Route) => void] {
  const [route, setRoute] = useState<Route>(() => parseHash(window.location.hash));

  useEffect(() => {
    const onHashChange = () => setRoute(parseHash(window.location.hash));
    window.addEventListener('hashchange', onHashChange);
    return () => window.removeEventListener('hashchange', onHashChange);
  }, []);

  const navigate = useCallback((next: Route) => {
    const hash = routeToHash(next);
    if (window.location.hash === hash) return;
    window.location.hash = hash;
  }, []);

  return [route, navigate];
}
