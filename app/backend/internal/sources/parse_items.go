package sources

import (
	"encoding/xml"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

func parseItems(body []byte, protocol string) ([]Item, error) {
	var x struct {
		XMLName xml.Name
		rssXML
	}
	if err := outbound.UnmarshalNamesXML(body, &x); err != nil {
		return nil, &Error{Kind: KindBroken, Msg: "results are not valid XML: " + err.Error()}
	}
	if strings.EqualFold(x.XMLName.Local, "html") {
		return nil, &Error{Kind: KindBroken, Msg: "results are not valid XML: a web page answered"}
	}
	out := make([]Item, 0, len(x.Items))
	for _, it := range x.Items {
		i := Item{Title: strings.TrimSpace(it.Title), GUID: it.GUID, Link: strings.TrimSpace(it.Enclosure.URL), Size: it.Enclosure.Length, Protocol: protocol,
			InfoURL: itemInfoURL(it.Comments, it.GUID)}
		if i.Link == "" {
			i.Link = strings.TrimSpace(it.Link)
		}
		if i.Size == 0 {
			i.Size = it.Size
		}
		switch it.Enclosure.Type {
		case "application/x-nzb":
			i.Protocol = "usenet"
		case "application/x-bittorrent":
			i.Protocol = "torrent"
		}
		pd := strings.TrimSpace(it.PubDate)
		if t, err := time.Parse(time.RFC1123Z, pd); err == nil {
			i.Published = t.UTC()
		} else if t, err := time.Parse(time.RFC1123, pd); err == nil {
			i.Published = t.UTC()
		}
		leechers := -1
		for _, a := range it.Attrs {
			name := strings.ToLower(a.Name)
			i.readFlag(name, a.Value)
			switch name {
			case "seeders":
				if n, err := strconv.Atoi(a.Value); err == nil {
					i.Seeders = &n
				}
			case "peers":
				if n, err := strconv.Atoi(a.Value); err == nil {
					i.Peers = &n
				}
			case "leechers":
				if n, err := strconv.Atoi(a.Value); err == nil && n >= 0 {
					leechers = n
				}
			case "infohash":
				if h := strings.ToLower(strings.TrimSpace(a.Value)); releasename.ValidInfoHash(h) {
					i.InfoHash = h
				}
			case "magneturl":
				// Prowlarr gives magnet-only indexers (Knaben) a download address but the magnet here; its hash needs no download.
				if h := MagnetHash(strings.TrimSpace(a.Value)); h != "" && i.InfoHash == "" {
					i.InfoHash = h
				}
				i.MagnetName = magnetName(strings.TrimSpace(a.Value))
			case "files":
				if n, err := strconv.Atoi(a.Value); err == nil && n > 0 {
					i.Files = n
				}
			case "tvdbid":
				i.TVDB, _ = strconv.Atoi(strings.TrimSpace(a.Value))
			case "tmdbid", "tmdb":
				i.TMDb, _ = strconv.Atoi(strings.TrimSpace(a.Value))
			case "imdb", "imdbid":
				i.IMDb = strings.TrimLeft(strings.TrimPrefix(strings.TrimSpace(a.Value), "tt"), "0")
			case "language":
				i.Languages = addLanguages(i.Languages, a.Value)
			case "size":
				if i.Size == 0 {
					i.Size, _ = strconv.ParseInt(a.Value, 10, 64)
				}
			}
		}
		// Some sites give leechers alone; peers counts the seeders too.
		if i.Peers == nil && i.Seeders != nil && leechers >= 0 {
			n := *i.Seeders + leechers
			i.Peers = &n
		}
		if len(i.Languages) == 0 {
			i.Languages = addLanguages(nil, it.Language)
		}
		if i.InfoHash == "" {
			i.InfoHash = MagnetHash(i.Link)
		}
		if i.Title == "" || i.Link == "" {
			continue
		}
		out = append(out, i)
	}
	return out, nil
}

// fullLink completes a link that names no server from its Source's address.
func fullLink(source, format, link string) string {
	ref, err := url.Parse(link)
	if err != nil || ref.Scheme != "" || link == "" || format == "site" {
		return link
	}
	if format != "rss" {
		source = feedAddress(source)
	}
	base, err := url.Parse(source)
	if err != nil || base.Host == "" {
		return link
	}
	return base.ResolveReference(ref).String()
}
