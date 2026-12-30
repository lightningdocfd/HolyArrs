import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { AppMessage } from '#lib/core/types.ts';

type Listener = (data: unknown, topic: string) => void;
const listeners = new Map<string, Set<Listener>>();

vi.mock('$app/navigation', () => ({ goto: vi.fn() }));
vi.mock('#lib/core/api.ts', () => ({ api: { get: vi.fn(() => new Promise(() => {})), post: vi.fn(), onSignedOut: vi.fn() } }));
vi.mock('#lib/core/live.svelte.ts', () => ({
	live: {
		on(topic: string, fn: Listener) {
			const set = listeners.get(topic) ?? new Set<Listener>();
			set.add(fn);
			listeners.set(topic, set);
			return () => set.delete(fn);
		}
	}
}));
vi.mock('#lib/downloads/index.ts', () => ({ decisions: { items: [] } }));
vi.mock('#lib/core/inbox.svelte.ts', () => ({ inbox: { messages: [] }, markRead: vi.fn(async () => {}) }));
vi.mock('#lib/core/toasts.svelte.ts', async (real) => {
	const { createToasts } = await real<typeof import('#lib/core/toasts.svelte.ts')>();
	const toasts = createToasts();
	vi.spyOn(toasts, 'push');
	return { toasts };
});

const { startBellFeeds, tellMessages, forgetFeeds, decisionPins } = await import('./bell-feeds.svelte.ts');
const { decisions } = await import('#lib/downloads/index.ts');
const { toasts } = await import('#lib/core/toasts.svelte.ts');
const { markRead } = await import('#lib/core/inbox.svelte.ts');
// The feeds' polls listen for the tab coming back.
vi.stubGlobal('document', new EventTarget());
const stored = new Map<string, string>();
vi.stubGlobal('localStorage', { getItem: (k: string) => stored.get(k) ?? null, setItem: (k: string, v: string) => void stored.set(k, v) });

// The live stream hands every topic listener null on a resync (server restart, missed events).
const fire = (data: unknown) => listeners.get('download')?.forEach((fn) => fn(data, 'resync'));

describe('bell download feed', () => {
	let stop: (() => void) | undefined;
	afterEach(() => {
		stop?.();
		vi.clearAllMocks();
	});

	it('ignores the empty event a resync sends', () => {
		stop = startBellFeeds(true);
		expect(() => fire(null)).not.toThrow();
		expect(() => fire(undefined)).not.toThrow();
		expect(toasts.push).not.toHaveBeenCalled();
	});

	it('still pops up a failed download', () => {
		stop = startBellFeeds(true);
		fire({ State: 'failed', StateReason: 'no seeders' });
		expect(toasts.push).toHaveBeenCalledTimes(1);
	});
});

describe('decision pins', () => {
	it('open the decision they are about on Downloads', () => {
		(decisions.items as unknown[]).push({ slot_id: 42, title: 'Arrival', year: 2016, reason: 'Two files match.' });
		expect(decisionPins()[0]).toMatchObject({ key: 'decision|42', href: '/downloads?show=problems.decide&slot=42' });
		decisions.items.length = 0;
	});
});

describe('request messages', () => {
	const message = (id: number): AppMessage => ({ id, kind: 'ready', text: `Show ${id} has a new episode.`, created_at: `2026-12-2${id}T20:00:00Z` });
	const messages = [message(2), message(1)];
	// The server's side: what was read there stays read.
	const read = new Set<number>();
	const signIn = (from = messages) => tellMessages(from.map((m) => (read.has(m.id) ? { ...m, read_at: '2026-12-23T00:00:00Z' } : m)));
	// The call goes out once the click is handled.
	const sent = () => new Promise((done) => setTimeout(done));
	// What signing out does: the list empties, but nobody cleared it.
	const signOut = () => {
		toasts.forgetAll();
		forgetFeeds();
	};
	const listed = () => toasts.past.map((p) => p.body);

	beforeEach(() => {
		stored.clear();
		read.clear();
		vi.mocked(markRead).mockReset().mockImplementation(async (ids) => ids?.forEach((id) => read.add(id)));
		signOut();
	});

	it('come back after signing in again while nobody cleared them', () => {
		signIn();
		signOut();
		signIn();
		expect(listed()).toHaveLength(2);
	});

	it('stay away after Clear all and signing in again, on another device too', async () => {
		signIn();
		toasts.clearAll();
		await sent();
		expect(markRead).toHaveBeenCalledTimes(1);
		signOut();
		stored.clear();
		signIn();
		expect(listed()).toEqual([]);
	});

	it('stay away one by one when dismissed', async () => {
		signIn();
		toasts.forget(toasts.past.find((p) => p.body?.includes('Show 1'))!.id);
		await sent();
		signOut();
		signIn();
		expect(listed()).toEqual(['Show 2 has a new episode']);
	});

	it('come back when the server did not hear it', async () => {
		vi.mocked(markRead).mockRejectedValueOnce(new Error('offline'));
		signIn();
		toasts.clearAll();
		await sent();
		signOut();
		signIn();
		expect(listed()).toHaveLength(2);
	});

	it('signing out reads nothing', async () => {
		signIn();
		signOut();
		await sent();
		expect(markRead).not.toHaveBeenCalled();
	});

	it('are listed newest first with the time they happened, also after a reload', () => {
		for (let i = 0; i < 2; i++) {
			signOut();
			toasts.record('Now');
			signIn();
			expect(toasts.past.map((p) => p.body ?? p.text)).toEqual(['Now', 'Show 2 has a new episode', 'Show 1 has a new episode']);
			expect(toasts.past[2].at).toBe(Date.parse(messages[1].created_at));
		}
	});

	it('take the time now when theirs is broken or ahead', () => {
		signIn([{ ...message(1), created_at: '' }, { ...message(2), created_at: '2999-01-01T00:00:00Z' }]);
		for (const p of toasts.past) expect(Math.abs(p.at - Date.now())).toBeLessThan(5000);
	});

	it('still arrive when new after Clear all', async () => {
		signIn();
		toasts.clearAll();
		await sent();
		signOut();
		signIn([message(3), ...messages]);
		expect(listed()).toEqual(['Show 3 has a new episode']);
	});
});
