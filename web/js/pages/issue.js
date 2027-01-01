import {h, icon} from '../lib/dom.js';
import {store, hooks} from '../lib/store.js';
import {call, take, peek} from '../lib/api.js';
import {NAMES, get, proj, milestones, blocked, usd, passed, tests, steps, testsPassed, stepsDone} from '../lib/model.js';
import {btn, ghost, st, ring, pri, input, select, addRow, edit, toggleEdit, timeline, crumbProject, empty} from '../ui/parts.js';
import {hero, finish} from '../ui/hero.js';
import {markdown} from '../lib/markdown.js';

function checklist(i) {
  const list = i.checks || [];
  return h('section.stack', {}, h('div.between', {}, h('h2.h', {}, 'Done when'), list.length ? h('span.small.t3', {}, passed(i) + ' of ' + list.length) : null),
    h('div.rows', {}, list.map(c => h('label', {},
      h('input.vh', {type: 'checkbox', checked: c.done, onchange: e => { const o = {}; o[e.target.checked ? 'done' : 'open'] = [c.id]; call('POST', 'issues/' + i.id + '/checks', o); }}),
      ring(c.done), h('span.grow' + (c.done ? '.t2' : ''), {}, c.text), h('span.vh', {}, c.done ? 'Passes' : 'Not yet'))),
    addRow('ck-' + i.id, 'Add check', 'New check', t => call('POST', 'issues/' + i.id + '/checks', {add: [t]}))));
}

// reviewSteps: what only you can do before approving. You tick them, and add your own.
function reviewSteps(i) {
  const list = steps(i), reviewing = i.status === 'needs' && i.askKind === 'review';
  if (!list.length && !reviewing) return null;
  return h('section.stack', {}, h('div.between', {}, h('h2.h', {}, 'Review steps'), list.length ? h('span.small.t3', {}, stepsDone(i) + ' of ' + list.length + ' done') : null),
    h('div.rows', {}, list.map((s, n) => h('label', {},
      h('input.vh', {type: 'checkbox', checked: s.done, onchange: e => { const o = {}; o[e.target.checked ? 'done' : 'open'] = [s.id]; call('POST', 'issues/' + i.id + '/steps', o); }}),
      ring(s.done), h('span.grow' + (s.done ? '.t2' : ''), {}, s.text), h('span.vh', {}, s.done ? 'Done' : 'Not yet'))),
    addRow('st-' + i.id, 'Add step', 'New review step', t => call('POST', 'issues/' + i.id + '/steps', {add: [t]}))));
}

// testsRun: an overview of what the agent ran, one row per suite, with the command and the result.
function testsRun(i) {
  const list = tests(i);
  if (!list.length) return null;
  const ok = testsPassed(i) === list.length;
  return h('section.stack', {}, h('div.between', {}, h('h2.h', {}, 'Tests run'), h('span.small' + (ok ? '.pass' : '.t3'), {}, testsPassed(i) + ' of ' + list.length + ' passed')),
    h('div.rows', {}, list.map(t => h('div', {},
      h('span.st' + (t.passed ? '.done' : '.bad'), {role: 'img', 'aria-label': t.passed ? 'Passed' : 'Failed'}),
      h('span.grow', {}, h('b', {}, t.name), t.command ? h('code.cmd', {}, t.command) : null),
      t.result ? h('span.small.t2.res', {}, t.result) : null))));
}

function links(i) {
  const id = i.id;
  const all = [].concat((i.blockedBy || []).map(x => ['Blocked by', x, {kind: 'blocks', from: x, to: id}]),
    (i.blocks || []).map(x => ['Blocks', x, {kind: 'blocks', from: id, to: x}]), (i.related || []).map(x => ['Related', x, {kind: 'related', from: id, to: x}]));
  const linked = all.map(x => x[1]);
  const can = store.S.issues.filter(x => x.id !== id && x.status !== 'dropped' && linked.indexOf(x.id) < 0).sort((a, b) => (b.project === i.project) - (a.project === i.project));
  const d = store.drafts, open = store.adding === 'lk-' + id;
  return h('section.card.panelc', {}, h('h2.h', {}, 'Linked issues'),
    h('div.rows', {}, all.map(x => {
      const o = get(x[1]);
      return h('div', {}, st(o), h('a.grow', {href: '#/i/' + o.id}, o.title, h('span.sub', {}, x[0] + ', ' + o.id)), ghost('Unlink ' + o.id, 'x', () => call('DELETE', 'links', x[2])));
    }), open ? h('div', {}, h('div.stack', {style: 'width:100%;gap:8px'},
      select('lk-kind', 'Kind of link', [['by', 'Blocked by'], ['blocks', 'Blocks'], ['related', 'Related to']], d.kind || 'by', v => { d.kind = v; }),
      h('select.field', {id: 'lk-to', 'aria-label': 'Issue to link', onchange: e => { d.to = e.target.value; }}, h('option', {value: ''}, 'Choose an issue'), can.map(o => h('option', {value: o.id, selected: d.to === o.id}, o.id + ' ' + o.title))),
      h('div.row', {}, btn('Link', () => {
        const k = d.kind || 'by', to = d.to;
        if (!to) return;
        delete d.to; store.adding = '';
        call('POST', 'links', k === 'by' ? {kind: 'blocks', from: to, to: id} : {kind: k, from: id, to});
      }, true), btn('Cancel', () => { store.adding = ''; hooks.render(); })))) :
      h('button.add', {type: 'button', onclick: () => { store.adding = 'lk-' + id; store.focus = 'lk-to'; hooks.render(); }}, icon('plus'), 'Link an issue')));
}

