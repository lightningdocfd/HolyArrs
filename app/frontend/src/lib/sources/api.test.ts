import { describe, expect, it } from 'vitest';
import { barHeight, emptyForm, formBody, formFrom, ms, seedGoalOf, sendToChoices, sourceTone, uses } from './api.ts';
import { siteList, takeSites } from './site-list.svelte.ts';
import { shippedSites } from './sites-for-tests.ts';
import type { SourceView } from './types.ts';

takeSites(shippedSites());

const saved: SourceView = {
	id: 3,
	name: 'Lab',
	protocol: 'torrent',
	format: 'torznab',
	url: 'http://lab/api',
	api_key: '••••••••',
	use_for: { feed: true, auto_search: false, hand_search: true },
	kinds: ['movie'],
	categories: { movie: [2000] },
	min_seeders: 2,
	limits: { searches_per_window: 100, window_seconds: 7200, timeout_ms: 15000 },
	state: 'enabled',
	health: { state: 'working', text: 'Working.' },
	priority: 10,
	allow_local_network: true,
	proxy: 'socks5://me@10.0.0.2:1080',
	proxy_password: '••••••••',
	proxy_allow_local_network: true,
	summary: { last_success: null, last_failure: null, calls_24h: 0, failures_24h: 0, avg_ms_24h: 0 }
};

describe('sources', () => {
	it('shows the right tone for each Source state', () => {
		expect(sourceTone('working')).toBe('ok');
		expect(sourceTone('disabled')).toBe('idle');
		expect(sourceTone('auth_failed')).toBe('fail');
		expect(sourceTone('unreachable')).toBe('fail');
	});

	it('shows a response time in ms or seconds', () => {
		expect(ms(0)).toBe('—');
		expect(ms(240)).toBe('240 ms');
		expect(ms(1500)).toBe('1.5 s');
	});

	it('lists what a Source is used for', () => {
		expect(uses(saved)).toBe('RSS monitoring · search by hand');
		expect(uses({ use_for: { feed: false, auto_search: false, hand_search: false } })).toBe('not used');
	});

	it('round-trips a saved Source through the form', () => {
		const b = formBody(formFrom(saved));
		expect(b.api_key).toBe('••••••••');
		expect(b.limits).toEqual({ searches_per_window: 100, window_seconds: 7200, gap_ms: 0, timeout_ms: 15000, seed_goal: {} });
		expect(b.use_for).toEqual({ feed: true, auto_search: false, hand_search: true });
		expect(b.priority).toBe(10);
		expect(b.proxy).toBe('socks5://me@10.0.0.2:1080');
	});

	it('round-trips the languages a name without one carries (#439)', () => {
		expect(emptyForm().no_language_languages).toBe('');
		const f = formFrom({ ...saved, no_language_languages: ['uk'] });
		expect(f.no_language_languages).toBe('uk');
		expect(formBody({ ...f, no_language_languages: ' UK, it;' }).no_language_languages).toEqual(['uk', 'it']);
	});

	it('keeps the Downloader a Source sends to', () => {
		expect(emptyForm().downloader_id).toBe(0);
		expect(formBody(formFrom({ ...saved, downloader_id: 4 })).downloader_id).toBe(4);
	});

	it('offers only live Downloaders of the same kind and spots a removed one', () => {
		const list = [
			{ id: 1, name: 'Public', protocol: 'torrent' },
			{ id: 2, name: 'SAB', protocol: 'usenet' }
		];
		expect(sendToChoices(list, 'torrent', 1)).toEqual({ choices: [{ id: 1, name: 'Public' }], missing: false });
		expect(sendToChoices(list, 'torrent', 9).missing).toBe(true);
		expect(sendToChoices(list, 'torrent', 0).missing).toBe(false);
	});

	it('keeps an rss Source to the newest list', () => {
		const f = { ...emptyForm(), name: ' Feed ', format: 'rss' as const, url: 'https://x/rss?passkey=1' };
		const b = formBody(f);
		expect(b.name).toBe('Feed');
		expect(b.use_for).toEqual({ feed: true, auto_search: false, hand_search: false });
	});

	it('drops seeders for usenet', () => {
		expect(formBody({ ...emptyForm(), protocol: 'usenet', min_seeders: 5 }).min_seeders).toBe(0);
	});

	it('draws each day bar in proportion to the busiest day', () => {
		expect(barHeight(0, 10)).toBe(0);
		expect(barHeight(10, 10)).toBe(100);
		expect(barHeight(1, 1000)).toBe(4);
		expect(barHeight(3, 0)).toBe(0);
	});
});

