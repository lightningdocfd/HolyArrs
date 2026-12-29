-- Two more secrets of a Source that signs in with a user name and a password:
-- what some sites ask beside the password, and the session the site gave for it.
ALTER TABLE sources ADD COLUMN site_secret_ref INTEGER;
ALTER TABLE sources ADD COLUMN session_secret_ref INTEGER;
