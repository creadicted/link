import {store, hooks} from './store.js';

let timer;
export function say(t) {
  const e = document.getElementById('toast');
  e.textContent = t;
  clearTimeout(timer);
  timer = setTimeout(() => { e.textContent = ''; }, 6000);
}

// call sends one change to the API, then refreshes. done is a message or a callback.
export function call(method, path, body, done) {
  return fetch('/api/' + path, {method, headers: {'Content-Type': 'application/json'}, body: JSON.stringify(body || {})})
    .then(r => r.json())
    .then(j => {
      if (j.error) { say(j.error); return; }
      if (typeof done === 'string') say(done);
      return hooks.refresh().then(() => { if (typeof done === 'function') done(j); });
    })
    .catch(() => say('Link is not running. Start it again and reload this page.'));
}

export function copy(text, msg) {
  navigator.clipboard.writeText(text).then(() => say(msg), () => say('Copying was blocked. Select the text instead.'));
}

// Drafts: text typed into a field is kept here until it is sent.
export const take = key => { const v = (store.drafts[key] || '').trim(); delete store.drafts[key]; return v; };
export const peek = key => (store.drafts[key] || '').trim();
