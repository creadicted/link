// All state of the page lives here, outside the DOM, so a live update that
// rebuilds the page never eats a half-typed answer.
export const store = {
  S: null,         // /api/state
  D: null,         // the open issue, with its log
  md: '',          // tasks.md of the open project
  drafts: {},      // text typed into fields, by field id
  pick: {},        // selected milestone, by project key
  reveal: {},      // answer fields opened inside a card, by field id
  editing: '',     // which edit form is open
  adding: '',      // which add row is open
  focus: '',       // field to focus after the next render
  heroNow: '',     // id of the bright card in this render
  heroSeen: '',    // id of the bright card in the last render
};

// Filled in by app.js. Components call these without importing the app.
export const hooks = {render() {}, refresh() { return Promise.resolve(); }};
