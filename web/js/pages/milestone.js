import {h, icon} from '../lib/dom.js';
import {store} from '../lib/store.js';
import {call, say} from '../lib/api.js';
import {NAMES, has, of, proj, milestoneByCode, sum, usd, plural, progress} from '../lib/model.js';
import {display, doneFold, seg, chip, ghost, addRow, rows, edit, toggleEdit, crumbProject, empty} from '../ui/parts.js';

// milestoneForm: the edit form of one milestone, with Delete. Shared by the Overview and the milestone page.
export function milestoneForm(m, afterDelete) {
  return edit('m' + m.id, 'milestones/' + m.id, [['name', 'Name'], ['due', 'Date, such as 30 January'], ['goal', 'What is true when it is reached']], m, () => {
    if (!confirm('Delete the milestone ' + m.name + '? Its issues stay, without a milestone.')) return;
    store.editing = '';
    call('DELETE', 'milestones/' + m.id, {}, 'Milestone deleted.');
    if (afterDelete) afterDelete();
  });
}

// mlink: the milestone name as a link to its page. Plain text when it has none ("No milestone").
export const mlink = m => m.code ? h('a.mlink', {href: '#/m/' + m.code}, m.name) : m.name;

// Milestone page: one milestone with its progress, cost and every issue in it, grouped by status.
export function m(code) {
  const ms = milestoneByCode(code);
  if (!ms) return {body: [empty('This milestone does not exist.', 'It may have been deleted. Pick one from a project Overview.')]};
  const key = ms.project, l = of(key).filter(i => i.milestoneId === ms.id).filter(i => i.status !== 'inbox' && i.status !== 'dropped');
  const secs = ['needs', 'running', 'ready', 'done'].map(s => [s, l.filter(has(s))]).filter(x => x[1].length);
  const add = addRow('is-' + ms.code, 'Add issue', 'New issue', t => call('POST', 'issues', {project: key, title: t, milestone: ms.name}, j => say(j.id + ' is ready.')));
  return {
    top: h('div.top', {}, crumbProject(key), h('span.id.t3', {}, ms.code)),
    body: [
      h('header.stack.t', {}, display(ms.name, ms.goal),
        h('div.facts.loose', {}, chip(ms.code, 'num', 'milestone'), ms.due ? chip(ms.due, '', 'calendar') : null, chip(progress(l), '', 'list-checks'),
          sum(l) ? chip(usd(sum(l)), 'num', 'coins') : null, ghost('Edit milestone', 'pencil', () => toggleEdit('m' + ms.id))),
        seg(l)),
      store.editing === 'm' + ms.id ? milestoneForm(ms, () => { location.hash = '#/p/' + key; }) : null,
      secs.length ? secs.map(([s, c]) => h('section.stack', {}, h('div.between', {}, h('h2.h', {}, NAMES[s]), h('span.small.t3.num', {}, c.length)),
        s === 'done' ? doneFold('m-' + ms.code, c) : rows(c))) : [h('p.t2', {}, 'No issue in this milestone yet.')],
      h('div.rows', {}, add)]};
}
