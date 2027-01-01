// Light or dark. Follows the system until the person picks one; the pick is kept in localStorage.
// js/theme-boot.js applies it before first paint.
const KEY = 'link-theme';

export function theme() {
  return document.documentElement.dataset.theme === 'light' ? 'light' : 'dark';
}

export function toggleTheme() {
  const next = theme() === 'light' ? 'dark' : 'light';
  document.documentElement.dataset.theme = next;
  try { localStorage.setItem(KEY, next); } catch (e) { /* private mode: the pick lasts until reload */ }
  return next;
}
