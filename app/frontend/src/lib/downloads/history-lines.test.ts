import { dayWord, episodeBits, eventText, fakeEpisodeName, plainWhy, resolutionOf, rowText } from './history-lines.ts';
import { groupDownloads } from './history.ts';
import { afterEach, describe, expect, it } from 'vitest';
import { lang } from '../core/i18n/i18n.svelte.ts';
import { serverWords } from '../core/i18n/server-words.ts';
import de from '../core/i18n/test-words/de/server-lines.json';
import en from '../core/i18n/messages/en/server-lines.json';
import type { EventRecord } from '../core/types.ts';

let id = 0;
const now = new Date(2026, 9, 28, 12);
const today = new Date(2026, 9, 28, 1).toISOString();
const ev = (Kind: string, extra: Partial<EventRecord> = {}): EventRecord => ({ ID: ++id, At: today, Kind, Summary: Kind, TitleID: 1, title_name: 'Dune', ...extra });
const ctx = { now, titles: new Map([[1, { kind: 'movie' }], [2, { kind: 'show' }]]), people: new Map([[5, 'Maya']]), me: 1 };

describe('line 1', () => {
	it('hides made-up episode names', () => {
		expect(fakeEpisodeName('Episode 8827')).toBe(true);
		expect(fakeEpisodeName('27/10/2026')).toBe(true);
		expect(fakeEpisodeName('2026-10-27')).toBe(true);
		expect(fakeEpisodeName('Pastry Week')).toBe(false);
		expect(episodeBits('S39E192 Episode 8827')).toEqual(['S39 E192']);
		expect(episodeBits('S10E06 Pastry Week')).toEqual(['S10 E06', 'Pastry Week']);
		expect(episodeBits('S3E2')).toEqual(['S03 E02']);
	});
	it('names the kind when there is no episode', () => {
		expect(eventText(ev('title_added'), ctx).bits.map((b) => b.text)).toEqual(['Movie']);
		expect(eventText(ev('gate_opened', { TitleID: 2, title_name: 'Home and Away', episode: 'S39E192 Episode 8827' }), ctx).bits.map((b) => b.text)).toEqual(['S39 E192']);
	});
});

