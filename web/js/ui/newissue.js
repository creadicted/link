// New issue modal: title, description, project, milestone, priority, checks, and whether to open it afterwards.
// Its choices live in store.modal and its text in store.drafts, so a live update keeps what was typed.
import {h, icon} from '../lib/dom.js';
import {store, hooks} from '../lib/store.js';
import {call, say, take, peek} from '../lib/api.js';
import {milestones} from '../lib/model.js';
import {input, select, btn} from './parts.js';

const FIELDS = ['ni-title', 'ni-why', 'ni-desc', 'ni-checks'];

export function openNewIssue(project, milestone) {
  store.modal = {project, milestone: milestone || '', priority: 'Medium', open: false};
  store.focus = 'ni-title';
  hooks.render();
}
function close() { FIELDS.forEach(k => delete store.drafts[k]); store.modal = null; hooks.render(); }

function save() {
  const m = store.modal, title = peek('ni-title');
  if (!title) { say('Give the issue a title.'); store.focus = 'ni-title'; hooks.render(); return; }
  const body = {project: m.project, title, why: peek('ni-why'), description: peek('ni-desc'), milestone: m.milestone, priority: m.priority,
    checks: peek('ni-checks').split('\n').map(x => x.trim()).filter(Boolean)};
  call('POST', 'issues', body, j => {
    const open = m.open;
    FIELDS.forEach(take);
    store.modal = null;
    say(j.id + ' is ready.');
    if (open) location.hash = '#/i/' + j.id; else hooks.render();
  });
}

const row = (label, el) => h('label.ni-row', {}, h('span.small.t2', {}, label), el);

export function newIssueModal() {
  const m = store.modal;
  if (!m) return null;
  const S = store.S, ms = milestones(m.project);
  return h('div.scrim', {onmousedown: e => { if (e.target === e.currentTarget) close(); }},
    h('form.modal', {role: 'dialog', 'aria-modal': 'true', 'aria-label': 'New issue', onsubmit: e => { e.preventDefault(); save(); },
      onkeydown: e => { if (e.key === 'Escape') close(); }},
      h('div.between', {}, h('h2.h', {}, 'New issue'), h('button.ghost', {type: 'button', 'aria-label': 'Close', title: 'Close', onclick: close}, icon('x'))),
      input('ni-title', 'Title'),
      input('ni-why', 'Why it matters, what to do', {area: 4}),
      input('ni-desc', 'Description in markdown: goal, read first, out of scope', {area: 6}),
      h('div.ni-grid', {},
        row('Project', select('ni-project', 'Project', S.projects.map(p => [p.key, p.name]), m.project, v => { m.project = v; m.milestone = ''; hooks.render(); })),
        row('Milestone', select('ni-ms', 'Milestone', [['', 'No milestone']].concat(ms.map(x => [x.name, x.name])), m.milestone, v => { m.milestone = v; })),
        row('Priority', select('ni-pri', 'Priority', ['High', 'Medium', 'Low'].map(x => [x, x]), m.priority, v => { m.priority = v; }))),
      row('Done when (one check per line)', input('ni-checks', 'Each line becomes a check', {area: 3})),
      h('div.between', {}, h('label.small.t2.ni-open', {}, h('input', {type: 'checkbox', id: 'ni-open', checked: m.open, onchange: e => { m.open = e.target.checked; }}), 'Open it after creating'),
        h('div.row', {}, btn('Cancel', close, false, null, true), h('button.btn.main', {type: 'submit'}, icon('plus'), 'Create issue')))));
}
