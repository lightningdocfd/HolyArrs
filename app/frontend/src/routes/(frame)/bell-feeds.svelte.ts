// What reaches the bell from outside the page you are on: request updates, failed downloads, downloads waiting for a decision and a new version. All of it rides on data the app already loads (the inbox, the decisions list, live events), plus one update check every few hours for people who manage the app.
import { clearPin, cut, messageWords } from './bell-words.ts';
import type { HealthChecks } from '#lib/health/index.ts';
import { decisions } from '#lib/downloads/index.ts';
import type { PinnedAlert } from '#lib/alerts/index.ts';
import { goto } from '$app/navigation';
import { api } from '#lib/core/api.ts';
import { live } from '#lib/core/live.svelte.ts';
import { to } from '#lib/core/paths.ts';
import { pollVisible } from '#lib/core/loader.ts';
import { inbox, markRead } from '#lib/core/inbox.svelte.ts';
import { alertsPanel, toasts } from '#lib/core/toasts.svelte.ts';
import { startUpdate } from '#lib/updates/index.ts';
import type { AppMessage, UpdateInfo } from '#lib/core/types.ts';
import { t } from '#lib/core/i18n/i18n.svelte.ts';

/** Pinned rows from these feeds (Settings warnings are added by the panel). */
export const feedPins = $state<{ update: PinnedAlert | null; clear: PinnedAlert | null }>({ update: null, clear: null });

/** Downloads waiting for a person, pinned until handled. */
export function decisionPins(): PinnedAlert[] {
	return decisions.items.map((d) => ({
		key: `decision|${d.slot_id}`,
		title: t('frame.feeds.decision', { title: `${d.title}${d.year ? ` (${d.year})` : ''}` }),
		body: d.reason ? cut(d.reason) : undefined,
		tone: 'warn',
		// Opens this decision's row on Downloads, as Home's Needs attention does.
		href: `/downloads?show=problems.decide&slot=${d.slot_id}`,
		label: t('frame.feeds.downloads')
	}));
}

// Messages already handled this visit. Kept across restarts of the feeds (permissions load after sign-in and start them again), so nothing lands in the list twice.
const known = new Set<number>();

const TOLD = 'holyarrs.bell.told';
const UPDATES = '/health?tab=updates';

// Clearing a message reads it on the server, so it stays away after signing in again and on every device. Clear all sends one call for all of them.
let clearing: number[] = [];
function readLater(id: number) {
	if (!clearing.length)
		queueMicrotask(() => {
			const ids = clearing;
			clearing = [];
			// Not saved: it is listed again at the next sign-in, and can be cleared then.
			void markRead(ids).catch(() => {});
		});
	clearing.push(id);
}

/** Request updates pop up once each, wherever you are, and stay in the list. Ones this browser already showed (kept in local storage) only go into the list after a reload, and ones cleared from the list are read, so they stay out of it. */
export function tellMessages(messages: AppMessage[]): void {
	const told = readTold();
	const unread = messages.filter((m) => !m.read_at && !known.has(m.id));
	for (const m of unread) {
		known.add(m.id);
		const w = messageWords(m);
		const more = { body: w.body, cleared: () => readLater(m.id), at: Date.parse(m.created_at) };
		if (told.has(m.id)) toasts.record(w.title, w.tone, more);
		else {
			// Ready: open the title. Anything else: the request itself on Requests.
			const open = m.kind === 'ready' && m.title_id ? { label: t('frame.feeds.open'), path: `/library/${m.title_id}` } : { label: t('frame.feeds.requests'), path: m.ask_id ? `/requests?ask=${m.ask_id}` : '/requests' };
			toasts.push(w.title, w.tone, { ...more, action: { label: open.label, run: () => void goto(to(open.path)) } });
		}
		told.add(m.id);
	}
	if (unread.length) saveTold(told);
}

// The bell's Update asks and starts it like every other Update button.
async function update(latest?: string) {
	alertsPanel.open = false;
	await startUpdate(latest);
}

/** Runs while someone is signed in. `canManage` turns on the parts only staff see (failed downloads, a new version). Returns the stop function. */
export function startBellFeeds(canManage: boolean): () => void {
	const stops: (() => void)[] = [];

	const stopInbox = $effect.root(() => {
		$effect(() => tellMessages(inbox.messages));
	});
	stops.push(stopInbox);

	if (canManage) {
		// A download that fails pops up with its reason and stays in the list.
		stops.push(
			live.on('download', (x) => {
				// A resync reaches this listener with no download at all.
				if (!x || typeof x !== 'object') return;
				const d = x as { State?: string; StateReason?: string | null; state?: string; state_reason?: string | null };
				if ((d.State ?? d.state) !== 'failed') return;
				const why = d.StateReason ?? d.state_reason ?? '';
				// Someone marked it failed by hand: they already know.
				if (/^marked failed/i.test(why)) return;
				toasts.push(t('frame.feeds.failed'), 'fail', { body: why ? cut(why) : t('frame.feeds.nextRelease'), action: { label: t('frame.feeds.downloads'), run: () => void goto(to('/downloads')) } });
			})
		);

		// A new version: one pinned row until it is installed.
		const check = () =>
			api
				.get<UpdateInfo>('/app/update')
				.then((u) => {
					feedPins.update = u.on && u.newer && u.latest ? { key: 'update', title: t('frame.feeds.update'), body: t('frame.feeds.updateReady', { version: u.latest }), tone: 'info', href: UPDATES, label: t('frame.feeds.updateLabel'), run: { label: t('frame.feeds.updateLabel'), go: () => update(u.latest) } } : null;
				})
				.catch(() => {});
		void check();
		stops.push(pollVisible(check, 6 * 3600_000));

		// Imported downloads the Downloader has not cleared yet: one pinned row with Clear now. Read from the Health checks every few minutes and soon after a download changes.
		const readClear = () =>
			api
				.get<HealthChecks>('/health/checks')
				.then((h) => (feedPins.clear = clearPin(h.checks ?? [], clearNow)))
				.catch(() => {});
		const clearNow = async () => {
			try {
				const r = await api.post<{ left: number }>('/downloads/clear-now');
				if (r.left) toasts.push(t('frame.feeds.clearStill'), 'warn', { body: t('frame.feeds.clearBody') });
				else toasts.push(t('frame.feeds.cleared'), 'ok');
			} catch {
				toasts.push(t('frame.feeds.clearStill'), 'warn', { body: t('frame.feeds.clearBody') });
			}
			await readClear();
		};
		void readClear();
		stops.push(pollVisible(readClear, 5 * 60_000));
		let soon: ReturnType<typeof setTimeout> | undefined;
		stops.push(
			live.on('download', () => {
				clearTimeout(soon);
				soon = setTimeout(readClear, 5_000);
			}),
			() => clearTimeout(soon)
		);
	}

	return () => {
		stops.forEach((s) => s());
		feedPins.update = null;
		feedPins.clear = null;
	};
}

/** For sign-out: the next person starts with nothing handled. */
export function forgetFeeds(): void {
	known.clear();
}

function readTold(): Set<number> {
	try {
		return new Set((JSON.parse(localStorage.getItem(TOLD) ?? '[]') as number[]).slice(-200));
	} catch {
		return new Set();
	}
}

function saveTold(ids: Set<number>) {
	try {
		localStorage.setItem(TOLD, JSON.stringify([...ids].slice(-200)));
	} catch {
		// Private window: the next reload may show one again.
	}
}