describe('line 2', () => {
	it('calls a Library folder out of reach only when it is', () => {
		const line = (health: string) => eventText(ev('library_folder_health', { TitleID: undefined, title_name: undefined, Data: { health, reason: '' } }), ctx).line;
		expect(line('no_hardlink')).toBe('Each import makes a full copy (uses extra space)');
		expect(line('unknown')).toBe('Could not check hardlinks');
		expect(line('missing')).toContain('out of reach');
	});
	it('says when an episode aired, with no word on what comes next', () => {
		const t = eventText(ev('gate_opened', { TitleID: 2, title_name: 'Home and Away', episode: 'S39E192', Summary: 'Home and Away S39E192 has aired: it is wanted now' }), ctx);
		expect(t.tag.word).toBe('Aired');
		expect(t.line).toBe('Aired today');
		expect(dayWord(new Date(2026, 9, 27, 9).toISOString(), now)).toBe('yesterday');
		expect(dayWord(new Date(2026, 9, 20, 9).toISOString(), now)).toBe('on Oct 20');
	});
	it('says who added a title', () => {
		expect(eventText(ev('title_added', { Actor: { kind: 'user', id: 5 }, Data: { why_added: 'by_hand' } }), ctx).line).toBe('Added to the Library by Maya');
		expect(eventText(ev('title_added', { Actor: { kind: 'user', id: 1 }, Data: { why_added: 'by_hand' } }), ctx).line).toBe('Added to the Library by you');
	});
	it('names the list a title came from', () => {
		expect(eventText(ev('title_added', { Actor: { kind: 'system' }, Data: { why_added: 'list', list_name: 'Weekend picks' } }), ctx).line).toBe('Added from the list Weekend picks');
		expect(eventText(ev('title_added', { Actor: { kind: 'system' }, Data: { why_added: 'list' } }), ctx).line).toBe('Added from a list');
	});
	it('checks, problems and plain reasons', () => {
		expect(eventText(ev('folder_scanned', { Data: { versions: [{ exists: true }] } }), ctx).line).toBe('Checked its folder · nothing changed');
		const f = eventText(ev('download_failed', { Data: { reason: 'the Downloader says error' } }), ctx);
		expect(f.tag.word).toBe('Failed');
		expect(f.line).toBe('Downloader error');
		expect(eventText(ev('download_failed'), ctx).line).toBe('Download failed');
		expect(eventText(ev('import_failed', { Data: { reason: 'no video file found' } }), ctx).line).toBe('No video file found');
		expect(eventText(ev('import_rejected'), ctx).line).toBe('Nothing could be placed');
		expect(plainWhy('no Release passed the Pick rules')).toBe('nothing good enough was found');
		// A smaller picture than the name said stays as sent, the Pick rules name too.
		for (const line of [
			'file is 1440p (2560x1440), the Release name said 2160p',
			'file is 1440p (2560x1440), its file name said 2160p',
			'file is 576p (720x436, shown as 1018x436), the Release name said 1080p',
			'file is 1440p (2560x1440), the Release name said 2160p; as 1080p web it is not allowed by the Pick rules "4K"',
			'file is 1440p (2560x1440), the Release name said 2160p; as 1080p web it is not allowed by the Pick rules "Release Pick rules"'
		])
			expect(plainWhy(line)).toBe(line);
		// Other lines are still reworded.
		expect(plainWhy('file is 720p, name said 1080p; no Release passed the Pick rules')).not.toContain('Pick rules');
		expect(plainWhy('not sent: no Usenet Downloader is set up')).toBe('not sent: no Usenet Downloader is set up');
		expect(resolutionOf('Se7en.1995.1080p.BluRay')).toBe('1080p');
		expect(resolutionOf('Dune.2160p.WEB')).toBe('4K');
	});
	it('calls a torrent removed only when the Downloader had it', () => {
		const gone = eventText(ev('download_vanished', { Data: { reason: 'removed outside HolyArrs: qBittorrent no longer has it' } }), ctx);
		expect([gone.tag.word, gone.line]).toEqual(['Removed', 'Removed outside HolyArrs']);
		const unseen = eventText(ev('download_vanished', { Data: { reason: 'never seen in qBittorrent after it was sent; its own log may say why' } }), ctx);
		expect([unseen.tag.word, unseen.line]).toEqual(['Failed', 'Never seen in qBittorrent after it was sent; its own log may say why']);
	});
	it('never says what comes next or repeats the step', () => {
		for (const [k, d] of [['title_added', { search_on_add: true }], ['search_done', {}], ['download_vanished', {}], ['file_missing', {}], ['release_chosen', { release: 'Dune.1080p' }], ['download_sent', { release: 'Dune.1080p' }], ['download_finished', { release: 'Dune.1080p' }]] as const)
			expect(eventText(ev(k, { Data: { ...d } }), ctx).line, k).not.toMatch(/will look|brings it|sending it|bringing it|in the Library$|^Sent to download|^Downloaded/);
		expect(eventText(ev('download_sent', { Data: { release: 'Dune.2021.1080p.WEB' } }), ctx).line).toBe('1080p');
		// A past download an import brought from an old app says where it came from.
		expect(eventText(ev('download_sent', { Data: { release: 'Dune.2021.1080p.WEB', moved_from: 'Radarr' } }), ctx).line).toBe('1080p · From Radarr');
		expect(eventText(ev('import_done', { Data: { release: 'Dune.2021.1080p.WEB', moved_from: 'Sonarr' } }), ctx).line).toBe('1080p · From Sonarr');
		expect(eventText(ev('needs_decision', { Data: { reason: 'nothing could be placed; look at the import plan' } }), ctx).line).toBe('Nothing could be placed');
		expect(eventText(ev('needs_decision', { Data: { reason: 'no file in the download matched an episode; match the files by hand' } }), ctx).line).toBe('No file in the download matched an episode');
	});
	it('says why a search failed when only the Summary has the reason', () => {
		// The server writes the reason into the Summary and lists the Sources in Data.
		const sources = [{ id: 1, name: 'Toloka', why: 'its tags (toloka) are not on this title' }];
		const failed = ev('search_failed', { Summary: "no Source takes this title's tags: Toloka: its tags (toloka) are not on this title", Data: { sources } });
		const line = eventText(failed, ctx).line;
		expect(line).toMatch(/^Search failed · /);
		expect(line).toContain('Toloka');
		expect(line).toContain('toloka');
		// A reason in Data still wins over the Summary.
		expect(eventText(ev('search_failed', { Summary: 'something else', Data: { reason: 'no Source answered: A: not reachable' } }), ctx).line).not.toContain('something else');
	});
	it('says when a search passed over the folder tags', () => {
		const note = "No Source this search can use has this folder's tags, so Sources without tags were asked too.";
		expect(eventText(ev('search_done', { Summary: 'no Release passed the Pick rules (2 found, 2 refused)', Data: { sources_note: note } }), ctx).line).toContain(note);
		expect(eventText(ev('search_failed', { Data: { reason: 'no Source answered: A: not reachable', sources_note: note } }), ctx).line).toContain(note);
		expect(eventText(ev('search_done', { Summary: 'no Release passed the Pick rules (2 found, 2 refused)' }), ctx).line).not.toContain('Source');
		expect(eventText(ev('release_chosen', { Summary: 'Chose Dune.2021.1080p.WEB out of 3 Releases', Data: { sources_note: note } }), ctx).line).toContain(note);
		expect(eventText(ev('release_held', { Summary: 'Holding Dune.2021.1080p.WEB', Data: { sources_note: note } }), ctx).line).toContain(note);
		expect(eventText(ev('release_chosen', { Summary: 'Chose Dune.2021.1080p.WEB out of 3 Releases' }), ctx).line).not.toContain('Source');
		// Folded into its download's row, the pick still says it, once.
		const pick = ev('release_chosen', { Summary: 'Chose Dune.2021.1080p.WEB out of 3 Releases', Data: { sources_note: note } });
		for (const head of [ev('download_sent', { Data: { release: 'Dune.2021.1080p.WEB' } }), ev('import_done', { Data: { release: 'Dune.2021.1080p.WEB' } }), ev('download_failed', { Data: { reason: 'the downloader says error' } })]) {
			const state = head.Kind === 'download_failed' ? 'failed' : 'done';
			const key = head.Kind === 'import_done' ? 'imported' : 'sent';
			const line = rowText({ key: 'd1', head, events: [head, pick], steps: [{ key, label: 'x', state }] }, ctx).line;
			expect(line.split(note).length - 1, head.Kind + ': ' + line).toBe(1);
		}
		expect(rowText({ key: 'e1', head: pick, events: [pick], steps: [{ key: 'sent', label: 'x', state: 'waiting' }] }, ctx).line.split(note).length - 1).toBe(1);
	});
	it('never repeats the title', () => {
		for (const k of ['title_added', 'gate_opened', 'title_refreshed', 'folder_scanned', 'ask_approved', 'album_changed', 'search_done', 'download_sent', 'import_done', 'title_removed', 'needs_decision', 'renamed', 'something_new'])
			expect(eventText(ev(k, { Summary: `Dune: ${k} for Dune`, Data: { reason: 'Dune is held' } }), ctx).line, k).not.toMatch(/Dune/);
	});
	it('a download that came in says its picture size', () => {
		const [row] = groupDownloads([
			ev('import_done', { DownloadID: 3, Data: { paths: [{ from: 'x/Dune.2021.1080p.mkv', to: 'y' }] } }),
			ev('download_finished', { DownloadID: 3, Data: { release: 'Dune.2021.1080p.WEB' } }),
			ev('download_sent', { DownloadID: 3, Data: { release: 'Dune.2021.1080p.WEB' } })
		]);
		const t = rowText(row, ctx);
		expect(t.tag.word).toBe('Came in');
		expect(t.line).toBe('1080p');
	});
});

