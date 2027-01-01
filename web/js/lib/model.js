// Questions about the data in /api/state. No DOM here.
import {store} from './store.js';

export const NAMES = {ready: 'Ready', running: 'Running', needs: 'Needs you', done: 'Done', inbox: 'Inbox', dropped: 'Dropped'};
const AGENT_TAGS = ['Started', 'Asked a question', 'Ready for review', 'Unblocked'];
const COLORS = ['teal', 'coral', 'violet', 'sky', 'amber', 'pink'];
const WORDS = ['No', 'One', 'Two', 'Three', 'Four', 'Five', 'Six', 'Seven', 'Eight', 'Nine'];

export const usd = n => '$' + n.toFixed(2);
export const sum = l => l.reduce((n, i) => n + (i.costUsd || 0), 0);
export const plural = (n, one, many) => n + ' ' + (n === 1 ? one : many || one + 's');
export const word = n => n < WORDS.length ? WORDS[n] : String(n);

export const blocked = i => i.status === 'ready' && (i.openBlockers || []).length > 0;
// What a ready, unblocked issue still lacks before an agent can start it: same rule as next.go.
export function missing(i) {
  if (i.status !== 'ready' || blocked(i)) return [];
  return [!(i.why || '').trim() && !(i.description || '').trim() && 'description', !(i.checks || []).length && 'checks'].filter(Boolean);
}
export const unrefined = i => missing(i).length > 0;
export const live = i => i.status !== 'inbox' && i.status !== 'dropped';
export const has = st => i => i.status === st;
export const get = id => store.S.issues.find(i => i.id === id);
export const proj = key => store.S.projects.find(p => p.key === key);
export const of = key => store.S.issues.filter(i => i.project === key && live(i));
export const fresh = i => i.changedAt > store.S.meta.seen && AGENT_TAGS.indexOf(i.changed) >= 0;

// Each project gets one of six colours, in creation order.
export function colorOf(key) {
  const n = store.S.projects.findIndex(p => p.key === key);
  return n < 0 ? '' : COLORS[n % COLORS.length];
}
export const colorOfName = name => { const p = store.S.projects.find(p => p.name === name); return p ? colorOf(p.key) : ''; };

export const checks = i => i.checks || [];
export const passed = i => checks(i).filter(c => c.done).length;
export const pct = i => checks(i).length ? Math.round(100 * passed(i) / checks(i).length) : 0;
export const passes = i => checks(i).length ? passed(i) + ' of ' + plural(checks(i).length, 'check') : 'no checks yet';
export const level = i => ({High: 3, Medium: 2, Low: 1})[i.priority] || 2;

// What an issue is doing, in words.
export function label(i) {
  if (blocked(i)) return 'Blocked by ' + i.openBlockers.join(', ');
  if (i.status === 'needs') return i.askKind === 'review' ? 'Ready for review' : 'Asked a question';
  if (i.status === 'running') return passes(i).replace('no checks yet', 'Running');
  if (i.status === 'ready') return i.changed === 'Answered' || i.changed === 'Changes asked' ? 'Ready with your answer' : 'Ready';
  if (i.status === 'done') return '';
  return NAMES[i.status];
}
export const stClass = i => blocked(i) ? 'block' : ({needs: 'need', running: 'run', done: 'done'})[i.status] || '';

export function when(ms) {
  const d = new Date(ms), t = new Date(), hm = d.toLocaleTimeString([], {hour: '2-digit', minute: '2-digit'});
  if (d.toDateString() === t.toDateString()) return hm;
  return d.toLocaleDateString([], {day: 'numeric', month: 'short'}) + ', ' + hm;
}

// How many live, unfinished issues wait on this one.
export const waits = i => (i.blocks || []).filter(b => { const o = get(b); return o && o.status !== 'done' && live(o); }).length;

// Asks, with the one that frees the most issues first.
export const asks = () => store.S.issues.filter(has('needs')).sort((a, b) => waits(b) - waits(a));

// The issue to start next: planned for this week first, then by priority.
export function nextUp(list) {
  const ready = list.filter(i => i.status === 'ready' && !blocked(i));
  return ready.map((i, n) => [i, n]).sort((a, b) => (b[0].week - a[0].week) || (level(b[0]) - level(a[0])) || (a[1] - b[1]))[0]?.[0] || null;
}

export const milestoneByCode = code => store.S.milestones.find(m => m.code === code);
export const milestones = key => store.S.milestones.filter(m => m.project === key);
export function groups(key) {
  const l = of(key), out = milestones(key).map(m => ({m, list: l.filter(i => i.milestoneId === m.id)}));
  const rest = l.filter(i => !i.milestoneId);
  if (rest.length || !out.length) out.push({m: {id: 0, name: 'No milestone', goal: '', due: ''}, list: rest});
  return out;
}
export const filterOf = key => store.filter[key] || {};
export const filtered = key => !!Object.values(filterOf(key)).some(Boolean);
export function applyFilter(list, key) {
  const f = filterOf(key);
  return list.filter(i => (!f.status || i.status === f.status) && (!f.pri || i.priority === f.pri) && (!f.ms || String(i.milestoneId || 0) === f.ms));
}
export const progress =l => l.length ? l.filter(has('done')).length + ' of ' + l.length + ' done' : 'No issues yet';

export const tests = i => i.tests || [];
export const steps = i => i.steps || [];
export const testsPassed = i => tests(i).filter(t => t.passed).length;
export const stepsDone = i => steps(i).filter(s => s.done).length;
