import { describe, expect, it } from 'vitest';
import { logDetail, logTone, logWord, partWord, channelBody, channelFormFrom, channelSecrets, channelTone, channelWord, countsLine, hasPassword, ircHost, secretsExposed, emptyChannelForm, emptyNetworkForm, emptyRuleForm, groupsOf, networkBody, networkFormFrom, ruleBody, ruleFormFrom, splitList, splitPatterns, stateTone, stateWord, emptyPresetForm, presetBody, presetReady } from './irc.ts';
import type { IrcNetwork, IrcPreset, IrcRule } from './irc-types.ts';

const network: IrcNetwork = {
	id: 1, name: 'Lab', server: 'irc.lab:6697', tls: true, nick: 'holy', username: 'holy', real_name: 'Holy', enabled: true, allow_local_network: false,
	has_server_password: true, sasl_account: 'acct', has_sasl_password: true, has_nickserv_password: false, state: 'connected', last_error: '',
	last_event_at: null, connected_at: null, channels: []
};

const rule: IrcRule = {
	id: 4, network_id: 1, source_id: 9, name: 'Lab rule', enabled: true, has_passkey: true, kinds: ['movie'], priority: 20, tags: ['hd'], downloader_id: null,
	allow_local_network: true, last_announce_at: null, last_error: '',
	definition: { channels: ['#announce'], announcers: ['Bot'], lines: [{ pattern: '(?P<title>.+)' }, { pattern: 'x', optional: true }], url: 'https://t.example/{id}', multiline_timeout_ms: 5000, fields: { size: 'sz' }, secret_fields: ['id'] }
};

describe('network form', () => {
	it('starts with TLS on and nothing typed', () => {
		const f = emptyNetworkForm();
		expect(f.tls).toBe(true);
		expect(f.server_password).toBe('');
	});
	it('never carries a stored password into the form', () => {
		const f = networkFormFrom(network);
		expect(f.server_password).toBe('');
		expect(f.sasl_password).toBe('');
		expect(f.sasl_account).toBe('acct');
	});
	it('leaves a password out unless typed, and sends a clear flag only when asked', () => {
		const f = networkFormFrom(network);
		const kept = networkBody(f);
		expect(kept).not.toHaveProperty('server_password');
		expect(kept).not.toHaveProperty('clear_server_password');
		const typed = networkBody({ ...f, server_password: 'new-one', clear_nickserv_password: true, nickserv_password: 'ignored' });
		expect(typed.server_password).toBe('new-one');
		expect(typed.clear_nickserv_password).toBe(true);
		expect(typed).not.toHaveProperty('nickserv_password');
	});
	it('trims names and never offers a way to skip certificate checks', () => {
		const body = networkBody({ ...emptyNetworkForm(), name: ' Lab ', server: ' irc.lab ', nick: ' holy ' });
		expect(body).toMatchObject({ name: 'Lab', server: 'irc.lab', nick: 'holy', tls: true });
		expect(Object.keys(body).join(' ')).not.toMatch(/skip|verify|insecure/);
	});
});

describe('saved secrets on a new host or without TLS', () => {
	const net = { id: 1, name: 'N', server: 'irc.one.org:6697', tls: true, nick: 'n', username: '', real_name: '', enabled: true, allow_local_network: false,
		has_server_password: true, sasl_account: '', has_sasl_password: false, has_nickserv_password: false, state: 'idle' as const, last_error: '',
		last_event_at: null, connected_at: null, channels: [{ id: 2, network_id: 1, name: '#a', has_key: false, has_invite_command: true, enabled: true, joined: false, last_error: '' }] };
	it('sees a new host, a new port and TLS turned off', () => {
		const f = networkFormFrom(net);
		expect(secretsExposed(net, f)).toBe(false);
		expect(secretsExposed(net, { ...f, server: 'IRC.one.org' })).toBe(false);
		expect(secretsExposed(net, { ...f, server: 'irc.one.org:6667' })).toBe(true);
		expect(secretsExposed(net, { ...f, server: 'irc.two.org' })).toBe(true);
		expect(secretsExposed(net, { ...f, tls: false })).toBe(true);
		expect(secretsExposed(null, { ...f, tls: false })).toBe(false);
		expect(ircHost('[::1]:6697')).toBe('::1');
	});
	it('knows a saved or typed password and the channel secrets', () => {
		const f = networkFormFrom(net);
		expect(hasPassword(net, f)).toBe(true);
		expect(hasPassword(net, { ...f, clear_server_password: true })).toBe(false);
		expect(hasPassword(null, { ...emptyNetworkForm(), sasl_password: 'p' })).toBe(true);
		expect(channelSecrets(net)).toBe(true);
		expect(networkBody({ ...f, clear_channel_secrets: true }).clear_channel_secrets).toBe(true);
		expect(networkBody(f)).not.toHaveProperty('clear_channel_secrets');
	});
});