describe('source health by reason', async () => {
	const { healthTone, healthWord, pausedUntil } = await import('./health.ts');
	it('shows the reason a Source waits', () => {
		expect(healthWord({ state: 'unreachable', reason: 'slowed' })).toBe('Slowed down');
		expect(healthTone({ state: 'unreachable', reason: 'slowed' })).toBe('wait');
		expect(healthWord({ state: 'unreachable', reason: 'blocked' })).toBe('Blocked');
		expect(healthWord({ state: 'auth_failed', reason: 'key' })).toBe('Key refused');
		expect(healthTone({ state: 'unreachable', reason: 'down' })).toBe('fail');
	});
	it('shows the state when there is no reason', () => {
		expect(healthWord({ state: 'working' })).toBe('Working');
		expect(healthTone({ state: 'disabled' })).toBe('idle');
		expect(healthWord({ state: 'unreachable' })).toBe('Unreachable');
	});
	it('shows when a paused Source tries again', () => {
		expect(pausedUntil({})).toBe('');
		expect(pausedUntil({ until: 'nope' })).toBe('');
		expect(pausedUntil({ until: '2026-11-02T14:05:00Z' })).toMatch(/^Paused until /);
	});
});

describe('a built-in site that asks for a user id', async () => {
	const { pickSite, siteByID } = await import('./api.ts');
	it('sends the user id beside the passkey for IPTorrents only', () => {
		const f = emptyForm();
		f.format = 'site';
		pickSite(f, 'iptorrents');
		f.site_user = ' 2134 ';
		f.api_key = 'passkey';
		expect(formBody(f)).toMatchObject({ site: 'iptorrents', site_user: '2134', api_key: 'passkey', protocol: 'torrent' });
		pickSite(f, 'knaben');
		expect(formBody(f)).not.toHaveProperty('site_user');
		expect(siteList.sites!.filter((s) => s.user).map((s) => s.id)).toEqual(['iptorrents']);
	});
	it('names the user id field as the site does', async () => {
		const { userLabel } = await import('./api.ts');
		expect(userLabel('iptorrents')).toBe('User ID');
		const site = siteList.sites!.find((s) => s.id === 'iptorrents')!;
		const was = site.user;
		site.user = 'member number';
		expect(userLabel('iptorrents')).toBe('Member number');
		site.user = was;
	});
	it('signs in to TorrentDay with the browser cookie and its user agent only', async () => {
		const { cookieSite } = await import('./api.ts');
		expect(siteList.sites!.filter((s) => cookieSite(s.id)).map((s) => s.id)).toEqual(['hd-space', 'immortalseed', 'iptorrents-cookie', 'torrentday', 'torrentleech']);
		expect(cookieSite('nope')).toBe(false);
		const f = emptyForm();
		f.format = 'site';
		pickSite(f, 'torrentday');
		f.api_key = 'uid=1; pass=x';
		f.site_agent = ' Mozilla/5.0 ';
		const body = formBody(f);
		expect(body).toMatchObject({ site: 'torrentday', url: 'https://www.torrentday.com', api_key: 'uid=1; pass=x', site_agent: 'Mozilla/5.0', protocol: 'torrent' });
		expect(body).not.toHaveProperty('site_login');
		expect(body).not.toHaveProperty('site_user');
		expect(f).toMatchObject({ gap_ms: 3000, searches_per_window: 60, kinds: ['movie', 'tv', 'music'] });
		pickSite(f, 'knaben');
		expect(formBody(f)).not.toHaveProperty('site_agent');
	});
	it('offers YTS as a public movie source with its current API address', () => {
		const f = emptyForm();
		f.format = 'site';
		pickSite(f, 'yts');
		expect(f).toMatchObject({ name: 'YTS', site: 'yts', url: 'https://movies-api.accel.li', kinds: ['movie'], gap_ms: 2500, searches_per_window: 100 });
		expect(formBody(f)).toMatchObject({ format: 'site', site: 'yts', protocol: 'torrent' });
		expect(siteByID('yts')?.sign_in).toBe('none');
	});
	it('shows the stored user id when a Source is edited', () => {
		const view = { name: 'IPT', format: 'site', site: 'iptorrents', site_user: '2134', protocol: 'torrent', url: 'https://iptorrents.com', api_key: 'kept', priority: 25 } as unknown as SourceView;
		expect(formFrom(view).site_user).toBe('2134');
		expect(formFrom({ ...view, site_user: undefined }).site_user).toBe('');
		expect(formFrom(view).site_login).toBe('passkey');
	});
	it('sends the browser cookie of the cookie site with its user agent and no user id', () => {
		const f = emptyForm();
		f.format = 'site';
		pickSite(f, 'iptorrents-cookie');
		f.site_agent = ' Mozilla/5.0 ';
		f.api_key = 'uid=1; pass=x';
		const body = formBody(f);
		expect(body).toMatchObject({ site_agent: 'Mozilla/5.0', api_key: 'uid=1; pass=x' });
		expect(body).not.toHaveProperty('site_user');
		expect(body).not.toHaveProperty('site_login');
	});
});

