import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { BUILT_IN, contrast, over, parseColour, type ThemeFile } from '../accounts/theme-file.ts';
import { emptyFilter, levelTone, logQuery, pageWords } from './logs.ts';

type Rgba = Parameters<typeof over>[0];
const PACKS = import.meta.glob<ThemeFile>('../accounts/test-themes/*.json', { eager: true, import: 'default' });

describe('logs', () => {
	it('builds the query from the filled fields only', () => {
		expect(logQuery(emptyFilter())).toBe('limit=100');
		expect(logQuery({ level: 'error', q: ' qbit ', from: '2026-10-01', to: '2026-10-02', offset: 100, limit: 50 })).toBe(
			'level=error&q=qbit&from=2026-10-01&to=2026-10-02&offset=100&limit=50'
		);
	});
	it('colours levels', () => {
		expect(levelTone('error')).toBe('fail');
		expect(levelTone('warning')).toBe('wait');
		expect(levelTone('info')).toBe('');
	});
	it('says which lines are shown', () => {
		expect(pageWords({ total: 0, offset: 0 }, 0)).toBe('No lines match.');
		expect(pageWords({ total: 250, offset: 100 }, 100)).toBe('Lines 101 to 200 of 250, newest first.');
	});
	it('keeps every area tag readable in every theme (WCAG AA)', () => {
		const src = readFileSync(new URL('./LogsView.svelte', import.meta.url), 'utf8');
		const areas = /AREA_COLORS = \[([^\]]+)\]/.exec(src)![1].match(/#[0-9a-f]{6}/gi)!;
		expect(areas.length).toBeGreaterThan(0);
		const rule = /\.ar\s*\{([^}]*)\}/.exec(src)![1];
		// How much of the area colour a declaration holds, 0 to 1; the rest is the text colour or the row behind it.
		const share = (prop: string) => {
			const v = new RegExp(`(?:^|;)\\s*${prop}:\\s*([^;]+)`).exec(rule)?.[1] ?? '';
			return v.includes('var(--c)') ? Number(/var\(--c\)\s*(\d+)%/.exec(v)?.[1] ?? 100) / 100 : 0;
		};
		expect(rule, 'the area name is written in the text colour').toMatch(/(?:^|;)\s*color:[^;]*var\(--text\)/);
		const part = (hex: string, a: number) => [...parseColour(hex)!.slice(0, 3), a] as Rgba;

		// Catalogue themes that have no copy in test-themes; Catppuccin has the softest text of all.
		const looks: [string, Record<string, string>][] = [
			['catppuccin light', { bg: '#e6e9ef', 'surface-1': '#eff1f5', 'surface-2': '#dce0e8', text: '#4c4f69' }],
			['catppuccin frappe dark', { bg: '#292c3c', 'surface-1': '#303446', 'surface-2': '#414559', text: '#c6d0f5' }],
			['rose window light', { bg: '#f1ebde', 'surface-1': '#fcf9f2', 'surface-2': '#f1eadc', text: '#241d2e' }],
			['rose window dark', { bg: '#0b0d18', 'surface-1': '#141729', 'surface-2': '#1d2138', text: '#f3ecdc' }]
		];
		for (const t of [...BUILT_IN, ...Object.values(PACKS)]) looks.push([`${t.id} light`, t.light as Record<string, string>], [`${t.id} dark`, t.dark as Record<string, string>]);
		for (const [name, p] of looks) {
			const c = (k: string) => parseColour(p[k])!;
			const row = over(c('surface-1'), c('bg'));
			for (const [state, bg] of [['row', row], ['hovered row', over(c('surface-2'), row)]] as [string, Rgba][])
				for (const hex of areas)
					expect(contrast(over(part(hex, share('color')), c('text')), over(part(hex, share('background')), bg)), `${hex} on ${name} ${state}`).toBeGreaterThanOrEqual(4.5);
		}
	});
});
