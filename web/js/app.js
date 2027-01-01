// Link web UI: boot, router, render loop, live updates. The pages are in pages/,
// the pieces they share in ui/, and everything that is not DOM in lib/.
import {h, icon} from './lib/dom.js';
import {store, hooks} from './lib/store.js';
import {has, of, unrefined, milestoneByCode} from './lib/model.js';
import {tile} from './ui/parts.js';
import {newIssueModal} from './ui/newissue.js';
import {pages} from './pages/index.js';
import {theme, toggleTheme} from './lib/theme.js';

function route() {
  const r = location.hash.replace(/^#\/?/, '').split('/').map(decodeURIComponent);
  return r[0] in pages ? r : ['home'];
}

function rail(r) {
  const S = store.S, D = store.D;
  const ms = r[0] === 'm' ? milestoneByCode(r[1]) : null, cur = r[0] === 'i' && D ? 'p/' + D.project : ms ? 'p/' + ms.project : r[0] === 'p' || r[0] === 'v' ? r[0] + '/' + r[1] : r[0];
  const item = (to, name, label, n, cls) => h('a', {href: '#/' + to, 'aria-current': cur === to ? 'page' : null}, icon(name), h('span.name', {}, label), n ? h('span.count.num' + (cls ? '.' + cls : ''), {}, n) : null);
  const needs = S.issues.filter(has('needs')).length, inbox = S.issues.filter(has('inbox')).length;
  return [h('a.brand', {href: '#/home'}, h('span.mark', {}, icon('chain')), 'Link'),
    h('nav.nav', {'aria-label': 'Main'}, item('home', 'house', 'Catch up', needs, 'hot'), item('inbox', 'inbox', 'Inbox', inbox), item('projects', 'layout-grid', 'Projects'), item('plan', 'milestone', 'Plan')),
    S.projects.length ? h('nav.nav', {'aria-label': 'Projects'}, h('p', {}, 'Projects'), S.projects.map(p => {
      const open = of(p.key).filter(i => i.status !== 'done').length;
      return h('a', {href: '#/p/' + p.key, 'aria-current': cur === 'p/' + p.key ? 'page' : null}, tile(p.key), h('span.name', {}, p.name), h('span.small.t3.num', {}, open));
    })) : null,
    h('nav.nav', {'aria-label': 'Views'}, h('p', {}, 'Views'), item('v/week', 'calendar', 'This week'), item('v/running', 'zap', 'Running now'), item('v/next', 'list-checks', 'Up next'), item('v/refine', 'pencil', 'Needs refinement', S.issues.filter(unrefined).length)),
    h('button.conn.theme.small', {type: 'button', title: theme() === 'light' ? 'Switch to dark' : 'Switch to light', onclick: () => { toggleTheme(); render(); }}, icon(theme() === 'light' ? 'moon' : 'sun'), theme() === 'light' ? 'Dark mode' : 'Light mode'),
    h('a.conn.small', {href: '#/setup', 'aria-current': r[0] === 'setup' ? 'page' : null}, icon('plug'), 'Connect agent')];
}

function render() {
  const S = store.S;
  if (!S) return;
  const r = route(), f = document.activeElement, id = f && f.id, y = window.scrollY;
  let a, b;
  if (id && 'selectionStart' in f) { a = f.selectionStart; b = f.selectionEnd; }

  store.heroNow = '';
  const page = pages[r[0]](r[1], r[2]);
  store.heroSeen = store.heroNow; // the bright card only enters when it is a different one

  document.getElementById('rail').replaceChildren(...rail(r).filter(Boolean));
  document.getElementById('main').replaceChildren(...[page.top, h('div.page' + (page.wide ? '.wide' : ''), {}, page.body.flat(9).filter(Boolean)), newIssueModal()].filter(Boolean));

  const want = store.focus || id;
  if (want) {
    const e = document.getElementById(want);
    if (e) {
      e.focus({preventScroll: !store.focus});
      if (!store.focus && a !== undefined && e.setSelectionRange) try { e.setSelectionRange(a, b); } catch (x) { /* not a text field */ }
    }
    store.focus = '';
  }
  window.scrollTo(0, y);
  const n = S.issues.filter(has('needs')).length;
  document.title = (n ? '(' + n + ') ' : '') + 'Link';
}

let turn = 0;
function refresh() {
  const n = ++turn, r = route(), json = x => x.ok ? x.json() : null;
  return Promise.all([fetch('/api/state').then(json),
    r[0] === 'i' ? fetch('/api/issues/' + encodeURIComponent(r[1])).then(json) : null,
    r[0] === 'p' && r[2] === 'file' ? fetch('/api/projects/' + encodeURIComponent(r[1]) + '/tasks.md').then(x => x.text()) : ''])
    .then(x => {
      if (n !== turn || !x[0]) return;
      store.S = x[0]; store.D = x[1]; store.md = x[2];
      if (!store.S.projects.length && !location.hash) { location.hash = '#/projects'; return; }
      render();
    });
}
hooks.render = render;
hooks.refresh = refresh;

window.addEventListener('hashchange', () => { store.editing = ''; store.adding = ''; store.reveal = {}; window.scrollTo(0, 0); refresh(); });
const events = new EventSource('/api/events');
events.onmessage = refresh;
events.addEventListener('hello', refresh);
