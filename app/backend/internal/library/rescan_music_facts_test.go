package library

import (
	"context"
	"database/sql"
	"encoding/binary"
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// wavFile is a small PCM file with ch channels and n bytes of sound.
func wavFile(ch, n int) string {
	le := binary.LittleEndian
	b := append([]byte("RIFF"), le.AppendUint32(nil, uint32(36+n))...)
	b = le.AppendUint32(append(b, "WAVEfmt "...), 16)
	b = le.AppendUint16(le.AppendUint16(b, 1), uint16(ch))
	b = le.AppendUint32(le.AppendUint32(b, 44100), uint32(44100*2*ch))
	b = le.AppendUint16(le.AppendUint16(b, uint16(2*ch)), 16)
	b = le.AppendUint32(append(b, "data"...), uint32(n))
	return string(append(b, make([]byte, n)...))
}

// A track whose codec and channels were read before, and that another app
// then replaced, gets them read again by a rescan. A track nobody checked is
// still not opened, and a file that cannot be read keeps no old details.
func TestRescanReadsCheckedMusicAgain(t *testing.T) {
	ctx := context.Background()
	for _, one := range []bool{false, true} {
		svc, s, _, lf := musicService(t)
		labMusicFolder(t, lf.Path)
		res, err := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Lab Band", ID: "mbid:" + labArtist}}, domain.System)
		if err != nil || res[0].Error != "" {
			t.Fatalf("adopt: %+v %v", res, err)
		}
		base, err := database.Select[mediafiles.File](ctx, s.Read(), "files", "origin = 'adopted'")
		if err != nil || len(base) == 0 {
			t.Fatal(len(base), err)
		}
		add := func(name string) (int64, string) {
			rel := "Lab Band/x/" + name
			p := filepath.Join(lf.Path, filepath.FromSlash(rel))
			body := wavFile(1, 400)
			writeFile(t, p, body)
			f := base[0]
			f.ID, f.RelativePath, f.Size, f.SlotIDs, f.MediaInfo = 0, rel, int64(len(body)), []int64{}, map[string]any{}
			if err := s.Write(ctx, func(tx *sql.Tx) error { _, err := database.Insert(tx, "files", &f, domain.System); return err }); err != nil {
				t.Fatal(err)
			}
			return f.ID, p
		}
		get := func(id int64) mediafiles.File {
			var f mediafiles.File
			if err := database.Get(ctx, s.Read(), "files", id, &f); err != nil {
				t.Fatal(err)
			}
			return f
		}
		checked, p1 := add("checked.wav")
		plain, p2 := add("plain.wav")
		broken, p3 := add("broken.wav")
		if _, err := svc.CheckFiles(ctx, []int64{checked, broken}, domain.System); err != nil {
			t.Fatal(err)
		}
		if got := get(checked).MediaInfo["audio_channels"]; got != "1.0" {
			t.Fatalf("check read %v channels", got)
		}
		writeFile(t, p1, wavFile(2, 800))
		writeFile(t, p2, wavFile(2, 800))
		writeFile(t, p3, "not sound at all")
		if one {
			left := 0
			err = svc.rescanFolder(ctx, lf, res[0].TitleID, &RescanResult{}, &left, domain.System)
		} else {
			_, err = svc.Rescan(ctx, domain.System)
		}
		if err != nil {
			t.Fatal(err)
		}
		if f := get(checked); f.Size != 844 || f.MediaInfo["audio_channels"] != "2.0" || f.MediaInfo["inspection_status"] != "complete" {
			t.Errorf("one=%v checked track: %d bytes, %v", one, f.Size, f.MediaInfo)
		}
		if f := get(plain); f.Size != 844 || f.MediaInfo["audio_channels"] != nil || f.MediaInfo["inspection_status"] != nil {
			t.Errorf("one=%v unchecked track was read: %d bytes, %v", one, f.Size, f.MediaInfo)
		}
		if f := get(broken); f.Size != 16 || f.MediaInfo["audio_channels"] != nil || f.MediaInfo["inspection_status"] == "complete" {
			t.Errorf("one=%v broken track kept old details: %d bytes, %v", one, f.Size, f.MediaInfo)
		}
	}
}
