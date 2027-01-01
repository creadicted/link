// Runs before the page paints, so the chosen scheme shows without a flash.
// Not a module: it has to be synchronous. Keep in step with lib/theme.js.
(function () {
  var t = null;
  try { t = localStorage.getItem('link-theme'); } catch (e) {}
  if (t !== 'light' && t !== 'dark') t = matchMedia('(prefers-color-scheme: light)').matches ? 'light' : 'dark';
  document.documentElement.dataset.theme = t;
})();
