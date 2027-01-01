import {h} from '../lib/dom.js';
import {store} from '../lib/store.js';
import {copy} from '../lib/api.js';
import {when} from '../lib/model.js';
import {display, btn} from '../ui/parts.js';

export function setup() {
  const meta = store.S.meta, o = location.origin.replace('localhost', '127.0.0.1');
  const at = (k, no) => meta[k] ? 'Last heard from ' + when(meta[k]) : no;
  const step = (n, title, ok, no, text, code) => h('section.card.step', {}, h('div.between', {}, h('h2.h', {}, n + '. ' + title), h('span.small' + (meta[ok] ? '' : '.t3'), {}, at(ok, no))),
    h('p.t2.long-text', {}, text), h('pre.code', {}, code), h('div.row', {}, btn('Copy', () => copy(code, 'Copied.'), false, 'copy')));
  return {body: [display('Connect agent', 'Two files on this computer. Nothing changes in your repositories.'),
    step(1, 'Give Claude Code the Link tools', 'mcp', 'Not connected yet', 'Add this to ~/.jetbrains/mcp/mcp.json (on Windows C:\\Users\\you\\.jetbrains\\mcp\\mcp.json). In JetBrains Air, check that link is on under AI, Air, MCP Servers. It applies to the next session.', JSON.stringify({mcpServers: {link: {url: o + '/mcp'}}}, null, 2)),
    step(2, 'Report cost', 'cost', 'No cost received yet', 'Merge this into ~/.claude/settings.json. The variables make Claude Code send its token use and estimated price to Link, without your prompts. The hook tells Link which session works on which issue.',
      JSON.stringify({env: {CLAUDE_CODE_ENABLE_TELEMETRY: '1', OTEL_LOGS_EXPORTER: 'otlp', OTEL_EXPORTER_OTLP_PROTOCOL: 'http/json', OTEL_EXPORTER_OTLP_ENDPOINT: o}, hooks: {PostToolUse: [{matcher: 'mcp__.*start_issue', hooks: [{type: 'http', url: o + '/hook', timeout: 5}]}]}}, null, 2)),
    h('p.small.t3', {}, 'Session hook: ' + at('hook', 'nothing received yet') + '.')]};
}
