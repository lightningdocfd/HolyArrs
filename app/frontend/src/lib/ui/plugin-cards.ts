// Home cards, title page sections and pages that running plugins add. A plugin sends plain data;
// HolyArrs draws it, so no plugin markup or script ever runs in the app's own page.
import { api } from '#lib/core/api.ts';
import { to } from '#lib/core/paths.ts';
import type { MenuItem } from './Menu.svelte';

export interface CardRow {
	/** A short figure drawn large in front of text, like the Home tiles' numbers. */
	value?: string;
	text: string;
	sub?: string;
	title_id?: number;
	link?: string;
}
export interface PluginCard {
	plugin: string;
	title: string;
	rows: CardRow[];
}
export interface PluginPageEntry {
	plugin: string;
	/** The plugin's own name; the id when it has none. */
	plugin_name?: string;
	id: string;
	title: string;
	/** The kinds of title whose menu also offers this page. */
	on_titles?: TitleKind[];
	/** Who besides the owner may open it (told to the owner only). */
	for?: 'admins' | 'everyone';
	kids?: boolean;
	/** The owner put it in the sidebar. */
	pinned?: boolean;
	/** Where the owner put it, over the plugin's suggestion: after that row, or at the top of the section. */
	place?: PagePlace;
	/** Where the plugin suggests it sits there; lower weights come first. */
	sidebar?: { section: string; heading?: string; section_weight?: number; weight?: number };
}

export interface PagePlace {
	section: string;
	/** The address of the row it goes after; none is the top. */
	after?: string;
}

export type TitleKind = 'movie' | 'show' | 'episode';

/** The episode a page is opened for, with the files HolyArrs has of it. */
export interface EpisodeRef {
	id: number;
	files: number[];
}

/** At most this many files of an episode go into a page's address. */
const mostFiles = 20;

// The page a plugin card's Open button shows: the plugin's first page that works on its own. A page for a title's menu
// needs a title, so it is used only when the plugin has no other page.
export function mainPage(pages: PluginPageEntry[], plugin: string): PluginPageEntry | undefined {
	const own = pages.filter((p) => p.plugin === plugin);
	return own.find((p) => !p.on_titles?.length) ?? own[0];
}

// The pages offered on one title, as addresses that carry the title along. An episode's carry its show and the episode.
export function titleActions(pages: PluginPageEntry[], kind: TitleKind, titleId: number, ep?: EpisodeRef): { plugin: string; label: string; path: string }[] {
	if (kind === 'episode' && !ep) return [];
	const one = ep ? `&episode_id=${ep.id}${[...new Set(ep.files)].slice(0, mostFiles).map((f) => `&file_id=${f}`).join('')}` : '';
	return pages
		.filter((p) => p.on_titles?.includes(kind))
		.map((p) => ({ plugin: p.plugin_name || p.plugin, label: p.title, path: `/add-ons/${encodeURIComponent(p.plugin)}/${encodeURIComponent(p.id)}?title_id=${titleId}&kind=${kind}${one}` }));
}

// A title menu with the plugins' actions under it, each named with the plugin it comes from.
export function withPluginActions(items: MenuItem[], pages: PluginPageEntry[], kind: TitleKind, titleId: number, ep?: EpisodeRef): MenuItem[] {
	const added: MenuItem[] = titleActions(pages, kind, titleId, ep).map((a) => ({ label: a.label, sub: a.plugin, icon: 'plug', href: to(a.path) }));
	return added.length ? [...items, ...(items.length ? [{ kind: 'separator' as const }] : []), ...added] : items;
}

// The page file's address with the title it was opened for. Anything but plain ids and a kind is dropped, and without a
// plain episode id nothing of an episode's address is passed on.
export function withTitle(src: string, query: Pick<URLSearchParams, 'get' | 'getAll'>): string {
	const plain = (v: string) => /^[1-9]\d{0,14}$/.test(v);
	const id = query.get('title_id') ?? '';
	const kind = query.get('kind') ?? '';
	if (!plain(id) || (kind !== 'movie' && kind !== 'show' && kind !== 'episode')) return src;
	let one = '';
	if (kind === 'episode') {
		const ep = query.get('episode_id') ?? '';
		if (!plain(ep)) return src;
		one = `&episode_id=${ep}${query.getAll('file_id').filter(plain).slice(0, mostFiles).map((f) => `&file_id=${f}`).join('')}`;
	}
	return `${src}${src.includes('?') ? '&' : '?'}title_id=${id}&kind=${kind}${one}`;
}