describe('reported problems', () => {
	it('the tag says the step; the line keeps the kind and the words', () => {
		const made = eventText(ev('report_made', { Data: { kind: 'wont_play', note: 'stops at 20 minutes', made_by: 'kim' } }), ctx);
		expect(made.tag.word).toBe('Reported');
		expect(made.line).toBe("Won't play · stops at 20 minutes");
		const fixed = eventText(ev('report_fixed', { Data: { kind: 'sound', reply: 'swapped the copy', fixed_by: 'luis' } }), ctx);
		expect(fixed.tag.word).toBe('Fixed');
		expect(fixed.line).toBe('Sound · swapped the copy');
		const again = eventText(ev('report_reopened', { Data: { kind: 'picture', reopened_by: 'luis' } }), ctx);
		expect([again.tag.word, again.line]).toEqual(['Reopened', 'Picture']);
	});
});

describe('asks', () => {
	it('who and what, never "Asked for by" or "Approved by"', () => {
		expect(eventText(ev('ask_made', { Actor: { kind: 'user', id: 7 }, actor_name: 'maria⁣2', Data: { asked_by: 'maria' } }), ctx).line).toBe('⁣maria⁤');
		expect(eventText(ev('ask_approved', { Actor: { kind: 'user', id: 7 }, actor_name: 'maria⁣2', Data: { approved_by: 'maria' } }), ctx).line).toBe('⁣maria⁤');
		expect(eventText(ev('ask_made', { Actor: { kind: 'user', id: 5 }, Data: { albums: 'every album', asked_by: 'Maya' } }), ctx).line).toBe('Maya · Every album');
		expect(eventText(ev('ask_made', { Actor: { kind: 'user', id: 9 }, actor_name: 'leo', Data: {} }), ctx).line).toBe('leo');
		expect(eventText(ev('ask_approved', { Actor: { kind: 'user', id: 2 }, Data: { approved_by: 'home' } }), ctx).line).toBe('home');
		expect(eventText(ev('ask_approved', { Actor: { kind: 'system' }, Data: { auto: true, approved_by: 'HolyArrs' } }), ctx).line).toBe('Automatic');
		const no = eventText(ev('ask_turned_down', { Actor: { kind: 'user', id: 2 }, Data: { turned_down_by: 'home', note: 'already have it' } }), ctx);
		expect([no.tag.word, no.line]).toEqual(['Turned down', 'home · Already have it']);
	});
	it('an approval that added nothing says so, with why', () => {
		const slow = eventText(ev('ask_not_added', { title_name: undefined, TitleID: undefined, Summary: 'Dune (2021): could not add it, back in Waiting', Data: { slow: true, reason: 'the metadata server did not answer in time' } }), ctx);
		expect([slow.name, slow.tag.word, slow.line]).toEqual(['Dune', 'Failed', 'Not added; back in Waiting · the metadata server did not answer in time']);
		// Never the raw error with its address, also on lines written before.
		const down = 'Not added; back in Waiting · the metadata server could not be reached';
		expect(eventText(ev('ask_not_added', { Data: { down: true, reason: 'the metadata server could not be reached' } }), ctx).line).toBe(down);
		expect(eventText(ev('ask_not_added', { Data: { slow: false, reason: 'TMDB: dial tcp 10.0.0.5:443: address refused by the network policy' } }), ctx).line).toBe(down);
	});
});