describe('seed goal (#948)', () => {
	it('turns hours into minutes and drops empty parts', () => {
		expect(seedGoalOf({ seed_ratio: 1.5, seed_hours: 72, pack_hours: '', pack_ratio: '' })).toEqual({ ratio: 1.5, minutes: 4320 });
		expect(seedGoalOf({ seed_ratio: '', seed_hours: null, pack_hours: 0, pack_ratio: 0 })).toEqual({});
		expect(seedGoalOf({ seed_ratio: -1, seed_hours: 0.001, pack_hours: 168, pack_ratio: 3 })).toEqual({ minutes: 1, pack_minutes: 10080, pack_ratio: 3 });
	});
	it('reads a stored goal back as hours', () => {
		const f = formFrom({ ...saved, limits: { seed_goal: { ratio: 2, minutes: 90, pack_minutes: 600, pack_ratio: 3 } } });
		expect([f.seed_ratio, f.seed_hours, f.pack_hours, f.pack_ratio]).toEqual([2, 1.5, 10, 3]);
		expect(formBody(f).limits).toMatchObject({ seed_goal: { ratio: 2, minutes: 90, pack_minutes: 600, pack_ratio: 3 } });
	});
	it('sends an empty goal for Usenet so none is kept', () => {
		const f = { ...emptyForm(), protocol: 'usenet' as const, seed_ratio: 3 };
		expect((formBody(f).limits as { seed_goal: unknown }).seed_goal).toEqual({});
	});
});

it('keeps a pick limit set elsewhere when the form is saved (#1719)', () => {
	const src = { ...saved, limits: { ...saved.limits, grabs_per_window: 7 } };
	expect((formBody(formFrom(src)).limits as { grabs_per_window?: number }).grabs_per_window).toBe(7);
	expect(formBody(formFrom(saved)).limits).not.toHaveProperty('grabs_per_window');
});

it('freeleech only is sent for torrent Torznab Sources and left out otherwise (#1289)', () => {
	const on = { ...emptyForm(), freeleech_only: true };
	expect((formBody(on).limits as { freeleech_only?: boolean }).freeleech_only).toBe(true);
	expect(formBody({ ...on, protocol: 'usenet' as const }).limits).not.toHaveProperty('freeleech_only');
	expect(formBody(emptyForm()).limits).not.toHaveProperty('freeleech_only');
});

describe('siteChoices', () => {
	it('lists every built-in site, the suggested open ones first', async () => {
		const { siteChoices } = await import('./api.ts');
		const all = siteChoices([]);
		expect(all.map((s) => s.id).sort()).toEqual(siteList.sites!.map((s) => s.id).sort());
		const first = all.filter((s) => s.suggested);
		expect(all.slice(0, first.length)).toEqual(first);
		for (const s of first) expect(s).toMatchObject({ key: false });
	});

	it('drops sites already added, also when they came in through Prowlarr or Jackett', async () => {
		const { siteChoices } = await import('./api.ts');
		const ids = siteChoices([{ site: 'yts', name: 'Films' }, { name: 'ThePirateBay (Prowlarr)' }, { name: 'nyaa.si' }, { name: 'My own feed' }]).map((s) => s.id);
		expect(ids).not.toContain('yts');
		expect(ids).not.toContain('thepiratebay');
		expect(ids).not.toContain('nyaa');
		expect(ids).toContain('knaben');
	});

	it('files anime sites under Anime only, and the rest by what they serve', async () => {
		const { siteChoices, siteFits } = await import('./api.ts');
		const all = siteChoices([]);
		const under = (f: 'movie' | 'tv' | 'music' | 'anime') => all.filter((s) => siteFits(s, f)).map((s) => s.id);
		expect(under('anime')).toContain('nyaa');
		expect(under('tv')).not.toContain('nyaa');
		expect(under('tv')).toContain('eztv');
		expect(under('movie')).toContain('yts');
		expect(under('music')).not.toContain('yts');
		expect(all.filter((s) => siteFits(s, 'all'))).toHaveLength(all.length);
	});
});

