package importer

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer/tags"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

const (
	// anotherAlbumWhy is why a download that holds a namesake is turned down.
	anotherAlbumWhy = "the files are another album with the same name"
	// otherLength is how far a file plays from its track before it speaks for
	// another recording; pressings of one album differ by a few seconds.
	otherLength = 15_000
	// recordingFiles is how many files it takes to call an album with the right
	// titles another recording (a live one) by its lengths alone.
	recordingFiles = 3
)

// anotherAlbum says why a download is another album of the artist with the
// same name as the one it is for, or "" when it is not or nothing tells. A
// Release name can't always tell namesakes apart; the files can. It looks at
// every file against the whole album, items, also when only some tracks are
// asked for, and reads files only when the artist has such a namesake.
// lie is a reason the download was already found out for; it is kept.
func anotherAlbum(ctx context.Context, db *sql.DB, lie string, cands []Candidate, items []mediafiles.Item, readTags bool) string {
	if lie != "" || len(items) == 0 || items[0].Kind != "track" || items[0].PartID == nil {
		return lie
	}
	ours, theirs, err := namesakeIDs(ctx, db, *items[0].PartID)
	if err != nil || theirs == nil {
		return ""
	}
	t := AlbumTarget{}
	if readTags {
		t.Tags = tags.ReadFile
	}
	for i, it := range items {
		tr := Track{ItemID: it.ID, Disc: 1, SlotID: int64(i), Wanted: true}
		if it.Numbers.Disc != nil && *it.Numbers.Disc > 0 {
			tr.Disc = *it.Numbers.Disc
		}
		if it.Numbers.Track != nil {
			tr.Number = *it.Numbers.Track
		}
		if it.Name != nil {
			tr.Name = *it.Name
		}
		if it.RecordingID != nil {
			tr.RecordingID = *it.RecordingID
		}
		t.Tracks = append(t.Tracks, tr)
	}
	files, tagged, known, off, foreign := 0, 0, 0, 0, 0
	for _, st := range PlanTracks(cands, t) {
		if _, err := os.Stat(st.SourceFile); err != nil || st.Method != "hardlink" || copyInProgress(cands, st.SourceFile) {
			continue // a file not here yet says nothing, one still being copied plays short
		}
		files++
		it := items[st.TargetSlotIDs[0]]
		var tg tags.Tags
		if readTags {
			tg, _ = tags.ReadFile(st.SourceFile)
		}
		switch id := strings.ToLower(tg.ReleaseGroupID); {
		case id != "" && id == ours:
			return ""
		case theirs[id]:
			tagged++
		}
		ms := 0
		if it.LengthMS != nil && *it.LengthMS > 0 {
			ms = tags.LengthFile(st.SourceFile)
		}
		if ms <= 0 {
			continue
		}
		known++
		if ms-*it.LengthMS <= otherLength && *it.LengthMS-ms <= otherLength {
			continue
		}
		off++
		n := ""
		if it.Name != nil {
			n = foldAnd(firstPart(*it.Name))
		}
		if n == "" || !strings.Contains(foldAnd(filepath.Base(st.SourceFile)), n) && !strings.Contains(foldAnd(tg.Title), n) {
			foreign++ // neither the title nor the length is the track's
		}
	}
	if tagged*2 > files || foreign > 0 && foreign*2 >= files || off >= recordingFiles && off == known && off*2 >= files {
		return anotherAlbumWhy
	}
	return ""
}

// namesakeIDs reads the MusicBrainz id of an album and those of the artist's
// other albums with the same name; theirs is nil when there are none.
func namesakeIDs(ctx context.Context, db *sql.DB, partID int64) (ours string, theirs map[string]bool, err error) {
	var p mediafiles.Part
	if err := mediafiles.LoadPart(ctx, db, partID, &p); err != nil {
		return "", nil, err
	}
	albums, err := mediafiles.AlbumPartsOfTitle(ctx, db, p.TitleID)
	if err != nil {
		return "", nil, err
	}
	ours, want := strings.ToLower(p.SourceIDs["musicbrainz"]), releasename.CleanName(p.Name)
	for _, o := range albums {
		id := strings.ToLower(o.SourceIDs["musicbrainz"])
		// Another edition of this album kept as its own row has the same id.
		if o.ID == p.ID || id != "" && id == ours || !releasename.SameName(o.Name, want) {
			continue
		}
		if theirs == nil {
			theirs = map[string]bool{}
		}
		if id != "" {
			theirs[id] = true
		}
	}
	return ours, theirs, nil
}
