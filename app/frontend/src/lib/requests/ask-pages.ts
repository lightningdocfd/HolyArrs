// The requests list in pages: the server sends the newest 200 at a time (?limit=, ?offset=), of every request or of one state (?state=).
import type { Ask } from '../core/types.ts';
import { approverCounts, totalCounts, type ApproverTab } from './ask-words.ts';

export type Counts = { pending: number; processing: number; done: number; failed: number; turned_down?: number };
export type ListPage = { asks: Ask[]; counts?: Counts; total?: number };
type Get = (path: string) => Promise<ListPage>;
type State = Ask['state'];

export const PAGE = 200;

const TAB_STATES: Record<ApproverTab, State[]> = { pending: ['asked'], processing: ['approved'], done: ['available', 'turned_down'] };
const held = (list: Pick<Ask, 'state'>[], s: State) => list.filter((a) => a.state === s).length;
const total = (c: Counts, s: State) => (s === 'asked' ? c.pending : s === 'approved' ? c.processing : s === 'turned_down' ? (c.turned_down ?? 0) : c.done - (c.turned_down ?? 0));

/** The requests of these states that `list` is short of, up to `want` of each. The server keeps one order with or without ?state=, so what the list holds of a state is that state's first ones and the rest starts right after them. */
async function readOn(get: Get, list: Ask[], states: State[], want: (s: State) => number): Promise<Ask[]> {
	const parts = await Promise.all(
		states.map(async (s) => {
			const out: Ask[] = [];
			for (let off = held(list, s); off < want(s); ) {
				const { asks } = await get(`/asks?state=${s}&limit=${Math.min(500, want(s) - off)}&offset=${off}`);
				if (!asks.length) break;
				out.push(...asks);
				off += asks.length;
			}
			return out;
		})
	);
	return parts.flat();
}

/** Two reads as one list, each request once; the later read is the fresher one. */
export const joinAsks = (list: Ask[], later: Ask[]): Ask[] => (later.length ? [...new Map([...list, ...later].map((a) => [a.id, a])).values()] : list);

/** The list from the top, and of the open tab as many as `had` (what the page had loaded), so a re-read keeps the cards already shown; of the other tabs up to one page. */
export async function readList(get: Get, had: Ask[], open: ApproverTab): Promise<ListPage> {
	const first = await get(`/asks?limit=${PAGE}`);
	const c = first.counts;
	if (!c) return first;
	const rest = await readOn(get, first.asks, ['asked', 'approved', 'available', 'turned_down'], (s) => Math.min(held(had, s), total(c, s), TAB_STATES[open].includes(s) ? Infinity : PAGE));
	return { ...first, asks: joinAsks(first.asks, rest) };
}

/** The next requests of one tab: another page (`more`), or only what its first page is short of. Nothing when the list holds them all. */
export const readTab = (get: Get, tab: ApproverTab, list: Ask[], c: Counts, more = true): Promise<Ask[]> =>
	readOn(get, list, TAB_STATES[tab], (s) => Math.min(more ? held(list, s) + PAGE : PAGE, total(c, s)));

/** How many of a tab's requests the list holds, while that is not all the server counts; null when every one is there. */
export function tabCap(tab: ApproverTab, list: Pick<Ask, 'state'>[], c: Counts): { shown: number; total: number } | null {
	const shown = TAB_STATES[tab].reduce((n, s) => n + held(list, s), 0);
	return shown < c[tab] ? { shown, total: c[tab] } : null;
}

/** The totals after an answer changed the list from `before` to `after`. */
export const movedCounts = (c: Counts, before: Ask[], after: Ask[]): Counts => ({
	...c,
	...totalCounts(c, approverCounts(after), approverCounts(before)),
	turned_down: (c.turned_down ?? 0) + held(after, 'turned_down') - held(before, 'turned_down')
});

/** Every waiting request the filters show, read page by page: what Approve all takes and counts. */
export async function allWaiting(get: Get, match: (a: Ask) => boolean): Promise<Ask[]> {
	const out: Ask[] = [];
	const seen = new Set<number>();
	for (let off = 0; ; off += 500) {
		const r = await get(`/asks?state=asked&limit=500${off ? `&offset=${off}` : ''}`);
		const fresh = r.asks.filter((a) => !seen.has(a.id));
		for (const a of fresh) seen.add(a.id);
		// A server that ignores ?offset= sends the same page again: stop there.
		if (off && !fresh.length) return out;
		out.push(...fresh.filter((a) => a.state === 'asked' && match(a)));
		if (r.asks.length < 500) return out;
	}
}
