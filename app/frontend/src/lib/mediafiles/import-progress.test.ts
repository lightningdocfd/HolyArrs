import { describe, expect, it } from 'vitest';
import { render } from 'svelte/server';
import ImportProgress from './ImportProgress.svelte';

const draw = (props: Partial<Parameters<typeof ImportProgress>[1]>) => render(ImportProgress, { props: { done: 0, total: 50, ...props } }).body;

describe('The progress of an import (#2853)', () => {
	it('says how far it is, in the bar and in words', () => {
		const body = draw({ done: 12 });
		expect(body).toContain('aria-valuenow="24"');
		expect(body).toMatch(/12\D+50/);
	});
	it('asks to keep the page open while folders are still being sent, then says it may close', () => {
		expect(draw({ handed: false })).toContain('Keep this page open');
		expect(draw({ handed: true })).not.toContain('Keep this page open');
	});
	it('says so when it waits for the metadata server, or when HolyArrs is not answering', () => {
		expect(draw({})).not.toMatch(/adopt-waiting|not-answering/);
		expect(draw({ waiting: { left: 3, min: 2 } })).toContain('data-testid="adopt-waiting"');
		expect(draw({ silent: true })).toContain('data-testid="not-answering"');
	});
	it('stays at 0 with nothing to do, and writes large counts with separators', () => {
		expect(draw({ total: 0 })).toContain('aria-valuenow="0"');
		expect(draw({ done: 1234, total: 5000 })).toContain('1,234');
	});
});