describe('system rows', () => {
	it('a sign-in keeps the username as it is', () => {
		expect(eventText(ev('signed_in', { TitleID: null, title_name: undefined, Summary: 'agent-check signed in', actor_name: 'agent-check', Data: { name: 'agent-check' } }), ctx).line).toBe('agent-check signed in');
	});
	it("a deleted person's sign-in is marked, a new person with the same name is not", () => {
		const gone = eventText(ev('signed_in', { TitleID: null, title_name: undefined, Summary: 'maria signed in', actor_name: 'maria⁣7', Data: { name: 'maria' } }), ctx).line;
		const fresh = eventText(ev('signed_in', { TitleID: null, title_name: undefined, Summary: 'maria signed in', actor_name: 'maria', Data: { name: 'maria' } }), ctx).line;
		expect(gone).toBe('⁣maria⁤ signed in');
		expect(fresh).toBe('maria signed in');
	});
	it('an ask that names a deleted asker by id marks that name only', () => {
		const line = eventText(ev('ask_available', { Summary: 'Dune is ready for maria, tom', Actor: { kind: 'system' }, asked_names: ['maria⁣7', 'tom'], Data: { asked_by: ['maria', 'tom'], asked_by_ids: [7, 8] } }), ctx).line;
		expect(line).toContain('⁣maria⁤');
		expect(line).not.toContain('⁣tom');
		const old = eventText(ev('ask_available', { Summary: 'Dune is ready for maria', Actor: { kind: 'system' }, Data: { asked_by: ['maria'] } }), ctx).line;
		expect(old).not.toContain('⁣');
	});
	it('a Library folder out of reach: the folder and the count, no question', () => {
		const t = eventText(ev('library_folder_unreachable', { TitleID: null, title_name: undefined, Summary: 'Library folder Music: 1347 of 1347 files are gone at once; is a drive or share not mounted? No file was marked missing', Data: { gone: 1347, known: 1347 } }), ctx);
		expect([t.tag.word, t.line]).toEqual(['Failed', 'Music folder · All 1,347 files gone']);
		expect(eventText(ev('library_folder_unreachable', { TitleID: null, title_name: undefined, Summary: 'Library folder TV: 1200 of 1347 files are gone at once', Data: { gone: 1200, known: 1347 } }), ctx).line).toBe('TV folder · 1,200 of 1,347 files gone');
	});
	it('no tails about what may come next', () => {
		expect(eventText(ev('turned_down_removed'), ctx).line).toBe('Unblocked a download');
		expect(eventText(ev('rename_planned'), ctx).line).toBe('Rename ready');
		expect(eventText(ev('season_changed', { Data: { season: 2, keep_up_to_date: true } }), ctx).line).toBe('Season 2 · Kept up to date');
		expect(eventText(ev('season_changed', { Data: { season: 2, keep_up_to_date: false } }), ctx).line).toBe('Season 2 · No longer kept up to date');
		expect(eventText(ev('download_removed'), ctx).line).toBe('Removed from downloader');
	});
	it('a remove says whether the files went, why they stayed, and a retry that worked later', () => {
		expect(eventText(ev('download_removed', { Data: { delete_files: false, left: true } }), ctx).line).toBe('Left in the download app');
		expect(eventText(ev('download_removed', { Data: { delete_files: true } }), ctx).line).toBe('Removed from downloader · files deleted');
		expect(eventText(ev('download_removed', { Data: { delete_files: false, kept: '/data/media is a whole save folder' } }), ctx).line).toBe('Removed from downloader · files kept: /data/media is a whole save folder');
		expect(eventText(ev('download_removed', { Data: { retried: true, delete_files: false } }), ctx).line).toBe('Removed from downloader on a later try');
		expect(eventText(ev('download_removed', { Data: { retried: true, delete_files: false, kept: '/data/media is a whole save folder' } }), ctx).line).toBe('Removed from downloader on a later try · files kept: /data/media is a whole save folder');
	});
	it('a failed download row says the reason alone', () => {
		const [row] = groupDownloads([
			ev('import_failed', { DownloadID: 4, Data: { reason: 'nothing could be placed' } }),
			ev('download_finished', { DownloadID: 4, Data: { release: 'Dune.2021.1080p.WEB' } }),
			ev('download_sent', { DownloadID: 4, Data: { release: 'Dune.2021.1080p.WEB' } })
		]);
		const t = rowText(row, ctx);
		expect([t.tag.word, t.line]).toEqual(['Failed', 'Nothing could be placed']);
	});
});