describe('channel form', () => {
	it('keeps the key out of a change that does not touch it', () => {
		const f = channelFormFrom({ id: 2, network_id: 1, name: '#a', has_key: true, has_invite_command: true, enabled: true, joined: false, last_error: '' });
		expect(f.key).toBe('');
		expect(channelBody(f)).toEqual({ name: '#a', enabled: true });
		expect(channelBody({ ...f, key: 'k' }).key).toBe('k');
		expect(channelBody({ ...f, clear_key: true, key: 'k' })).toMatchObject({ clear_key: true });
		expect(channelBody({ ...f, clear_key: true, key: 'k' })).not.toHaveProperty('key');
	});
	it('starts enabled', () => expect(emptyChannelForm().enabled).toBe(true));
	it('sends the invite command only when typed, and clears it only when asked', () => {
		const f = emptyChannelForm();
		expect(channelBody({ ...f, name: '#a', invite_command: ' Bot !invite k ' })).toMatchObject({ invite_command: 'Bot !invite k' });
		expect(channelBody({ ...f, name: '#a', invite_command: 'x', clear_invite_command: true })).toEqual({ name: '#a', enabled: true, clear_invite_command: true });
	});
});

describe('rule form', () => {
	it('splits nicks on lines and commas without blanks or repeats', () => {
		expect(splitList(' Bot, Other\nBot\n\n')).toEqual(['Bot', 'Other']);
	});
	it('reads a stored rule back and keeps what the page does not show', () => {
		const f = ruleFormFrom(rule);
		expect(f.multiline_seconds).toBe(5);
		expect(f.passkey).toBe('');
		expect(f.lines[1]).toEqual({ pattern: 'x', optional: true });
		const body = ruleBody({ ...f, announcers: 'Bot\nOther' }, rule);
		expect(body.definition).toMatchObject({ fields: { size: 'sz' }, secret_fields: ['id'], multiline_timeout_ms: 5000 });
		expect(body).not.toHaveProperty('passkey');
		expect(body.downloader_id).toBe(0);
	});
	it('drops empty line patterns and writes optional only when set', () => {
		const f = { ...emptyRuleForm(), name: 'R', url: 'https://t.example/x', channels: ['#a'], announcers: 'Bot', lines: [{ pattern: ' a ', optional: false }, { pattern: '', optional: true }, { pattern: 'b', optional: true }], passkey: 'abcd1234' };
		const body = ruleBody(f);
		expect((body.definition as { lines: unknown[] }).lines).toEqual([{ pattern: 'a' }, { pattern: 'b', optional: true }]);
		expect(body.passkey).toBe('abcd1234');
	});
	it('clears a passkey instead of sending one', () => {
		const body = ruleBody({ ...ruleFormFrom(rule), clear_passkey: true, passkey: 'abcd' });
		expect(body.clear_passkey).toBe(true);
		expect(body).not.toHaveProperty('passkey');
	});
	it('finds named groups in a pattern', () => {
		expect(groupsOf('^(?P<title>.+) - (?<size>[0-9.]+ GB) \\((\\d+)\\)')).toEqual(['title', 'size']);
		expect(groupsOf('no groups (here)')).toEqual([]);
	});
});

