import type { SourceHealth, SourceView } from './types.ts';
import type { Tone } from '../core/format.ts';
import { t } from '#lib/core/i18n/i18n.svelte.ts';
import { siteList, type BuiltInSite } from './site-list.svelte.ts';

export interface SourceForm {
	name: string;
	format: 'torznab' | 'newznab' | 'rss' | 'site';
	// site is the built-in site a site Source reads.
	site: string;
	// site_user is the person's user id on a built-in site that asks for one beside the key.
	named_site: string;
	site_user: string;
	// site_login is how a password site signs in: the password ("passkey" here), or a browser cookie.
	// 'passkey' also stands for the password of a site that signs in with one.
	site_login: 'passkey' | 'cookie';
	// site_secret is the second secret some sites ask beside the password.
	site_secret: string;
	// site_agent is the browser user agent sent with the cookie.
	site_agent: string;
	protocol: 'torrent' | 'usenet';
	url: string;
	api_key: string;
	feed: boolean;
	auto_search: boolean;
	hand_search: boolean;
	kinds: string[];
	min_seeders: number;
	freeleech_only: boolean;
	priority: number;
	searches_per_window: number;
	// grabs_per_window is kept as it came: the form has no field for it, and saving must not clear it.
	grabs_per_window: number;
	window_hours: number;
	gap_ms: number;
	timeout_s: number;
	// Seed goal: empty is unset. Times are hours, as on the Downloader.
	seed_ratio: number | '' | null;
	seed_hours: number | '' | null;
	pack_hours: number | '' | null;
	pack_ratio: number | '' | null;
	allow_local_network: boolean;
	proxy: string;
	proxy_password: string;
	proxy_allow_local_network: boolean;
	tags: string[];
	only_if_empty: boolean;
	// multi_languages: what MULTi means on this Source, as typed ("fr, en").
	multi_languages: string;
	// no_language_languages: the audio languages a release here carries when its name shows none, as typed ("uk").
	no_language_languages: string;
	downloader_id: number;
}

// Getters, so each line follows the language picked when it is read.
export const healthWords: Record<SourceHealth['state'], string> = {
	get working() { return t('sources.health.working'); },
	get unreachable() { return t('sources.health.unreachable'); },
	get auth_failed() { return t('sources.health.authFailed'); },
	get disabled() { return t('sources.health.disabled'); }
};

export const opWords: Record<string, string> = {
	get caps() { return t('sources.op.caps'); },
	get search() { return t('sources.op.search'); },
	get feed() { return t('sources.op.feed'); },
	get test() { return t('sources.op.test'); }
};

export function sourceTone(state: string): Tone {
	if (state === 'working') return 'ok';
	if (state === 'disabled') return 'idle';
	return 'fail';
}

export function ms(n: number | null | undefined): string {
	if (!n) return '—';
	if (n < 1000) return `${Math.round(n)} ms`;
	return `${(n / 1000).toFixed(1)} s`;
}

export function uses(s: Pick<SourceView, 'use_for' | 'only_if_empty'>): string {
	const out: string[] = [];
	if (s.use_for?.feed) out.push(t('sources.uses.feed'));
	if (s.use_for?.auto_search) out.push(t('sources.uses.auto'));
	if (s.use_for?.hand_search) out.push(t('sources.uses.hand'));
	if (s.only_if_empty && (s.use_for?.auto_search || s.use_for?.hand_search)) out.push(t('sources.uses.onlyIfEmpty'));
	return out.length ? out.join(' · ') : t('sources.uses.none');
}

export function emptyForm(): SourceForm {
	return {
		name: '',
		format: 'torznab',
		site: '',
		named_site: '',
		site_user: '',
		site_login: 'passkey',
		site_secret: '',
		site_agent: '',
		protocol: 'torrent',
		url: '',
		api_key: '',
		feed: true,
		auto_search: true,
		hand_search: true,
		only_if_empty: false,
		kinds: ['movie', 'tv', 'music'],
		min_seeders: 1,
		freeleech_only: false,
		priority: 25,
		searches_per_window: 0,
		grabs_per_window: 0,
		window_hours: 1,
		gap_ms: 0,
		timeout_s: 30,
		seed_ratio: '',
		seed_hours: '',
		pack_hours: '',
		pack_ratio: '',
		allow_local_network: false,
		proxy: '',
		proxy_password: '',
		proxy_allow_local_network: false,
		tags: [],
		multi_languages: '',
		no_language_languages: '',
		downloader_id: 0
	};
}

