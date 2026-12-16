-- What an IRC rule keeps from the announces it reads: only freeleech ones or
-- all, and category patterns to keep or to leave out. The defaults keep
-- every announce, so a stored rule reads as before.
ALTER TABLE irc_rules ADD COLUMN freeleech TEXT NOT NULL DEFAULT 'any' CHECK (freeleech IN ('any', 'only'));
ALTER TABLE irc_rules ADD COLUMN categories TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(categories));
ALTER TABLE irc_rules ADD COLUMN exclude_categories TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(exclude_categories));
