// A small markdown renderer for issue descriptions. It builds elements with h(), so text is never HTML
// and the strict CSP holds. Supports headings, paragraphs, bullet and numbered lists, task boxes,
// code fences, inline code, bold, italic and links. Links go only to http(s) and #/ pages.
import {h} from './dom.js';

// parse turns text into blocks: {t: 'h', n, text} {t: 'p', text} {t: 'ul'|'ol', items: [{text, box}]} {t: 'code', text}
export function parse(src) {
  const out = [], lines = String(src || '').replace(/\r\n?/g, '\n').split('\n');
  let para = [], list = null, fence = null;
  const flush = () => { if (para.length) out.push({t: 'p', text: para.join(' ')}); para = []; list = null; };
  for (const line of lines) {
    if (fence) {
      if (/^\s*```/.test(line)) { out.push({t: 'code', text: fence.join('\n')}); fence = null; } else fence.push(line);
      continue;
    }
    let m;
    if (/^\s*```/.test(line)) { flush(); fence = []; }
    else if (!line.trim()) flush();
    else if ((m = /^(#{1,6})\s+(.*?)\s*#*$/.exec(line))) { flush(); out.push({t: 'h', n: m[1].length, text: m[2]}); }
    else if ((m = /^\s*([-*+]|\d+[.)])\s+(?:\[([ xX])\]\s+)?(.*)$/.exec(line))) {
      const kind = /\d/.test(m[1]) ? 'ol' : 'ul';
      if (para.length) flush();
      if (!list || list.t !== kind) { list = {t: kind, items: []}; out.push(list); }
      list.items.push({text: m[3], box: m[2] === undefined ? null : m[2] !== ' '});
    } else if (list && /^\s+\S/.test(line)) list.items[list.items.length - 1].text += ' ' + line.trim(); // wrapped item
    else { list = null; para.push(line.trim()); }
  }
  if (fence) out.push({t: 'code', text: fence.join('\n')});
  flush();
  return out;
}

const safe = u => /^(https?:\/\/|#\/)/i.test(u);
const INLINE = () => /`([^`]+)`|\*\*([^*]+)\*\*|(?<![\w*])\*([^*\s][^*]*)\*(?!\w)|\[([^\]]+)\]\(([^)\s]+)\)/g; // a new one per call: nested calls must not share lastIndex

// inline turns one line of text into a list of nodes and strings.
export function inline(text) {
  const out = [];
  let at = 0, m;
  const re = INLINE();
  while ((m = re.exec(text))) {
    if (m.index > at) out.push(text.slice(at, m.index));
    if (m[1] !== undefined) out.push(h('code', {}, m[1]));
    else if (m[2] !== undefined) out.push(h('strong', {}, inline(m[2])));
    else if (m[3] !== undefined) out.push(h('em', {}, inline(m[3])));
    else if (safe(m[5])) out.push(h('a', {href: m[5], target: m[5][0] === '#' ? null : '_blank', rel: 'noopener noreferrer'}, m[4]));
    else out.push(h('code', {title: 'Not a link you can open here'}, m[4])); // a file path or other scheme stays text
    at = m.index + m[0].length;
  }
  if (at < text.length) out.push(text.slice(at));
  return out;
}

export function markdown(src) {
  return h('div.md', {}, parse(src).map(b => {
    if (b.t === 'h') return h('h' + Math.min(b.n + 1, 6) + '.md-h', {}, inline(b.text));
    if (b.t === 'code') return h('pre.code', {}, b.text);
    if (b.t === 'p') return h('p', {}, inline(b.text));
    return h(b.t + '.md-list', {}, b.items.map(it => h('li' + (it.box === null ? '' : '.md-task'),
      {}, it.box === null ? null : h('input', {type: 'checkbox', checked: it.box, disabled: true, 'aria-label': it.box ? 'Done' : 'Not done'}), h('span', {}, inline(it.text)))));
  }));
}
