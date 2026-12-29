package sources

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func attr(name, value string) string {
	return `<torznab:attr name="` + name + `" value="` + value + `"/>`
}

func TestParseItemsReadsIndexerFlags(t *testing.T) {
	for _, c := range []struct {
		protocol, attrs string
		want            []string
	}{
		{"torrent", "", nil},
		{"torrent", attr("downloadvolumefactor", "0") + attr("tag", "freeleech"), []string{"freeleech"}},
		{"torrent", attr("downloadvolumefactor", "0.25"), []string{"freeleech_75"}},
		{"torrent", attr("downloadvolumefactor", "0.5") + attr("uploadvolumefactor", "2"), []string{"halfleech", "double_upload"}},
		{"torrent", attr("downloadvolumefactor", "0.75"), []string{"freeleech_25"}},
		{"torrent", attr("downloadvolumefactor", "1") + attr("uploadvolumefactor", "1") + attr("tag", "movies"), nil},
		{"torrent", attr("tag", "Internal") + attr("tag", "scene"), []string{"internal", "scene"}},
		{"torrent", attr("tag", "golden") + attr("tag", "approved"), []string{"golden", "approved"}},
		{"torrent", attr("prematch", "1") + attr("nuked", "1"), nil},
		{"usenet", attr("prematch", "1") + attr("haspretime", "1"), []string{"scene"}},
		{"usenet", attr("nuked", "1") + attr("subs", "English"), []string{"nuked", "subtitles"}},
		{"usenet", attr("nuked", "0") + attr("subs", "") + attr("tag", "internal"), nil},
	} {
		body := feedOf(`<item><title>Dune.2021.1080p.WEB-DL.H264-GRP</title><link>http://x.test/a</link>` + c.attrs + `</item>`)
		items, err := parseItems([]byte(body), c.protocol)
		if err != nil || len(items) != 1 {
			t.Fatalf("%s: %d items, %v", c.attrs, len(items), err)
		}
		it := items[0]
		if !slices.Equal(it.Flags, c.want) || it.Freeleech != slices.Contains(c.want, "freeleech") || it.DoubleUpload != slices.Contains(c.want, "double_upload") {
			t.Errorf("%s %s: %v free %v double %v, want %v", c.protocol, c.attrs, it.Flags, it.Freeleech, it.DoubleUpload, c.want)
		}
		if got := parseItem(it, releasename.Hints{}).SourceFlags; !slices.Equal(got, c.want) {
			t.Errorf("%s %s: judged with %v", c.protocol, c.attrs, got)
		}
	}
}

func TestUnit3DReadsFlags(t *testing.T) {
	items, err := parseUnit3D([]byte(`{"data":[
		{"id":"1","attributes":{"name":"A.2020.1080p.WEB-DL.H264-G","freeleech":"50%","internal":1,"download_link":"https://t.example/1"}},
		{"id":"2","attributes":{"name":"B.2020.1080p.WEB-DL.H264-G","freeleech":"0%","internal":false,"double_upload":true,"download_link":"https://t.example/2"}}]}`))
	if err != nil || len(items) != 2 {
		t.Fatalf("%d items, %v", len(items), err)
	}
	if !slices.Equal(items[0].Flags, []string{"halfleech", "internal"}) || items[0].Freeleech || !slices.Equal(items[1].Flags, []string{"double_upload"}) {
		t.Fatalf("flags %v and %v", items[0].Flags, items[1].Flags)
	}
}

// A stored Release is judged again with the flags its Source sent, also one
// stored when only the freeleech mark was kept.
func TestReadStoredTakesFlagsBack(t *testing.T) {
	p := parseItem(Item{Title: web1080, Flags: []string{"freeleech", "internal"}}, releasename.Hints{})
	raw, _ := json.Marshal(p)
	var parsed map[string]any
	_ = json.Unmarshal(raw, &parsed)
	for _, c := range []struct {
		parsed map[string]any
		want   []string
	}{{parsed, []string{"freeleech", "internal"}}, {map[string]any{freeleechKey: true}, []string{"freeleech"}}, {map[string]any{}, nil}} {
		var it Item
		it.readStored(c.parsed, domain.Source{})
		if !slices.Equal(it.Flags, c.want) || it.Freeleech != (c.want != nil) {
			t.Errorf("%v: %v free %v, want %v", c.parsed, it.Flags, it.Freeleech, c.want)
		}
	}
}

