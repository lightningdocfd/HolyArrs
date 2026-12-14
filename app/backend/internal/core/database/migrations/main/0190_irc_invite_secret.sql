-- A tracker's invite command often carries a personal key, as in
-- "Bot !invite <key>", so it is kept in the vault like a channel key. The
-- table holds only the id of the secret. The old plain column stays so a
-- stored row still reads; a save moves its value into the vault.
ALTER TABLE irc_channels ADD COLUMN invite_secret_ref INTEGER;