/** The owner's four choices for a page, as one value. */
export type PageAudience = 'owner' | 'admins' | 'everyone' | 'kids';
export function pageAudience(p: Pick<PluginPageEntry, 'for' | 'kids'>): PageAudience {
	if (p.for === 'everyone') return p.kids ? 'kids' : 'everyone';
	return p.for === 'admins' ? 'admins' : 'owner';
}

// A row's link: a page inside HolyArrs, or a website the owner approved for the plugin.
export interface CardLink {
	href: string;
	/** True when the link leaves HolyArrs. */
	external: boolean;
	/** The website's name, for external links. */
	host?: string;
}

// Internal links keep today's rules: one leading slash, no scheme, no host, no climbing.
// External links: the server already checked the host against the websites the owner approved
// for the plugin; this is defense in depth, so it checks the shape only: a plain http(s)
// address with no username or password.
export function cardLink(link: string | undefined): CardLink | undefined {
	if (!link) return undefined;
	if (/^\/[a-z0-9][a-z0-9/_\-?=&.]*$/.test(link) && !link.includes('..') && !link.startsWith('//') && !link.startsWith('/api/') && link !== '/api') {
		return { href: link, external: false };
	}
	if (!/^https?:\/\//i.test(link)) return undefined;
	let u: URL;
	try {
		u = new URL(link);
	} catch {
		return undefined;
	}
	if (u.username || u.password) return undefined;
	return { href: link, external: true, host: u.hostname };
}

export async function homeCards(): Promise<PluginCard[]> {
	const r = await api.get<{ widgets?: PluginCard[] }>('/plugin-widgets').catch(() => null);
	return r?.widgets ?? [];
}

export async function titleSections(titleId: number): Promise<PluginCard[]> {
	if (!titleId) return [];
	const r = await api.get<{ sections?: PluginCard[] }>(`/titles/${titleId}/plugin-sections`).catch(() => null);
	return r?.sections ?? [];
}

export async function pluginPages(): Promise<PluginPageEntry[]> {
	const r = await api.get<{ pages?: PluginPageEntry[] }>('/plugin-pages').catch(() => null);
	return r?.pages ?? [];
}

// One message a sandboxed plugin page may send: an API call by method and path.
export interface BridgeCall {
	id: string | number;
	method: 'GET' | 'POST' | 'PUT' | 'DELETE';
	path: string;
	body?: unknown;
}

// bridgeCall reads a postMessage from the page's frame. Only the frame's own window counts, and only a
// call shaped like BridgeCall to an /api/v1/ path; the server then checks the plugin's scopes and the
// person's own permission.
export function bridgeCall(e: { source: unknown; origin: string; data: unknown }, frame: unknown): BridgeCall | null {
	if (!frame || e.source !== frame || e.origin !== 'null') return null;
	const d = e.data as Partial<BridgeCall> | null;
	if (!d || typeof d !== 'object' || (typeof d.id !== 'string' && typeof d.id !== 'number')) return null;
	if (!['GET', 'POST', 'PUT', 'DELETE'].includes(String(d.method))) return null;
	if (typeof d.path !== 'string' || !d.path.startsWith('/api/v1/') || d.path.includes('..') || d.path.includes('//')) return null;
	// Streams and the player are the app's own: a page never asks for a link or the player's route.
	if (/^\/api\/v1\/(plugin-stream\/|plugin-hooks\/stream|plugin-pages\/)/.test(d.path)) return null;
	return { id: d.id, method: d.method as BridgeCall['method'], path: d.path, body: d.body };
}

// One message a page may send to the app's player: play a file by id, pause, resume, seek or close.
// The page never gets a stream address; the app shows the video itself and sends back events.
export interface PlayerCall {
	id: string | number;
	op: 'play' | 'pause' | 'resume' | 'seek' | 'close';
	file_id?: number;
	time?: number;
}

/** playerCall reads a player message from the page's frame (same rules as bridgeCall: only the frame's own window, origin "null"). */
export function playerCall(e: { source: unknown; origin: string; data: unknown }, frame: unknown): PlayerCall | null {
	if (!frame || e.source !== frame || e.origin !== 'null') return null;
	const d = e.data as { id?: unknown; player?: unknown; file_id?: unknown; time?: unknown } | null;
	if (!d || typeof d !== 'object' || (typeof d.id !== 'string' && typeof d.id !== 'number')) return null;
	if (!['play', 'pause', 'resume', 'seek', 'close'].includes(String(d.player))) return null;
	const op = d.player as PlayerCall['op'];
	if (op === 'play') {
		if (typeof d.file_id !== 'number' || !Number.isSafeInteger(d.file_id) || d.file_id <= 0) return null;
		return { id: d.id, op, file_id: d.file_id };
	}
	if (op === 'seek') {
		if (typeof d.time !== 'number' || !Number.isFinite(d.time) || d.time < 0) return null;
		return { id: d.id, op, time: d.time };
	}
	return { id: d.id, op };
}

// One message a page may send to open one of HolyArrs' own pages: {id, open: "/library/412"}.
export interface OpenCall {
	id: string | number;
	/** Undefined when the path is one HolyArrs won't open for a plugin. */
	path?: string;
}

// Pages about titles, downloads, requests and plugin pages only: never settings, accounts, sign-in or the
// approve screens. No query, hash, dots or escapes, so the path can't climb or carry an instruction.
const openable = /^\/(?:(?:library|downloads|requests|calendar|explore|popular|search)(?:\/[A-Za-z0-9_-]+)*|(?:title|music|people|plugins|add-ons)(?:\/[A-Za-z0-9_-]+)+)$/;

/** openCall reads an open message from the page's frame (same rules as bridgeCall: only the frame's own window, origin "null"). */
export function openCall(e: { source: unknown; origin: string; data: unknown }, frame: unknown): OpenCall | null {
	if (!frame || e.source !== frame || e.origin !== 'null') return null;
	const d = e.data as { id?: unknown; open?: unknown } | null;
	if (!d || typeof d !== 'object' || (typeof d.id !== 'string' && typeof d.id !== 'number') || typeof d.open !== 'string') return null;
	return { id: d.id, path: openable.test(d.open) ? d.open : undefined };
}

// A plugin page's address with the theme picked in HolyArrs. A sandboxed page's prefers-color-scheme always
// follows the device, and browsers don't pass the frame's color-scheme in, so the page is told the theme instead:
// here for its first paint, and by a { theme } message when it changes.
export function themedPage(url: string, theme: 'light' | 'dark'): string {
	const at = url.includes('#') ? url.indexOf('#') : url.length;
	const path = url.slice(0, at);
	return `${path}${path.includes('?') ? '&' : '?'}theme=${theme}${url.slice(at)}`;
}

/**
 * Keeps an open plugin page's address alive; the server ends it ten minutes after its last renewal. Asks every minute,
 * so a page is back within a minute of a sleep, a lost connection or a restart, and at once when its tab is shown
 * again. A tab hidden for a day stops asking until then, so a forgotten one doesn't hold its sign-in open for ever.
 * Returns the stop, for when the page is left.
 */
export function keepPageOpen(renew: () => Promise<unknown>, doc: Document = document): () => void {
	let seen = Date.now();
	const now = () => {
		if (doc.visibilityState === 'visible') seen = Date.now();
		if (Date.now() - seen < 24 * 3_600_000) void renew().catch(() => {});
	};
	const shown = () => {
		if (doc.visibilityState === 'visible') now();
	};
	const every = setInterval(now, 60_000);
	doc.addEventListener('visibilitychange', shown);
	return () => {
		clearInterval(every);
		doc.removeEventListener('visibilitychange', shown);
	};
}

/**
 * Whether a plugin page's frame got an error instead of the page. Browsers fire the frame's load event either way and
 * show their own light error page, so the app reads the frame's own entry in the page's resource timings: status 0 is a
 * refused or broken answer (Chrome), 400 and up an error (Firefox). No entry or no status (Safari) counts as loaded.
 */
export function pageLoadFailed(entries: readonly { initiatorType?: string; responseStatus?: number }[]): boolean {
	const e = entries.filter((x) => x.initiatorType === 'iframe').at(-1);
	if (!e || typeof e.responseStatus !== 'number') return false;
	return e.responseStatus === 0 || e.responseStatus >= 400;
}