describe('stored reasons in another language', () => {
	it('shows the refused-send and no-file reasons in German, even after the row capitalises them', () => {
		const was = { value: lang.value, words: lang.words };
		lang.value = 'de';
		lang.words = { ...(en as Record<string, string>), ...(de as Record<string, string>) };
		try {
			expect(plainWhy('the Source has no such Release file')).toBe('die Quelle hat diese Release-Datei nicht');
			expect(serverWords('The Source has no such Release file')).toBe('Die Quelle hat diese Release-Datei nicht');
		} finally {
			lang.value = was.value;
			lang.words = was.words;
		}
	});
});

describe('a removal waiting on a Downloader that is down', () => {
	const down = () => ev('download_not_removed', { DownloadID: 4, Actor: { kind: 'user', id: 5 }, actor_name: 'Maya', Summary: 'qBit is not answering right now; HolyArrs tries again on the next sync' });
	it('says the event’s own sentence, not that it was removed', () => {
		const t = eventText(down(), ctx);
		expect(t.line).toBe('qBit is not answering right now; HolyArrs tries again on the next sync');
		expect(t.tag.word).not.toMatch(/Removed|Deleted/);
	});
	it('falls back to the fixed line when the event has no sentence', () => {
		expect(eventText(ev('download_not_removed', { Summary: '' }), ctx).line).toBe('Could not remove it from the downloader');
	});
	it('reads the sentence in the person’s language', () => {
		const was = { value: lang.value, words: lang.words };
		try {
			lang.value = 'de';
			lang.words = { ...lang.words, ...de };
			expect(eventText(down(), ctx).line).toBe(serverWords('qBit is not answering right now; HolyArrs tries again on the next sync'));
			expect(eventText(down(), ctx).line).not.toBe('qBit is not answering right now; HolyArrs tries again on the next sync');
		} finally {
			lang.value = was.value;
			lang.words = was.words;
		}
	});
});

