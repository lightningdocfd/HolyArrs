-- IPTorrents used with a browser cookie is its own site now; the saved cookie,
-- user agent and address stay (#3387). A damaged row is left as it is.
UPDATE sources SET extra = json_remove(json_set(extra, '$.site', 'iptorrents-cookie'), '$.site_login')
WHERE format = 'site' AND CASE WHEN json_valid(extra)
  THEN json_extract(extra, '$.site') = 'iptorrents' AND json_extract(extra, '$.site_login') = 'cookie' ELSE 0 END;
