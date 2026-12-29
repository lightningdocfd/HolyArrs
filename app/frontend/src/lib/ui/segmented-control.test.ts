import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { compile } from 'svelte/compiler';

const segCss = readFileSync(new URL('../plugins/seg.css', import.meta.url), 'utf8');
const controlSrc = readFileSync(new URL('./SegmentedControl.svelte', import.meta.url), 'utf8');
const tokensCss = readFileSync(new URL('../core/tokens.css', import.meta.url), 'utf8');
const searchTypesSrc = readFileSync(new URL('../../routes/search/SearchTypes.svelte', import.meta.url), 'utf8');
const controlCss =
	compile(controlSrc, { filename: 'SegmentedControl.svelte', css: 'external' }).css?.code.replace(
		/:where\(\.svelte-[\w-]+\)|\.svelte-[\w-]+/g,
		''
	) ?? '';

describe('SegmentedControl and plugin seg.css isolation', () => {
	it('keeps plugin seg.css off the shared .ui-seg class', () => {
		expect(segCss).not.toMatch(/\.ui-seg\b/);
		expect(segCss).toMatch(/\.addon-seg\b/);
	});

	it('styles both sm and fit modes and reserves bold label width', () => {
		expect(controlCss).toMatch(/\.sm\s+button\s*\{/);
		expect(controlCss).toMatch(/\.fit\s*\{[^}]*display:\s*inline-flex/);
		expect(controlCss).toMatch(/button\s+span::after\s*\{[^}]*font-weight:\s*600/);
	});

	// #3452: a space before .wrap matched nothing; keyboard focus keeps its ring.
	it('gives the picked choice of a wrapping bar its edge in the Square style', () => {
		expect(tokensCss).toContain(":root[data-controls] .ui-seg.wrap button[aria-checked='true']:where(:not(:focus-visible))");
		expect(tokensCss).not.toMatch(/\.ui-seg \.wrap\b/);
	});

	it('keeps SearchTypes divider spacing logical and scales the pillbox as one unit', () => {
		expect(searchTypesSrc).toContain('padding-inline: 6px 3px');
		expect(searchTypesSrc).toContain('transform: none !important');
	});
});
