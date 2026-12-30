-- A person took their email out of My account. Without this it looks like one
-- they never typed, and single sign-on would put it back.
ALTER TABLE user_ask_settings ADD COLUMN email_cleared INTEGER NOT NULL DEFAULT 0;