export function formFrom(s: SourceView): SourceForm {
	const f = emptyForm();
	return {
		...f,
		name: s.name,
		format: s.format === 'bridge' || s.format === 'irc' ? 'torznab' : s.format,
		site: s.site ?? '',
		named_site: s.named_site ?? '',
		site_user: s.site_user ?? '',
		site_login: s.site_login === 'cookie' ? 'cookie' : 'passkey',
		site_secret: s.site_secret ?? '',
		site_agent: s.site_agent ?? '',
		protocol: s.protocol,
		url: s.url,
		api_key: s.api_key,
		feed: s.use_for?.feed ?? false,
		auto_search: s.use_for?.auto_search ?? false,
		hand_search: s.use_for?.hand_search ?? false,
		only_if_empty: s.only_if_empty ?? false,
		kinds: s.kinds ?? [],
		min_seeders: s.min_seeders ?? 0,
		freeleech_only: s.limits?.freeleech_only ?? false,
		priority: s.priority,
		searches_per_window: s.limits?.searches_per_window ?? 0,
		grabs_per_window: s.limits?.grabs_per_window ?? 0,
		window_hours: s.limits?.window_seconds ? s.limits.window_seconds / 3600 : 1,
		gap_ms: s.limits?.gap_ms ?? 0,
		timeout_s: s.limits?.timeout_ms ? s.limits.timeout_ms / 1000 : 30,
		seed_ratio: s.limits?.seed_goal?.ratio ?? '',
		seed_hours: hoursOf(s.limits?.seed_goal?.minutes),
		pack_hours: hoursOf(s.limits?.seed_goal?.pack_minutes),
		pack_ratio: s.limits?.seed_goal?.pack_ratio ?? '',
		allow_local_network: s.allow_local_network,
		proxy: s.proxy,
		proxy_password: s.proxy_password,
		proxy_allow_local_network: s.proxy_allow_local_network,
		tags: [...(s.tags ?? [])],
		multi_languages: (s.multi_languages ?? []).join(', '),
		no_language_languages: (s.no_language_languages ?? []).join(', '),
		downloader_id: s.downloader_id ?? 0
	};
}

// The built-in sites offered first to someone setting up Sources: open to
// anyone, no bot check, and between them covering movies, shows, music and anime.
const suggested = ['knaben', 'thepiratebay', 'yts', 'eztv', 'nyaa', 'subsplease'];
// Sites mostly for anime.
const animeSites = ['subsplease', 'nyaa', 'acgrip', 'mikan', 'tokyotoshokan', 'bangumimoe'];

// siteByID finds a site on the server's list; none before the list is read, or once the site left it.
export function siteByID(id: string): BuiltInSite | undefined {
	return siteList.sites?.find((x) => x.id === id);
}

// passwordSite says whether a site signs in with a user name and a password.
export const passwordSite = (id: string) => siteByID(id)?.sign_in === 'password';

// tokenSite says whether a password site trades the password for a token, so a browser cookie is no use there.
export const tokenSite = (id: string) => siteByID(id)?.uses === 'avistaz';

// asksUser says whether a site takes a user id beside the key.
export const asksUser = (id: string) => !!siteByID(id)?.user;

// userLabel is the field's name in the site's own words; the usual one is translated.
export function userLabel(id: string): string {
	const own = siteByID(id)?.user ?? '';
	return !own || own.toLowerCase() === 'user id' ? t('settings.sources.siteUserLabel') : own[0].toUpperCase() + own.slice(1);
}

// noSiteList says the list of sites hasn't arrived: only the type a person adds by address is there.
export const noSiteList = () => !!siteList.sites && siteList.sites.every((s) => s.id === 'unit3d');

// cookieSite says whether a built-in site signs in only with the browser cookie.
export const cookieSite = (id: string) => siteByID(id)?.sign_in === 'cookie';

// SiteChoice is a site as the pickers show it: key says it asks for something of the person's own.
export type SiteChoice = BuiltInSite & { key: boolean; anime: boolean; language: string; suggested: boolean };
export type SiteFilter = 'all' | 'movie' | 'tv' | 'music' | 'anime';

