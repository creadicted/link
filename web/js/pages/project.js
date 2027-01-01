import {h, icon} from '../lib/dom.js';
import {store, hooks} from '../lib/store.js';
import {call, copy, say} from '../lib/api.js';
import {NAMES, has, of, proj, groups, sum, usd, plural, progress, nextUp, asks, blocked, passes} from '../lib/model.js';
import {display, btn, tile, seg, segChecks, liveBar, pri, st, chip, ghost, linkBtn, addRow, rows, edit, toggleEdit, crumbProject, empty} from '../ui/parts.js';
import {hero} from '../ui/hero.js';
import {timeline} from './timeline.js';
import {chains} from './chains.js';

const TABS = [['overview', 'Overview'], ['board', 'Board'], ['list', 'List'], ['timeline', 'Timeline'], ['chains', 'Chains'], ['file', 'tasks.md']];

function topBar(key, tab) {
  return h('div.top', {}, crumbProject(key),
    h('nav.tabs', {'aria-label': 'Project'}, TABS.map(t => h('a', {href: '#/p/' + key + '/' + t[0], 'aria-current': tab === t[0] ? 'page' : null}, t[1]))));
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
    rows(g.list, addRow('is-' + key + '-' + m.id, 'Add issue', 'New issue', t => call('POST', 'issues', {project: key, title: t, milestone: m.id ? m.name : ''}, j => say(j.id + ' is ready.'))))));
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
  else if (tab === 'list') body = gs.map(g => h('section.stack', {}, h('div.between', {}, h('h2.h', {}, g.m.name), h('span.small.t3', {}, progress(g.list))), rows(g.list)));
  else if (tab === 'file') body = [h('p.t2.long-text', {}, 'A readable copy for your repository. Agents work through Link itself, so nothing depends on this file. Save it with: curl -o tasks.md ' + location.origin + '/api/projects/' + key + '/tasks.md'),
    h('div.row', {}, btn('Copy', () => copy(store.md, 'Copied.'), false, 'copy')), h('pre.code', {}, store.md)];
  else body = overview(key, pr, l, gs);
  return {top: topBar(key, tab), body, wide: tab === 'board' || tab === 'timeline' || tab === 'chains'};
}
