// The bright card, and the dark cards for the other asks.
//   lime  (.hero)       an issue needs you: the question and the answer buttons
//   sky   (.hero.next)  nothing needs you: the next ready issue
import {h, svg, icon} from '../lib/dom.js';
import {store, hooks} from '../lib/store.js';
import {call, say, copy, take, peek} from '../lib/api.js';
import {proj, waits, plural} from '../lib/model.js';
import {btn, go, input, tile, reviewMeta} from './parts.js';

export function finish(i) {
  call('POST', 'issues/' + i.id + '/done', {}, j => {
    const f = j.freed || [];
    say(i.id + ' is done.' + (f.length ? ' ' + f.join(' and ') + (f.length > 1 ? ' are' : ' is') + ' no longer blocked.' : ''));
  });
}

// dial: the large ring behind the card. One dark segment for each check that passed,
// a thin outline for the rest, and a plain full ring when there are no checks.
function dial(i) {
  const list = i.checks || [], n = list.length, d = list.filter(c => c.done).length, C = 2 * Math.PI * 39, gap = 4;
  const ring = (w, dash, off) => svg('circle', {cx: 50, cy: 50, r: 39, fill: 'none', stroke: 'currentColor', 'stroke-width': w,
    'stroke-dasharray': dash, 'stroke-dashoffset': off, transform: 'rotate(-90 50 50)'});
  const s = svg('svg', {class: 'dial', viewBox: '0 0 100 100', 'aria-hidden': 'true'});
  if (!n) { s.append(ring(20, 'none', 0)); return s; }
  const len = C / n - gap;
  for (let k = 0; k < d; k++) s.append(ring(20, len + ' ' + (C - len), -k * (C / n)));
  if (d < n) s.append(ring(2, 'none', 0));
  return s;
}

// answers: the buttons, and the text field that "Ask for changes" and "Write my own answer" reveal.
function answers(i, card) {
  const key = 'answer-' + i.id, review = i.askKind === 'review', options = i.askOptions || [];
  const send = t => { delete store.drafts[key]; delete store.reveal[key]; call('POST', 'issues/' + i.id + '/answer', {text: t}, i.id + ' is ready again with your answer.'); };
  const open = !!store.reveal[key] || (!review && !options.length);
  const show = () => { store.reveal[key] = true; store.focus = key; hooks.render(); };
  const buttons = review
    ? [btn('Approve', () => finish(i), true), open ? null : btn('Ask for changes', show, false, null, card)]
    : [options.map((o, n) => btn(o, () => send(o), n === 0)), open || !options.length ? null : btn('Write my own answer', show, false, null, card)];
  const field = open ? h('form.reply', {onsubmit: e => { e.preventDefault(); if (peek(key)) send(take(key)); }},
    input(key, review ? 'Say what to change' : 'Write your own answer', {keys: e => { if (e.key === 'Escape' && (review || options.length)) { delete store.reveal[key]; hooks.render(); } }}),
    h('button.btn.main', {type: 'submit'}, 'Send')) : null;
  return {buttons, field};
}

const KIND = i => i.askKind === 'review' ? ['Review', 'git-pull-request-arrow'] : ['Decision', 'message-circle-question-mark'];

// hero: kind is 'ask' or 'next'. onIssue hides "Open issue" on the issue's own page.
export function hero(i, kind, onIssue) {
  const key = kind + ':' + i.id, enter = store.heroSeen !== key;
  store.heroNow = key;
  const p = proj(i.project);
  if (kind === 'ask') {
    const a = answers(i), k = KIND(i), more = waits(i);
    return h('article.hero' + (enter ? '.enter' : ''), {'aria-label': 'Needs you'}, dial(i),
      h('div.who', {}, icon(k[1]), h('span', {}, k[0]), onIssue ? (more ? h('span', {}, 'Frees ' + plural(more, 'issue')) : null) : [h('span', {}, p.name), h('span.id', {}, i.id)]),
      h('h2' + (i.ask.length > 70 ? '.long' : ''), {}, i.ask), i.askContext ? h('p', {}, i.askContext) : null, reviewMeta(i),
      h('div.act', {}, a.buttons), a.field);
  }
  return h('article.hero.next' + (enter ? '.enter' : ''), {'aria-label': 'Next up'}, dial(i),
    h('div.who', {}, icon('play'), h('span', {}, 'Next up'), i.milestone ? h('span', {}, i.milestone) : null, h('span.id', {}, i.id)),
    h('h2' + (i.title.length > 70 ? '.long' : ''), {}, i.title),
    h('p', {}, 'Nothing blocks this issue. Paste the prompt into Claude Code to start it.'),
    h('div.act', {}, btn('Copy prompt', () => copy('Use the link tools to work on ' + i.id + '. Call start_issue first and follow the instructions of the link server.', 'Copied. Paste it into a new Claude Code session.'), true, 'copy'), onIssue ? null : go('Open issue', '#/i/' + i.id)));
}

// askCard: a dark card for an ask that is not the first one.
export function askCard(i) {
  const a = answers(i, true), k = KIND(i);
  return h('article.card.ask', {}, h('div.kind', {}, icon(k[1]), k[0], tile(i.project), h('a.id.t3', {href: '#/i/' + i.id}, i.id)),
    h('h3', {}, i.ask), i.askContext ? h('p.small.t2', {}, i.askContext) : null, reviewMeta(i),
    h('div.act', {}, a.buttons), a.field);
}
