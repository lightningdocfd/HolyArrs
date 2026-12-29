-- holyarrs:foreign-key-rebuild
-- IRC announce records. A rule that reads release announcements from an IRC
-- channel owns one Source of format 'irc', so judging, choosing, priorities
-- and seen-release checks work as they do for any Source. Widen the format
-- check to allow it, keeping every id, row and trigger and the counter that
-- stops a removed id being handed out again, then add the network,
-- channel and rule tables. Passwords and keys are kept in the vault; the
-- tables hold only the id of each secret.

DROP TRIGGER import_created_source_resumed;
DROP TRIGGER import_created_source_gone;

CREATE TEMP TABLE sources_seq AS SELECT seq FROM sqlite_sequence WHERE name = 'sources';

CREATE TABLE sources_new (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    created_at TEXT NOT NULL, created_by TEXT NOT NULL,
    updated_at TEXT NOT NULL, updated_by TEXT NOT NULL,
    name         TEXT NOT NULL UNIQUE,
    protocol     TEXT NOT NULL CHECK (protocol IN ('torrent', 'usenet') OR (length(protocol) BETWEEN 2 AND 31 AND protocol GLOB '[a-z]*' AND protocol NOT GLOB '*[^a-z0-9-]*')),
    format       TEXT NOT NULL CHECK (format IN ('newznab', 'torznab', 'rss', 'bridge', 'site', 'irc')),
    url          TEXT NOT NULL,
    secret_ref   INTEGER,
    use_for      TEXT NOT NULL DEFAULT '{}',
    kinds        TEXT NOT NULL DEFAULT '[]',
    categories   TEXT NOT NULL DEFAULT '{}',
    min_seeders  INTEGER,
    limits       TEXT NOT NULL DEFAULT '{}',
    proxy_id     INTEGER,
    priority     INTEGER NOT NULL DEFAULT 25,
    state        TEXT NOT NULL DEFAULT 'enabled' CHECK (state IN ('enabled', 'paused', 'disabled')),
    pause_reason TEXT CHECK (pause_reason IN ('down', 'rate_limited', 'login_refused', 'blocked', 'broken_definition')),
    paused_until TEXT,
    extra        TEXT NOT NULL DEFAULT '{}',
    allow_local_network INTEGER NOT NULL DEFAULT 0,
    proxy_url TEXT NOT NULL DEFAULT '',
    proxy_secret_ref INTEGER,
    proxy_allow_local_network INTEGER NOT NULL DEFAULT 0,
    path_secret_ref INTEGER,
    tags TEXT NOT NULL DEFAULT '[]' CHECK(json_valid(tags)),
    downloader_id INTEGER,
    multi_languages TEXT NOT NULL DEFAULT '[]' CHECK(json_valid(multi_languages)),
    no_language_languages TEXT NOT NULL DEFAULT '[]' CHECK(json_valid(no_language_languages)),
    site_secret_ref INTEGER,
    session_secret_ref INTEGER
);

INSERT INTO sources_new(id, created_at, created_by, updated_at, updated_by, name, protocol, format, url, secret_ref,
    use_for, kinds, categories, min_seeders, limits, proxy_id, priority, state, pause_reason, paused_until, extra,
    allow_local_network, proxy_url, proxy_secret_ref, proxy_allow_local_network, path_secret_ref, tags,
    downloader_id, multi_languages, no_language_languages, site_secret_ref, session_secret_ref)
SELECT id, created_at, created_by, updated_at, updated_by, name, protocol, format, url, secret_ref,
    use_for, kinds, categories, min_seeders, limits, proxy_id, priority, state, pause_reason, paused_until, extra,
    allow_local_network, proxy_url, proxy_secret_ref, proxy_allow_local_network, path_secret_ref, tags,
    downloader_id, multi_languages, no_language_languages, site_secret_ref, session_secret_ref FROM sources;

DROP TABLE sources;
ALTER TABLE sources_new RENAME TO sources;

