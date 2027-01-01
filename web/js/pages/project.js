import {h, icon} from '../lib/dom.js';
import {store, hooks} from '../lib/store.js';
import {call, copy, say} from '../lib/api.js';
import {NAMES, label, has, of, proj, groups, sum, usd, plural, progress, nextUp, asks, blocked, passes, applyFilter, filtered} from '../lib/model.js';
import {display, doneFold, filterBar, btn, tile, seg, segChecks, liveBar, pri, st, chip, ghost, linkBtn, addRow, rows, edit, toggleEdit, crumbProject, empty} from '../ui/parts.js';
import {hero} from '../ui/hero.js';
import {openNewIssue} from '../ui/newissue.js';
import {timeline} from './timeline.js';
import {chains} from './chains.js';

const TABS = [['overview', 'Overview'], ['board', 'Board'], ['list', 'List'], ['workflow', 'Workflow'],['timeline', 'Timeline'], ['chains', 'Chains'], ['file', 'tasks.md']];

function topBar(key, tab) {
  return h('div.top', {}, crumbProject(key),
    h('nav.tabs', {'aria-label': 'Project'}, TABS.map(t => h('a', {href: '#/p/' + key + '/' + t[0], 'aria-current': tab === t[0] ? 'page' : null}, t[1]))),
    h('span.sp'), search(key), topAdd(key));
}

// search: finds any issue of the project (all statuses) by id, title or description. Enter opens the first hit, Escape clears.
function search(key) {
  const id = 'q-' + key, q = (store.drafts[id] || '').trim().toLowerCase();
  const hits = q ? store.S.issues.filter(i => i.project === key && (i.id.toLowerCase().includes(q) || i.title.toLowerCase().includes(q) || (i.why || '').toLowerCase().includes(q) || (i.description || '').toLowerCase().includes(q) || (i.topic || '').toLowerCase().includes(q))) : [];
  const clear = () => { delete store.drafts[id]; hooks.render(); };
  const go = i => { delete store.drafts[id]; location.hash = '#/i/' + i.id; };
  return h('div.search', {},
    icon('search'),
    h('input', {id, type: 'search', 'aria-label': 'Search issues', placeholder: 'Search issues', autocomplete: 'off', value: store.drafts[id] || '',
      oninput: e => { store.drafts[id] = e.target.value; hooks.render(); },
      onkeydown: e => { if (e.key === 'Escape') clear(); else if (e.key === 'Enter' && hits[0]) { e.preventDefault(); go(hits[0]); } }}),
    q ? h('div.search-hits.rows', {role: 'listbox'}, hits.length ? hits.slice(0, 8).map(i => h('a', {href: '#/i/' + i.id, onclick: () => { delete store.drafts[id]; }}, st(i), h('span.id.t3.idc', {}, i.id), h('b.grow' + (i.status === 'done' ? '.t2' : ''), {}, i.title), chip(i.status === 'dropped' ? 'Dropped' : i.status === 'inbox' ? 'Inbox' : label(i)))).concat(hits.length > 8 ? [h('p.small.t3.search-more', {}, hits.length - 8 + ' more. Keep typing to narrow it.')] : []) : [h('p.small.t3.search-more', {}, 'No issue matches.')]) : null);
}

// topAdd: always-reachable "Add issue" in the sticky header. Opens the modal, on the milestone picked on Overview.
function topAdd(key) {
  const m = (groups(key).find(x => x.m.id === store.pick[key]) || {}).m;
  return btn('Add issue', () => openNewIssue(key, m && m.id ? m.name : ''), true, 'plus');
}

function board(l) {
  const lanes = [['needs', 'need'], ['running', 'run'], ['ready', ''], ['done', 'done']];
  return h('div.board', {}, lanes.map(([s, cls]) => {
    let c = l.filter(has(s));
    const n = c.length;
    if (s === 'done') c = c.slice().reverse().slice(0, 12);
    return h('section.lane', {}, h('h2.h', {}, h('span.st' + (cls ? '.' + cls : ''), {'aria-hidden': 'true'}), NAMES[s], h('span.t3.num', {}, n)),
      c.map(i => h('a.card.bc' + (blocked(i) ? '.dim' : ''), {href: '#/i/' + i.id}, h('span.small.t3.id', {}, i.id), h('b' + (s === 'done' ? '.t2' : ''), {}, i.title),
        s === 'running' ? liveBar(i) : s === 'needs' || s === 'done' ? segChecks(i) : null,
        h('div.f.small.' + (blocked(i) ? 't2' : 't3'), {},
          blocked(i) ? [icon('lock'), h('span', {}, 'Waits for ' + i.openBlockers.join(', '))] : [s === 'done' ? null : pri(i),
            h('span', {}, s === 'needs' ? (i.askKind === 'review' ? 'Review' : 'Decision') : s === 'running' ? (i.agent + ', ' + passes(i)) : s === 'ready' ? plural((i.checks || []).length, 'check') : '')],
          i.costUsd ? h('span.num', {}, usd(i.costUsd)) : null))));
  }));
}