// fold keeps letters and digits only, so "ThePirateBay" and "The Pirate Bay (Prowlarr)" meet.
const fold = (s: string) => s.toLowerCase().replace(/[^\p{L}\p{N}]/gu, '');

// languageOf is the language a site's releases are mostly in when none are English.
function languageOf(id: string): string {
	const all = siteList.facts[id]?.languages ?? [];
	return all.includes('en') ? '' : (all[0] ?? '');
}

// allSites is every built-in site, the suggested ones first.
export function allSites(): SiteChoice[] {
	return (siteList.sites ?? [])
		.map((s) => ({ ...s, key: s.sign_in !== 'none', anime: animeSites.includes(s.id), language: languageOf(s.id), suggested: suggested.includes(s.id) }))
		.sort((x, y) => (x.suggested === y.suggested ? 0 : x.suggested ? -1 : 1) || suggested.indexOf(x.id) - suggested.indexOf(y.id));
}

// siteTaken finds the Source a built-in site was already added as.
// A site that came in through Jackett or Prowlarr is an ordinary feed, so it is
// also known by its name. Any number of UNIT3D trackers can be added.
export function siteTaken<T extends { site?: string; named_site?: string; name: string }>(s: Pick<SiteChoice, 'id' | 'name'>, have: readonly T[]): T | undefined {
	return s.id === 'unit3d' ? undefined : have.find((h) => h.site === s.id || h.named_site === s.id || fold(h.name).startsWith(fold(s.name)));
}

// siteChoices is every built-in site not added yet.
export function siteChoices(have: readonly { site?: string; named_site?: string; name: string }[]): SiteChoice[] {
	return allSites().filter((s) => !siteTaken(s, have));
}

// siteFits says whether a site belongs under a media filter; anime sites stay out of Movies and TV shows.
export function siteFits(s: Pick<SiteChoice, 'kinds' | 'anime'>, f: SiteFilter): boolean {
	if (f === 'all') return true;
	if (f === 'anime') return s.anime;
	return !s.anime && s.kinds.includes(f);
}

// siteProtocol is what a built-in site's releases are downloaded by.
export const siteProtocol = (id: string) => (siteByID(id)?.uses === 'newznab' ? 'usenet' : 'torrent');

// pickSite fills a new form with a built-in site's address and limits.
export function pickSite(f: SourceForm, id: string): void {
	const s = siteByID(id);
	if (!s) return;
	const before = siteByID(f.site);
	// A key belongs to the site it was typed for.
	if (f.site !== s.id) f.api_key = '';
	f.site = s.id;
	f.protocol = siteProtocol(s.id);
	f.url = s.url;
	if (!f.name.trim() || f.name === before?.name) f.name = s.name;
	f.kinds = [...s.kinds];
	f.gap_ms = s.gap_ms;
	f.searches_per_window = s.per_hour;
	f.window_hours = 1;
	f.timeout_s = s.timeout_ms / 1000;
}

// switchFormat changes a form's kind of feed. A picked site says what it
// downloads by; a feed typed by hand after one starts as a torrent feed.
export function switchFormat(f: SourceForm, to: SourceForm['format']): void {
	if (to === 'site' && f.site) f.protocol = siteProtocol(f.site);
	else if (f.format === 'site' && to !== 'site') f.protocol = 'torrent';
	f.format = to;
}

// freeleechKnown says the Source marks freeleech torrents: a torrent Torznab feed, a UNIT3D tracker or an AvistaZ site, also one picked by name.
export function freeleechKnown(f: Pick<SourceForm, 'format' | 'protocol' | 'site'>): boolean {
	return (f.format === 'torznab' && f.protocol === 'torrent') || (f.format === 'site' && (f.site === 'unit3d' || ['unit3d', 'torznab', 'avistaz'].includes(siteByID(f.site)?.uses ?? '')));
}

// An rss Source only feeds.
// codeList reads typed language codes ("fr, en") into a list.
function codeList(v: string): string[] {
	return v
		.split(/[\s,;]+/)
		.map((c) => c.trim().toLowerCase())
		.filter(Boolean);
}

// keySiteOf is the list's entry whose words for the key the form shows: the site picked now, or the one a saved Source was added as.
export const keySiteOf = (f: Pick<SourceForm, 'format' | 'site' | 'named_site'>) => siteByID(f.named_site || (f.format === 'site' ? f.site : ''));