const mref = id => { const m = store.S.milestones.find(x => x.id === id); return m ? h('a.id.t3', {href: '#/m/' + m.code}, m.code) : null; };

function props(i) {
  const id = i.id, save = (o, t) => call('PATCH', 'issues/' + id, o, t), p = proj(i.project);
  return h('dl.card.props', {},
    h('dt', {}, 'Status'), h('dd', {}, st(i), blocked(i) ? 'Blocked' : NAMES[i.status]),
    h('dt', {}, 'Priority'), h('dd', {}, pri(i), select('f-pr', 'Priority', [['High', 'High'], ['Medium', 'Medium'], ['Low', 'Low']], i.priority, v => save({priority: v}))),
    h('dt', {}, 'Milestone'), h('dd', {}, icon('milestone'), select('f-ms', 'Milestone', [['', 'None']].concat(milestones(p.key).map(m => [m.name, m.name])), i.milestone || '', v => save({milestone: v})), i.milestoneId ? mref(i.milestoneId) : null),
    h('dt', {}, 'Plan'), h('dd', {}, h('label', {}, icon('calendar'), h('input', {type: 'checkbox', checked: i.week, onchange: e => save({week: String(e.target.checked)})}), 'This week')),
    i.topic ? h('dt', {}, 'Topic') : null, i.topic ? h('dd', {}, icon('tag'), i.topic) : null,
    h('dt', {}, 'Agent'), h('dd', {}, icon('bot'), i.agent || 'None yet'),
    h('dt', {}, 'Cost'), h('dd.num', {}, icon('coins'), i.costUsd ? usd(i.costUsd) : 'None yet'));
}

export function i(id) {
  const x = store.D;
  if (!x || x.id !== id) return {body: [empty('There is no issue ' + id + '.', 'It may have been removed. Go back to the project to find it.')]};
  const save = (o, t) => call('PATCH', 'issues/' + id, o, t);
  const bright = x.ask ? hero(x, 'ask', true) : x.status === 'ready' && !blocked(x) ? hero(x, 'next', true) : null;
  const ms = x.milestoneId ? store.S.milestones.find(m => m.id === x.milestoneId) : null, sep = () => h('span.t3', {}, icon('chevron-right'));
  const top = h('div.top', {}, crumbProject(x.project), sep(), ms ? [h('a.crumb.small', {href: '#/m/' + ms.code, title: ms.name}, icon('milestone'), ms.code + ' ' + ms.name), sep()] : null, h('span.id.t2', {}, id), h('span.sp'),
    x.status === 'ready' || x.status === 'running' ? btn('Mark as done', () => finish(x), false, 'check') : null);
  return {top, body: [h('div.two', {},
    h('div.stack.w', {},
      store.editing === id ? edit(id, 'issues/' + id, [['title', 'Title'], ['why', 'Why it matters', 4], ['description', 'Description (markdown)', 12], ['topic', 'Topic']], x) :
        h('header.stack', {}, h('div.between', {style: 'align-items:flex-start'}, h('h1.title', {}, x.title), ghost('Edit issue', 'pencil', () => toggleEdit(id))), x.why ? h('p.t2.long-text', {style: 'font-size:16px'}, x.why) : null),
      store.editing === id || !x.description ? null : h('section.stack', {}, h('h2.h', {}, 'Description'), markdown(x.description)),
      bright,
      x.status === 'inbox' ? h('div.row', {}, btn('Accept as ready', () => call('POST', 'issues/' + id + '/accept', {}, 'Accepted.'), true), btn('Drop', () => call('POST', 'issues/' + id + '/drop', {}, 'Dropped.'))) : null,
      blocked(x) ? h('p.card.note', {}, 'Becomes ready when ' + x.openBlockers.join(' and ') + (x.openBlockers.length > 1 ? ' are done.' : ' is done.')) : null,
      reviewSteps(x),
      testsRun(x),
      checklist(x),
      h('section.stack', {}, h('h2.h', {}, 'What happened'), timeline((x.log || []).slice().reverse().map(l => ({text: l.text, who: l.who, at: l.at})), false))),
    h('aside.stack', {}, props(x), links(x),
      h('section.card.note', {}, h('h2.h', {}, 'Note for the agent'), input('note-' + id, 'Write a note', {area: 3}),
        h('div.row', {}, btn('Save note', () => { if (peek('note-' + id)) call('POST', 'issues/' + id + '/note', {text: take('note-' + id)}, 'Saved. The agent sees it the next time it reads this issue.'); }))),
      ['ready', 'needs'].indexOf(x.status) >= 0 ? btn('Drop', () => { if (confirm('Drop ' + id + '? You can still bring it back, or delete it after.')) call('POST', 'issues/' + id + '/drop', {}, 'Dropped.'); }, false, 'x', true) : null,
      ['running', 'done', 'dropped'].indexOf(x.status) >= 0 ? btn('Back to ready', () => save({status: 'ready'})) : null,
      x.status === 'dropped' ? btn('Delete issue', () => {
        if (confirm('Delete ' + id + ' for good? Its checks, notes and links go too.')) call('DELETE', 'issues/' + id, {}, () => { location.hash = '#/p/' + x.project; });
      }) : null))]};
}
