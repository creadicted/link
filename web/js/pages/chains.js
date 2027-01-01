// Chains: who waits for whom. Issues are laid out in columns by how many issues
// come before them, with a curve from each blocker to the issue it blocks.
import {h, svg} from '../lib/dom.js';
import {of, get, plural, label, blocked} from '../lib/model.js';
import {st, empty} from '../ui/parts.js';

const W = 230, HH = 66, GX = 70, GY = 16;

export function chains(key) {
  const list = of(key), ids = new Set(list.map(i => i.id));
  const next = i => (i.blocks || []).filter(b => ids.has(b)), prev = i => (i.blockedBy || []).filter(b => ids.has(b));
  const linked = list.filter(i => next(i).length || prev(i).length);
  if (!linked.length) {
    return [empty('No chains yet.', 'Nothing in this project waits for anything else. Link issues with "Blocked by" on an issue page, or with a blocked by: line in a task file.')];
  }

  // Column = the longest run of issues before this one.
  const col = {};
  const depth = i => col[i.id] ?? (col[i.id] = 1 + Math.max(-1, ...prev(i).map(b => depth(get(b)))));
  linked.forEach(depth);
  const cols = [];
  linked.forEach(i => (cols[col[i.id]] = cols[col[i.id]] || []).push(i));

  // Order each column by the average place of its neighbours, to keep curves from crossing much.
  const row = {};
  cols.forEach(c => c.forEach((i, n) => { row[i.id] = n; }));
  for (let pass = 0; pass < 4; pass++) {
    cols.forEach((c, x) => {
      const mid = i => { const ns = (x ? prev(i) : next(i)).filter(b => row[b] !== undefined); return ns.length ? ns.reduce((a, b) => a + row[b], 0) / ns.length : row[i.id]; };
      c.sort((a, b) => mid(a) - mid(b) || a.num - b.num).forEach((i, n) => { row[i.id] = n; });
    });
  }
  const tall = Math.max(...cols.map(c => c.length));
  const X = i => col[i.id] * (W + GX), Y = i => row[i.id] * (HH + GY);
  const width = cols.length * (W + GX) - GX, height = tall * (HH + GY) - GY;

  // The longest chain, so you can see what decides the finish.
  const longest = {};
  const run = i => longest[i.id] ?? (longest[i.id] = 1 + Math.max(0, ...next(i).map(b => run(get(b)))));
  linked.forEach(run);
  const chainLen = Math.max(...linked.map(run));

  const nodes = new Map(), edges = [];
  linked.forEach(i => next(i).forEach(b => edges.push([i, get(b)])));

  // Hover or focus lights everything before and after an issue, and dims the rest.
  const walk = (i, step, seen) => { if (!seen.has(i.id)) { seen.add(i.id); step(i).forEach(b => walk(get(b), step, seen)); } return seen; };
  const light = i => {
    const on = i ? new Set([...walk(i, next, new Set()), ...walk(i, prev, new Set())]) : null;
    nodes.forEach((e, id) => e.classList.toggle('off', !!on && !on.has(id)));
    paths.forEach(([e, a, b]) => e.classList.toggle('off', !!on && !(on.has(a.id) && on.has(b.id))));
  };

  const paths = edges.map(([a, b]) => {
    const x1 = X(a) + W, y1 = Y(a) + HH / 2, x2 = X(b), y2 = Y(b) + HH / 2, k = Math.max(GX, (x2 - x1) / 2);
    return [svg('path', {class: 'edge' + (a.status === 'done' ? ' done' : ''), d: `M${x1} ${y1} C${x1 + k} ${y1} ${x2 - k} ${y2} ${x2} ${y2}`, fill: 'none'}), a, b];
  });

  linked.forEach(i => {
    const e = h('a.node' + (blocked(i) ? '.wait' : ''), {href: '#/i/' + i.id, style: `left:${X(i)}px;top:${Y(i)}px;width:${W}px;height:${HH}px`,
      onpointerenter: () => light(i), onpointerleave: () => light(null), onfocus: () => light(i), onblur: () => light(null)},
      h('span.row', {style: 'gap:8px;flex-wrap:nowrap'}, st(i), h('span.id.t3.small', {}, i.id), h('span.small.t3.grow.nl', {}, label(i))), h('b.title', {}, i.title));
    nodes.set(i.id, e);
  });

  const alone = list.length - linked.length;
  return [
    h('div.facts', {}, h('span.chip', {}, plural(linked.length, 'linked issue')), h('span.chip', {}, plural(edges.length, 'link')), h('span.chip', {}, 'Longest chain: ' + plural(chainLen, 'issue')),
      alone ? h('span.chip.t3', {}, plural(alone, 'issue') + ' with no links') : null),
    h('div.chain-wrap', {role: 'region', 'aria-label': 'Chains of issues that wait for each other', tabindex: '0'},
      h('div.chain', {style: `width:${width}px;height:${height}px`}, svg('svg', {class: 'edges', width, height, viewBox: `0 0 ${width} ${height}`, 'aria-hidden': 'true'}, paths.map(p => p[0])), [...nodes.values()])),
    h('p.small.t3', {}, 'Left to right: an issue waits for the ones on its left. Hover or focus one to see its whole chain.'),
  ];
}
