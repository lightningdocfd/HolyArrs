package mediaservers

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
)

const PlaybackPollInterval = 5 * time.Second
const playbackMaxGap = 2 * PlaybackPollInterval
const playbackTimeout = 4 * time.Second

type playbackKey struct {
	Session string
	Account string
	Item    string
}

type playbackSample struct {
	key                   playbackKey
	title, person, device string
	method, state         string
	position, duration    int64
	kind                  string
	guids                 []string
	details               streamDetails
	thumb, file           string
	showKey               string
	library               string
}

type plexPlayback struct {
	Type       string `xml:"type,attr"`
	RatingKey  string `xml:"ratingKey,attr"`
	SessionKey string `xml:"sessionKey,attr"`
	Title      string `xml:"title,attr"`
	Show       string `xml:"grandparentTitle,attr"`
	Thumb      string `xml:"thumb,attr"`
	ShowThumb  string `xml:"grandparentThumb,attr"`
	ShowGUID   string `xml:"grandparentGuid,attr"`
	ShowKey    string `xml:"grandparentRatingKey,attr"`
	GUID       string `xml:"guid,attr"`
	Library    string `xml:"librarySectionTitle,attr"`
	Guids      []struct {
		ID string `xml:"id,attr"`
	} `xml:"Guid"`
	Position int64 `xml:"viewOffset,attr"`
	Duration int64 `xml:"duration,attr"`
	User     struct {
		ID   string `xml:"id,attr"`
		Name string `xml:"title,attr"`
	} `xml:"User"`
	Player struct {
		Name    string `xml:"title,attr"`
		State   string `xml:"state,attr"`
		Relayed string `xml:"relayed,attr"`
	} `xml:"Player"`
	Session struct {
		ID        string `xml:"id,attr"`
		Location  string `xml:"location,attr"`
		Bandwidth int    `xml:"bandwidth,attr"`
	} `xml:"Session"`
	Transcode struct {
		Video      string `xml:"videoDecision,attr"`
		Audio      string `xml:"audioDecision,attr"`
		Subtitle   string `xml:"subtitleDecision,attr"`
		VideoCodec string `xml:"videoCodec,attr"`
		AudioCodec string `xml:"audioCodec,attr"`
		Height     int    `xml:"height,attr"`
		Hardware   string `xml:"transcodeHwEncoding,attr"`
	} `xml:"TranscodeSession"`
	Media []plexPlaybackMedia `xml:"Media"`
}

// trackDecision reads a track decision in lower case, with "directstream" and
// "directplay" as "copy".
func trackDecision(decision string) string {
	switch d := strings.ToLower(decision); d {
	case "directstream", "directplay":
		return "copy"
	default:
		return d
	}
}

// method reads the session's decisions as the stream details show them: the
// TranscodeSession's, else each selected stream's own.
func (p plexPlayback) method(part plexPlaybackPart, d streamDetails) string {
	video, audio := trackDecision(d.VideoDecision), trackDecision(d.AudioDecision)
	if video == "transcode" || audio == "transcode" {
		return "transcode"
	}
	// Plex marks a repackaged file's part "transcode" even when its tracks are
	// copied, so the part counts only while the video, or an audio track the
	// part has, is not known to be copied.
	audioCopied := audio == "copy" || !slices.ContainsFunc(part.Streams, func(s plexPlaybackStream) bool { return s.Type == 2 })
	if strings.EqualFold(part.Decision, "transcode") && (video != "copy" || !audioCopied) {
		return "transcode"
	}
	switch strings.ToLower(part.Decision) {
	case "directplay":
		return "direct_play"
	case "copy", "directstream", "transcode":
		return "direct_stream"
	}
	// With no part decision, tracks both played directly read as Details shows them.
	if strings.EqualFold(d.VideoDecision, "directplay") && strings.EqualFold(d.AudioDecision, "directplay") {
		return "direct_play"
	}
	if video == "copy" || audio == "copy" {
		return "direct_stream"
	}
	return "unknown"
}

func parsePlayback(body []byte) (map[playbackKey]playbackSample, error) {
	var container struct {
		XMLName xml.Name       `xml:"MediaContainer"`
		Size    *int           `xml:"size,attr"`
		Videos  []plexPlayback `xml:"Video"`
	}
	if err := xml.Unmarshal(body, &container); err != nil || container.Size == nil || *container.Size < len(container.Videos) {
		return nil, errors.New("the server's answer was not a Plex sessions list")
	}
	plays := make(map[playbackKey]playbackSample)
	for _, p := range container.Videos {
		if p.Type != "movie" && p.Type != "episode" {
			continue
		}
		key := playbackKey{Session: p.Session.ID, Account: p.User.ID, Item: p.RatingKey}
		if key.Session == "" {
			key.Session = p.SessionKey
		}
		if key.Session == "" || key.Account == "" || key.Item == "" || len(key.Session) > 160 || len(key.Account) > 160 || len(key.Item) > 160 {
			continue // one odd session does not hide the others
		}
		media := chosenPlex(p.Media, func(m plexPlaybackMedia) bool { return m.Selected })
		part := chosenPlex(media.Parts, func(p plexPlaybackPart) bool { return p.Selected })
		details := p.details(media, part)
		sample := playbackSample{key: key, title: p.Title, person: p.User.Name, device: p.Player.Name, method: p.method(part, details), details: details,
			state: playbackPlayerState(p.Player.State), position: max(0, p.Position), duration: max(0, p.Duration), kind: "movie", guids: []string{p.GUID}}
		if len(part.File) <= 4096 {
			sample.file = part.File
		}
		sample.library = playbackText(p.Library, 160)
		if plexThumbPath.MatchString(p.Thumb) {
			sample.thumb = p.Thumb
		}
		if p.Type == "episode" && plexThumbPath.MatchString(p.ShowThumb) {
			sample.thumb = p.ShowThumb
		}
		for _, g := range p.Guids {
			sample.guids = append(sample.guids, g.ID)
		}
		if p.Type == "episode" {
			sample.kind, sample.guids, sample.showKey = "show", []string{p.ShowGUID}, p.ShowKey
			if p.Show != "" {
				sample.title = p.Show + " · " + p.Title
			}
		}
		plays[key] = sample
	}
	return plays, nil
}

