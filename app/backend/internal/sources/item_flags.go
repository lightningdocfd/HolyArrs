package sources

import (
	"slices"
	"strconv"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// addFlag gives the result an indexer flag, once.
func (it *Item) addFlag(flag string) {
	if slices.Contains(it.Flags, flag) {
		return
	}
	it.Flags = append(it.Flags, flag)
	switch flag {
	case mediafiles.FlagFreeleech:
		it.Freeleech = true
	case mediafiles.FlagDoubleUpload:
		it.DoubleUpload = true
	}
}

// torrentTags are the Torznab tags that are flags. Prowlarr names a site's
// own flags as tags too, golden and approved among them.
var torrentTags = map[string]string{
	"freeleech": mediafiles.FlagFreeleech, "halfleech": mediafiles.FlagHalfleech, "doubleupload": mediafiles.FlagDoubleUpload,
	"internal": mediafiles.FlagInternal, "scene": mediafiles.FlagScene, "golden": mediafiles.FlagGolden, "approved": mediafiles.FlagApproved,
}

// downloadFactors are the flags of the part of a download that counts.
var downloadFactors = map[float64]string{
	0: mediafiles.FlagFreeleech, 0.25: mediafiles.FlagFreeleech75, 0.5: mediafiles.FlagHalfleech, 0.75: mediafiles.FlagFreeleech25,
}

// readFlag reads the indexer flag one feed attribute gives, if any. As in
// the old apps, a torrent feed and a Usenet feed say them in their own
// attributes.
func (it *Item) readFlag(name, value string) {
	value = strings.TrimSpace(value)
	flag := ""
	if it.Protocol == "usenet" {
		switch {
		case (name == "prematch" || name == "haspretime") && value == "1":
			flag = mediafiles.FlagScene
		case name == "nuked" && value == "1":
			flag = mediafiles.FlagNuked
		case name == "subs" && value != "":
			flag = mediafiles.FlagSubtitles
		}
	} else {
		switch name {
		case "tag":
			flag = torrentTags[strings.ToLower(value)]
		case "downloadvolumefactor":
			if f, err := strconv.ParseFloat(value, 64); err == nil {
				flag = downloadFactors[f]
			}
		case "uploadvolumefactor":
			if f, err := strconv.ParseFloat(value, 64); err == nil && f == 2 {
				flag = mediafiles.FlagDoubleUpload
			}
		}
	}
	if flag != "" {
		it.addFlag(flag)
	}
}
