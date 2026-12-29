-- A built-in Downloader kind may be served by a plugin instead of the code
-- inside HolyArrs: plugin holds that plugin's id, '' keeps the built-in. The
-- kind stays, so everything that depends on it keeps working. Add-only.
ALTER TABLE downloaders ADD COLUMN plugin TEXT NOT NULL DEFAULT '';
