// IRC announce: the form to request mapping and the words for a network's state.
import type { Tone } from '#lib/core/format.ts';
import { t } from '#lib/core/i18n/i18n.svelte.ts';
import type { IrcChannel, IrcChannelForm, IrcLogLine, IrcLogPartName, IrcNetwork, IrcNetworkForm, IrcPreset, IrcPresetForm, IrcRule, IrcRuleForm, IrcState, IrcStatus } from './irc-types.ts';

/** The longest invite command the server takes (the bot name and its text together). */
export const inviteLimit = 501;

export function emptyNetworkForm(): IrcNetworkForm {
	return {
		name: '', server: '', tls: true, nick: '', username: '', real_name: '', enabled: true, allow_local_network: false,
		server_password: '', clear_server_password: false, sasl_account: '', sasl_password: '', clear_sasl: false,
		nickserv_password: '', clear_nickserv_password: false
	};
}

// Passwords are never sent back, so an edit starts with them empty.
export function networkFormFrom(n: IrcNetwork): IrcNetworkForm {
	return {
		...emptyNetworkForm(), name: n.name, server: n.server, tls: n.tls, nick: n.nick, username: n.username, real_name: n.real_name,
		enabled: n.enabled, allow_local_network: n.allow_local_network, sasl_account: n.sasl_account
	};
}

// A password goes only when typed (empty keeps the stored one); a clear flag goes only when asked.
export function networkBody(f: IrcNetworkForm): Record<string, unknown> {
	const body: Record<string, unknown> = {
		name: f.name.trim(), server: f.server.trim(), tls: f.tls, nick: f.nick.trim(), enabled: f.enabled, allow_local_network: f.allow_local_network,
		username: f.username.trim(), real_name: f.real_name.trim(), sasl_account: f.sasl_account.trim()
	};
	if (f.clear_server_password) body.clear_server_password = true;
	else if (f.server_password) body.server_password = f.server_password;
	if (f.clear_sasl) body.clear_sasl = true;
	else if (f.sasl_password) body.sasl_password = f.sasl_password;
	if (f.clear_nickserv_password) body.clear_nickserv_password = true;
	else if (f.nickserv_password) body.nickserv_password = f.nickserv_password;
	if (f.clear_channel_secrets) body.clear_channel_secrets = true;
	return body;
}

/** The host of a server typed as host, host:port or [v6]:port, lowercased. */
export function ircHost(server: string): string {
	const s = server.trim().toLowerCase();
	const v6 = /^\[([^\]]+)\]/.exec(s);
	if (v6) return v6[1];
	return (s.match(/:/g) ?? []).length === 1 ? s.slice(0, s.indexOf(':')) : s;
}

/** The host and port a server text stands for; without a port it is the usual one for the transport. */
export function ircAddress(server: string, tls: boolean): string {
	const s = server.trim().toLowerCase();
	const port = /^(?:\[[^\]]*\]|[^:]*):(\d+)$/.exec(s);
	return `${ircHost(s)} ${port ? Number(port[1]) : tls ? 6697 : 6667}`;
}

/** Whether saving the form would send a stored network's saved secrets to a new server or without TLS; the server then wants them typed again. */
export function secretsExposed(n: IrcNetwork | null, f: IrcNetworkForm): boolean {
	return !!n && (ircAddress(f.server, f.tls) !== ircAddress(n.server, n.tls) || (n.tls && !f.tls));
}

/** Whether a network keeps a password, typed or saved. */
export function hasPassword(n: IrcNetwork | null, f: IrcNetworkForm): boolean {
	const saved = (has: boolean | undefined, clear: boolean) => !!has && !clear;
	return !!(f.server_password || f.sasl_password || f.nickserv_password) ||
		saved(n?.has_server_password, f.clear_server_password) || saved(n?.has_sasl_password, f.clear_sasl) || saved(n?.has_nickserv_password, f.clear_nickserv_password);
}

/** Whether any channel of the network keeps a key or an invite command. */
export function channelSecrets(n: IrcNetwork | null): boolean {
	return !!n?.channels.some((c) => c.has_key || c.has_invite_command);
}

export function emptyChannelForm(): IrcChannelForm {
	return { name: '', key: '', clear_key: false, invite_command: '', clear_invite_command: false, enabled: true };
}

// The key and the invite command are never sent back, so an edit starts with them empty.
export function channelFormFrom(c: IrcChannel): IrcChannelForm {
	return { ...emptyChannelForm(), name: c.name, enabled: c.enabled };
}

// A secret goes only when typed (left out keeps the stored one); a clear flag goes only when asked.
export function channelBody(f: IrcChannelForm): Record<string, unknown> {
	const body: Record<string, unknown> = { name: f.name.trim(), enabled: f.enabled };
	if (f.clear_key) body.clear_key = true;
	else if (f.key) body.key = f.key;
	if (f.clear_invite_command) body.clear_invite_command = true;
	else if (f.invite_command.trim()) body.invite_command = f.invite_command.trim();
	return body;
}