// internalRules makes the fixture's Quality Rules score internal releases.
func internalRules(t *testing.T, f fixture, points int) {
	t.Helper()
	t.Cleanup(func() { mediafiles.SetOwnTraits(nil) })
	tr, err := library.CreateOwnTrait(context.Background(), f.s, library.OwnTraitInput{Name: "Internal", Match: mediafiles.MatchSpecs, Terms: []string{},
		Specs: []mediafiles.OwnSpec{{Kind: "indexer_flag", Value: "internal"}}}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	exec(t, f, `UPDATE pick_rules SET body = json_set(body, '$.traits', json(?))`, jsonText([]mediafiles.TraitPoints{{Trait: mediafiles.OwnTraitKey(tr.ID), Points: points}}))
}

func flagged(name string, seeders int, attrs string) string {
	s := item(name, time.Now().Add(-2*time.Hour), seeders, "")
	return s[:len(s)-len("</item>")] + attrs + "</item>"
}

// Two copies of one quality: the internal one wins, from a search and from
// the feed, and its flags are stored with it.
func TestInternalReleaseWins(t *testing.T) {
	const plain, internal = "Dune.Part.Two.2024.1080p.WEB-DL.DDP5.1.H.264-PLAIN", "Dune.Part.Two.2024.1080p.WEB-DL.DDP5.1.H.264-INSIDE"
	for _, kind := range []string{jobs.KindFeedCheck, jobs.KindSearchSlot} {
		lf := &liveFeed{}
		lf.set(feedOf(flagged(plain, 500, ""), flagged(internal, 5, attr("tag", "internal"))))
		f := seed(t, lf.url(t))
		feedOn(t, f)
		internalRules(t, f, 500)
		var subj *domain.Subject
		if kind == jobs.KindSearchSlot {
			subj = &domain.Subject{Type: "slot", ID: f.slotID}
		}
		runKind(t, f, &Searcher{Store: f.s}, kind, subj, nil)
		rel := relByName(t, f, internal)
		if rel.State != "chosen" || !slices.Equal(mediafiles.SourceFlags(rel.Parsed), []string{"internal"}) {
			t.Errorf("%s: release %s with %v", kind, rel.State, rel.Parsed[mediafiles.SourceFlagsKey])
		}
	}
}

// A Release refused for not being free is taken when its site makes it free,
// and is then stored with the flags it was taken with.
func TestRefusedReleaseJudgedAgainUpdatesFlags(t *testing.T) {
	lf := &liveFeed{}
	lf.set(feedOf(flagged(web1080, 50, attr("downloadvolumefactor", "0.5")+attr("tag", "internal"))))
	f := seed(t, lf.url(t))
	feedOn(t, f)
	exec(t, f, `UPDATE sources SET limits = json_set(limits, '$.freeleech_only', json('true'))`)
	sr := &Searcher{Store: f.s}
	runKind(t, f, sr, jobs.KindFeedCheck, nil, nil)
	first := relByName(t, f, web1080)
	if first.State != "refused" || !slices.Equal(mediafiles.SourceFlags(first.Parsed), []string{"halfleech", "internal"}) {
		t.Fatalf("first read: %s %v", first.State, first.Parsed)
	}
	lf.set(feedOf(flagged(web1080, 50, attr("downloadvolumefactor", "0"))))
	runKind(t, f, sr, jobs.KindFeedCheck, nil, nil)
	rel := relByName(t, f, web1080)
	if rel.ID != first.ID || rel.State != "chosen" || !slices.Equal(mediafiles.SourceFlags(rel.Parsed), []string{"freeleech"}) || rel.Parsed[freeleechKey] != true || rel.Parsed["codec"] == nil {
		t.Fatalf("second read: %s %v", rel.State, rel.Parsed)
	}
}