// feedOnly says the Source can't be searched: an rss feed, also one picked by name.
export const feedOnly = (f: Pick<SourceForm, 'format' | 'site'>) => f.format === 'rss' || (f.format === 'site' && siteByID(f.site)?.uses === 'rss');

export function formBody(f: SourceForm): Record<string, unknown> {
	const rss = feedOnly(f);
	return {
		name: f.name.trim(),
		format: f.format,
		...(f.format === 'site' ? { site: f.site } : {}),
		...(f.format === 'site' && asksUser(f.site) ? { site_user: f.site_user.trim() } : {}),
		...(f.format === 'site' && passwordSite(f.site)
			? f.site_login === 'cookie'
				? { site_login: 'cookie', site_agent: f.site_agent.trim() }
				: { site_login: 'passkey', site_user: f.site_user.trim(), ...(passwordSite(f.site) && f.site_secret ? { site_secret: f.site_secret } : {}) }
			: f.format === 'site' && cookieSite(f.site)
				? { site_agent: f.site_agent.trim() }
				: {}),
		protocol: f.format === 'site' ? siteProtocol(f.site) : f.protocol,
		url: f.url.trim(),
		api_key: f.api_key,
		use_for: { feed: f.feed, auto_search: rss ? false : f.auto_search, hand_search: rss ? false : f.hand_search },
		only_if_empty: rss ? false : f.only_if_empty,
		kinds: f.kinds,
		min_seeders: f.protocol === 'torrent' ? Number(f.min_seeders) || 0 : 0,
		priority: Number(f.priority) || 25,
		limits: {
			searches_per_window: Number(f.searches_per_window) || 0,
			...(f.grabs_per_window > 0 ? { grabs_per_window: f.grabs_per_window } : {}),
			window_seconds: Math.round((Number(f.window_hours) || 0) * 3600),
			gap_ms: Number(f.gap_ms) || 0,
			timeout_ms: Math.round((Number(f.timeout_s) || 0) * 1000),
			...(freeleechKnown(f) && f.freeleech_only ? { freeleech_only: true } : {}),
			seed_goal: (f.format === 'site' ? siteProtocol(f.site) : f.protocol) === 'torrent' ? seedGoalOf(f) : {}
		},
		allow_local_network: f.allow_local_network,
		proxy: f.proxy.trim(),
		proxy_password: f.proxy_password,
		proxy_allow_local_network: f.proxy_allow_local_network,
		tags: f.tags,
		multi_languages: codeList(f.multi_languages),
		no_language_languages: codeList(f.no_language_languages),
		downloader_id: Number(f.downloader_id) || 0
	};
}

// sendToChoices lists the Downloaders a Source of this kind may send to, and
// says when the chosen one is gone (removed), so grabs now go to any.
export function sendToChoices(
	all: { id: number; name: string; protocol: string }[],
	protocol: string,
	chosen: number
): { choices: { id: number; name: string }[]; missing: boolean } {
	const choices = all.filter((d) => d.protocol === protocol).map((d) => ({ id: d.id, name: d.name }));
	return { choices, missing: chosen > 0 && !choices.some((d) => d.id === chosen) };
}

export function barHeight(n: number, most: number): number {
	if (!most || n <= 0) return 0;
	return Math.max(4, Math.round((n / most) * 100));
}

// hoursOf shows stored minutes as hours; '' when unset.
function hoursOf(min: number | undefined): number | '' {
	return min ? Math.round((min / 60) * 100) / 100 : '';
}

type SeedGoal = { ratio?: number; minutes?: number; pack_minutes?: number; pack_ratio?: number };

// seedGoalOf is the form's seed goal; an empty one clears the stored goal.
export function seedGoalOf(f: Pick<SourceForm, 'seed_ratio' | 'seed_hours' | 'pack_hours' | 'pack_ratio'>): SeedGoal {
	const out: SeedGoal = {};
	const set = (v: number | '' | null) => v != null && v !== '' && Number(v) > 0;
	if (set(f.seed_ratio)) out.ratio = Number(f.seed_ratio);
	if (set(f.seed_hours)) out.minutes = Math.max(1, Math.round(Number(f.seed_hours) * 60));
	if (set(f.pack_ratio)) out.pack_ratio = Number(f.pack_ratio);
	if (set(f.pack_hours)) out.pack_minutes = Math.max(1, Math.round(Number(f.pack_hours) * 60));
	return out;
}
