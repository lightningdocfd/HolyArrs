import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Ask } from '../core/types.ts';
import { tabCap, type Counts, type ListPage } from './ask-pages.ts';
import { createTabReader, RETRY_MS } from './tab-reader.ts';

type State = Ask['state'];
const ask = (id: number, state: State = 'approved'): Ask => ({ id, state }) as unknown as Ask;
const ids = (list: Ask[]) => list.map((a) => a.id);

/** A page on Processing holding `held`, and a server holding `all`; `at` runs in the middle of a read. */
function page(held: number[], all: number[], at: () => void | Promise<void> = () => {}) {
	const srv = { all: all.map((i) => ask(i)), down: false, calls: [] as string[] };
	const p = {
		tab: 'processing' as 'pending' | 'processing' | 'done',
		list: held.map((i) => ask(i)),
		counts: { pending: 0, processing: all.length, done: 0, failed: 0 } as Counts | null,
		gen: 0,
		reloads: 0
	};
	const reader = createTabReader({
		get tab() { return p.tab; },
		get list() { return p.list; },
		set list(v) { p.list = v; },
		get counts() { return p.counts; },
		get gen() { return p.gen; },
		reload: () => void p.reloads++,
		get: async (path): Promise<ListPage> => {
			srv.calls.push(path);
			const q = new URLSearchParams(path.split('?')[1]);
			const off = Number(q.get('offset'));
			const asks = srv.all.filter((a) => a.state === q.get('state')).slice(off, off + Number(q.get('limit')));
			await at();
			if (srv.down) throw new Error('down');
			return { asks };
		}
	});
	return { p, srv, reader };
}

describe('The open tab reading its requests', () => {
	beforeEach(() => void vi.useFakeTimers());
	afterEach(() => void vi.useRealTimers());

	it('ends with a card for every request the tab counts (#3390)', async () => {
		const { p, srv, reader } = page([1, 2, 3], [1, 2, 3, 4, 5, 6]);
		await reader.read(false);
		expect(ids(p.list)).toEqual([1, 2, 3, 4, 5, 6]);
		await reader.read(true);
		expect(srv.calls).toHaveLength(1);
	});

	it('a page of cards it already has reads the list again once, not the same page for ever', async () => {
		// Request 9 was approved meanwhile and is the newest: every offset has moved by one.
		const { p, srv, reader } = page([1, 2, 3, 4, 5], [9, 1, 2, 3, 4, 5]);
		const before = p.list;
		await reader.read(true);
		expect(srv.calls).toHaveLength(1);
		expect(p.reloads).toBe(1);
		expect(p.list).toBe(before); // no new list, so the screen does not look at its end again
	});

	it('stops when the server has fewer than it counted', async () => {
		const { p, srv, reader } = page([1, 2], [1, 2]);
		p.counts = { pending: 0, processing: 5, done: 0, failed: 0 };
		const before = p.list;
		await reader.read(true);
		expect([srv.calls.length, p.reloads, p.list === before]).toEqual([1, 0, true]);
	});

	it('an answer or a refresh in the middle drops that read and reads again', async () => {
		let once = true;
		const { p, srv, reader } = page([1, 2, 3], [1, 2, 3, 4], () => {
			if (once) { once = false; p.gen++; p.list = [ask(1), ask(2)]; }
		});
		await reader.read(false);
		expect(ids(p.list)).toEqual([1, 2, 3, 4]);
		expect(srv.calls).toEqual(['/asks?state=approved&limit=1&offset=3', '/asks?state=approved&limit=2&offset=2']);
	});

	it('tries a failed read again by itself, until it works', async () => {
		const { p, srv, reader } = page([1, 2, 3], [1, 2, 3, 4]);
		srv.down = true;
		await reader.read(false);
		await vi.advanceTimersByTimeAsync(RETRY_MS);
		expect(srv.calls).toHaveLength(2);
		srv.down = false;
		await vi.advanceTimersByTimeAsync(RETRY_MS);
		expect(ids(p.list)).toEqual([1, 2, 3, 4]);
		await vi.advanceTimersByTimeAsync(RETRY_MS * 5);
		expect(srv.calls).toHaveLength(3);
	});

	it('does not try again after leaving the page', async () => {
		const { srv, reader } = page([1], [1, 2]);
		srv.down = true;
		await reader.read(false);
		reader.stop();
		await vi.advanceTimersByTimeAsync(RETRY_MS * 3);
		expect(srv.calls).toHaveLength(1);
	});

	it('leaving while a read is under way does not start a new try', async () => {
		const { srv, reader } = page([1], [1, 2], () => reader.stop());
		srv.down = true;
		await reader.read(false);
		await vi.advanceTimersByTimeAsync(RETRY_MS * 3);
		expect(srv.calls).toHaveLength(1);
	});

	it('another tab opened during a read is read at once', async () => {
		let once = true;
		const pg = page([1], [1, 2], () => {
			if (!once) return;
			once = false;
			pg.p.tab = 'pending';
			void pg.reader.read(false);
		});
		pg.srv.all.push(ask(7, 'asked'));
		pg.p.counts = { pending: 1, processing: 2, done: 0, failed: 0 };
		await pg.reader.read(false);
		await vi.advanceTimersByTimeAsync(0);
		expect(ids(pg.p.list).sort()).toEqual([1, 2, 7]);
		expect(tabCap('pending', pg.p.list, pg.p.counts)).toBeNull();
	});
});
