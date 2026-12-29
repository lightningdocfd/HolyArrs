package tags

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"io"
	"strings"
)

const (
	maxOggHead = 32 << 20                 // the most bytes of an Ogg file gone through for its comments or its first music
	maxOggTail = 2 * (27 + 255 + 255*255) // the last two pages at their biggest
	maxPacket  = 8192                     // more samples than a packet of either codec plays
)

// oggStream reads the packets of the first stream of an Ogg file, which are
// cut into pages. A cover of several megabytes may come before the title,
// in pages of 4 kB: it is read past, as seeking over each page is slower.
type oggStream struct {
	r      *bufio.Reader
	serial uint32
	begun  bool
	pos    int64  // samples played up to the end of this page
	segs   []byte // sizes on this page not yet begun
	left   int    // bytes left of the current segment
	more   bool   // the packet goes on after the current segment
}

// newOgg reads at most limit bytes of r.
func newOgg(r io.Reader, limit int64) *oggStream {
	return &oggStream{r: bufio.NewReaderSize(io.LimitReader(r, limit), int(min(limit, 64<<10)))}
}

// page goes to the stream's next page.
func (o *oggStream) page() bool {
	for {
		var h [27]byte
		if _, err := io.ReadFull(o.r, h[:]); err != nil || string(h[:4]) != "OggS" || h[4] != 0 {
			return false
		}
		segs := make([]byte, h[26])
		if _, err := io.ReadFull(o.r, segs); err != nil {
			return false
		}
		serial := binary.LittleEndian.Uint32(h[14:18])
		if !o.begun {
			o.begun, o.serial = true, serial
		}
		if serial == o.serial {
			o.segs, o.pos = segs, int64(binary.LittleEndian.Uint64(h[6:14]))
			return true
		}
		size := 0
		for _, s := range segs {
			size += int(s)
		}
		if _, err := o.r.Discard(size); err != nil {
			return false
		}
	}
}

// segment goes to the next segment, on the next page when this one is done.
func (o *oggStream) segment() bool {
	for len(o.segs) == 0 {
		if !o.page() {
			return false
		}
	}
	o.left, o.more = int(o.segs[0]), o.segs[0] == 255
	o.segs = o.segs[1:]
	return true
}

// packet goes to the start of the next packet.
func (o *oggStream) packet() bool {
	for o.left > 0 || o.more {
		if !o.skip(int64(o.left)) || o.more && !o.segment() {
			return false
		}
	}
	return o.segment()
}

// take uses up the next n bytes of the packet, a segment at a time. It is
// false when the packet or the file ends first.
func (o *oggStream) take(n int64, use func(n int) error) bool {
	for n > 0 {
		if o.left == 0 {
			if !o.more || !o.segment() {
				return false
			}
			continue
		}
		k := int(min(int64(o.left), n))
		if use(k) != nil {
			return false
		}
		o.left -= k
		n -= int64(k)
	}
	return true
}

func (o *oggStream) skip(n int64) bool {
	return o.take(n, func(k int) error {
		_, err := o.r.Discard(k)
		return err
	})
}

func (o *oggStream) read(b []byte) bool {
	return o.take(int64(len(b)), func(k int) error {
		_, err := io.ReadFull(o.r, b[:k])
		b = b[k:]
		return err
	})
}

// size reads a little-endian 32-bit number.
func (o *oggStream) size() (int64, bool) {
	var b [4]byte
	ok := o.read(b[:])
	return int64(binary.LittleEndian.Uint32(b[:])), ok
}

// oggHead reads the first packet of an Ogg file: whether it is Opus or
// Vorbis, how many samples it has a second, and how many of them come before
// the music starts. The rate is 0 for anything else.
func oggHead(o *oggStream) (opus bool, rate, before int64) {
	var h [16]byte
	if !o.packet() || !o.read(h[:]) {
		return false, 0, 0
	}
	switch {
	case string(h[:8]) == "OpusHead" && h[8]>>4 == 0: // positions always count 48 kHz samples
		return true, 48000, int64(binary.LittleEndian.Uint16(h[10:12]))
	case string(h[:7]) == "\x01vorbis":
		return false, int64(binary.LittleEndian.Uint32(h[12:16])), 0
	}
	return false, 0, 0
}

