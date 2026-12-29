package tags

import (
	"bytes"
	"encoding/binary"
	"path/filepath"
	"strings"
	"testing"
)

// oggPages cuts one packet into pages of at most segs segments each.
func oggPages(serial uint32, granule int64, segs int, packet []byte) []byte {
	lace := append(bytes.Repeat([]byte{255}, len(packet)/255), byte(len(packet)%255))
	var out []byte
	for len(lace) > 0 {
		n := min(segs, len(lace))
		h := make([]byte, 27)
		copy(h, "OggS")
		pos := int64(-1) // the packet ends on a later page
		if n == len(lace) {
			pos = granule
		}
		binary.LittleEndian.PutUint64(h[6:], uint64(pos))
		binary.LittleEndian.PutUint32(h[14:], serial)
		h[26] = byte(n)
		size := 0
		for _, s := range lace[:n] {
			size += int(s)
		}
		out = append(append(append(out, h...), lace[:n]...), packet[:size]...)
		lace, packet = lace[n:], packet[size:]
	}
	return out
}

func opusHead(skip uint16) []byte {
	h := append([]byte("OpusHead\x01\x02"), 0, 0, 0x80, 0xBB, 0, 0, 0, 0, 0)
	binary.LittleEndian.PutUint16(h[10:], skip)
	return h
}

func vorbisHead(rate uint32) []byte {
	h := append([]byte("\x01vorbis\x00\x00\x00\x00\x02"), make([]byte, 18)...)
	binary.LittleEndian.PutUint32(h[12:], rate)
	return h
}

// commentPacket is the block a FLAC file holds, after the packet's name.
func commentPacket(name string, comments ...string) []byte {
	b := append([]byte(name), 4, 0, 0, 0, 't', 'e', 's', 't')
	b = binary.LittleEndian.AppendUint32(b, uint32(len(comments)))
	for _, c := range comments {
		b = append(binary.LittleEndian.AppendUint32(b, uint32(len(c))), c...)
	}
	return b
}

// firstPage has music from the start of the stream.
var firstPage = oggPages(7, 960, 255, make([]byte, 600))

func opusFile(segs int, last int64, comments ...string) []byte {
	return bytes.Join([][]byte{oggPages(7, 0, 255, opusHead(312)), oggPages(7, 0, segs, commentPacket("OpusTags", comments...)),
		firstPage, oggPages(7, last, 255, make([]byte, 600))}, nil)
}

func vorbisFile(rate uint32, last int64, comments ...string) []byte {
	return bytes.Join([][]byte{oggPages(7, 0, 255, vorbisHead(rate)), oggPages(7, 0, 255, commentPacket("\x03vorbis", comments...)),
		firstPage, oggPages(7, last, 255, make([]byte, 600))}, nil)
}

func TestOgg(t *testing.T) {
	const id = "ce37f6b9-fa75-4e59-950f-716ec7e91637"
	comments := []string{"TITLE=Tide", "tracknumber=4/9", "DISCNUMBER=1", "ARTIST=Lab Lanterns", "ALBUM=Small Hours", "ALBUMARTIST=Lanterns",
		"MUSICBRAINZ_ALBUMID=" + id, "MUSICBRAINZ_TRACKID=" + id, "MUSICBRAINZ_RELEASEGROUPID=" + id,
		"MUSICBRAINZ_ARTISTID=" + id, "MUSICBRAINZ_ALBUMARTISTID=" + id, "junk"}
	want := Tags{Title: "Tide", Artist: "Lab Lanterns", Album: "Small Hours", AlbumArtist: "Lanterns", Track: 4, Disc: 1,
		ReleaseID: id, RecordingID: id, ReleaseGroupID: id, ArtistID: id, AlbumArtistID: id}
	// A cover bigger than all that is read of the comments, before them.
	cover := append([]string{"METADATA_BLOCK_PICTURE=" + strings.Repeat("A", 6<<20)}, comments...)
	// A packet of a multiple of 255 bytes ends with an empty segment.
	even := append(opusHead(0), make([]byte, 255-len(opusHead(0)))...)
	between := append(oggPages(7, 0, 255, opusHead(0)), oggPages(9, 0, 255, []byte("another stream"))...)
	for name, b := range map[string][]byte{
		"opus":              opusFile(255, 48000, comments...),
		"opus small pages":  opusFile(1, 48000, comments...),
		"opus with a cover": opusFile(16, 48000, cover...), // pages of 4 kB, as ffmpeg writes them
		"vorbis":            vorbisFile(44100, 44100, comments...),
		"even packet":       append(oggPages(7, 0, 255, even), oggPages(7, 0, 2, commentPacket("OpusTags", comments...))...),
		"second stream":     append(between, oggPages(7, 0, 1, commentPacket("OpusTags", comments...))...),
	} {
		if got, err := Read(bytes.NewReader(b)); err != nil || got != want {
			t.Errorf("%s: %+v %v", name, got, err)
		}
	}
}

