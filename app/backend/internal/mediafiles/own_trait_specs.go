package mediafiles

import (
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// MatchSpecs is the Match of an own trait a person built from tests
// (Specs), like an imported format.
const MatchSpecs = "specs"

// SpecMaxHandTests bounds the tests of a trait a person builds.
const SpecMaxHandTests = 20

// SpecSources are the sources a source test may name.
var SpecSources = []string{"cam", "telesync", "telecine", "workprint", "dvd", "tv", "web_dl", "web_rip", "bluray", "remux", "disc_image"}

// SpecResolutions are the resolutions a resolution test may name.
var SpecResolutions = []int{360, 480, 540, 576, 720, 1080, 2160}

// specKinds are the test kinds a person may use, in the order shown.
var specKinds = []string{"name", "group", "language", "source", "resolution", "size", "release_type", "edition", "year", "indexer_flag"}

// spanishVariants are the language values a language test takes besides
// the codes, "original" and "any": Spain's and Latin America's Spanish.
var spanishVariants = []string{"es-es", "es-419"}

// specLanguageKnown says a language test's value (without "!") is one
// HolyArrs reads.
func specLanguageKnown(v string) bool {
	if v == "original" || v == "any" || slices.Contains(spanishVariants, v) {
		return true
	}
	_, ok := langNames[v]
	return ok
}

// CheckOwnSpecs checks and cleans the tests of a trait a person builds; a
// test it cannot read is answered, never dropped, so a trait never matches
// other Releases than the person wrote.
func CheckOwnSpecs(specs []OwnSpec) ([]OwnSpec, error) {
	if len(specs) == 0 || len(specs) > SpecMaxHandTests {
		return nil, fieldErr("specs", "Add 1 to %d conditions.", SpecMaxHandTests)
	}
	out := make([]OwnSpec, 0, len(specs))
	for i, s := range specs {
		n := i + 1
		s.Kind = strings.TrimSpace(s.Kind)
		s.Value = strings.TrimSpace(s.Value)
		s.Name = strings.TrimSpace(s.Name)
		if !utf8.ValidString(s.Name) || utf8.RuneCountInString(s.Name) > 60 {
			return nil, fieldErr("specs", "Condition %d: a name holds at most 60 characters.", n)
		}
		switch s.Kind {
		case "name", "group", "edition":
			if s.Value == "" {
				return nil, fieldErr("specs", "Condition %d: give words or a pattern.", n)
			}
			if limit := SpecPatternLimit(s.Kind); len(s.Value) > limit {
				return nil, fieldErr("specs", "Condition %d: the pattern is %d bytes long; the limit is %d.", n, len(s.Value), limit)
			}
			if _, err := CompileSpecPattern(s.Kind, s.Value); err != nil {
				return nil, fieldErr("specs", "Condition %d: %s is not a pattern HolyArrs can read.", n, s.Value)
			}
		case "language":
			v, except := strings.CutPrefix(strings.ToLower(s.Value), "!")
			if !specLanguageKnown(v) || except && v == "any" {
				return nil, fieldErr("specs", "Condition %d: pick a language.", n)
			}
			s.Value = strings.ToLower(s.Value)
		case "source":
			parts := strings.Split(s.Value, ",")
			for _, p := range parts {
				if !slices.Contains(SpecSources, strings.TrimSpace(p)) {
					return nil, fieldErr("specs", "Condition %d: pick a source.", n)
				}
			}
		case "resolution":
			r, err := strconv.Atoi(s.Value)
			if err != nil || !slices.Contains(SpecResolutions, r) {
				return nil, fieldErr("specs", "Condition %d: pick a resolution.", n)
			}
		case "size":
			over, upTo, ok := ParseSizeRange(s.Value)
			if !ok {
				return nil, fieldErr("specs", "Condition %d: give an over or an up to size in GB, and up to above over.", n)
			}
			s.Value = SizeRangeValue(over, upTo)
		case "release_type":
			if !slices.Contains(ReleaseTypes, s.Value) {
				return nil, fieldErr("specs", "Condition %d: pick a release type.", n)
			}
		case "year":
			lo, hi, found := strings.Cut(s.Value, "-")
			a, err1 := strconv.Atoi(strings.TrimSpace(lo))
			b, err2 := strconv.Atoi(strings.TrimSpace(hi))
			if !found || err1 != nil || err2 != nil || a <= 0 || b < a || b > 9999 {
				return nil, fieldErr("specs", "Condition %d: give a from and a to year, to not before from.", n)
			}
			s.Value = strconv.Itoa(a) + "-" + strconv.Itoa(b)
		case "indexer_flag":
			if !slices.Contains(IndexerFlags, s.Value) {
				return nil, fieldErr("specs", "Condition %d: pick an indexer flag.", n)
			}
		default:
			return nil, fieldErr("specs", "Condition %d: pick what it tests.", n)
		}
		if s.Name == "" {
			s.Name = s.Kind + " " + s.Value
		}
		out = append(out, s)
	}
	return out, nil
}
