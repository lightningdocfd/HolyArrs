// The open Requests tab reads its own requests on from where the loaded ones end, until it has a card for every request it counts.
import type { Ask } from '../core/types.ts';
import { joinAsks, readTab, tabCap, type Counts, type ListPage } from './ask-pages.ts';
import type { ApproverTab } from './ask-words.ts';

export const RETRY_MS = 5000;

export interface TabReaderCtx {
	readonly tab: ApproverTab;
	list: Ask[];
	/** The server's totals; null while they are not known. */
	readonly counts: Counts | null;
	/** Goes up with each read of the whole list and each answer: a tab read started before that is out of date. */
	readonly gen: number;
	/** Reads the whole list again. */
	reload(): void;
	get(path: string): Promise<ListPage>;
}

export function createTabReader(ctx: TabReaderCtx) {
	let reading: ApproverTab | '' = '';
	let retry: ReturnType<typeof setTimeout> | undefined;
	let stopped = false;

	/** Up to a first page when the tab opens, the next page (`more`) as it scrolls. */
	async function read(more: boolean): Promise<void> {
		const tab = ctx.tab;
		if (!ctx.counts || reading === tab || !tabCap(tab, ctx.list, ctx.counts)) return;
		clearTimeout(retry);
		reading = tab;
		const gen = ctx.gen;
		let late = false;
		try {
			const next = await readTab((p) => ctx.get(p), tab, ctx.list, ctx.counts, more);
			late = gen !== ctx.gen;
			if (!late && next.length) {
				const joined = joinAsks(ctx.list, next);
				// Only cards it already had: requests moved on the server since, so the places no longer fit.
				if (joined.length > ctx.list.length) ctx.list = joined;
				else ctx.reload();
			}
		} catch {
			if (!stopped && ctx.tab === tab) retry = setTimeout(() => void read(more), RETRY_MS);
		} finally {
			if (reading === tab) reading = '';
		}
		if (late && !stopped && ctx.tab === tab) await read(more);
	}

	return {
		read,
		stop() {
			stopped = true;
			clearTimeout(retry);
		}
	};
}
