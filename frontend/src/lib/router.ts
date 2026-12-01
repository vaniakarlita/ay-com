import { writable } from 'svelte/store';

function getPath(): string {
  return window.location.pathname;
}

export const path = writable<string>(getPath());
export const query = writable<string>(window.location.search);

export function navigate(to: string, replace = false) {
  const current = window.location.pathname + window.location.search;
  if (to === current) return;
  if (replace) {
    window.history.replaceState({}, '', to);
  } else {
    window.history.pushState({}, '', to);
  }
  path.set(window.location.pathname);
  query.set(window.location.search);
}

window.addEventListener('popstate', () => {
  path.set(getPath());
  query.set(window.location.search);
});