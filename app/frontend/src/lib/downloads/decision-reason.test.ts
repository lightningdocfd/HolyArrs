import { describe, expect, it } from 'vitest';
import { lang } from '../core/i18n/i18n.svelte.ts';
import en from '../core/i18n/messages/en/server-lines.json';
import { inReview, reasonLine, reviewReason } from './decision-reason.ts';
import { problem } from './problem.ts';
import type { Decision, DownloadRow } from '../core/types.ts';

const decision = (o: Partial<Decision> = {}) => ({ slot_id: 1, title_id: 2, title: 'Iron Lullaby', kind: 'movie', version: 'Main', versions: 1, why: 'ran_out', reason: '', has_copy: false, since: '', ...o }) as Decision;
const row = (o: Partial<DownloadRow> = {}) => ({ id: 7, phase: 'failed', state: 'failed', label: 'Failed', text: '', progress: 0, active: false, name: 'Iron.Lullaby', ...o }) as DownloadRow;

describe('the reason a Review row shows', () => {
	it('is the reason itself, never an import that did not happen', () => {
		const reason = 'The download failed and no other Release passed the Pick rules (3 found, 3 refused).';
		const r = inReview(row(), [decision({ reason })]);
		expect(r.phase).toBe('needs_a_decision');
		expect(problem(r)).toEqual({ text: 'import blocked', tone: 'fail', said: reason });
	});
	it('falls back on what kind of stop it is when no reason was saved', () => {
		expect(reviewReason([decision()])).toContain('ran out of Releases');
		expect(reviewReason([decision({ why: 'taken' })])).toContain('Another app took the files');
	});
	it('is said once for a pack whose episodes share it', () => {
		const reason = 'The archive files look damaged or incomplete, so they could not be unpacked.';
		expect(reviewReason([decision({ why: 'conflict', reason }), decision({ slot_id: 2, why: 'conflict', reason })])).toBe(reason);
	});
	const pack = Array.from({ length: 10 }, (_, i) => ({ slot_id: i + 1 })) as unknown as Decision['pack'];
	it('says how many wait when each file of a pack was stopped with its own line', () => {
		const ds = [1, 2].map((n) => decision({ slot_id: n, kind: 'show', why: 'conflict', pack, reason: `The file for S01E0${n} could not be placed: no room.` }));
		expect(problem(inReview(row(), ds))?.said).toBe('2 of the 10 episodes in this download need a decision');
	});
	it('says how many wait, as the details do, when a pack waits for different reasons', () => {
		const ran = decision({ kind: 'show', pack, reason: 'Searched again and no Release passed the Pick rules (0 found, 0 refused).' });
		const unsent = decision({ slot_id: 2, kind: 'show', pack, why: 'not_sent', reason: 'Not sent: no tags.' });
		const stuck = decision({ slot_id: 3, kind: 'show', pack, why: 'conflict', reason: 'Nothing could be placed.' });
		expect(reviewReason([ran, unsent])).toBe('2 of the 10 episodes in this download need a decision');
		expect(reviewReason([unsent, ran, stuck])).toBe('3 of the 10 episodes in this download need a decision');
		expect(reviewReason([ran, unsent].map((d) => ({ ...d, kind: 'artist' as const })))).toBe('2 of the 10 tracks in this download need a decision');
	});
	it('still names a reason when the pack is not known', () => {
		expect(reviewReason([decision({ reason: 'One.' }), decision({ slot_id: 2, reason: 'Two.' })])).toBe('One.');
	});
	it('is said on a Usenet row too, over what the Downloader last wrote', () => {
		const reason = 'The download failed and no other Release passed the Pick rules (3 found, 3 refused).';
		for (const [text, cause] of [['Aborted, missing articles', 'missing articles'], ['Repair failed', 'repair needed']]) {
			const r = inReview(row({ protocol: 'usenet', text }), [decision({ reason })]);
			expect(problem(r)).toEqual({ text: cause, tone: 'fail', said: reason });
		}
	});
	it('reaches a row the server already placed in Review', () => {
		expect(inReview(row({ phase: 'needs_a_decision' }), [decision()]).reviewWhy).toContain('ran out of Releases');
	});
	it('leaves a row alone with no decision or while it is moving', () => {
		const still = row();
		expect(inReview(still, undefined)).toBe(still);
		const moving = row({ phase: 'downloading', active: true });
		expect(inReview(moving, [decision()])).toBe(moving);
	});
});

it('a refused Release link is said in the picked language', () => {
	const refused = decision({ why: 'link_refused', reason: `Not sent: ${en['server.downloads.the-release-link-leads-to-a']}.` });
	expect(reasonLine(refused)).toMatch(/^The Release link leads to /);
	const start = { value: lang.value, words: lang.words };
	lang.value = 'de';
	lang.words = { 'server.downloads.the-release-link-leads-to-a': 'der Link führt zu einer gesperrten Adresse' };
	try {
		expect(reasonLine(refused)).toMatch(/^Der Link führt zu einer gesperrten Adresse/);
	} finally {
		lang.value = start.value;
		lang.words = start.words;
	}
});
