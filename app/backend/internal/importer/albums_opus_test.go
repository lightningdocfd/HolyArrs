package importer

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// opusAlbumSetup is a download of one real .opus file that says it plays this
// many seconds, for a track of 3 minutes 36.
func opusAlbumSetup(t *testing.T, seconds uint64) albumWorld {
	t.Helper()
	w := albumSetup(t, 1, "Night Train.opus")
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE items SET length_ms = 216000 WHERE kind = 'track'")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join("tags", "testdata", "ffmpeg.opus"))
	if err != nil {
		t.Fatal(err)
	}
	// The position of the last page is what tells the length.
	binary.LittleEndian.PutUint64(b[bytes.LastIndex(b, []byte("OggS"))+6:], seconds*48000+312)
	if err := os.WriteFile(filepath.Join(w.dl, albumRel, "Night Train.opus"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	return w
}

// A whole album in one .opus file is refused for a single track, as a FLAC is.
func TestAlbumImportRefusesWholeAlbumOpus(t *testing.T) {
	opusAlbumSetup(t, 44*60).wholeAlbumRefused(t, "plays 44 minutes")
}

// An .opus file as long as its track is taken.
func TestAlbumImportTakesOpusTrack(t *testing.T) {
	w := opusAlbumSetup(t, 216)
	imp, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if st := w.state(t, 2); st != mediafiles.SlotInLibrary {
		t.Fatalf("track 3: %s, want in the library (%+v)", st, imp.Plan)
	}
}
