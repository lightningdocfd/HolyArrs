package mediafiles

// The indexer flags a Source can give a Release, as an indexer_flag trait
// test names them. The percentages say how much of the download is free.
const (
	FlagFreeleech    = "freeleech"
	FlagFreeleech75  = "freeleech_75"
	FlagHalfleech    = "halfleech"
	FlagFreeleech25  = "freeleech_25"
	FlagDoubleUpload = "double_upload"
	FlagInternal     = "internal"
	FlagScene        = "scene"
	FlagNuked        = "nuked"
	FlagSubtitles    = "subtitles"
	FlagGolden       = "golden"
	FlagApproved     = "approved"
)

// IndexerFlags are the values an indexer_flag test takes, in the order shown.
var IndexerFlags = []string{FlagFreeleech, FlagFreeleech75, FlagHalfleech, FlagFreeleech25, FlagDoubleUpload,
	FlagInternal, FlagScene, FlagNuked, FlagSubtitles, FlagGolden, FlagApproved}

// SourceFlagsKey keeps a Release's indexer flags with the stored Release,
// and with the media info of the File imported from it.
const SourceFlagsKey = "source_flags"

// SourceFlags reads the indexer flags kept in a stored Release's parse or a
// File's media info. nil: the Source gave none, or they are not known, which
// score alike, as in the old apps.
func SourceFlags(facts map[string]any) []string {
	switch v := facts[SourceFlagsKey].(type) {
	case []string:
		return v
	case []any:
		var out []string
		for _, f := range v {
			if s, ok := f.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	// Releases stored before the flags were kept have only these marks.
	var out []string
	for _, f := range []string{FlagFreeleech, FlagDoubleUpload} {
		if facts[f] == true {
			out = append(out, f)
		}
	}
	return out
}
