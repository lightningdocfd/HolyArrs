package library

import (
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// opusFile writes a tiny .opus with these comments.
func opusFile(t *testing.T, p string, comments ...string) {
	t.Helper()
	tags := binary.LittleEndian.AppendUint32([]byte("OpusTags\x00\x00\x00\x00"), uint32(len(comments)))
	for _, c := range comments {
		tags = append(binary.LittleEndian.AppendUint32(tags, uint32(len(c))), c...)
	}
	var out []byte
	for _, packet := range [][]byte{append([]byte("OpusHead\x01\x02"), make([]byte, 9)...), tags, make([]byte, 600)} {
		page := make([]byte, 26)
		copy(page, "OggS")
		page = append(page, byte(len(packet)/255+1))
		for range len(packet) / 255 {
			page = append(page, 255)
		}
		out = append(append(out, append(page, byte(len(packet)%255))...), packet...)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

// Tagged .opus files whose folder and file names say nothing useful are
// matched by their tags on a rescan, like MP3, FLAC and .m4a files.
func TestReconcileFoundMusicOpus(t *testing.T) {
	svc, s, lf, slots := reconcileWorld(t)
	dir := filepath.Join(lf.Path, "Reco Band", "Album", "2015 - Rip")
	for i := 1; i <= 10; i++ {
		p := filepath.Join(dir, fmt.Sprintf("file%02d.opus", i))
		if i <= 5 { // MusicBrainz ids only, as beets or Picard write them
			opusFile(t, p, "MUSICBRAINZ_ALBUMID=f1000000-0000-4000-8000-000000000001",
				"MUSICBRAINZ_RELEASEGROUPID=f1000000-0000-4000-8000-000000000001",
				fmt.Sprintf("MUSICBRAINZ_TRACKID=f1000000-0000-4000-8000-%06d%06d", 1, i))
		} else { // album, track number and title
			opusFile(t, p, "ALBUM=Fifteen", fmt.Sprintf("TITLE=Song Number %d", i), "ALBUMARTIST=Reco Band", fmt.Sprintf("TRACKNUMBER=%d", i))
		}
	}
	opusFile(t, filepath.Join(dir, "file11.opus")) // no tags: stays unmatched

	if _, err := svc.Rescan(context.Background(), domain.System); err != nil {
		t.Fatal(err)
	}
	linked := linkedPaths(t, s)
	for i, sid := range slots["Fifteen"][:10] {
		want := fmt.Sprintf("file%02d.opus", i+1)
		if got := linked[sid]; filepath.Base(got) != want {
			t.Errorf("track %d linked to %q, want %s", i+1, got, want)
		}
	}
	var left int
	if err := s.Read().QueryRow("SELECT count(*) FROM files WHERE origin = 'found' AND slot_ids = '[]'").Scan(&left); err != nil || left != 1 {
		t.Fatalf("%d found files left unmatched, want 1 (the untagged one): %v", left, err)
	}
}
