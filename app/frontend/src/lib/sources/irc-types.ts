// What the IRC announce routes (/api/v1/irc/networks) answer and take.

export type IrcState = 'idle' | 'connecting' | 'connected' | 'failed' | 'stopped';

export interface IrcChannel {
	id: number;
	network_id: number;
	name: string;
	has_key: boolean;
	// The invite command may carry a tracker key, so it is never sent back.
	has_invite_command: boolean;
	enabled: boolean;
	joined: boolean;
	last_error: string;
}

export interface IrcNetwork {
	id: number;
	name: string;
	server: string;
	tls: boolean;
	nick: string;
	username: string;
	real_name: string;
	enabled: boolean;
	allow_local_network: boolean;
	has_server_password: boolean;
	sasl_account: string;
	has_sasl_password: boolean;
	has_nickserv_password: boolean;
	state: IrcState;
	last_error: string;
	last_event_at: string | null;
	connected_at: string | null;
	channels: IrcChannel[];
}

export interface IrcStatus {
	network_id: number;
	name: string;
	enabled: boolean;
	state: IrcState;
	running: boolean;
	last_error: string;
	last_event_at: string | null;
	connected_at: string | null;
	last_announce_at: string | null;
	channels: { id: number; name: string; enabled: boolean; joined: boolean; reason: string }[];
	rules: { id: number; name: string; enabled: boolean; last_announce_at: string | null; last_error: string }[];
	counts: {
		channels: number;
		channels_joined: number;
		rules: number;
		rules_enabled: number;
		announces_handled: number;
		announces_dropped: number;
		announces_filtered?: number;
	};
}

/** any reads every announce; only reads the ones marked freeleech. */
export type IrcFreeleech = 'any' | 'only';

export interface IrcDefinition {
	name?: string;
	channels: string[];
	announcers: string[];
	lines: { pattern: string; optional?: boolean }[];
	url: string;
	fields?: Record<string, string>;
	secret_fields?: string[];
	free_words?: string[];
	accept_notice?: boolean;
	multiline_timeout_ms?: number;
}

export interface IrcRule {
	id: number;
	network_id: number;
	source_id: number;
	name: string;
	enabled: boolean;
	definition: IrcDefinition;
	has_passkey: boolean;
	kinds: string[];
	priority: number;
	tags: string[] | null;
	downloader_id: number | null;
	allow_local_network: boolean;
	last_announce_at: string | null;
	last_error: string;
	freeleech?: IrcFreeleech;
	categories?: string[];
	exclude_categories?: string[];
	/** The announce list entry that keeps the lines current. */
	preset?: string;
	/** The list now names another server, channel or download host than the rule uses. */
	list_changed?: boolean;
	/** The site left the list, which switched the rule off. */
	list_removed?: boolean;
}

export interface IrcNetworkForm {
	name: string;
	server: string;
	tls: boolean;
	nick: string;
	username: string;
	real_name: string;
	enabled: boolean;
	allow_local_network: boolean;
	server_password: string;
	clear_server_password: boolean;
	sasl_account: string;
	sasl_password: string;
	clear_sasl: boolean;
	nickserv_password: string;
	clear_nickserv_password: boolean;
	// Set by the form when a new host or TLS turned off would send the channels' saved secrets.
	clear_channel_secrets?: boolean;
}

export interface IrcChannelForm {
	name: string;
	key: string;
	clear_key: boolean;
	invite_command: string;
	clear_invite_command: boolean;
	enabled: boolean;
}

export interface IrcRuleForm {
	name: string;
	enabled: boolean;
	channels: string[];
	// announcers are typed one per line.
	announcers: string;
	lines: { pattern: string; optional: boolean }[];
	url: string;
	accept_notice: boolean;
	free_words: string;
	multiline_seconds: number | '';
	passkey: string;
	clear_passkey: boolean;
	kinds: string[];
	priority: number;
	tags: string[];
	downloader_id: number;
	allow_local_network: boolean;
	freeleech: IrcFreeleech;
	// Category patterns are typed one per line.
	categories: string;
	exclude_categories: string;
}

/** One site of the announce list and what it asks for. */
export interface IrcPreset {
	id: string;
	name: string;
	about: string;
	kinds: string[];
	network: string;
	server: string;
	channel: string;
	sign_in: 'none' | 'nickserv' | 'sasl';
	passkey: boolean;
	invite_key: boolean;
	channel_key: boolean;
	network_added: boolean;
	channel_added: boolean;
	network_off: boolean;
	download_host: string;
	invite_bot: string;
	invite_text: string;
}

export interface IrcPresetForm {
	nick: string;
	password: string;
	account: string;
	passkey: string;
	invite_key: string;
	channel_key: string;
}

export type IrcLogPartName = 'title' | 'category' | 'size' | 'freeleech' | 'address';

export interface IrcLogLine {
	parts?: { text: string; part?: IrcLogPartName }[];
	at: string;
	channel: string;
	nick: string;
	text: string;
	outcome: 'read' | 'waiting' | 'no_rule' | 'nick' | 'notice' | 'no_match' | 'filtered' | 'dropped' | 'unreadable';
	rule?: string;
	filter?: 'freeleech' | 'category';
	title?: string;
	category?: string;
	size?: number;
	freeleech?: boolean;
	result?: 'chosen' | 'held' | 'not_picked' | 'failed';
}
