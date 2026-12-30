import { describe, expect, it, vi } from 'vitest';

const leave: (() => void)[] = [];
vi.mock('svelte', async (real) => ({ ...(await real<typeof import('svelte')>()), onDestroy: (f: () => void) => void leave.push(f) }));
const { formOpenings } = await import('./sheet-form.ts');

describe('A save and the form it was pressed in', () => {
	it('is that form until it closes', () => {
		let open = true;
		const forms = formOpenings(() => open);
		forms.opened();
		const sent = forms.sent();
		expect([sent.latest(), sent.shown()]).toEqual([true, true]);
		open = false;
		expect([sent.latest(), sent.shown()]).toEqual([true, false]);
	});
	it('is not a form opened later, the same item again included', () => {
		const forms = formOpenings(() => true);
		forms.opened();
		const first = forms.sent();
		forms.opened();
		const second = forms.sent();
		expect([first.latest(), first.shown()]).toEqual([false, false]);
		expect([second.latest(), second.shown()]).toEqual([true, true]);
	});
	it('knows a form opened since that nobody changed', async () => {
		let open = true;
		let box = 'old';
		const forms = formOpenings(() => open, () => ({ box }));
		forms.opened();
		const sent = forms.sent();
		await Promise.resolve();
		expect(sent.reopened()).toBe(false);
		forms.opened();
		await Promise.resolve();
		expect(sent.reopened()).toBe(true);
		box = 'typed';
		expect(sent.reopened()).toBe(false);
		box = 'old';
		open = false;
		expect(sent.reopened()).toBe(false);
	});
	it('is not on screen once the page is left', () => {
		const forms = formOpenings(() => true);
		const sent = forms.sent();
		leave.at(-1)!();
		expect(sent.shown()).toBe(false);
	});
});