// workflow: the same issues grouped by status instead of milestone. Done is folded.
function workflow(key, l) {
  const list = applyFilter(l, key);
  const secs = ['needs', 'running', 'ready', 'done'].map(s => [s, list.filter(has(s))]).filter(x => x[1].length);
  return [filterBar(key)].concat(secs.length ? secs.map(([s, c]) => h('section.stack', {}, h('div.between', {}, h('h2.h', {}, NAMES[s]), h('span.small.t3.num', {}, c.length)),
    s === 'done' ? doneFold('w-' + key, c) : rows(c))) : [h('p.t2', {}, 'No issue matches these filters.')]);
}

function overview(key, p, l, gs) {
  const agents = l.filter(has('running')).map(i => i.agent).filter((x, n, all) => all.indexOf(x) === n);
  const g = gs.find(x => x.m.id === store.pick[key]) || gs.find(x => x.list.some(i => i.status !== 'done')) || gs[0], m = g.m;
  const needs = l.filter(has('needs')).length, top = asks().filter(i => i.project === key)[0], nxt = top ? null : nextUp(l);
  const out = [];
  out.push(h('header.stack.t', {}, tile(key, true), display(p.name, p.desc),
    h('div.facts.loose', {},
      p.repo ? chip(p.repo, '', 'folder-git-2') : linkBtn('Add repository', () => { store.editing = key; hooks.render(); }),
      p.version ? chip(p.version, '', 'tag') : linkBtn('Add version', () => { store.editing = key; hooks.render(); }),
      agents.length ? chip(agents.join(', ') + ' working', '', 'bot') : null,
      needs ? chip(needs + ' waiting for you', 'new', 'message-circle-question-mark') : null,
      sum(l) ? chip(usd(sum(l)), 'num', 'coins') : null,
      ghost('Edit project', 'pencil', () => toggleEdit(key)))));
  if (store.editing === key) out.push(edit(key, 'projects/' + key, [['name', 'Name'], ['desc', 'What it does'], ['repo', 'Repository'], ['version', 'Version'], ['goal', 'Goal this project serves']], p));
  if (top || nxt) out.push(hero(top || nxt, top ? 'ask' : 'next'));
  out.push(h('section.stack', {}, h('h2.h', {}, 'Milestones'), h('div.miles', {},
    gs.map(x => h('button.card.mile', {type: 'button', 'aria-current': x === g ? 'true' : null, onclick: () => { store.pick[key] = x.m.id; hooks.render(); }},
      h('div.between', {}, h('b.h', {}, x.m.name), x.m.due ? h('span.small.t3', {}, x.m.due) : null), seg(x.list),
      h('div.between.small.t2', {}, h('span', {}, progress(x.list)), sum(x.list) ? h('span.num.t3', {}, usd(sum(x.list))) : null))),
    addRow('ms-' + key, 'Add milestone', 'New milestone', t => call('POST', 'projects/' + key + '/milestones', {name: t}, 'Milestone added.'), 'mile'))));
  out.push(h('section.stack', {}, h('div.between', {}, h('div', {}, h('h2.h', {}, m.name), m.goal ? h('p.t2', {}, m.goal) : null), m.id ? ghost('Edit milestone', 'pencil', () => toggleEdit('m' + m.id)) : null),
    m.id && store.editing === 'm' + m.id ? edit('m' + m.id, 'milestones/' + m.id, [['name', 'Name'], ['due', 'Date, such as 30 January'], ['goal', 'What is true when it is reached']], m, () => {
      if (confirm('Delete the milestone ' + m.name + '? Its issues stay, without a milestone.')) { store.editing = ''; call('DELETE', 'milestones/' + m.id, {}, 'Milestone deleted.'); }
    }) : null,
    doneFold('o-' + key + '-' + m.id, g.list, addRow('is-' + key + '-' + m.id, 'Add issue', 'New issue', t => call('POST', 'issues', {project: key, title: t, milestone: m.id ? m.name : ''}, j => say(j.id + ' is ready.'))))));
  return out;
}

export function p(key, tab) {
  const pr = proj(key);
  if (!pr) return {body: [empty('This project does not exist.', 'Pick one from the navigation, or add it on the Projects page.')]};
  tab = TABS.some(t => t[0] === tab) ? tab : 'overview';
  const l = of(key), gs = groups(key);
  let body;
  if (tab === 'board') body = [board(l)];
  else if (tab === 'timeline') body = timeline(key);
  else if (tab === 'chains') body = chains(key);
  else if (tab === 'list') {
    const shown = gs.map(g => ({m: g.m, all: g.list, list: applyFilter(g.list, key)})).filter(g => !filtered(key) || g.list.length);
    body = [filterBar(key)].concat(shown.length ? shown.map(g => h('section.stack', {}, h('div.between', {}, h('h2.h', {}, g.m.name), h('span.small.t3', {}, progress(g.all))), doneFold('l-' + key + '-' + g.m.id, g.list))) : [h('p.t2', {}, 'No issue matches these filters.')]);
  } else if (tab === 'workflow') body = workflow(key, l);
  else if (tab === 'file') body = [h('p.t2.long-text', {}, 'A readable copy for your repository. Agents work through Link itself, so nothing depends on this file. Save it with: curl -o tasks.md ' + location.origin + '/api/projects/' + key + '/tasks.md'),
    h('div.row', {}, btn('Copy', () => copy(store.md, 'Copied.'), false, 'copy')), h('pre.code', {}, store.md)];
  else body = overview(key, pr, l, gs);
  return {top: topBar(key, tab), body, wide: tab === 'board' || tab === 'timeline' || tab === 'chains'};
}
