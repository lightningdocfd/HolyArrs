import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { rove } from './rove.ts';

// The few DOM parts rove reads: a row, its cards, and the links in them.
class El {
	attrs = new Map<string, string>();
	dataset: Record<string, string> = {};
	children: El[];
	constructor(...children: El[]) { this.children = children; }
	set tabIndex(n: number) { this.attrs.set('tabindex', String(n)); }
	getAttribute(k: string) { return this.attrs.get(k) ?? null; }
	removeAttribute(k: string) { this.attrs.delete(k); }
	closest() { return null; }
	querySelectorAll() { return this.children; }
	addEventListener() {}
	removeEventListener() {}
}
let changed: () => void;
beforeEach(() => vi.stubGlobal('MutationObserver', class { constructor(cb: () => void) { changed = cb; } observe() {} disconnect() {} }));
afterEach(() => vi.unstubAllGlobals());
const start = (row: El) => rove(row as unknown as HTMLElement);

it('a row of linked cards is one Tab stop: its first card, never the row too', () => {
	const links = [new El(), new El(), new El()];
	const row = new El(...links.map((l) => new El(l)));
	start(row);
	expect(links.map((l) => l.getAttribute('tabindex'))).toEqual(['0', '-1', '-1']);
	expect(row.getAttribute('tabindex')).toBeNull();
});

it('a row without links takes the stop itself, and gives it back when a linked card arrives', async () => {
	const row = new El(new El(), new El());
	start(row);
	expect(row.getAttribute('tabindex')).toBe('0');
	const link = new El();
	row.children.push(new El(link));
	changed();
	await Promise.resolve();
	expect(link.getAttribute('tabindex')).toBe('0');
	expect(row.getAttribute('tabindex')).toBeNull();
});
