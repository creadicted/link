import {h, icon} from '../lib/dom.js';
import {store, hooks} from '../lib/store.js';
import {call, say, peek} from '../lib/api.js';
import {has, of, blocked, sum, usd, plural, progress} from '../lib/model.js';
import {display, btn, tile, seg, chip, input} from '../ui/parts.js';

function addForm() {
  const d = store.drafts;
  return h('section.card.form', {}, h('h2.h', {}, 'Add an application'),
    h('div.row', {}, h('span.grow', {}, input('np-name', 'Name')), h('span.grow', {}, input('np-key', 'Short key, such as PAN'))),
    input('np-desc', 'What it does, in one sentence'), input('np-repo', 'Repository (optional)'),
    input('np-md', 'Paste an existing tasks.md (optional). Headings become milestones, checkboxes become issues.', {area: 5}),
    h('div.row', {}, btn('Add application', () => {
      const key = peek('np-key').toUpperCase();
      call('POST', 'import', {name: peek('np-name'), key, desc: peek('np-desc'), repo: peek('np-repo'), text: d['np-md'] || ''}, j => {
        ['name', 'key', 'desc', 'repo', 'md'].forEach(k => delete d['np-' + k]);
        store.adding = '';
        location.hash = '#/p/' + key;
        say('Added with ' + plural(j.issues, 'issue') + ' and ' + plural(j.milestones, 'milestone') + '.');
      });
    }, true), btn('Cancel', () => { store.adding = ''; hooks.render(); })));
}

export function projects() {
  const S = store.S, adding = store.adding === 'np' || !S.projects.length;
  return {body: [
    display('Projects', S.projects.length ? 'One for each application you are building.' : 'Add your first application to begin.'),
    S.projects.length ? h('div.projs', {}, S.projects.map(p => {
      const l = of(p.key), n = l.filter(has('needs')).length, open = l.filter(i => i.status !== 'done').length;
      return h('a.card.proj', {href: '#/p/' + p.key}, h('div.row', {style: 'gap:12px'}, tile(p.key, true), h('span.grow', {}, h('h3.h', {}, p.name), h('span.small.t3', {}, p.desc))),
        seg(l), h('div.between.small.t2', {}, h('span', {}, progress(l)), sum(l) ? h('span.num.t3', {}, usd(sum(l))) : null),
        h('div.facts', {}, n ? chip(plural(n, 'needs', 'need') + ' you', 'hot') : null, chip(plural(open, 'open issue')), l.some(blocked) ? chip(l.filter(blocked).length + ' blocked') : null));
    }), adding ? null : h('button.add.mile', {type: 'button', onclick: () => { store.adding = 'np'; store.focus = 'np-name'; hooks.render(); }}, icon('plus'), 'Add application')) : null,
    adding ? addForm() : null,
    h('section.stack.phone-only', {}, h('h2.h', {}, 'More'),
      h('div.rows', {}, [['#/v/week', 'calendar', 'This week'], ['#/v/running', 'zap', 'Running now'], ['#/v/next', 'list-checks', 'Up next'], ['#/v/refine', 'pencil', 'Needs refinement'], ['#/setup', 'plug', 'Connect agent']].map(x => h('a', {href: x[0]}, icon(x[1]), h('span.grow', {}, x[2])))))]};
}
