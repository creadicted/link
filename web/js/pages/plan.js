import {h} from '../lib/dom.js';
import {store} from '../lib/store.js';
import {live, groups, progress} from '../lib/model.js';
import {display, tile, seg, rows} from '../ui/parts.js';

export function plan() {
  const S = store.S, goals = {}, week = S.issues.filter(i => i.week && live(i));
  S.projects.forEach(p => { const g = p.goal || 'No goal set'; (goals[g] = goals[g] || []).push(p); });
  return {body: [
    display('Plan', 'Your goals, and the projects that serve them.'),
    h('section.stack', {}, h('div.between', {}, h('h2.h', {}, 'This week'), week.length ? h('span.small.t3', {}, progress(week)) : null),
      week.length ? rows(week) : h('p.t2', {}, 'Open an issue and tick "This week" to plan it.')),
    Object.keys(goals).map(g => h('section.stack', {}, h('h2.h', {}, g), goals[g].map(p =>
      h('a.card.proj', {href: '#/p/' + p.key}, h('div.row', {style: 'gap:10px'}, tile(p.key), h('b.h', {}, p.name)),
        groups(p.key).map(x => h('div.stack', {style: 'gap:6px'}, h('div.between.small', {}, h('span', {}, x.m.name), h('span.t3', {}, progress(x.list))), seg(x.list)))))))]};
}
