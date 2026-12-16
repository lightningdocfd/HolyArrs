// @ts-nocheck
// Finds English typed straight into a page or a component instead of the language files: text between tags, words in
// labels (aria-label, title, placeholder ...), the words of label-like fields and toasts in scripts. serverWords() lines
// and names are left alone.
// Run: node scripts/page-words.mjs  lists what it finds and fails when there is any (the i18n tests run it).
// A word that reads the same in every language (a product, a file type) goes in `names` below.
import { readdirSync, readFileSync } from 'node:fs';
import { join, relative, sep } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { parse } from 'svelte/compiler';
import ts from 'typescript';

const src = fileURLToPath(new URL('../src/', import.meta.url));

// Attributes and component properties a person reads.
const read = new Set(['aria-label', 'aria-valuetext', 'aria-description', 'aria-roledescription', 'title', 'placeholder', 'label', 'alt', 'description', 'hint', 'text', 'message', 'subtitle', 'heading', 'note', 'caption', 'tooltip', 'empty', 'confirm', 'confirmLabel', 'body', 'why', 'word']);
const names = new Set(['HolyArrs', 'Plex', 'Jellyfin', 'Emby', 'Silo', 'Kodi', 'Navidrome / Subsonic', 'Discord', 'Telegram', 'Gotify', 'Pushover', 'ntfy', 'Lingarr', 'MusicBrainz', 'Prowlarr', 'Jackett', 'Soulseek', 'CoderLuii',
	'Docker', 'Go', 'SQLite', 'Torrent', 'Usenet', 'RSS', 'IRC', '#announce', 'HTTP', 'HTTPS', 'HTTP / HTTPS', 'SOCKS5', 'UTC', 'GB', 'KB/s', 'px', 'http', 'https', 'Geist', 'Anton', 'Chakra Petch', 'VT323', 'Serif', 'Aa', 'openapi.json',
	// Example values in empty boxes and on sample cards, typed the same way in every language.
	'XXXX-XXXX-XXXX-XXXX-XXXX-XXXX', 'admins=admin, family=member', 'groups', 'holyarrs', 'holyarrs-alerts', 'NLSubs', 'HOLYARRS', '*.example.com, 10.0.0.0/8', 'fr, en', 'fr', 'uk', 'it', 'srt', 'Season 01', '.hi (Movie.en.hi.srt)', '.cc (Movie.en.cc.srt)', '.sdh (Movie.en.sdh.srt)', 'ABCDEFGHIJKLM abcdefghijklm 0123456789',
	// The maker's name and how HolyArrs is said (health/WhyNote.svelte).
	'Luis', '/ˈhoʊ·li·ɑːrz/', 'holy" + "arrs']);
