// Small pieces every page uses. Each returns an element built with h().
import {h, icon} from '../lib/dom.js';
import {store, hooks} from '../lib/store.js';
import {call, say, take, peek} from '../lib/api.js';
import {proj, colorOf, stClass, pct, level, label, usd, has, NAMES, groups, filtered, tests, steps, testsPassed, plural} from '../lib/model.js';

export const display = (first, second) => h('h1.display', {}, first, second ? h('span', {}, second) : null);

// ---- badges
export function tile(key, large) {
  const p = proj(key);
  return h('span.tile.' + colorOf(key) + (large ? '.l' : ''), {'aria-hidden': 'true'}, (p ? p.name : '?').charAt(0).toUpperCase());
}
export function st(i) {
  const c = stClass(i), name = c === 'block' ? 'Blocked' : ({need: 'Needs you', run: 'Running', done: 'Done'})[c] || 'Ready';
  return h('span.st' + (c ? '.' + c : ''), {role: 'img', 'aria-label': name, style: i.status === 'running' ? '--v:' + pct(i) : null});
}
// ring is a status ring with no meaning of its own, for check lists.
export const ring = done => h('span.st' + (done ? '.done' : ''), {'aria-hidden': 'true'});
export function pri(i) {
  return h('span.pri', {role: 'img', 'aria-label': i.priority + ' priority'}, [1, 2, 3].map(n => h('i' + (n <= level(i) ? '.on' : ''))));
}
export function chip(text, cls, name) { return text ? h('span.chip' + (cls ? '.' + cls : ''), {}, name ? icon(name) : null, text) : null; }

// seg: one segment per issue, done first, then needs you, then running, then the rest.
export function seg(list) {
  const kinds = [['done', 'd'], ['needs', 'n'], ['running', 'r']];
  if (list.length > 20) {
    const n = x => list.filter(has(x)).length, rest = list.length - n('done') - n('needs') - n('running');
    return h('div.seg.solid', {'aria-hidden': 'true'}, kinds.map(k => n(k[0]) ? h('i.' + k[1], {style: 'flex:' + n(k[0])}) : null), rest ? h('i', {style: 'flex:' + rest}) : null);
  }
  const sorted = [].concat(...kinds.map(k => list.filter(has(k[0])).map(() => k[1])), list.filter(i => !kinds.some(k => k[0] === i.status)).map(() => ''));
  return h('div.seg', {'aria-hidden': 'true'}, (sorted.length ? sorted : ['']).map(c => h('i' + (c ? '.' + c : ''))));
}
// segChecks: one segment per check, for a single issue.
export const segChecks = i => (i.checks || []).length ? h('div.seg', {'aria-hidden': 'true'}, i.checks.map(c => h('i' + (c.done ? '.d' : '')))) : null;
export const liveBar = i => h('div.live', {'aria-hidden': 'true'}, h('i', {style: 'width:' + pct(i) + '%'}));

// ---- buttons
export function btn(text, go, main, name, quiet) { return h('button.btn' + (main ? '.main' : '') + (quiet ? '.quiet' : ''), {type: 'button', onclick: go}, name ? icon(name) : null, text); }
export const ghost = (text, name, go) => h('button.ghost', {type: 'button', 'aria-label': text, title: text, onclick: go}, icon(name));
export const linkBtn = (text, go) => h('button.link', {type: 'button', onclick: go}, icon('plus'), text);
export const go = (text, href, main) => h('a.btn' + (main ? '.main' : ''), {href}, text);

// ---- fields. Their text lives in store.drafts, and their ids stay the same, so a render keeps them.
export function input(key, text, o) {
  o = o || {};
  return h((o.area ? 'textarea' : 'input') + (o.bare ? '' : '.field'), {id: key, 'aria-label': text, placeholder: o.hint || text, rows: o.area, autocomplete: 'off',
    value: key in store.drafts ? store.drafts[key] : o.value || '', oninput: e => { store.drafts[key] = e.target.value; }, onkeydown: o.keys});
}
export function select(key, text, list, val, change) {
  return h('select.sel', {id: key, 'aria-label': text, onchange: e => change(e.target.value)}, list.map(o => h('option', {value: o[0], selected: o[0] === val}, o[1])));
}

// ---- add rows: a quiet row that turns into the field. Enter saves and stays open, Escape closes.
export function addRow(key, text, hint, send, cls) {
  if (store.adding !== key) {
    return h('button.add' + (cls ? '.' + cls : ''), {type: 'button', onclick: () => { store.adding = key; store.focus = key; hooks.render(); }}, icon('plus'), text);
  }
  const close = () => { delete store.drafts[key]; store.adding = ''; hooks.render(); };
  return h('form.add-form' + (cls ? '.' + cls : ''), {onsubmit: e => { e.preventDefault(); if (peek(key)) send(take(key)); }},
    icon('plus'), input(key, hint, {bare: true, keys: e => { if (e.key === 'Escape') close(); }}));
}

// ---- rows
export function issueRow(i, note) {
  return h('a', {href: '#/i/' + i.id}, st(i), pri(i), h('span.id.t3.idc', {}, i.id),
    h('b.grow' + (i.status === 'done' ? '.t2' : ''), {}, i.title),
    note || null,
    chip(label(i), i.status === 'needs' || (i.changedAt > store.S.meta.seen && i.status !== 'done' && i.status !== 'ready') ? 'new' : ''),
    i.costUsd ? h('span.num.t3', {}, usd(i.costUsd)) : null);
}
export const rows = (list, extra) => h('div.rows', {}, list.map(issueRow), extra);