describe('people removed on a media server', () => {
	const inGerman = (f: () => void) => {
		const was = { value: lang.value, words: lang.words };
		lang.value = 'de';
		lang.words = { ...(en as Record<string, string>), ...(de as Record<string, string>) };
		try {
			f();
		} finally {
			lang.value = was.value;
			lang.words = was.words;
		}
	};
	it('translates the health warnings that end in a full stop', () => {
		inGerman(() => {
			const msg = "Can't check for people removed on the Jellyfin server: its user list could not be read 3 times in a row.";
			const line = eventText(ev('health_broken', { TitleID: undefined, title_name: undefined, Summary: msg, Data: { state: 'warning', message: msg } }), ctx).line;
			expect(line).not.toContain("Can't check");
			expect(line).toContain('Jellyfin');
		});
	});
	it('keeps the name as typed', () => {
		const e = ev('account_changed', { TitleID: undefined, title_name: undefined, Summary: 'ana-2 was removed on the Jellyfin server, so turned off here', Data: { user_id: 3, reason: 'jellyfin' } });
		expect(eventText(e, ctx).line).toBe('ana-2 was removed on the Jellyfin server, so turned off here');
		inGerman(() => expect(eventText(e, ctx).line).toBe('ana-2 wurde auf dem Jellyfin-Server entfernt, daher hier ausgeschaltet'));
	});
});

describe('partly imported (#521)', () => {
	it('names the episodes removal after seeding waits for, else asks for a look', () => {
		const held = eventText(ev('import_partly_done', { TitleID: 2, Data: { cleanup_wait: ['S02E01', 'S02E02'] } }), ctx).line;
		expect(held).toContain('removal on hold: S02E01, S02E02 still to import');
		expect(eventText(ev('import_partly_done', { TitleID: 2, Data: {} }), ctx).line).toContain('some files need a look');
	});
});

describe('a newer release (#1554)', () => {
	it('says which one is out, without repeating this version (#1554)', () => {
		const msg = 'HolyArrs 1.3.27 is out (this is 1.3.23)';
		expect(eventText(ev('health_broken', { TitleID: undefined, title_name: undefined, Summary: msg, Data: { check: 'update', state: 'warning', subject: 'HolyArrs 1.3.23', message: msg } }), ctx).line).toBe('HolyArrs 1.3.27 is out');
	});
});

describe('another language (#2637)', () => {
	const start = { value: lang.value, words: lang.words };
	const spanish = () => {
		lang.value = 'es';
		lang.words = Object.fromEntries(Object.entries(en as Record<string, string>).map(([k, v]) => [k, `es:${v}`]));
	};
	const broken = (check: string, subject: string, message: string) => eventText(ev('health_broken', { TitleID: undefined, title_name: subject, Summary: message, Data: { check, state: 'warning', subject, message } }), ctx).line;
	const resting = 'Source Nyaa: No answer in time. Check the address, and that no firewall is in the way. HolyArrs tries again on its own.';
	afterEach(() => {
		lang.value = start.value;
		lang.words = start.words;
	});

	it('keeps the name where English says "it"', () => {
		expect(broken('media_server:1', 'Plex', 'HolyArrs could not connect to Plex.')).toBe('HolyArrs could not connect to it');
		spanish();
		expect(broken('media_server:1', 'Plex', 'HolyArrs could not connect to Plex.')).toBe('HolyArrs could not connect to Plex');
	});

	it('words your own add and ask as whole lines, and stands you alone as You', () => {
		const own = (Kind: string, Data: Record<string, unknown> = {}) => eventText(ev(Kind, { Actor: { kind: 'user', id: 1 } as EventRecord['Actor'], Data }), { ...ctx, people: undefined }).line;
		expect(own('title_added')).toBe('Added to the Library by you');
		expect(own('title_added', { why_added: 'ask' })).toBe('Added after an ask by you');
		expect(own('ask_made', { seasons: 'S01' })).toBe('You · S01');
	});

	it('translates a resting Source and the update line, each without what the row name says', () => {
		expect(broken('source:1', 'Nyaa', resting)).toBe(resting.replace('Source Nyaa: ', '').slice(0, -1));
		expect(broken('update', 'HolyArrs 1.4.3', 'HolyArrs 1.4.5 is out (this is 1.4.3)')).toBe('HolyArrs 1.4.5 is out');
		spanish();
		expect(broken('source:1', 'Nyaa', resting)).toBe(`Es:es:${resting.replace('Source Nyaa: ', '')}`);
		expect(broken('update', 'HolyArrs 1.4.3', 'HolyArrs 1.4.5 is out (this is 1.4.3)')).toBe('Es:HolyArrs 1.4.5 is out');
	});
});

describe('a title shown in another language (#2053)', () => {
	it('takes the English title off the stored summary', () => {
		const e = ev('episodes_removed', { title_name: 'La casa', title_original: 'The House', Summary: 'The House: removed 2 episodes' });
		expect(eventText(e, {}).line).toBe('Removed 2 episodes');
	});
});
