// Shared unread, waiting and report counts for the inbox badge.

import { api } from './api.ts';
import type { AppMessage } from './types.ts';

// Reactive so every badge updates from one place.
export const inbox = $state<{ unread: number; waiting: number; reports: number; messages: AppMessage[] }>({ unread: 0, waiting: 0, reports: 0, messages: [] });

let reads = 0;

/** Marks messages read on the server, so every device knows: the ones named, or all of them. */
export async function markRead(ids?: number[]): Promise<void> {
	await api.post('/messages/read', ids && { ids });
	reads++;
	const hit = (m: AppMessage) => !m.read_at && (!ids || ids.includes(m.id));
	inbox.unread = ids ? Math.max(0, inbox.unread - inbox.messages.filter(hit).length) : 0;
	inbox.messages = inbox.messages.map((m) => (hit(m) ? { ...m, read_at: new Date().toISOString() } : m));
}

export async function refreshInbox(): Promise<void> {
	const before = reads;
	try {
		const r = await api.get<{ messages: AppMessage[]; unread: number; waiting?: number; reports_open?: number }>('/messages');
		// Asked before something was read: this answer still calls it unread.
		if (before !== reads) return refreshInbox();
		inbox.messages = r.messages;
		inbox.unread = r.unread;
		inbox.waiting = r.waiting ?? 0;
		inbox.reports = r.reports_open ?? 0;
	} catch {
		// A failed refresh keeps the last counts so the badge does not flash to zero.
	}
}