func TestOggLength(t *testing.T) {
	// Audio that holds what a page starts with, by chance and as a whole header of this stream.
	chance := make([]byte, 900)
	copy(chance[200:], "OggS\x00")
	fake := make([]byte, 900)
	copy(fake[200:], oggPages(7, 3600*48000, 255, make([]byte, 10)))
	long := opusFile(255, 0)
	for i := range 40 { // far more than the end that is read
		long = append(long, oggPages(7, int64(i+1)*48000+312, 255, make([]byte, 60000))...)
	}
	// A piece from the middle of a stream, with and without a cover before it.
	late := func(cover int) []byte {
		return bytes.Join([][]byte{oggPages(7, 0, 255, opusHead(312)), oggPages(7, 0, 16, commentPacket("OpusTags", "COVER="+strings.Repeat("A", cover))),
			oggPages(7, 1200*48000, 255, make([]byte, 600)), oggPages(7, 1380*48000, 255, make([]byte, 600))}, nil)
	}
	noEnd := oggPages(7, -1, 255, make([]byte, 100))
	for name, c := range map[string]struct {
		b    []byte
		want int
	}{
		"opus":              {opusFile(255, 215*48000+312, "TITLE=a"), 215000},
		"vorbis":            {vorbisFile(44100, 215*44100, "TITLE=a"), 215000},
		"no end on last":    {append(opusFile(255, 48000+312), noEnd...), 1000},
		"cut page header":   {append(opusFile(255, 48000+312), "OggS\x00"...), 1000},
		"cut last page":     {append(opusFile(255, 48000+312), oggPages(7, 96000, 255, make([]byte, 600))[:300]...), 1000},
		"long":              {long, 40000},
		"page start inside": {append(opusFile(255, 0), oggPages(7, 48000+312, 255, chance)...), 1000},
		"page inside":       {append(opusFile(255, 0), oggPages(7, 48000+312, 255, fake)...), 1000},
		"below zero":        {opusFile(255, -1<<63), 0},
		"only lead-in":      {opusFile(255, 312), 0},
		"other stream last": {append(opusFile(255, 48000), oggPages(8, 96000, 255, opusHead(0))...), 0},
		"starts late":       {late(10), 0},
		"late after cover":  {late(200000), 0},
		"late, big cover":   {late(6 << 20), 0},
		"big cover":         {opusFile(16, 215*48000+312, "COVER="+strings.Repeat("A", 6<<20)), 215000},
		"no rate":           {vorbisFile(0, 44100), 0},
		"over a day":        {opusFile(255, 1<<62), 0},
		"other codec":       {oggPages(7, 48000, 255, []byte("Speex   is not one that is read")), 0},
	} {
		if got := Length(bytes.NewReader(c.b), int64(len(c.b))); got != c.want {
			t.Errorf("%s: %d ms, want %d", name, got, c.want)
		}
	}
}

func TestOggNoTags(t *testing.T) {
	for name, b := range map[string][]byte{
		"no comments":  opusFile(255, 0),
		"only a cover": opusFile(255, 0, "METADATA_BLOCK_PICTURE="+strings.Repeat("A", 100000)),
		"head only":    oggPages(7, 0, 255, opusHead(0)),
		"other codec":  oggPages(7, 0, 255, []byte("Speex   is not one that is read")),
		"wrong name":   append(oggPages(7, 0, 255, opusHead(0)), oggPages(7, 0, 255, commentPacket("\x03vorbis", "TITLE=a"))...),
	} {
		if got, err := Read(bytes.NewReader(b)); err == nil || !got.Empty() {
			t.Errorf("%s: %+v %v", name, got, err)
		}
	}
}

func TestOggHostile(t *testing.T) {
	good := opusFile(1, 48000, "ALBUM=Album", "TITLE=Song")
	for n := range good { // every truncation is safe
		_, _ = Read(bytes.NewReader(good[:n]))
		_ = Length(bytes.NewReader(good[:n]), int64(n))
	}
	// A vendor and a comment claiming 4 GB, and four billion comments.
	head := oggPages(7, 0, 255, opusHead(0))
	huge := []byte{0xFF, 0xFF, 0xFF, 0xFF}
	vendor := append(append([]byte{}, head...), oggPages(7, 0, 255, append([]byte("OpusTags"), huge...))...)
	if got, err := Read(bytes.NewReader(vendor)); err == nil {
		t.Errorf("vendor: %+v", got)
	}
	p := commentPacket("OpusTags", "TITLE=x")
	copy(p[16:], huge)
	p = append(p, huge...)
	if got, err := Read(bytes.NewReader(append(append([]byte{}, head...), oggPages(7, 0, 255, p)...))); err != nil || got.Title != "x" {
		t.Errorf("count: %+v %v", got, err)
	}
	// What comes after the limit is not looked for.
	far := opusFile(255, 0, "COVER="+strings.Repeat("A", maxOggHead), "TITLE=x")
	if got, err := Read(bytes.NewReader(far)); err == nil {
		t.Errorf("limit: %+v", got)
	}
}

// Files written by ffmpeg with libopus and libvorbis: five seconds each.
func TestOggFromEncoder(t *testing.T) {
	want := Tags{Title: "Tide", Artist: "Lanterns", Album: "Hours", AlbumArtist: "Lab", Track: 4, Disc: 1}
	for _, name := range []string{"ffmpeg.opus", "ffmpeg.ogg"} {
		p, err := filepath.Abs(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		if got, err := ReadFile(p); err != nil || got != want {
			t.Errorf("%s: %+v %v", name, got, err)
		}
		if ms := LengthFile(p); ms != 5000 {
			t.Errorf("%s: %d ms, want 5000", name, ms)
		}
	}
}
