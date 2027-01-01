// Timeline: one bar per issue, from when work started to when it was finished.
// Only real dates are drawn. Issues without any sit in "Not scheduled".
import {h} from '../lib/dom.js';
import {groups, progress, has, plural} from '../lib/model.js';
import {st, rows, empty} from '../ui/parts.js';

const H = 36e5, DAY = 24 * H, STEPS = [H, 3 * H, 6 * H, 12 * H, DAY, 2 * DAY, 7 * DAY, 14 * DAY, 30 * DAY];

// span says when an issue's bar starts and ends, or null if it has no dates.
export function span(i, now) {
  if (['done', 'needs', 'running'].indexOf(i.status) < 0) return null;
  const from = i.startedAt || i.finishedAt;
  if (!from) return null;
  return {from, to: i.status === 'running' ? Math.max(now, from) : Math.max(i.finishedAt || from, from)};
}

// ticks picks round moments for the axis: whole days when the range is long, whole hours when short.
function ticks(min, max) {
  const step = STEPS.find(s => (max - min) / s <= 9) || STEPS[STEPS.length - 1], out = [];
  const d = new Date(min);
  if (step >= DAY) d.setHours(0, 0, 0, 0); else d.setMinutes(0, 0, 0);
  for (let t = d.getTime(); t <= max; t += step) {
    if (t < min) continue;
    const day = new Date(t), midnight = day.getHours() === 0 && day.getMinutes() === 0;
    out.push({at: t, label: step >= DAY || midnight ? day.toLocaleDateString([], {day: 'numeric', month: 'short'}) : day.toLocaleTimeString([], {hour: '2-digit', minute: '2-digit'})});
  }
  return out;
}

const fmt = ms => new Date(ms).toLocaleString([], {day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit'});

export function timeline(key) {
  const now = Date.now(), gs = groups(key);
  const scheduled = gs.map(g => ({g, list: g.list.filter(i => span(i, now))})).filter(x => x.list.length);
  const loose = gs.map(g => ({g, list: g.list.filter(i => !span(i, now) && i.status !== 'done')})).filter(x => x.list.length);
  const all = scheduled.flatMap(x => x.list.map(i => span(i, now)));
  if (!all.length) {
    return [empty('No dates yet.', 'Bars appear when an agent starts and finishes an issue. An imported task file can bring history with started: and finished: lines.')];
  }
  const lo = Math.min(...all.map(s => s.from)), hi = Math.max(now, ...all.map(s => s.to)), pad = Math.max((hi - lo) * .03, H / 2);
  const min = lo - pad, max = hi + pad, at = t => ((t - min) / (max - min)) * 100;
  const pos = (a, b) => 'left:' + at(a).toFixed(3) + '%;width:' + Math.max(at(b) - at(a), 0).toFixed(3) + '%';
  const ts = ticks(min, max);

  const grid = h('div.tl-grid', {},
    h('div.tl-axis', {}, h('span.tl-name'), h('div.tl-track', {}, ts.map(t => h('span.tl-tick.small.t3', {style: 'left:' + at(t.at).toFixed(3) + '%'}, t.label)))),
    scheduled.map(({g, list}) => {
      const sp = list.map(i => span(i, now)), from = Math.min(...sp.map(s => s.from)), to = Math.max(...sp.map(s => s.to));
      return h('section.tl-group', {},
        h('div.tl-row.tl-ms', {}, h('span.tl-name', {}, h('b.h', {}, g.m.name), h('span.small.t3', {}, progress(g.list))), h('div.tl-track', {}, h('i.tl-span', {style: pos(from, to)}))),
        list.map(i => {
          const s = span(i, now), cls = {done: 'd', needs: 'n', running: 'r'}[i.status];
          return h('a.tl-row', {href: '#/i/' + i.id, title: i.id + ': ' + fmt(s.from) + (s.to > s.from ? ' to ' + fmt(s.to) : '')},
            h('span.tl-name', {}, st(i), h('span.id.t3', {}, i.id), h('span.tl-title' + (i.status === 'done' ? '.t2' : ''), {}, i.title)),
            h('div.tl-track', {}, h('i.tl-bar.' + cls, {style: pos(s.from, s.to)})));
        }));
    }),
    // Lines over the whole chart: one per tick, and today.
    h('div.tl-lines', {'aria-hidden': 'true'}, h('div.tl-track', {},
      ts.map(t => h('i.tl-line', {style: 'left:' + at(t.at).toFixed(3) + '%'})), h('i.tl-now', {style: 'left:' + at(now).toFixed(3) + '%'}, h('span.small', {}, 'Now')))));

  return [
    h('div.tl-wrap', {role: 'region', 'aria-label': 'Timeline', tabindex: '0'}, grid),
    h('div.facts', {}, h('span.chip', {}, h('i.key.d'), 'Done'), h('span.chip', {}, h('i.key.n'), 'In review'), h('span.chip', {}, h('i.key.r'), 'Running')),
    loose.length ? h('section.stack', {}, h('h2.h', {}, 'Not scheduled'), h('p.small.t3', {}, 'No start or finish date yet. They get a bar once an agent works on them.'),
      loose.map(({g, list}) => h('div.stack', {style: 'gap:4px'}, h('div.between', {}, h('b.small.t2', {}, g.m.name), h('span.small.t3', {}, plural(list.length, 'issue'))), rows(list)))) : null,
  ];
}