// Never in a release build: the parts gallery, the plugin page's preview bar, sample alerts, and samples behind ?releases=demo.
const skipped = ['routes/dev/', 'lib/plugins/DesignBar.svelte', 'lib/plugins/scenarios.svelte.ts', 'routes/(frame)/ToastList.svelte'];
const samples = /^\s*(?:mk\(|\{ version: ')/;
// Words a page looks up by, not shown: a download's problem (downloads/problem.ts PROBLEM_KEY) and an old page address's answer.
const codes = new Set(['waiting for files', 'missing articles', 'repair needed', 'import blocked', 'tracker error', 'no tracker reply', 'downloader stopped', 'no full copy', 'no peers', 'tracker warning', 'Not Found', 'When']);

const fields = new RegExp(`\\b(?:${[...read].filter((r) => /^\w+$/.test(r)).join('|')})\\b['"]?\\s*:|\\btoasts\\.`);

const plain = (s) => s.replace(/&\w+;|&#\d+;/g, ' ').replace(/\s+/g, ' ').trim();
/** Whether a text holds a word to translate: two letters in a row that are not only names. */
export function hasWords(text) {
	let s = plain(text);
	if (names.has(s) || codes.has(s)) return false;
	// A message key, a path, a link, an address or a drawing.
	if (/^[\w-]+(\.[\w-]+)+$/.test(s) || /^\S*[/:@_*\\]\S*$/.test(s) || /^\S+@\S+, \S+@\S+$/.test(s) || /^M[\d.]/.test(s)) return false;
	s = s.replace(/^[^\p{L}\d]+|[^\p{L}\d]+$/gu, '');
	return /\p{L}{2,}/u.test(s) && !names.has(s);
}

// In code a lower-case single word is a value ('wide', 'round'), not something to read.
const saying = (s) => /^\W*\p{Lu}/u.test(s) || /\p{L}{2,} \p{L}{2,}/u.test(s);

// The strings an expression can put on the page: both sides of a choice, joined parts, but not what is compared or passed on.
function shown(node, out) {
	if (!node) return;
	switch (node.type) {
		case 'Literal': if (typeof node.value === 'string') out.push([node.value, node.start]); break;
		case 'TemplateLiteral': out.push([node.quasis.map((q) => q.value.cooked).join(' '), node.start]); node.expressions.forEach((e) => shown(e, out)); break;
		case 'ConditionalExpression': shown(node.consequent, out); shown(node.alternate, out); break;
		case 'LogicalExpression': shown(node.right, out); if (node.operator !== '&&') shown(node.left, out); break;
		case 'BinaryExpression': if (node.operator === '+') { shown(node.left, out); shown(node.right, out); } break;
		case 'ArrayExpression': node.elements.forEach((e) => shown(e, out)); break;
		case 'TSAsExpression': shown(node.expression, out); break;
	}
}

function shownTs(n, out) {
	if (ts.isStringLiteralLike(n)) out.push([n.text, n.getStart()]);
	else if (ts.isTemplateExpression(n)) { out.push([[n.head.text, ...n.templateSpans.map((s) => s.literal.text)].join(' '), n.getStart()]); n.templateSpans.forEach((s) => shownTs(s.expression, out)); }
	else if (ts.isConditionalExpression(n)) { shownTs(n.whenTrue, out); shownTs(n.whenFalse, out); }
	else if (ts.isBinaryExpression(n) && ['+', '||', '??'].includes(n.operatorToken.getText())) { shownTs(n.left, out); shownTs(n.right, out); }
	else if (ts.isParenthesizedExpression(n) || ts.isAsExpression(n)) shownTs(n.expression, out);
}

function script(code, base, found, wide) {
	const file = ts.createSourceFile('x.ts', code, ts.ScriptTarget.Latest, true);
	const visit = (n) => {
		const out = [];
		if (ts.isPropertyAssignment(n) && read.has(n.name.text ?? '')) shownTs(n.initializer, out);
		if (ts.isCallExpression(n) && /^toasts\.\w+$/.test(n.expression.getText()) && n.arguments[0]) shownTs(n.arguments[0], out);
		if (wide && ts.isStringLiteralLike(n) && !ts.isImportDeclaration(n.parent) && /\p{L}{2,} \p{L}{2,}/u.test(n.text)) out.push([n.text, n.getStart()]);
		if (wide && ts.isTemplateExpression(n)) shownTs(n, out);
		for (const [text, at] of out) if (wide || saying(text)) found.push([text, base + at]);
		ts.forEachChild(n, visit);
	};
	visit(file);
}

/** The words in one file's text, as { line, text }. */
export function wordsIn(code, svelte, wide = false) {
	const found = [];
	if (!svelte) script(code, 0, found, wide);
	else {
		const ast = parse(code, { modern: true });
		for (const s of [ast.module, ast.instance]) if (s) script(code.slice(s.content.start, s.content.end), s.content.start, found, wide);
		const walk = (n) => {
			if (!n || typeof n !== 'object') return;
			if (Array.isArray(n)) return n.forEach(walk);
			if (n.type === 'RegularElement' && ['style', 'script', 'code'].includes(n.name)) return;
			if (n.type === 'Text') found.push([n.data, n.start]);
			if (n.type === 'ExpressionTag') shown(n.expression, found);
			if (n.type === 'StyleDirective' || n.type === 'ClassDirective') return;
			if (n.type === 'Attribute' && !read.has(n.name)) return walkCode(n.value);
			// A component's own `placeholder="wide"` is a value unless it reads like words.
			if (n.type === 'Component') {
				for (const a of n.attributes) {
					const from = found.length;
					walk(a);
					found.push(...found.splice(from).filter(([text]) => saying(text)));
				}
				return walk(n.fragment);
			}
			for (const [k, v] of Object.entries(n)) if (k !== 'metadata' && !['expression', 'test', 'context', 'key'].includes(k)) walk(v);
		};
		const said = (n) => { const out = []; shown(n, out); found.push(...out.filter(([text]) => saying(text))); };
		// An object handed to a component (options, items): its label-like fields are read too.
		const walkCode = (n) => {
			if (!n || typeof n !== 'object') return;
			if (Array.isArray(n)) return n.forEach(walkCode);
			if (n.type === 'Property' && read.has(n.key?.name ?? n.key?.value)) said(n.value);
			if (n.type === 'CallExpression' && n.callee.type === 'MemberExpression' && n.callee.object.name === 'toasts') said(n.arguments[0]);
			for (const [k, v] of Object.entries(n)) if (k !== 'metadata') walkCode(v);
		};
		walk(ast.fragment);
	}
	const seen = new Set();
	return found
		.filter(([text, at]) => hasWords(text) && !seen.has(at) && seen.add(at))
		.map(([text, at]) => ({ line: code.slice(0, at).split('\n').length, text: plain(text) }));
}

/** Every file's words, as "path:line text". */
export function pageWords(wide = false) {
	const out = [];
	for (const f of readdirSync(src, { recursive: true })) {
		const name = f.split(sep).join('/');
		if (!/\.(svelte|ts)$/.test(name) || /\.(test|d)\.ts$/.test(name) || /test-/.test(name)) continue;
		if (skipped.some((p) => name.startsWith(p))) continue;
		const code = readFileSync(join(src, f), 'utf8');
		if (!wide && name.endsWith('.ts') && !fields.test(code)) continue;
		const lines = code.split('\n');
		for (const w of wordsIn(code, name.endsWith('.svelte'), wide)) if (!samples.test(lines[w.line - 1])) out.push(`${name}:${w.line} ${w.text}`);
	}
	return out;
}

if (import.meta.url === pathToFileURL(process.argv[1] ?? '').href) {
	const words = pageWords(process.argv.includes('--wide'));
	for (const w of words) console.error(w);
	console.log(`page words: ${words.length} found`);
	process.exit(words.length ? 1 : 0);
}
