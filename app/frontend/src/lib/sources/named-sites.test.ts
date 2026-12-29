import { describe, expect, it } from 'vitest';
import { emptyForm, formBody, freeleechKnown, keySiteOf, pickSite, switchFormat, tokenSite } from './api.ts';
import { siteList, type BuiltInSite } from './site-list.svelte.ts';

const named = (uses: 'newznab' | 'unit3d'): BuiltInSite => ({ id: `n-${uses}`, name: uses, url: 'https://named.test', private: true, sign_in: 'key', uses, kinds: ['movie'], gap_ms: 1000, per_hour: 60, timeout_ms: 5000 });

describe('named sites', () => {
	it('a Newznab one is Usenet with no torrent fields; a UNIT3D one is a torrent that knows freeleech', () => {
		siteList.sites = [named('newznab'), named('unit3d')];
		const f = emptyForm();
		f.format = 'site';
		f.seed_ratio = 2;
		pickSite(f, 'n-newznab');
		expect([formBody(f).protocol, formBody(f).min_seeders, (formBody(f).limits as Record<string, unknown>).seed_goal, freeleechKnown(f)]).toEqual(['usenet', 0, {}, false]);
		pickSite(f, 'n-unit3d');
		expect([formBody(f).protocol, freeleechKnown(f)]).toEqual(['torrent', true]);
		siteList.sites = null;
	});

	it('the kind of download follows the kind of feed, there and back', () => {
		siteList.sites = [named('newznab')];
		const f = emptyForm();
		switchFormat(f, 'site');
		pickSite(f, 'n-newznab');
		const seen = [f.protocol];
		for (const to of ['torznab', 'site'] as const) {
			switchFormat(f, to);
			seen.push(f.protocol);
		}
		expect(seen).toEqual(['usenet', 'torrent', 'usenet']);
		siteList.sites = null;
	});

	it('a key typed for one site is not carried to another one', () => {
		siteList.sites = [named('newznab'), { ...named('unit3d'), sign_in: 'none' }];
		const f = emptyForm();
		f.format = 'site';
		pickSite(f, 'n-newznab');
		f.api_key = 'mine';
		pickSite(f, 'n-newznab');
		expect(f.api_key).toBe('mine');
		pickSite(f, 'n-unit3d');
		expect(formBody(f).api_key).toBe('');
		siteList.sites = null;
	});

	it('a feed typed by hand after picking a site has none of that site\'s words', () => {
		siteList.sites = [named('unit3d')];
		const f = emptyForm();
		switchFormat(f, 'site');
		pickSite(f, 'n-unit3d');
		expect(keySiteOf(f)?.id).toBe('n-unit3d');
		switchFormat(f, 'rss');
		expect(keySiteOf(f)).toBeUndefined();
		expect(keySiteOf({ ...f, named_site: 'n-unit3d' })?.id).toBe('n-unit3d');
		siteList.sites = null;
	});
});

describe('a site with a password', () => {
	const site: BuiltInSite = { ...named('unit3d'), id: 'pw', uses: undefined, sign_in: 'password', second_name: 'PIN' };
	it('sends user name, password and second secret, or only the cookie', () => {
		siteList.sites = [site];
		const f = emptyForm();
		switchFormat(f, 'site');
		pickSite(f, 'pw');
		Object.assign(f, { site_user: ' me ', api_key: ' made up ', site_secret: '1' });
		expect(formBody(f)).toMatchObject({ site_login: 'passkey', site_user: 'me', api_key: ' made up ', site_secret: '1' });
		f.site_login = 'cookie';
		expect(formBody(f)).toMatchObject({ site_login: 'cookie', site_agent: '' });
		expect(Object.keys(formBody(f)).filter((k) => ['site_user', 'site_secret'].includes(k))).toEqual([]);
		siteList.sites = null;
	});

	it('an AvistaZ site is a torrent site that knows freeleech and takes no cookie', () => {
		siteList.sites = [{ ...site, id: 'az', uses: 'avistaz', second_name: 'PID' }, site];
		const f = emptyForm();
		switchFormat(f, 'site');
		pickSite(f, 'az');
		Object.assign(f, { site_user: 'me', api_key: 'made up', site_secret: 'p' });
		expect(formBody(f)).toMatchObject({ protocol: 'torrent', site: 'az', site_login: 'passkey', site_user: 'me', site_secret: 'p' });
		expect([freeleechKnown(f), tokenSite('az'), tokenSite('pw')]).toEqual([true, true, false]);
		siteList.sites = null;
	});
});
