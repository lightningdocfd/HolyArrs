package sources

import (
	"net/url"
	"strings"
)

// infoURLKey keeps the link to the release's own page on its Source with a
// stored Release, so the search screens can open it.
const infoURLKey = "info_url"

// fileCountKey keeps how many files a Source says a torrent holds with a
// stored Release.
const fileCountKey = "file_count"

// freeleechKey marks a stored torrent Release its Source called freeleech.
const freeleechKey = "freeleech"

// doubleUploadKey marks a stored torrent Release its Source gives double upload credit for.
const doubleUploadKey = "double_upload"

// runtimeKey marks a stored Release with how long everything in it runs, in minutes.
const runtimeKey = "runtime_minutes"

// estimatedBitrate is the whole Release's average in bits per second, from its
// size and runtime; 0 when either is not known.
func estimatedBitrate(size int64, parsed map[string]any) int64 {
	var minutes float64
	switch m := parsed[runtimeKey].(type) {
	case int:
		minutes = float64(m)
	case float64:
		minutes = m
	}
	if size <= 0 || minutes <= 0 {
		return 0
	}
	return int64(float64(size) * 8 / (minutes * 60))
}

// categoryKey keeps the category an IRC announce named for a Release.
const categoryKey = "category"

// storedFreeleech and storedCategory read back what was kept with a Release.
func storedFreeleech(parsed map[string]any) bool {
	b, _ := parsed[freeleechKey].(bool)
	return b
}

func storedCategory(parsed map[string]any) string {
	s, _ := parsed[categoryKey].(string)
	return s
}

// storedFileCount reads back the count kept with a Release: 0 when the Source
// gave none. Usenet counts are not files on disk, so only torrents keep one.
func storedFileCount(parsed map[string]any) int {
	n, _ := parsed[fileCountKey].(float64)
	if n < 1 {
		return 0
	}
	return int(n)
}

// webLink returns s when it is an http or https address with a host, and ""
// for anything else, so no script or data link reaches a screen.
func webLink(s string) string {
	s = strings.TrimSpace(s)
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return ""
	}
	if sc := strings.ToLower(u.Scheme); sc != "http" && sc != "https" {
		return ""
	}
	return s
}

// itemInfoURL picks the release's page: the comments link, else the guid
// when that is a web address, as the old apps do.
func itemInfoURL(comments, guid string) string {
	if u := webLink(comments); u != "" {
		return u
	}
	return webLink(guid)
}

// keepInfoURL returns the link to store, or "" when it holds one of the
// Source's keys, which must never reach a screen.
func keepInfoURL(link string, keys []string) string {
	link = webLink(link)
	if link == "" || cleanLink(link, keys) != link {
		return ""
	}
	return link
}

// storedInfoURL reads back the link kept with a Release.
func storedInfoURL(parsed map[string]any) string {
	s, _ := parsed[infoURLKey].(string)
	return webLink(s)
}
