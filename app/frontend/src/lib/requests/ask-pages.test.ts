import { describe, expect, it } from 'vitest';
import type { Ask } from '../core/types.ts';
import { allWaiting, joinAsks, movedCounts, readList, readTab, tabCap } from './ask-pages.ts';

type State = Ask['state'];
const ask = (id: number, state: State = 'asked'): Ask => ({ id, state }) as unknown as Ask;
// A server holding these requests in this order, answering ?state=, ?limit= and ?offset= like the real one (its totals always count every one).
function server(...groups: [State, number][]) {
	let id = 0;
	const all = groups.flatMap(([state, n]) => Array.from({ length: n }, () => ask(++id, state)));
	const calls: string[] = [];
	const get = async (path: string) => {
		calls.push(path);
		const q = new URLSearchParams(path.split('?')[1] ?? '');
		const off = Number(q.get('offset') ?? 0);
		const n = (s: State) => all.filter((a) => a.state === s).length;
		const counts = { pending: n('asked'), processing: n('approved'), done: n('available') + n('turned_down'), failed: 0, turned_down: n('turned_down') };
		return { asks: all.filter((a) => !q.get('state') || a.state === q.get('state')).slice(off, off + Number(q.get('limit') ?? 200)), counts, total: all.length };
	};
	return { get, calls, all };
}
const ids = (list: Ask[]) => list.map((a) => a.id);

describe('Reading the requests list', () => {
	it('reads one page when that covers what is shown', async () => {
		const s = server(['asked', 251]);
		const r = await readList(s.get, [], 'pending');
		expect(r.asks).toHaveLength(200);
		expect(r.total).toBe(251);
		expect(s.calls).toEqual(['/asks?limit=200']);
	});
	it('reads again as far as the page had loaded each kind, with nothing repeated', async () => {
		const s = server(['asked', 900], ['approved', 30], ['available', 300]);
		const had = [...s.all.slice(0, 750), ...s.all.slice(900, 930)];
		const r = await readList(s.get, had, 'pending');
		expect(ids(r.asks).sort((a, b) => a - b)).toEqual(ids(had));
		expect(s.calls).toEqual(['/asks?limit=200', '/asks?state=asked&limit=500&offset=200', '/asks?state=approved&limit=30&offset=0', '/asks?state=asked&limit=50&offset=700']);
	});
	it('keeps one page of the tabs that are not open, so a refresh stays small', async () => {
		const s = server(['asked', 900], ['available', 900]);
		const r = await readList(s.get, s.all, 'done');
		expect(r.asks.filter((a) => a.state === 'asked')).toHaveLength(200);
		expect(r.asks.filter((a) => a.state === 'available')).toHaveLength(900);
	});
	it('does not read past what the server still holds', async () => {
		const s = server(['asked', 100], ['approved', 5]);
		await readList(s.get, Array.from({ length: 300 }, (_, i) => ask(i + 1)), 'pending');
		expect(s.calls).toEqual(['/asks?limit=200']);
	});
});

describe('Reading one tab on', () => {
	// chesh's list (#3390): 6 approved, 3 of them older than the newest 200.
	const chesh = () => server(['asked', 140], ['approved', 3], ['available', 335], ['approved', 3]);
	it('reads exactly the Processing requests the list is short of (#3390)', async () => {
		const s = chesh();
		const first = await s.get('/asks?limit=200');
		expect(tabCap('processing', first.asks, first.counts)).toEqual({ shown: 3, total: 6 });
		const got = await readTab(s.get, 'processing', first.asks, first.counts);
		expect(ids(got)).toEqual([479, 480, 481]);
		expect(s.calls.slice(1)).toEqual(['/asks?state=approved&limit=3&offset=3']);
		expect(tabCap('processing', [...first.asks, ...got], first.counts)).toBeNull();
	});
	it('asks nothing for a tab that has all its requests', async () => {
		const s = chesh();
		const first = await s.get('/asks?limit=200');
		expect(tabCap('pending', first.asks, first.counts)).toBeNull();
		expect(await readTab(s.get, 'pending', first.asks, first.counts)).toEqual([]);
		expect(s.calls).toHaveLength(1);
	});
	it('scrolls a very long tab to its end, page by page', async () => {
		const s = server(['asked', 1100], ['approved', 6]);
		const first = await s.get('/asks?limit=200');
		let list = first.asks;
		let reads = 0;
		while (tabCap('pending', list, first.counts)) (list = [...list, ...(await readTab(s.get, 'pending', list, first.counts))]), reads++;
		expect(new Set(ids(list)).size).toBe(1100);
		expect(reads).toBe(5);
	});
	it('reads both kinds of Done', async () => {
		const s = server(['asked', 200], ['available', 250], ['turned_down', 40]);
		const first = await s.get('/asks?limit=200');
		expect(await readTab(s.get, 'done', first.asks, first.counts)).toHaveLength(240);
		expect(s.calls.slice(1).sort()).toEqual(['/asks?state=available&limit=200&offset=0', '/asks?state=turned_down&limit=40&offset=0']);
	});
	it('stops when the server has fewer than it counted', async () => {
		const s = server(['approved', 2]);
		expect(await readTab(s.get, 'processing', s.all, { pending: 0, processing: 9, done: 0, failed: 0 })).toEqual([]);
		expect(s.calls).toHaveLength(1);
	});
});

describe('An answer', () => {
	it('moves the totals with its card, so no tab looks short', () => {
		const list = [ask(1), ask(2)];
		const c = { pending: 2, processing: 0, done: 0, failed: 0, turned_down: 0 };
		const declined = [ask(1, 'turned_down'), ask(2)];
		const after = movedCounts(c, list, declined);
		expect(after).toEqual({ pending: 1, processing: 0, done: 1, failed: 0, turned_down: 1 });
		expect(tabCap('pending', declined, after)).toBeNull();
		expect(tabCap('done', declined, after)).toBeNull();
	});
	it('a later read of a request replaces the older one, once', () => {
		expect(joinAsks([ask(1), ask(2)], [ask(2, 'approved'), ask(3)]).map((a) => a.id + a.state)).toEqual(['1asked', '2approved', '3asked']);
	});
});

describe('Approve all', () => {
	it('finds every waiting request, past the first page', async () => {
		const s = server(['asked', 1100]);
		const list = await allWaiting(s.get, () => true);
		expect(list).toHaveLength(1100);
		expect(s.calls).toEqual(['/asks?state=asked&limit=500', '/asks?state=asked&limit=500&offset=500', '/asks?state=asked&limit=500&offset=1000']);
	});
	it('keeps only the ones the filters show', async () => {
		const s = server(['asked', 300]);
		expect(await allWaiting(s.get, (a) => a.id % 2 === 0)).toHaveLength(150);
	});
});

describe('An older server', () => {
	it('that ignores offset ends Approve all after one page', async () => {
		const page = Array.from({ length: 500 }, (_, i) => ask(i + 1));
		let n = 0;
		const get = async () => (n++, { asks: page });
		expect(await allWaiting(get, () => true)).toHaveLength(500);
		expect(n).toBe(2);
	});
});
