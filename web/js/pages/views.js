import {h} from '../lib/dom.js';
import {store} from '../lib/store.js';
import {has, live, blocked} from '../lib/model.js';
import {display, tile, rows} from '../ui/parts.js';

const VIEWS = {
  week: ['This week', 'Everything you planned for this week.', i => i.week && live(i)],
  running: ['Running now', 'What your agents are working on.', has('running')],
  next: ['Up next', 'Ready issues that nothing blocks.', i => i.status === 'ready' && !blocked(i)],
};

export function v(name) {
  const view = VIEWS[name] || VIEWS.next, S = store.S, l = S.issues.filter(view[2]);
  return {body: [display(view[0], view[1]),
    l.length ? S.projects.map(p => {
      const x = l.filter(i => i.project === p.key);
      return x.length ? h('section.stack', {}, h('h2.h.row', {style: 'gap:8px'}, tile(p.key), p.name), rows(x)) : null;
    }) : h('p.t2', {}, 'Nothing here right now.')]};
}