describe('state words', () => {
	it('names each state and tone, and Off beats the state when the network is off', () => {
		expect(stateWord('connected')).toBe('Connected');
		expect(stateWord('connecting')).toBe('Connecting');
		expect(stateWord('failed')).toBe('Failed');
		expect(stateWord('idle')).toBe('Waiting');
		expect(stateWord('connected', false)).toBe('Off');
		expect(stateTone('connected')).toBe('ok');
		expect(stateTone('connecting')).toBe('wait');
		expect(stateTone('failed')).toBe('fail');
		expect(stateTone('connected', false)).toBe('idle');
	});
	it('says why a channel is not joined', () => {
		expect(channelWord({ enabled: true, joined: true }, '', 'connected')).toBe('Joined');
		expect(channelWord({ enabled: true, joined: false }, 'invite only', 'connected')).toBe('Not joined: invite only');
		expect(channelWord({ enabled: true, joined: false }, '', 'connected')).toBe('Joining');
		expect(channelWord({ enabled: true, joined: false }, '', 'failed')).toBe('Waiting for the network');
		expect(channelWord({ enabled: false, joined: false }, '', 'connected')).toBe('Off');
		expect(channelTone({ enabled: true, joined: false }, 'banned')).toBe('fail');
		expect(channelTone({ enabled: true, joined: true }, '')).toBe('ok');
	});
	it('adds the filtered count only when something was left out', () => {
		const base = { channels: 2, channels_joined: 1, rules: 3, rules_enabled: 2, announces_handled: 7, announces_dropped: 1 };
		expect(countsLine({ ...base, announces_filtered: 0 })).not.toContain('filters');
		expect(countsLine({ ...base, announces_filtered: 4 })).toBe('1 of 2 channels joined · 2 rules on · 7 announces read, 1 dropped · 4 left out by filters');
	});
	it('writes the counts line', () => {
		expect(countsLine({ channels: 2, channels_joined: 1, rules: 3, rules_enabled: 2, announces_handled: 7, announces_dropped: 1 })).toBe('1 of 2 channels joined · 2 rules on · 7 announces read, 1 dropped');
	});
});

describe('rule filters', () => {
	it('starts with every announce kept', () => {
		const f = emptyRuleForm();
		expect([f.freeleech, f.categories, f.exclude_categories]).toEqual(['any', '', '']);
		expect(ruleBody(f)).toMatchObject({ freeleech: 'any', categories: [], exclude_categories: [] });
	});
	it('reads an older rule with no filters as keeping everything', () => {
		const f = ruleFormFrom(rule);
		expect([f.freeleech, f.categories, f.exclude_categories]).toEqual(['any', '', '']);
	});
	it('shows stored patterns one per line and sends them back trimmed, without blanks or repeats', () => {
		const f = ruleFormFrom({ ...rule, freeleech: 'only', categories: ['Movies*', 'TV, HD'], exclude_categories: ['*XXX*'] });
		expect(f.freeleech).toBe('only');
		expect(f.categories).toBe('Movies*\nTV, HD');
		const body = ruleBody({ ...f, categories: ' Movies* \n\nTV, HD\nMovies*\n', exclude_categories: '' });
		expect(body).toMatchObject({ freeleech: 'only', categories: ['Movies*', 'TV, HD'], exclude_categories: [] });
	});
	it('splits patterns on new lines only', () => {
		expect(splitPatterns('a, b\n c ')).toEqual(['a, b', 'c']);
	});
});