export function emptyRuleForm(): IrcRuleForm {
	return {
		name: '', enabled: true, channels: [], announcers: '', free_words: '', lines: [{ pattern: '', optional: false }], url: '', accept_notice: false,
		multiline_seconds: '', passkey: '', clear_passkey: false, kinds: ['movie', 'tv', 'music'], priority: 25, tags: [], downloader_id: 0,
		allow_local_network: false, freeleech: 'any', categories: '', exclude_categories: ''
	};
}

export function ruleFormFrom(r: IrcRule): IrcRuleForm {
	const d = r.definition;
	return {
		name: r.name, enabled: r.enabled, channels: [...(d.channels ?? [])], announcers: (d.announcers ?? []).join('\n'), free_words: (d.free_words ?? []).join('\n'),
		lines: (d.lines ?? []).map((l) => ({ pattern: l.pattern, optional: !!l.optional })), url: d.url, accept_notice: !!d.accept_notice,
		multiline_seconds: d.multiline_timeout_ms ? d.multiline_timeout_ms / 1000 : '', passkey: '', clear_passkey: false,
		kinds: [...(r.kinds ?? [])], priority: r.priority, tags: [...(r.tags ?? [])], downloader_id: r.downloader_id ?? 0,
		allow_local_network: r.allow_local_network, freeleech: r.freeleech === 'only' ? 'only' : 'any',
		categories: (r.categories ?? []).join('\n'), exclude_categories: (r.exclude_categories ?? []).join('\n')
	};
}

/** Nicks or lines typed one per row (commas work too), without blanks or repeats. */
export function splitList(text: string): string[] {
	return [...new Set(text.split(/[\n,]/).map((x) => x.trim()).filter(Boolean))];
}

/** Category patterns typed one per line, without blanks or repeats. Commas stay, since a category may hold one. */
export function splitPatterns(text: string): string[] {
	return [...new Set(text.split('\n').map((x) => x.trim()).filter(Boolean))];
}

// kept is the stored rule, so fields the page does not show (field names, secret fields) stay as they are.
function definitionOf(f: IrcRuleForm, kept?: IrcRule): Record<string, unknown> {
	const seconds = f.multiline_seconds === '' ? 0 : Number(f.multiline_seconds);
	const definition: Record<string, unknown> = {
		channels: f.channels,
		announcers: splitList(f.announcers),
		lines: f.lines.filter((l) => l.pattern.trim()).map((l) => (l.optional ? { pattern: l.pattern.trim(), optional: true } : { pattern: l.pattern.trim() })),
		url: f.url.trim(),
		accept_notice: f.accept_notice,
		multiline_timeout_ms: Math.max(0, Math.round(seconds * 1000))
	};
	const freeWords = splitPatterns(f.free_words);
	if (freeWords.length) definition.free_words = freeWords;
	if (kept?.definition.fields) definition.fields = kept.definition.fields;
	if (kept?.definition.secret_fields) definition.secret_fields = kept.definition.secret_fields;
	return definition;
}

// Ticking a channel off and on again only moves it, which is not a change.
const sameDefinition = (a: Record<string, unknown>, b: Record<string, unknown>) => {
	const shape = (d: Record<string, unknown>) => JSON.stringify({ ...d, channels: [...(d.channels as string[])].sort() });
	return shape(a) === shape(b);
};

export function ruleBody(f: IrcRuleForm, kept?: IrcRule): Record<string, unknown> {
	const definition = definitionOf(f, kept);
	const body: Record<string, unknown> = {
		name: f.name.trim(), enabled: f.enabled, kinds: f.kinds, priority: Number(f.priority), tags: f.tags,
		downloader_id: f.downloader_id, allow_local_network: f.allow_local_network, freeleech: f.freeleech,
		categories: splitPatterns(f.categories), exclude_categories: splitPatterns(f.exclude_categories)
	};
	// Lines left as they were are not sent, so a correction from the site list that arrived while the form was open stays.
	if (!kept || !sameDefinition(definition, definitionOf(ruleFormFrom(kept), kept))) body.definition = definition;
	if (f.clear_passkey) body.clear_passkey = true;
	else if (f.passkey) body.passkey = f.passkey;
	return body;
}

