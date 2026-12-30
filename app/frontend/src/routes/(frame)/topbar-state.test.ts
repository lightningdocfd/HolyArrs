import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { pageTopbar, registerPageTopbar } from '#lib/core/top-crumbs.svelte.ts';
import { resolveTopbarState } from './topbar-state.ts';

describe('resolveTopbarState', () => {
	it('returns none when the shell is not visible', () => {
		expect(resolveTopbarState({ shellVisible: false, topHidden: false, pageTopbarActive: false, barHidden: false })).toBe('none');
		expect(resolveTopbarState({ shellVisible: false, topHidden: true, pageTopbarActive: true, barHidden: false })).toBe('none');
	});

	it('returns page only when a page-owned topbar is mounted', () => {
		expect(resolveTopbarState({ shellVisible: true, topHidden: true, pageTopbarActive: true, barHidden: false })).toBe('page');
		expect(resolveTopbarState({ shellVisible: true, topHidden: true, pageTopbarActive: true, barHidden: true })).toBe('page');
		expect(resolveTopbarState({ shellVisible: true, topHidden: true, pageTopbarActive: false, barHidden: false })).toBe('none');
	});

	it('returns away when the shared topbar has scrolled away, otherwise bar', () => {
		expect(resolveTopbarState({ shellVisible: true, topHidden: false, pageTopbarActive: false, barHidden: true })).toBe('away');
		expect(resolveTopbarState({ shellVisible: true, topHidden: false, pageTopbarActive: false, barHidden: false })).toBe('bar');
	});
});

describe('registerPageTopbar', () => {
	it('tracks mount, update, and destroy without double-counting', () => {
		const node = {} as HTMLElement;
		expect(pageTopbar.active).toBe(false);
		const action = registerPageTopbar(node, false);
		expect(pageTopbar.active).toBe(false);
		action.update(true);
		expect(pageTopbar.active).toBe(true);
		action.update(true);
		action.update(false);
		expect(pageTopbar.active).toBe(false);
		action.update(true);
		expect(pageTopbar.active).toBe(true);
		action.destroy();
		expect(pageTopbar.active).toBe(false);
	});
});

describe('topbar CSS selectors', () => {
	it('avoids page-wide :has() topbar selectors in app.css and AppShell.svelte', () => {
		const appCss = readFileSync(new URL('../../app.css', import.meta.url), 'utf8');
		const appShell = readFileSync(new URL('./AppShell.svelte', import.meta.url), 'utf8');

		expect(appCss).not.toMatch(/:has\([^)]*(?:ui-topbar|toolbar\.topbar|strip\.hdr\.topbar)/);
		expect(appCss).toMatch(/\[data-topbar='bar'\],\s*\[data-topbar='page'\]/);

		expect(appShell).not.toMatch(/\.ui-shell[^}]*:has\(/);
		expect(appShell).toMatch(/\[data-topbar='bar'\]/);
		// The frame draws no blurred layer of its own: the bars are solid, and a hidden window-wide blur made every scroll slow.
		expect(appShell).not.toMatch(/backdrop-filter/);
		expect(appShell).toMatch(/\[data-topbar='page'\]/);
	});
});

describe('page scrollbar', () => {
	it('keeps its width when the top bar scrolls away', () => {
		const appCss = readFileSync(new URL('../../app.css', import.meta.url), 'utf8');
		const rules = appCss.split('\n').filter((line) => line.includes('[data-topbar='));
		const track = rules.filter((line) => line.includes('::-webkit-scrollbar-track'));
		const sized = rules.filter((line) => !line.includes('::-webkit-scrollbar-track'));

		expect(sized).toHaveLength(4);
		for (const rule of sized) expect(rule).toContain("[data-topbar='away']");
		expect(track).toHaveLength(1);
		expect(track[0]).not.toContain("[data-topbar='away']");
	});
});

describe('HomeOverview System board', () => {
	it('keeps the board ready but only polls while System is shown', () => {
		const overview = readFileSync(new URL('../(home)/HomeOverview.svelte', import.meta.url), 'utf8');
		const board = readFileSync(new URL('../(home)/HomeSystemBoard.svelte', import.meta.url), 'utf8');
		// Mounted with Home, so the first switch to System fades in with its numbers already there.
		expect(overview).toMatch(/\{#if overview\.showSystem\}/);
		expect(overview).toMatch(/active=\{overview\.shown === 'system'\}/);
		// The first read waits for an idle moment, and the minute timer runs only while active.
		expect(board).toMatch(/requestIdleCallback\(/);
		expect(board).toMatch(/if \(!active\) return;/);
		expect(board).not.toMatch(/onMount\(\(\) => \{ void loadToday\(\); const id = setInterval/);
	});
});