describe('a site that comes with a newer list', () => {
	const fresh = { id: 'fresh', name: 'Fresh', url: 'https://fresh.example', private: true, sign_in: 'cookie' as const, kinds: ['movie'], gap_ms: 5000, per_hour: 60, timeout_ms: 30000 };
	it('is offered last, by its own facts, and fills the form', async () => {
		const { cookieSite, pickSite, siteChoices } = await import('./api.ts');
		const shipped = shippedSites();
		takeSites({ sites: [...shipped.sites, fresh], facts: { ...shipped.facts, fresh: { about: 'x', languages: ['pl'] } } });
		expect(siteChoices([]).at(-1)).toMatchObject({ id: 'fresh', key: true, language: 'pl', suggested: false });
		const f = { ...emptyForm(), format: 'site' as const };
		pickSite(f, 'fresh');
		f.site_agent = 'UA';
		expect(cookieSite('fresh')).toBe(true);
		expect(formBody(f)).toMatchObject({ site: 'fresh', name: 'Fresh', url: 'https://fresh.example', site_agent: 'UA', limits: { gap_ms: 5000, searches_per_window: 60, timeout_ms: 30000 } });
		// The site leaves the list again: the open form keeps what it has.
		takeSites(shipped);
		expect(cookieSite('fresh')).toBe(false);
		expect(formBody(f)).toMatchObject({ site: 'fresh', url: 'https://fresh.example' });
		pickSite(f, 'fresh');
		expect(f.site).toBe('fresh');
	});
	it('offers nothing, and breaks nothing, before the list is read', async () => {
		const { pickSite, siteChoices } = await import('./api.ts');
		siteList.sites = null;
		const f = emptyForm();
		pickSite(f, 'knaben');
		expect([siteChoices([]), f.site]).toEqual([[], '']);
		takeSites(shippedSites());
	});
});

describe('freeleech only', () => {
	it('adds a site its card names as a type HolyArrs reads (#3373)', async () => {
		const { feedOnly, freeleechKnown, pickSite } = await import('./api.ts');
		const answer = shippedSites();
		const named = (uses: 'torznab' | 'newznab' | 'unit3d' | 'rss') => ({ id: `n-${uses}`, name: uses, url: 'https://n.test', private: true, sign_in: 'key' as const, uses, kinds: ['movie', 'music'], gap_ms: 5000, per_hour: 60, timeout_ms: 30000 });
		takeSites({ ...answer, sites: [...answer.sites, named('torznab'), named('newznab'), named('unit3d'), named('rss')] });
		const body = (id: string) => {
			const f = emptyForm();
			f.format = 'site';
			pickSite(f, id);
			return { f, b: formBody(f) };
		};
		expect(body('n-newznab').b).toMatchObject({ format: 'site', site: 'n-newznab', protocol: 'usenet', url: 'https://n.test', kinds: ['movie', 'music'] });
		expect(body('n-torznab').b).toMatchObject({ protocol: 'torrent', use_for: { feed: true, auto_search: true, hand_search: true } });
		expect(body('n-rss').b.use_for).toEqual({ feed: true, auto_search: false, hand_search: false });
		expect(['n-torznab', 'n-newznab', 'n-unit3d', 'n-rss'].map((id) => freeleechKnown(body(id).f))).toEqual([true, false, true, false]);
		expect(['n-torznab', 'n-rss', 'knaben'].map((id) => feedOnly(body(id).f))).toEqual([false, true, false]);
		const { siteTaken } = await import('./api.ts');
		expect(siteTaken({ id: 'n-unit3d', name: 'Lat' }, [{ site: 'unit3d', named_site: 'n-unit3d', name: 'Mine' }])).toBeTruthy();
		expect(formFrom({ ...saved, format: 'rss', named_site: 'n-rss' }).named_site).toBe('n-rss');
		takeSites(answer);
	});

	it('is offered for torrent Torznab feeds and UNIT3D trackers', async () => {
		const { freeleechKnown } = await import('./api.ts');
		expect(freeleechKnown({ format: 'site', protocol: 'torrent', site: 'unit3d' })).toBe(true);
		expect(freeleechKnown({ format: 'torznab', protocol: 'torrent', site: '' })).toBe(true);
		expect(freeleechKnown({ format: 'site', protocol: 'torrent', site: 'knaben' })).toBe(false);
		expect(freeleechKnown({ format: 'torznab', protocol: 'usenet', site: '' })).toBe(false);
	});
});
