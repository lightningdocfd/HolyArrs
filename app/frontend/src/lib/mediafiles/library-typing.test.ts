import { svelte } from '@sveltejs/vite-plugin-svelte';
import { expect, it } from 'vitest';
import { build, type Rolldown } from 'vite';

// Unit tests compile Svelte for the server, where nothing re-runs, so this one builds the search as the browser gets it
// and counts how often a list that uses it is filtered.
const page = `
import { flushSync } from 'svelte';
import { libraryIndexedSearch, settledSearch } from '/src/lib/mediafiles/library-indexed-search.svelte.ts';
export async function type() {
	let q = $state(''), runs = 0, shown;
	const wait = (ms) => new Promise((r) => setTimeout(r, ms));
	let search;
	const stop = $effect.root(() => {
		search = settledSearch(() => q);
		const indexed = libraryIndexedSearch(() => ({ query: search.words, kind: 'show', mounted: true, revision: 0 }));
		const list = $derived.by(() => { runs++; return search.words + indexed.ids.size; });
		$effect(() => { shown = list; });
	});
	const key = (v) => { search.typed(); q = v; flushSync(); };
	flushSync();
	runs = 0;
	for (const w of ['a', 'am', 'amb', 'ambe']) key(w);
	const whileTyping = runs;
	await wait(300);
	flushSync();
	const after = shown;
	key('');
	key('h');
	const cleared = search.words;
	stop();
	return { whileTyping, after, cleared };
}`;

it('typing alone never filters the list, and a cleared search stays cleared', async () => {
	const out = (await build({
		configFile: false, logLevel: 'silent', publicDir: false,
		plugins: [svelte({ configFile: false }), {
			name: 'typing-page', enforce: 'pre',
			resolveId: (id) => (id.endsWith('core/api.ts') ? '\0api' : id.endsWith('typing.svelte.js') ? '/typing.svelte.js' : undefined),
			load: (id) => (id === '\0api' ? 'export const message = String; export const api = { get: async () => ({ titles: [{ id: 1 }] }) };' : id === '/typing.svelte.js' ? page : undefined)
		}],
		build: { write: false, minify: false, target: 'esnext', lib: { entry: 'typing.svelte.js', formats: ['es'] } }
	})) as Rolldown.RolldownOutput[];
	const { type } = await import(/* @vite-ignore */ `data:text/javascript;base64,${Buffer.from(out[0].output[0].code).toString('base64')}`);
	expect(await type()).toEqual({ whileTyping: 0, after: 'ambe1', cleared: '' });
}, 30_000);
