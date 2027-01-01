import {h} from '../lib/dom.js';
import {store} from '../lib/store.js';
import {has, live, blocked, missing, unrefined} from '../lib/model.js';
import {display, tile, issueRow, chip} from '../ui/parts.js';

const VIEWS = {
  week: ['This week', 'Everything you planned for this week.', i => i.week && live(i)],
  running: ['Running now', 'What your agents are working on.', has('running')],
  next: ['Up next', 'Ready issues that nothing blocks.', i => i.status === 'ready' && !blocked(i)],
  refine: ['Needs refinement', 'Ready issues with no description or no "done when" checks. Agents skip them until you fill these in.', unrefined],
};

const LACKS = {description: 'No description', checks: 'No checks'};

export function v(name) {
  const view = VIEWS[name] || VIEWS.next, S = store.S, l = S.issues.filter(view[2]);
  return {body: [display(view[0], view[1]),
    l.length ? S.projects.map(p => {
      const x = l.filter(i => i.project === p.key);
      return x.length ? h('section.stack', {}, h('h2.h.row', {style: 'gap:8px'}, tile(p.key), p.name), h('div.rows', {}, x.map(i => issueRow(i, name === 'refine' ? missing(i).map(m => chip(LACKS[m], 'new')) : null)))) : null;
    }) : h('p.t2', {}, 'Nothing here right now.')]};
}
