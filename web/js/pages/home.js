import {h} from '../lib/dom.js';
import {store} from '../lib/store.js';
import {call} from '../lib/api.js';
import {has, live, asks, waits, word, plural, when, nextUp, usd, passes, colorOfName} from '../lib/model.js';
import {display, btn, tile, liveBar, composer, timeline, empty} from '../ui/parts.js';
import {hero, askCard} from '../ui/hero.js';

function running() {
  const list = store.S.issues.filter(has('running'));
  if (!list.length) return null;
  return h('section.stack', {}, h('h2.h', {}, 'Running now'), list.map(i =>
    h('a.card.job', {href: '#/i/' + i.id}, h('div.kind', {}, tile(i.project), h('span.id', {}, i.id)), h('b.h', {}, i.title), liveBar(i), h('span.small.t3', {}, i.agent + ', ' + passes(i)))));
}

function cost() {
  const S = store.S, total = S.month.reduce((n, c) => n + c.usd, 0);
  if (!S.month.length || !total) return null;
  const month = new Date().toLocaleString([], {month: 'long'});
  return h('section.stack', {}, h('h2.h', {}, 'Agent cost in ' + month), h('p.money.num', {}, usd(total)),
    h('div.split', {'aria-hidden': 'true'}, S.month.map(c => h('i.' + colorOfName(c.name), {style: 'flex:' + c.usd}))),
    h('dl.small.legend', {}, S.month.map(c => h('div', {}, h('dt.t2', {}, h('span.dotc.' + colorOfName(c.name)), c.name || 'Not linked to an issue'), h('dd.num', {}, usd(c.usd))))),
    h('p.small.t3', {}, 'Estimated from tokens used. Your Azure bill has the final amount.'));
}

export function home() {
  const S = store.S, needs = asks(), top = needs[0], changed = S.issues.filter(i => i.changedAt > S.meta.seen).length;
  const next = top ? null : nextUp(S.issues.filter(live));
  const first = needs.length ? word(needs.length) + ' ' + (needs.length === 1 ? 'thing needs' : 'things need') + ' you.' : 'Nothing needs you.';
  const second = top && waits(top) ? 'The first one frees ' + word(waits(top)).toLowerCase() + ' ' + (waits(top) === 1 ? 'issue' : 'issues') + '.'
    : S.recent.length ? plural(changed, 'issue') + ' changed since ' + when(S.meta.seen) + '.' : 'You are caught up.';
  if (!S.issues.length) return {body: [empty('Nothing here yet.', 'Add an application, and its issues show up here.', btn('Add an application', () => { location.hash = '#/projects'; }, true))]};

  const side = [running(), cost()].filter(Boolean), recent = S.recent.filter(r => !/^Test passes/.test(r.text)); // passing tests are on the issue, not in the feed
  return {body: [
    h('header.head', {}, display(first, second), S.recent.length ? btn('Mark all as seen', () => call('POST', 'seen'), false, 'check') : null),
    h('div.two', {},
      h('div.stack.w', {},
        top || next ? h('div.stack', {}, hero(top || next, top ? 'ask' : 'next'), needs.length > 1 ? h('div.asks', {}, needs.slice(1).map(askCard)) : null) : null,
        S.projects.length ? composer() : null,
        recent.length ? h('section.stack', {}, h('h2.h', {}, 'Since ' + when(S.meta.seen)), timeline(recent.slice(0, 8), true)) : null),
      side.length ? h('aside.stack.w', {}, side) : null)]};
}
