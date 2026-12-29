import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { shippedSites } from './sites-for-tests.ts';

const root = new URL('../../../../../', import.meta.url);
const read = (p: string) => readFileSync(new URL(p, root), 'utf8');
const en = (file: string): Record<string, string> => JSON.parse(read(`app/frontend/src/lib/core/i18n/messages/en/${file}.json`));

describe('built-in sites are told about', () => {
	it('the Sources page points to the built-in sites in Add-ons', () => {
		const m = en('settings-sources');
		expect(m['settings.sources.browseBuiltIn']).toMatch(/built-in sites/i);
		expect(m['settings.sources.noneText']).toMatch(/built-in site/i);
		const page = read('app/frontend/src/routes/settings/sources/+page.svelte');
		expect(page).toContain("to('/add-ons/indexers')");
		expect(page).toContain("t('settings.sources.browseBuiltIn')");
	});

	it('the first-run step mentions them', () => {
		expect(en('welcome')['welcome.linkProwlarrOrJackett']).toMatch(/built-in site/i);
	});

	it('the built-in sites guide names every site, and the Sources guide does not say Jackett or Prowlarr is the only way', () => {
		const guide = read('docs/downloads/sources.md');
		const { sites } = shippedSites();
		expect(sites.length).toBeGreaterThan(20);
		const all = read('docs/downloads/built-in-sites.md');
		for (const s of sites) expect(all).toContain(s.name);
		expect(guide).toContain('built-in-sites');
		expect(guide).not.toMatch(/Most torrent sites have no feed of their own\. For those, run Jackett or Prowlarr/);
		for (const f of ['docs/start/connect.md', 'docs/downloads/index.md']) expect(read(f)).toMatch(/built-in/i);
	});
});