/** The named groups a pattern defines, as {name} holes the address may use. */
export function groupsOf(pattern: string): string[] {
	return [...pattern.matchAll(/\(\?P?<([A-Za-z_][A-Za-z0-9_]*)>/g)].map((m) => m[1]);
}

export function stateWord(state: IrcState | string, enabled = true): string {
	if (!enabled) return t('irc.state.off');
	switch (state) {
		case 'connecting': return t('irc.state.connecting');
		case 'connected': return t('irc.state.connected');
		case 'failed': return t('irc.state.failed');
		case 'stopped': return t('irc.state.stopped');
		default: return t('irc.state.idle');
	}
}

export function stateTone(state: IrcState | string, enabled = true): Tone {
	if (!enabled) return 'idle';
	if (state === 'connected') return 'ok';
	if (state === 'connecting') return 'wait';
	if (state === 'failed') return 'fail';
	return 'idle';
}

/** One line for a channel: joined, off, or why it is not in. */
export function channelWord(c: { enabled: boolean; joined: boolean }, reason: string, networkState: IrcState | string): string {
	if (!c.enabled) return t('irc.channel.off');
	if (c.joined) return t('irc.channel.joined');
	if (reason) return t('irc.channel.notJoinedWhy', { reason });
	return networkState === 'connected' ? t('irc.channel.joining') : t('irc.channel.waiting');
}

export function channelTone(c: { enabled: boolean; joined: boolean }, reason: string): Tone {
	if (!c.enabled) return 'idle';
	if (c.joined) return 'ok';
	return reason ? 'fail' : 'wait';
}

/** The count line of a network's status: channels in, rules on, announces read. */
export function countsLine(s: IrcStatus['counts']): string {
	const line = t('irc.counts', { joined: s.channels_joined, channels: s.channels, rules: s.rules_enabled, handled: s.announces_handled, dropped: s.announces_dropped });
	return s.announces_filtered ? `${line} · ${t('irc.countsFiltered', { filtered: s.announces_filtered })}` : line;
}

export function emptyPresetForm(): IrcPresetForm {
	return { nick: '', password: '', account: '', passkey: '', invite_key: '', channel_key: '' };
}

// Only what the site asks for goes, so a value left from a hidden field is never sent.
export function presetBody(p: IrcPreset, f: IrcPresetForm): Record<string, unknown> {
	const body: Record<string, unknown> = {};
	if (!p.network_added) {
		body.nick = f.nick.trim();
		if (p.sign_in !== 'none' && f.password) body.password = f.password;
		if (p.sign_in === 'sasl' && f.account.trim()) body.account = f.account.trim();
	}
	if (p.passkey) body.passkey = f.passkey;
	if (p.invite_key && !p.channel_added) body.invite_key = f.invite_key;
	if (p.channel_key && !p.channel_added) body.channel_key = f.channel_key;
	return body;
}

export function presetReady(p: IrcPreset | null, f: IrcPresetForm): boolean {
	return !!p && (p.network_added || !!f.nick.trim()) && (!p.passkey || !!f.passkey) && (!p.invite_key || p.channel_added || !!f.invite_key) &&
		(!p.channel_key || p.channel_added || !!f.channel_key);
}

/** What happened to a logged channel line, in a few words. */
export function logWord(l: IrcLogLine): string {
	switch (l.outcome) {
		case 'read': return t('irc.log.read');
		case 'waiting': return t('irc.log.waiting');
		case 'nick': return t('irc.log.nick');
		case 'notice': return t('irc.log.notice');
		case 'no_rule': return t('irc.log.noRule');
		case 'no_match': return t('irc.log.noMatch');
		case 'filtered': return l.filter === 'freeleech' ? t('irc.log.filteredFreeleech') : t('irc.log.filteredCategory');
		case 'dropped': return t('irc.log.dropped');
		default: return t('irc.log.unreadable');
	}
}

/** What was read from the line and what became of it; empty when nothing was. */
export function logDetail(l: IrcLogLine): string {
	const result = l.result === 'chosen' ? t('irc.log.chosen') : l.result === 'held' ? t('irc.log.held') : l.result === 'not_picked' ? t('irc.log.notPicked') : l.result === 'failed' ? t('irc.log.failed') : '';
	return [l.title, l.category, l.freeleech ? t('irc.rule.freeleech') : '', result].filter(Boolean).join(' · ');
}

/** The parts of a line a rule picks out, in the legend's order. */
export const logParts: IrcLogPartName[] = ['title', 'category', 'size', 'freeleech', 'address'];

export function partWord(part: IrcLogPartName): string {
	switch (part) {
		case 'title': return t('irc.log.part.title');
		case 'category': return t('irc.log.part.category');
		case 'size': return t('irc.log.part.size');
		case 'freeleech': return t('irc.rule.freeleech');
		default: return t('irc.log.part.address');
	}
}

/** The mark beside a line: the words say the same, so it never carries the meaning alone. */
export function logTone(l: IrcLogLine): 'ok' | 'wait' | 'fail' | 'idle' {
	if (l.outcome === 'read') return 'ok';
	if (l.outcome === 'filtered' || l.outcome === 'waiting') return 'wait';
	if (l.outcome === 'dropped' || l.outcome === 'unreadable') return 'fail';
	return 'idle';
}
