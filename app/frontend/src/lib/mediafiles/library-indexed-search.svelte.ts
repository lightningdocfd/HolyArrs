import { api, message } from '../core/api.ts';
import { untrack } from 'svelte';
import type { Kind } from './library.ts';

// Movies include indexed and display-name matches in their paged read. Other
// libraries still merge indexed IDs with the names available in the browser.
// `query` is the settled search, so it is asked at once: a key alone changes nothing here.
export function libraryIndexedSearch(state: () => { query: string; kind: Kind; revision: number; mounted: boolean; }) {
	let ids = $state.raw(new Set<number>());
	let error = $state('');
	let pending = $state(false);
	$effect(() => {
		const { query, kind, mounted } = state();
		// A new empty set would filter the whole list again for nothing.
		if (untrack(() => ids.size)) ids = new Set();
		error = '';
		const lookup = mounted && !!query && kind !== 'movie';
		pending = lookup;
		if (!lookup) return;
		const controller = new AbortController();
		void untrack(async () => {
			try {
				const result = await api.get<{ titles: { id: number; }[]; }>(`/titles?brief=1&q=${encodeURIComponent(query)}${kind === 'all' ? '' : '&kind=' + kind}`, controller.signal);
				if (!controller.signal.aborted) ids = new Set(result.titles.map(t => t.id));
			} catch (e) {
				if (!controller.signal.aborted) error = message(e);
			} finally {
				if (!controller.signal.aborted) pending = false;
			}
		});
		return () => controller.abort();
	});
	return { get ids() { return ids; }, get error() { return error; }, get pending() { return pending; } };
}

/** The Library search, held for 200 ms after each key so typing reads the list once. Call `typed` before the search changes. A search from the address (opened, Back, a side menu link) and an emptied box count at once. */
export function settledSearch(query: () => string) {
	let held = $state<string>();
	let timer: ReturnType<typeof setTimeout> | undefined;
	// Kept as one value: a plain getter reads the live search, so every key would run whatever uses it.
	const words = $derived(query() && (held ?? query()));
	return {
		get words() { return words; },
		typed() {
			// From an emptied box, the words before it never come back.
			held = query() && (held ?? query());
			clearTimeout(timer);
			timer = setTimeout(() => (held = undefined), 200);
		}
	};
}