// readOgg reads the comments of an Ogg Opus or Ogg Vorbis file, which are its
// second packet: the same ones a FLAC file has, after a name.
func readOgg(r io.Reader) (Tags, error) {
	o := newOgg(r, maxOggHead)
	opus, rate, _ := oggHead(o)
	name := "\x03vorbis"
	if opus {
		name = "OpusTags"
	}
	h := make([]byte, len(name))
	if rate == 0 || !o.packet() || !o.read(h) || string(h) != name {
		return Tags{}, ErrNoTags
	}
	vendor, ok := o.size()
	if !ok || vendor > maxValueBytes*4 || !o.skip(vendor) {
		return Tags{}, ErrNoTags
	}
	count, ok := o.size()
	if !ok {
		return Tags{}, ErrNoTags
	}
	var t Tags
	for i, budget := int64(0), int64(MaxTagBytes); i < count && i < maxComments; i++ {
		n, ok := o.size()
		if !ok {
			break
		}
		// Only a cover or lyrics are this long.
		if n > maxValueBytes*4 {
			if i+1 == count || !o.skip(n) {
				break
			}
			continue
		}
		if budget -= n; budget < 0 {
			break
		}
		c := make([]byte, n)
		if !o.read(c) {
			break
		}
		if k, v, ok := strings.Cut(string(c), "="); ok {
			t.set(k, v)
		}
	}
	if t.Empty() {
		return t, ErrNoTags
	}
	return t, nil
}

// startsLate says whether the music does not start at zero, as in a piece cut
// out of a longer stream: its first page of music is further on than its
// packets can play. Without a page of music in reach that is not known, and
// the length is not told.
func startsLate(o *oggStream) bool {
	for o.page() {
		size, packets := 0, int64(0)
		for _, s := range o.segs {
			if size += int(s); s < 255 {
				packets++
			}
		}
		if o.pos > 0 { // the pages before the music say 0, or -1 when no packet ends there
			return o.pos > packets*maxPacket
		}
		if _, err := o.r.Discard(size); err != nil {
			break
		}
	}
	return true
}

// oggLength is the position of the last page, which counts the samples
// played up to its end.
func oggLength(r io.ReadSeeker, size int64) int {
	o := newOgg(r, maxOggHead)
	_, rate, before := oggHead(o)
	// The first packet has a page of its own; what is left of it is passed.
	if rate == 0 || o.more || !o.skip(int64(o.left)) || len(o.segs) > 0 || startsLate(o) {
		return 0
	}
	if _, err := r.Seek(max(0, size-maxOggTail), io.SeekStart); err != nil {
		return 0
	}
	b, err := io.ReadAll(io.LimitReader(r, maxOggTail))
	if err != nil {
		return 0
	}
	for i := bytes.LastIndex(b, []byte("OggS")); i >= 0; i = bytes.LastIndex(b[:i], []byte("OggS")) {
		if !wholePage(b[i:]) {
			continue
		}
		pos := int64(binary.LittleEndian.Uint64(b[i+6 : i+14]))
		if pos == -1 { // no packet ends on this page
			continue
		}
		// Another stream at the end: how long the whole file plays is not told here.
		if binary.LittleEndian.Uint32(b[i+14:i+18]) != o.serial || pos <= before {
			return 0
		}
		if pos -= before; pos/rate >= 24*3600 {
			return 0
		}
		return int(pos * 1000 / rate)
	}
	return 0
}

// wholePage says whether b starts with a page that ends where the next one
// begins or the file does. The audio may hold a page's first bytes by chance.
func wholePage(b []byte) bool {
	if len(b) < 27 || b[4] != 0 || len(b) < 27+int(b[26]) {
		return false
	}
	end := 27 + int(b[26])
	for _, s := range b[27:end] {
		end += int(s)
	}
	return end == len(b) || end < len(b) && bytes.HasPrefix(b[end:], []byte("OggS"))
}
