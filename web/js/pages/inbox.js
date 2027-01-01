import {h, icon} from '../lib/dom.js';
import {store} from '../lib/store.js';
import {call} from '../lib/api.js';
import {has, proj, plural} from '../lib/model.js';
import {display, btn, tile, composer, go} from '../ui/parts.js';

export function inbox() {
  const l = store.S.issues.filter(has('inbox'));
  return {body: [
    display(l.length ? plural(l.length, 'issue') + ' to sort.' : 'Inbox is clear.', 'Work your agents find waits here until you accept it.'),
    store.S.projects.length ? composer() : null,
    l.length ? h('div.asks', {}, l.map(i => h('article.card.ask', {},
      h('div.kind', {}, icon('sparkles'), i.source || 'Proposed', tile(i.project), h('span.t3', {}, proj(i.project).name)),
      h('h3', {}, i.title), i.why ? h('p.small.t2', {}, i.why) : null,
      (i.checks || []).length ? h('p.small.t3', {}, 'Done when: ' + i.checks.map(c => c.text).join('; ')) : null,
      h('div.act', {}, btn('Accept as ready', () => call('POST', 'issues/' + i.id + '/accept', {}, i.id + ' is ready.'), true),
        btn('Drop', () => call('POST', 'issues/' + i.id + '/drop', {}, 'Dropped. Agents will not propose it again.')), go('Open', '#/i/' + i.id))))) : null]};
}