describe('a site from the list', () => {
	const preset: IrcPreset = {
		id: 'example', name: 'Example Tracker', about: '', kinds: ['movie'], network: 'ExampleNet', server: 'irc.example.org:6697', channel: '#announce',
		sign_in: 'sasl', passkey: true, invite_key: true, channel_key: false, network_added: false, channel_added: false,
		network_off: false, download_host: 'tracker.example.org', invite_bot: 'ExampleBot', invite_text: 'letmein {invite_key} {nick}'
	};
	const typed = { ...emptyPresetForm(), nick: ' holy ', password: 'pw', passkey: 'key1', invite_key: 'inv', channel_key: 'left over' };

	it('sends only what the site asks for', () => {
		expect(presetBody(preset, typed)).toEqual({ nick: 'holy', password: 'pw', passkey: 'key1', invite_key: 'inv' });
	});

	it('leaves the nick and passwords out when the server is already added', () => {
		const there = { ...preset, network_added: true, channel_added: true };
		expect(presetBody(there, typed)).toEqual({ passkey: 'key1' });
		expect(presetReady(there, { ...emptyPresetForm(), passkey: 'key1' })).toBe(true);
	});

	it('is not ready without the nick and keys the site needs', () => {
		expect(presetReady(null, typed)).toBe(false);
		expect(presetReady(preset, { ...typed, nick: ' ' })).toBe(false);
		expect(presetReady(preset, { ...typed, invite_key: '' })).toBe(false);
		expect(presetReady(preset, typed)).toBe(true);
	});
});

describe('saving a stored rule', () => {
	it('sends the lines only when they were changed', () => {
		const f = ruleFormFrom(rule);
		expect(ruleBody(f, rule)).not.toHaveProperty('definition');
		expect(ruleBody({ ...f, name: 'Other', priority: 3 }, rule)).not.toHaveProperty('definition');
		expect(ruleBody({ ...f, url: 'https://t.example/other/{id}' }, rule)).toHaveProperty('definition.url', 'https://t.example/other/{id}');
		expect(ruleBody(f)).toHaveProperty('definition');
	});

	it('asks for the channel key a listed site needs', () => {
		const p = { passkey: false, invite_key: false, channel_key: true, network_added: true, channel_added: false } as IrcPreset;
		expect(presetReady(p, emptyPresetForm())).toBe(false);
		expect(presetReady(p, { ...emptyPresetForm(), channel_key: 'k' })).toBe(true);
	});
});

describe('other words for free', () => {
	it('sends one word per line, and nothing when empty', () => {
		const f = { ...emptyRuleForm(), free_words: 'gratis\n gratis \n0$ today\n' };
		expect((ruleBody(f).definition as Record<string, unknown>).free_words).toEqual(['gratis', '0$ today']);
		expect(ruleBody(emptyRuleForm()).definition).not.toHaveProperty('free_words');
	});
});

describe('announce log', () => {
	const line = { at: '2026-01-01T00:00:00Z', channel: '#a', nick: 'Bot', text: 'x' };
	it('says what happened to a line', () => {
		expect(logWord({ ...line, outcome: 'nick' })).toBe('Ignored: not an announcer');
		expect(logWord({ ...line, outcome: 'filtered', filter: 'category' })).toBe('Left out by filters: category');
		expect(logWord({ ...line, outcome: 'filtered', filter: 'freeleech' })).toBe('Left out by filters: not freeleech');
	});
	it('lists what was read and what became of it', () => {
		expect(logDetail({ ...line, outcome: 'read', title: 'A.Title', category: 'TV', freeleech: true, result: 'held' })).toBe('A.Title · TV · Freeleech · held');
		expect(logDetail({ ...line, outcome: 'no_match' })).toBe('');
	});
});

describe('log marks', () => {
	const line = { at: '2026-01-01T00:00:00Z', channel: '#a', nick: 'Bot', text: 'x' };
	it('names each part and tones each outcome', () => {
		expect([partWord('title'), partWord('freeleech'), partWord('address')]).toEqual(['Title', 'Freeleech', 'Address']);
		expect(logTone({ ...line, outcome: 'read' })).toBe('ok');
		expect(logTone({ ...line, outcome: 'filtered' })).toBe('wait');
		expect(logTone({ ...line, outcome: 'dropped' })).toBe('fail');
		expect(logTone({ ...line, outcome: 'nick' })).toBe('idle');
	});
});
