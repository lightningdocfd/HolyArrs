import { beforeEach, expect, it, vi } from 'vitest';

const api = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn(async () => {}) }));
vi.mock('./api.ts', () => ({ api }));
const { inbox, markRead, refreshInbox } = await import('./inbox.svelte.ts');

const page = (read = false) => Array.from({ length: 30 }, (_, i) => ({ id: 35 - i, kind: 'ready', text: 'x', created_at: '2026-12-22T20:00:00Z', ...(read && { read_at: '2026-12-23T00:00:00Z' }) }));

beforeEach(async () => {
	api.get.mockReset().mockResolvedValue({ messages: page(), unread: 35 });
	api.post.mockClear();
	await refreshInbox();
});

it('counts older unread messages it has not loaded, until all are read', async () => {
	await markRead(page().map((m) => m.id));
	expect(inbox.unread).toBe(5);
	await markRead();
	expect(inbox.unread).toBe(0);
	expect(api.post).toHaveBeenLastCalledWith('/messages/read', undefined);
});

it('asks again when an answer from before the read arrives after it', async () => {
	let late!: (v: unknown) => void;
	api.get.mockReset().mockReturnValueOnce(new Promise((r) => (late = r))).mockResolvedValue({ messages: page(true), unread: 5 });
	const asked = refreshInbox();
	await markRead(page().map((m) => m.id));
	late({ messages: page(), unread: 35 });
	await asked;
	expect(inbox.unread).toBe(5);
	expect(inbox.messages.every((m) => m.read_at)).toBe(true);
});
