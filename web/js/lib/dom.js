// h builds an element. Text always goes in as text, never as HTML.
// h('a.btn.main', {href: '#/x', onclick: fn}, 'Label', childElement, [more, children])
const SVG = 'http://www.w3.org/2000/svg';

export function h(tag, a) {
  const parts = tag.split('.'), e = document.createElement(parts[0] || 'div');
  if (parts.length > 1) e.className = parts.slice(1).join(' ');
  for (const k in a || {}) {
    const v = a[k];
    if (v === undefined || v === null || v === false) continue;
    if (k.slice(0, 2) === 'on') e.addEventListener(k.slice(2), v);
    else if (k === 'value' || k === 'checked') e[k] = v;
    else if (k === 'style') e.style.cssText = v; // set through the CSSOM, which the strict CSP allows
    else e.setAttribute(k, v === true ? '' : v);
  }
  (function add(list) {
    list.forEach(c => {
      if (Array.isArray(c)) add(c);
      else if (c !== null && c !== undefined && c !== false && c !== '') e.append(c);
    });
  })([].slice.call(arguments, 2));
  return e;
}

// svg builds an SVG element. createElement cannot, so this uses the SVG namespace.
export function svg(tag, attrs, ...kids) {
  const e = document.createElementNS(SVG, tag);
  for (const k in attrs || {}) e.setAttribute(k, attrs[k]);
  kids.flat(9).forEach(c => c && e.append(c));
  return e;
}

// icon draws one symbol from the sprite in index.html.
export function icon(name, cls) {
  return svg('svg', {class: 'i' + (cls ? ' ' + cls : ''), 'aria-hidden': 'true'}, svg('use', {href: '#i-' + name}));
}