func playbackPlayerState(state string) string {
	switch state {
	case "playing", "paused", "buffering":
		return state
	default:
		return "unknown"
	}
}

// monitorsPlayback reports the kinds of server whose streams can be read.
func monitorsPlayback(kind string) bool {
	return kind == "plex" || kind == "jellyfin" || kind == "emby"
}

// PollPlayback observes only the connections whose owners enabled monitoring.
func (l *Linker) PollPlayback(ctx context.Context) error {
	servers, err := playbackServers(ctx, l.Store.Read())
	if err != nil {
		return err
	}
	// All at once: a server that hangs must not cost the others watch time.
	errs := make([]error, len(servers))
	var wg sync.WaitGroup
	for i, server := range servers {
		wg.Go(func() {
			defer func() {
				if p := recover(); p != nil {
					errs[i] = fmt.Errorf("playback check panicked (%T)", p) // the type only: the text may hold a secret
				}
			}()
			errs[i] = l.pollPlaybackSource(ctx, server)
		})
	}
	wg.Wait()
	return errors.Join(errs...)
}

func (l *Linker) pollPlaybackSource(ctx context.Context, server playbackSource) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	// One limit for the streams and every lookup: a longer pass would leave a gap in all servers' watch time.
	request, cancel := context.WithTimeout(ctx, playbackTimeout)
	defer cancel()
	var body []byte
	var err error
	parse := parsePlayback
	if server.Kind == "plex" {
		body, err = l.do(request, server.MediaServer, http.MethodGet, "/status/sessions?includeGuids=1", nil) // External API path
	} else {
		parse = func(body []byte) (map[playbackKey]playbackSample, error) {
			return parseJellyPlayback(body, func(item, source string) (jellyCopy, bool) {
				return l.jellyCopyOf(request, server.MediaServer, item, source)
			})
		}
		body, err = l.sessions(request, server.MediaServer)
	}
	if err != nil {
		return storePlaybackUnavailable(ctx, l.Store, server.ID, server.Generation)
	}
	samples, err := parse(body)
	if err != nil {
		return storePlaybackUnavailable(ctx, l.Store, server.ID, server.Generation)
	}
	for key, sample := range samples {
		switch {
		case server.Kind != "plex":
			item := sample.showKey // an episode is matched by its series
			if item == "" && sample.kind == "movie" && len(sample.guids) == 0 {
				item = sample.key.Item
			}
			if item != "" {
				sample.guids = l.jellyItemGUIDs(request, server.MediaServer, item)
			}
			// The library is the same for every episode of a show: one lookup per series or movie.
			if item = sample.showKey; item == "" {
				item = sample.key.Item
			}
			sample.library = l.jellyLibrary(request, server.MediaServer, item)
			samples[key] = sample
		case sample.showKey != "":
			sample.guids = append(sample.guids, l.showGUIDs(request, server.MediaServer, sample.showKey)...)
			samples[key] = sample
		}
	}
	previous, _ := l.playbackSeen.Load(server.ID)
	applied, err := savePlaybackSnapshot(ctx, l.Store, server.ID, server.Generation, samples, time.Now(), previous == server.Generation)
	if applied {
		l.playbackSeen.Store(server.ID, server.Generation)
	}
	return err
}

const maxPlaybackShows = 1024

type playbackCache struct {
	mu sync.Mutex
	m  map[string]any
}

func (c *playbackCache) Load(key string) (any, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.m[key]
	return v, ok
}

func (c *playbackCache) Store(key string, val any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil || len(c.m) >= maxPlaybackShows {
		c.m = make(map[string]any)
	}
	c.m[key] = val
}

// showGUIDs reads a show's TMDB, TVDB and IMDb ids once: a session names
// the show only by its plex:// id, which the Library cannot match.
func (l *Linker) showGUIDs(ctx context.Context, m domain.MediaServer, key string) []string {
	cacheKey := strconv.FormatInt(m.ID, 10) + "|" + key
	if ids, ok := l.playbackShows.Load(cacheKey); ok {
		return ids.([]string)
	}
	request, cancel := context.WithTimeout(ctx, playbackTimeout)
	defer cancel()
	b, err := l.do(request, m, http.MethodGet, "/library/metadata/"+url.PathEscape(key), nil) // External API path
	if err != nil {
		return nil // tried again on the next pass
	}
	var mc struct {
		Shows []struct {
			Guids []struct {
				ID string `xml:"id,attr"`
			} `xml:"Guid"`
		} `xml:"Directory"`
	}
	if outbound.UnmarshalXML(b, &mc) != nil || len(mc.Shows) != 1 {
		return nil
	}
	ids := guidIDs(mc.Shows[0].Guids)
	l.playbackShows.Store(cacheKey, ids)
	return ids
}

func playbackTitle(sample playbackSample, keys map[string]int64) *int64 {
	for _, raw := range sample.guids {
		if id := keys[sample.kind+"|"+plexGUID(raw)]; id != 0 {
			return &id
		}
	}
	return nil
}

func playbackText(s string, limit int) string {
	runes := []rune(strings.TrimSpace(s))
	return string(runes[:min(len(runes), limit)])
}

func playbackOffset(raw string) (int, error) {
	if raw == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		return 0, errors.New("invalid playback history offset")
	}
	return n, nil
}
