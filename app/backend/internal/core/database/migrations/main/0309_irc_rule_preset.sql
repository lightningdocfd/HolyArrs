-- The announce list entry a rule was set up from, so a corrected line format
-- reaches it. Empty for a rule written by hand.
ALTER TABLE irc_rules ADD COLUMN preset TEXT NOT NULL DEFAULT '';
ALTER TABLE irc_rules ADD COLUMN preset_terms TEXT NOT NULL DEFAULT '';