// doneFold: open issues as rows, done ones behind a toggle that starts closed.
export function doneFold(id, list, extra) {
  const open = list.filter(i => i.status !== 'done'), done = list.filter(i => i.status === 'done'), shown = store.showDone[id];
  const toggle = done.length ? h('button.add.fold', {type: 'button', 'aria-expanded': shown ? 'true' : 'false',
    onclick: () => { store.showDone[id] = !shown; hooks.render(); }},
    icon(shown ? 'chevron-down' : 'chevron-right'), open.length ? done.length + ' done' : 'All ' + done.length + ' done') : null;
  return h('div.rows', {}, open.map(issueRow), toggle, shown ? done.map(issueRow) : null, extra);
}

// filterBar: status, priority and milestone selects for one project. Values live in store.filter[key].
export function filterBar(key) {
  const f = store.filter[key] = store.filter[key] || {};
  const sel = (name, label, opts) => h('select.sel', {id: 'f-' + key + '-' + name, 'aria-label': label,
    onchange: e => { f[name] = e.target.value; hooks.render(); }},
    h('option', {value: ''}, label), opts.map(o => h('option', {value: o[0], selected: o[0] === f[name]}, o[1])));
  return h('div.filters', {},
    sel('status', 'Any status', ['needs', 'running', 'ready', 'done'].map(s => [s, NAMES[s]])),
    sel('pri', 'Any priority', ['High', 'Medium', 'Low'].map(p => [p, p])),
    sel('ms', 'Any milestone', groups(key).map(g => [String(g.m.id), g.m.name])),
    filtered(key) ? h('button.link', {type: 'button', onclick: () => { store.filter[key] = {}; hooks.render(); }}, icon('x'), 'Clear filters') : null);
}

const EVENTS = [[/^Check passes/, 'check', 'ok'], [/^Test passes/, 'check', 'ok'], [/^Test fails/, 'x', 'bad'], [/^Asked/, 'message-circle-question-mark', 'q'], [/^Finished/, 'git-pull-request-arrow', 'q'],
  [/^Started/, 'zap', 'b'], [/^Proposed/, 'sparkles', '']];
export function timeline(entries, withIssue) {
  return h('ul.tl', {}, entries.map(r => {
    const e = EVENTS.find(x => x[0].test(r.text)) || [0, 'chevron-right', ''];
    const at = new Date(r.at).toLocaleTimeString([], {hour: '2-digit', minute: '2-digit'});
    return h('li', {}, h('span.ev' + (e[2] ? '.' + e[2] : ''), {}, icon(e[1])), h('p', {}, r.text.split('\n')[0] + ' ', h('span.t3.id', {}, (withIssue ? r.issue + ', ' : r.who + ', ') + at)));
  }));
}

export function empty(title, text, action) {
  return h('div.empty', {}, display(title, text), action);
}

// edit is the open edit form: a card of fields with Save and Cancel.
export function edit(key, path, fields, o, del) {
  const k = f => 'e-' + key + f[0];
  return h('div.card.form', {}, fields.map(f => h('div.fld', {}, h('label.lbl', {for: k(f)}, f[1]), input(k(f), f[1], {value: o[f[0]] || '', area: f[2]}))),
    h('div.row', {}, btn('Save', () => {
      const b = {};
      fields.forEach(f => { if (k(f) in store.drafts) { b[f[0]] = store.drafts[k(f)]; delete store.drafts[k(f)]; } });
      store.editing = '';
      call('PATCH', path, b, 'Saved.');
    }, true), btn('Cancel', () => { fields.forEach(f => delete store.drafts[k(f)]); store.editing = ''; hooks.render(); }), del ? btn('Delete milestone', del) : null));
}
export const toggleEdit = key => { store.editing = store.editing === key ? '' : key; hooks.render(); };

// composer: describe what you want done. It drafts an issue in the Inbox.
export function composer(fixedKey) {
  const S = store.S, k = fixedKey || (S.projects.find(p => p.key === store.drafts.where) || S.projects[0]).key;
  const pick = S.projects.length > 1 && !fixedKey
    ? h('label.pickp', {}, tile(k), select0('where', S.projects.map(p => [p.key, p.name]), k))
    : h('span.pickp', {}, tile(k), proj(k).name);
  return h('form.card.composer', {onsubmit: e => {
    e.preventDefault();
    const t = peek('new');
    if (!t) return;
    delete store.drafts.new;
    call('POST', 'issues', {project: k, title: t, inbox: true, source: 'Written by you'}, j => { location.hash = '#/i/' + j.id; say('Drafted as ' + j.id + '. Add details, then accept it.'); });
  }}, input('new', 'Describe what you want done', {bare: true}),
  h('div', {}, pick, h('span.grow'), h('button.btn.main.round', {type: 'submit', 'aria-label': 'Draft issue'}, icon('arrow-up'))));
}
function select0(key, list, val) {
  return h('select', {id: key, 'aria-label': 'Project', onchange: e => { store.drafts.where = e.target.value; hooks.render(); }}, list.map(o => h('option', {value: o[0], selected: o[0] === val}, o[1])));
}

export const crumbProject = key => h('a.crumb', {href: '#/p/' + key}, tile(key), proj(key).name);
export const countOf = (l, st) => l.filter(has(st)).length;

// reviewMeta: what the agent tested and what is left for you, as small chips on a review card.
export function reviewMeta(i) {
  if (i.askKind !== 'review' || (!tests(i).length && !steps(i).length)) return null;
  const bad = tests(i).length - testsPassed(i);
  return h('div.facts.meta', {},
    tests(i).length ? chip(bad ? bad + ' of ' + plural(tests(i).length, 'test') + ' failed' : (tests(i).length === 1 ? 'Test passes' : 'All ' + tests(i).length + ' tests pass'), bad ? 'bad' : 'ok', bad ? 'x' : 'check') : null,
    steps(i).length ? chip(plural(steps(i).length, 'step') + ' for you', '', 'list-checks') : null);
}