UPDATE sqlite_sequence SET seq = max(seq, coalesce((SELECT max(seq) FROM sources_seq), 0)) WHERE name = 'sources';
DROP TABLE sources_seq;

CREATE TRIGGER import_created_source_resumed AFTER UPDATE OF state ON sources
WHEN OLD.state = 'disabled' AND NEW.state <> 'disabled'
BEGIN
    UPDATE import_created SET live = 0 WHERE tbl = 'sources' AND item_id = NEW.id;
END;

CREATE TRIGGER import_created_source_gone AFTER DELETE ON sources
BEGIN
    UPDATE import_created SET live = 0 WHERE tbl = 'sources' AND item_id = OLD.id;
END;

CREATE TABLE irc_networks (
    id                    INTEGER PRIMARY KEY,
    created_at TEXT NOT NULL, created_by TEXT NOT NULL,
    updated_at TEXT NOT NULL, updated_by TEXT NOT NULL,
    name                  TEXT NOT NULL UNIQUE COLLATE NOCASE CHECK (length(name) BETWEEN 1 AND 80),
    server                TEXT NOT NULL CHECK (length(server) BETWEEN 3 AND 300),
    tls                   INTEGER NOT NULL DEFAULT 1 CHECK (tls IN (0, 1)),
    nick                  TEXT NOT NULL CHECK (length(nick) BETWEEN 1 AND 64),
    username              TEXT NOT NULL DEFAULT '' CHECK (length(username) <= 64),
    real_name             TEXT NOT NULL DEFAULT '' CHECK (length(real_name) <= 128),
    enabled               INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1)),
    allow_local_network   INTEGER NOT NULL DEFAULT 0 CHECK (allow_local_network IN (0, 1)),
    server_password_ref   INTEGER,
    sasl_account          TEXT NOT NULL DEFAULT '' CHECK (length(sasl_account) <= 128),
    sasl_password_ref     INTEGER,
    nickserv_password_ref INTEGER,
    state                 TEXT NOT NULL DEFAULT 'idle' CHECK (state IN ('idle', 'connecting', 'connected', 'failed', 'stopped')),
    last_error            TEXT NOT NULL DEFAULT '',
    last_event_at         TEXT,
    connected_at          TEXT
);

CREATE TABLE irc_channels (
    id             INTEGER PRIMARY KEY,
    created_at TEXT NOT NULL, created_by TEXT NOT NULL,
    updated_at TEXT NOT NULL, updated_by TEXT NOT NULL,
    network_id     INTEGER NOT NULL REFERENCES irc_networks(id) ON DELETE CASCADE,
    name           TEXT NOT NULL COLLATE NOCASE CHECK (length(name) BETWEEN 2 AND 200),
    key_secret_ref INTEGER,
    invite_command TEXT NOT NULL DEFAULT '' CHECK (length(invite_command) <= 501),
    enabled        INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1)),
    joined         INTEGER NOT NULL DEFAULT 0 CHECK (joined IN (0, 1)),
    last_error     TEXT NOT NULL DEFAULT '',
    UNIQUE (network_id, name)
);

CREATE TABLE irc_rules (
    id               INTEGER PRIMARY KEY,
    created_at TEXT NOT NULL, created_by TEXT NOT NULL,
    updated_at TEXT NOT NULL, updated_by TEXT NOT NULL,
    network_id       INTEGER NOT NULL REFERENCES irc_networks(id) ON DELETE CASCADE,
    source_id        INTEGER NOT NULL UNIQUE REFERENCES sources(id) ON DELETE CASCADE,
    name             TEXT NOT NULL COLLATE NOCASE CHECK (length(name) BETWEEN 1 AND 70),
    enabled          INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1)),
    definition       TEXT NOT NULL CHECK (json_valid(definition)),
    last_announce_at TEXT,
    last_error       TEXT NOT NULL DEFAULT '',
    UNIQUE (network_id, name)
);

CREATE INDEX irc_channels_network ON irc_channels(network_id);
CREATE INDEX irc_rules_network ON irc_rules(network_id);
