package mediafiles

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

func (v Verdict) refuse() Verdict {
	v.Passed, v.Outcome = false, "refused"
	return v
}

func hasFail(v Verdict, step, prefix string) bool {
	for _, r := range v.Reasons {
		if r.Step == step && r.Effect == "fail" && strings.HasPrefix(r.Rule, prefix) {
			return true
		}
	}
	return false
}

// sumPoints adds in 64 bits and stops at MaxPoints either way, so many
// large scores cannot wrap around where int is 32 bits (armv7).
func sumPoints(p releasename.Result, rules PickRulesBody) int {
	points, _ := scoreTraits(p, rules)
	return points
}

// traitHit is one points Trait's test on a Release, kept so the judge
// tests each Trait once and reuses the answer for the total and the reasons.
type traitHit struct {
	ok  bool
	why string
}

// scoreTraits tests every points Trait once; it returns the total (see
// sumPoints) and each Trait's answer, in the order of rules.Traits.
func scoreTraits(p releasename.Result, rules PickRulesBody) (int, []traitHit) {
	var n int64
	hits := make([]traitHit, len(rules.Traits))
	for i, tp := range rules.Traits {
		ok, why := traitMatches(tp.Trait, p)
		hits[i] = traitHit{ok, why}
		if ok {
			n += int64(tp.Points)
		}
	}
	n -= int64(DevicePenalty * len(deviceMisses(p, rules.Devices)))
	return int(max(-MaxPoints, min(MaxPoints, n))), hits
}

// sameRelease says two release names are one release, written with other
// separators, case or a file extension ("S W A T S01 DDP5 1" and
// "S.W.A.T.S01.DDP5.1.mkv"). A plus still counts (HDR10+ is not HDR10). A
// Source lists a release with the extension where the stored name of the
// file has none.
func sameRelease(a, b string) bool {
	key := func(s string) string {
		s = strings.ToLower(strings.TrimSpace(s))
		for _, ext := range []string{".mkv", ".mp4", ".avi", ".m4v", ".mov", ".wmv", ".mpg", ".ts", ".torrent", ".nzb"} {
			if strings.HasSuffix(s, ext) {
				s = strings.TrimSuffix(s, ext)
				break
			}
		}
		return strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '+' {
				return r
			}
			return -1
		}, s)
	}
	return key(a) != "" && key(a) == key(b)
}

// gainOver reports whether points beat cur by at least step, worked out in
// 64 bits so the difference of two large totals cannot wrap around.
func gainOver(points, cur, step int) bool { return int64(points)-int64(cur) >= int64(step) }

// titleSaysSample says the word "sample" in a Release's name is only part of
// the names of its title and episodes, as in "S01E02.The.Free.Sample".
func titleSaysSample(rel ReleaseFacts, set SlotSet) bool {
	names := set.EpisodeTitles
	if t := set.Match.Title; t != nil {
		names = append(t.Names(), names...)
	}
	inTitle, outside := releasename.SampleWord(rel.Name, names...)
	return inTitle && !outside
}

func (v *Verdict) safety(rel ReleaseFacts, rules PickRulesBody, step string, set SlotSet) {
	p := rel.Parse
	runtime := set.RuntimeMinutes
	start := len(v.Reasons)
	never := func(t string) bool { return slices.Contains(rules.Never, t) }
	if p.Has("double_extension") {
		v.add("hard", "safety:double_extension", "fail", "file name hides a program", 0)
	}
	if rel.Dangerous {
		v.add("hard", "safety:dangerous_files", "fail", "its files were a program when it was downloaded before", 0)
	}
	if p.Has("executable") {
		what := "a program file"
		for _, f := range rel.Files {
			if j := strings.LastIndexByte(f, '.'); j >= 0 && slices.Contains([]string{"exe", "scr", "bat", "cmd", "msi", "lnk", "js", "vbs", "ps1"}, strings.ToLower(f[j+1:])) {
				what = "a program file (" + f + ")"
				break
			}
		}
		v.add("hard", "safety:executable", "fail", "contains "+what+", not a video", 0)
	}
	if never("packed") {
		if p.Has("packed") {
			v.add("hard", "safety:packed", "fail", "is packed in an archive (rar, zip or 7z)", 0)
		} else if packedFiles(rel.Files) {
			v.add("hard", "safety:packed", "fail", "its video is inside an archive (rar, zip or 7z)", 0)
		}
	}
	if p.Has("password_hint") {
		v.add("hard", "safety:password_protected", "fail", "archive needs a password", 0)
	}
	if p.Has("sample") && (rel.Size == 0 || rel.Size < SampleBelow) && !titleSaysSample(rel, set) {
		v.add("hard", "safety:sample", "fail", "is a sample", 0)
	}
	if p.Has("extras") {
		v.add("hard", "safety:extras_only", "fail", "only extras", 0)
	}
	if p.Source.Value == "disc_image" && never("disc_image") {
		v.add("hard", "safety:disc_image", "fail", "full disc image", 0)
	}
	if l, ok := sizeLimit(rules, step); ok && runtime > 0 && rel.Size > 0 {
		lo, hi := scaledSizeLimit(l, runtime)
		if rel.Size < lo/5 || (hi > 0 && rel.Size > saturatingPositiveMul(hi, 5)) {
			what := fmt.Sprintf("%dp", p.Resolution.Value)
			if p.Music != nil {
				what = step
			}
			v.add("hard", "safety:fake_by_size", "fail",
				fmt.Sprintf("%s in %.0f MB is not believable", what, float64(rel.Size)/(1<<20)), 0)
		}
	}
	v.earlyAndTiny(rel, set)
	if len(v.Reasons) == start {
		v.add("hard", "safety", "pass", "no safety problems", 0)
	}
}

func (v *Verdict) size(rel ReleaseFacts, rules PickRulesBody, step string, runtime int) {
	l, ok := sizeLimit(rules, step)
	if !ok {
		v.add("hard", "size", "pass", "no size limits", 0)
		return
	}
	if l.PerMinute && runtime <= 0 {
		v.add("hard", "size", "warn", "runtime unknown, size not checked", 0)
		return
	}
	lo, hi := scaledSizeLimit(l, runtime)
	if rel.Parse.Music != nil {
		v.musicSize(rel.Size, lo, hi)
		return
	}
	got := gbOf(rel.Size)
	v.sizeOff = rel.Size - sizeTarget(l, runtime, lo, hi)
	if v.sizeOff < 0 {
		v.sizeOff = -v.sizeOff
	}
	switch {
	case rel.Size < lo:
		v.add("hard", "size", "fail", fmt.Sprintf("%.2f GB is under the %.2f GB minimum", got, gbOf(lo)), 0)
	case hi > 0 && rel.Size > hi:
		v.add("hard", "size", "fail", fmt.Sprintf("%.2f GB is over the %.2f GB maximum", got, gbOf(hi)), 0)
	default:
		v.add("hard", "size", "pass", fmt.Sprintf("%.2f GB within %.2f to %.2f GB", got, gbOf(lo), gbOf(hi)), 0)
	}
	if runtime > 0 {
		if min, ok := believablePerHour[rel.Parse.Resolution.Value]; ok {
			if per := got / (float64(runtime) / 60); per < min {
				v.add("hard", "size_mismatch", "warn",
					fmt.Sprintf("%.2f GB per hour is small for %dp", per, rel.Parse.Resolution.Value), 0)
			}
		}
	}
}

// langNames names every language the release-name reader knows.
var langNames = map[string]string{"en": "English", "fr": "French", "de": "German", "it": "Italian",
	"es": "Spanish", "ru": "Russian", "ja": "Japanese", "ko": "Korean",
	"pl": "Polish", "nl": "Dutch", "pt": "Portuguese", "sv": "Swedish", "da": "Danish", "no": "Norwegian",
	"fi": "Finnish", "cs": "Czech", "hu": "Hungarian", "el": "Greek", "he": "Hebrew", "tr": "Turkish",
	"ar": "Arabic", "hi": "Hindi", "zh": "Chinese", "th": "Thai", "vi": "Vietnamese", "uk": "Ukrainian",
	"bg": "Bulgarian", "ro": "Romanian", "ca": "Catalan", "lv": "Latvian", "lt": "Lithuanian", "sk": "Slovak", "is": "Icelandic", "fa": "Persian", "bn": "Bengali", "ta": "Tamil", "te": "Telugu", "ml": "Malayalam", "kn": "Kannada", "ka": "Georgian", "ur": "Urdu", "et": "Estonian", "sr": "Serbian", "hr": "Croatian", "sl": "Slovenian", "id": "Indonesian", "ms": "Malay", "sq": "Albanian", "af": "Afrikaans", "mr": "Marathi", "tl": "Filipino", "mk": "Macedonian", "bs": "Bosnian", "pa": "Punjabi", "gu": "Gujarati", "rm": "Romansh", "mn": "Mongolian"}

func (v *Verdict) language(p releasename.Result, rules PickRulesBody, t *TitleRef) {
	langs := p.Languages
	// Only ever stricter than the reading below: a dub the rules may want is left to it.
	if len(langs) == 0 && DubbedAway(p, t.OriginalLanguage) && onlyOriginalWanted(rules.Language, t.OriginalLanguage) {
		v.add("hard", "language", "fail", "dubbed, with no language named, so not the original language, "+LanguageName(t.OriginalLanguage), 0)
		return
	}
	if len(langs) == 0 && rules.Synced.OldApp() && t.OriginalLanguage != "" {
		// As the old apps: no language word means the original language.
		langs = []string{t.OriginalLanguage}
	}
	if len(langs) == 0 && (p.Has("dual") || p.Has("multi")) {
		// DUAL / MULTi with no language word: more than one audio language,
		// so not the original language alone; import reads the audio. A bare
		// MULTi can hold any mix: with the original turned off and not wanted
		// (or unknown), nothing confirms a wanted language (#1789). Bare DUAL
		// stays a warning: it is the original plus English.
		if o := t.OriginalLanguage; p.Has("multi") && !rules.Language.OriginalOK && len(rules.Language.Wanted) > 0 && (o == "" || !containsLanguage(rules.Language.Wanted, o)) {
			v.add("hard", "language", "fail", "dual or multi audio with no language named; no wanted language confirmed", 0)
			return
		}
		v.add("hard", "language", "warn", "dual or multi audio with no language named; audio languages get checked at import", 0)
		return
	}
	if len(langs) == 0 {
		// Read as the original language: turned away when only other languages are wanted.
		if o := t.OriginalLanguage; o != "" && !rules.Language.OriginalOK && len(rules.Language.Wanted) > 0 && !containsLanguage(rules.Language.Wanted, o) {
			v.add("hard", "language", "fail", "no language in the name; assumed the original language, "+LanguageName(o)+", not wanted", 0)
			return
		}
		v.add("hard", "language", "warn", "no language in the name; assumed the original language", 0)
		v.originalOnly = rules.Language.OriginalOK && len(rules.Language.Wanted) > 0 && !containsLanguage(rules.Language.Wanted, t.OriginalLanguage)
		return
	}
	keepsOriginal := p.MoreAudio()
	if p.Has("original") && rules.Synced.OldApp() && t.OriginalLanguage != "" && !slices.Contains(langs, t.OriginalLanguage) {
		// As the old apps: a name that keeps the original language (German
		// DL) is in that language too.
		langs = append(slices.Clip(langs), t.OriginalLanguage)
	}
	for _, l := range langs {
		if containsLanguage(rules.Language.Wanted, l) {
			v.add("hard", "language", "pass", LanguageName(l)+" is wanted", 0)
			return
		}
	}
	for _, l := range langs {
		if rules.Language.OriginalOK && SameLanguage(l, t.OriginalLanguage) {
			v.add("hard", "language", "pass", LanguageName(l)+" is the original language", 0)
			v.originalOnly = len(rules.Language.Wanted) > 0
			return
		}
	}
	if rules.Language.OriginalOK && keepsOriginal {
		v.add("hard", "language", "pass", "also has the original language", 0)
		v.originalOnly = len(rules.Language.Wanted) > 0
		return
	}
	v.add("hard", "language", "fail", "language "+LanguageName(langs[0])+" not wanted", 0)
}

// SameLanguage says whether two language codes name one language. TMDB writes Cantonese as "cn",
// release names read Chinese, Mandarin and Cantonese as "zh", and audio tracks say "yue" or "cmn".
// Norwegian tracks say "nb" or "nn", Filipino ones "fil". "mo" is the old code of Moldavian, which is Romanian.
func SameLanguage(a, b string) bool {
	in := func(codes ...string) bool { return slices.Contains(codes, a) && slices.Contains(codes, b) }
	return strings.EqualFold(a, b) || in("zh", "cn", "yue", "cmn") || in("no", "nb", "nn") || in("tl", "fil") || in("ro", "mo")
}

// containsLanguage says whether list holds code, folding Chinese codes the way SameLanguage does.
func containsLanguage(list []string, code string) bool {
	return slices.ContainsFunc(list, func(l string) bool { return SameLanguage(l, code) })
}

// LanguageName is the English name of a language code, or the code when it is not known.
func LanguageName(code string) string {
	if n, ok := langNames[code]; ok {
		return n
	}
	return code
}

// LanguageCode is the code for a language name or code a Source sends
// ("French", "fr", "pt-BR"), or "" when it is not one the reader knows.
func LanguageCode(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	if v == "" {
		return ""
	}
	if _, ok := langNames[v]; ok {
		return v
	}
	if base, _, ok := strings.Cut(v, "-"); ok {
		if _, known := langNames[base]; known {
			return base
		}
	}
	if base, _, ok := strings.Cut(v, "("); ok {
		v = strings.TrimSpace(base)
	}
	for code, name := range langNames {
		if strings.ToLower(name) == v {
			return code
		}
	}
	return ""
}

// better applies pick-rules.md section 4. A fix of the same step counts
// first under take_any, with no time limit, so a proper replaces a copy that is already good enough.
// One from another group repairs that group's copy, not this one, so it may not lose points.
func (v *Verdict) better(rel ReleaseFacts, rules PickRulesBody, cur *Current, idx, points, runtime int) {
	if sameRelease(rel.Name, cur.Download) || sameRelease(rel.Name, cur.Release) {
		// The same release from another Source or protocol: its points can
		// differ only by how the name is written, never by the copy. This
		// holds for a fix tag too: a file that is already "E42v2" is not
		// repaired by "E42v2", however the file's own name was read.
		v.add("better", "same_release", "fail", "the same release as the current file", 0)
		return
	}
	// Before every way of being better: no step, fix or size makes up for a
	// kept trait the new copy would lose.
	if why := lostTrait(rel, rules.Keep, cur); why != "" {
		v.add("better", "keeps_trait", "fail", "keep from the current file: "+why, 0)
		return
	}
	n := len(v.Reasons)
	v.betterStock(rel, rules, cur, idx, points, runtime)
	if rel.PolicyUpgrade == "" || rel.PolicyReject != "" || !v.failed() {
		return
	}
	// Policy can relax the stock improvement threshold, not an earlier
	// refusal or a veto on the candidate's language or protocol.
	for _, r := range v.Reasons[:n] {
		if r.Effect == "fail" {
			return
		}
	}
	for _, r := range v.Reasons[n:] {
		if r.Effect == "fail" && (r.Rule == "wanted_language" || r.Rule == "french_version" || r.Rule == "spanish_version" || r.Rule == "preferred_protocol") {
			return
		}
	}
	curIdx := stepIndex(rules, cur.Step)
	if curIdx < 0 || idx < 0 || idx < curIdx || ladderBelow(rules.Steps[idx].Quality, cur.Step) || rankStep(rules, idx) < rankStep(rules, curIdx) {
		return
	}
	v.Reasons = append(v.Reasons[:n], Reason{Step: "better", Rule: "policy_upgrade", Effect: "pass", Detail: rel.PolicyUpgrade})
}

// ladderBelow reports whether it cannot be shown that step is at or above
// cur on the canonical ladder: both must be known and on the same ladder,
// whatever order the rules list their steps in.
func ladderBelow(step, cur string) bool {
	for _, l := range [][]string{Ladder, MusicLadder} {
		a, b := slices.Index(l, step), slices.Index(l, cur)
		if a >= 0 && b >= 0 {
			return a < b
		}
	}
	return true
}

func (v *Verdict) betterStock(rel ReleaseFacts, rules PickRulesBody, cur *Current, idx, points, runtime int) {
	curIdx := stepIndex(rules, cur.Step)
	if rankStep(rules, idx) >= rankStep(rules, curIdx) && cur.parse != nil && FileUnderMin(rules, cur.Step, cur.parse.Size, runtime) {
		v.add("better", "under_min", "pass", "the current file is below the smallest size for "+StepWord(cur.Step), 0)
		return
	}
	p := rel.Parse
	pol := rules.ProperPolicy
	fixCounts := p.Fix > cur.Fix && idx == curIdx
	sameGroup := p.Group.Value != "" && strings.EqualFold(p.Group.Value, cur.Group)
	switch pol.Mode {
	case "take_any":
		fixCounts = fixCounts && (sameGroup || points >= cur.Points)
	case "same_group_only":
		fixCounts = fixCounts && sameGroup && points >= cur.Points
	case "prefer_only", "ignore":
		fixCounts = false
	}
	// Steps of one old-app group rank equal from here on.
	low := StepWord(rules.Steps[idx].Quality)
	idx, curIdx = rankStep(rules, idx), rankStep(rules, curIdx)
	if fixCounts && pol.MaxAgeDays > 0 && !cur.ImportedAt.IsZero() && time.Since(cur.ImportedAt) > time.Duration(pol.MaxAgeDays)*24*time.Hour {
		fixCounts = false
	}
	if idx >= curIdx && languageUpgrade(p, rules, cur) {
		v.add("better", "language", "pass", "in a wanted language; the current file is not", 0)
		return
	}
	if losesLanguage(p, rules, cur) {
		v.add("better", "wanted_language", "fail", "the current file is in a wanted language; this name does not show one", 0)
		return
	}
	switch frenchBetter(p, rules, cur) {
	case 1:
		if idx >= curIdx {
			v.add("better", "french_version", "pass", "a wanted French version; the current file is not", 0)
			return
		}
	case -1:
		v.add("better", "french_version", "fail", "the current file has a wanted French version; this one does not", 0)
		return
	}
	switch spanishBetter(p, rules, cur) {
	case 1:
		if idx >= curIdx {
			v.add("better", "spanish_version", "pass", "a wanted Spanish version; the current file is not", 0)
			return
		}
	case -1:
		v.add("better", "spanish_version", "fail", "the current file has a wanted Spanish version; this one does not", 0)
		return
	}
	// Preferred protocol first: a file that came on the preferred protocol
	// is never replaced by a Release on another one, or the Release that
	// lost the rank would be taken as an upgrade once the file is in.
	if pref := rules.Protocol.Prefer; rules.Protocol.First && pref != "either" && cur.Protocol == pref && rel.Protocol != pref {
		v.add("better", "preferred_protocol", "fail", "the current file came on the preferred protocol ("+pref+")", 0)
		return
	}
	// Points first is a choice old apps do not have, so once it is set
	// the rules are judged the way rules made here are.
	if rules.Synced.OldApp() && rules.Order != "points_then_quality" {
		v.betterImported(rules, cur, idx, curIdx, points, fixCounts, low)
		return
	}
	ge := curIdx >= stepIndex(rules, rules.GoodEnoughAt) && (rules.GoodEnoughPoints == nil || cur.Points >= *rules.GoodEnoughPoints)
	switch {
	case idx < curIdx:
		v.add("better", "lower_step", "fail", fmt.Sprintf("%s is lower than the current file's %s", low, StepWord(cur.Step)), 0)
	case fixCounts:
		v.add("better", "fix", "pass", fmt.Sprintf("a fixed copy (fix %d over %d) of the same step", p.Fix, cur.Fix), 0)
	case ge:
		v.add("better", "good_enough_already", "fail", "the current file is already good enough", 0)
	case rules.Order == "points_then_quality":
		if gainOver(points, cur.Points, rules.UpgradeMinPoints) || (points == cur.Points && idx > curIdx) {
			v.add("better", "points", "pass", fmt.Sprintf("%d points over the current %d", points, cur.Points), 0)
		} else {
			v.add("better", "not_better", "fail", "not better than the current file", 0)
		}
	default:
		if idx > curIdx || gainOver(points, cur.Points, rules.UpgradeMinPoints) {
			v.add("better", "higher", "pass", "better than the current file", 0)
		} else {
			v.add("better", "not_better", "fail", "not better than the current file", 0)
		}
	}
}

// lostTrait describes the first kept trait the current file has and the
// Release does not, "" when none.
func lostTrait(rel ReleaseFacts, keep []string, cur *Current) string {
	if cur.parse == nil {
		return ""
	}
	p := rel.Parse
	if rel.Size > 0 {
		p.Size = rel.Size
	}
	// A pack's per-episode check has not read the title into the Release.
	if p.OriginalLanguage == "" {
		p.OriginalLanguage = cur.parse.OriginalLanguage
	}
	if p.TitleYear == 0 {
		p.TitleYear = cur.parse.TitleYear
	}
	for _, trait := range keep {
		if has, why := traitMatches(trait, *cur.parse); !has {
			continue
		} else if ok, _ := traitMatches(trait, p); !ok {
			return why
		}
	}
	return ""
}

// FileUnderMin reports whether a File of this step and size is below the
// step's smallest size while the rules replace such Files. An unknown size
// or runtime is never below.
func FileUnderMin(rules PickRulesBody, step string, size int64, runtime int) bool {
	if !rules.ReplaceUnderMin || step == "" || size <= 0 || runtime <= 0 {
		return false
	}
	l, ok := sizeLimit(rules, step)
	if !ok {
		return false
	}
	lo, _ := scaledSizeLimit(l, runtime)
	return size < lo
}

// betterImported is the check for Pick rules brought from an old app, in
// its order: a higher step counts only while the file is below the Good
// enough step, and more points only while the file is below the Good
// enough points, each on its own.
func (v *Verdict) betterImported(rules PickRulesBody, cur *Current, idx, curIdx, points int, fixCounts bool, low string) {
	switch {
	case idx < curIdx:
		v.add("better", "lower_step", "fail", fmt.Sprintf("%s is lower than the current file's %s", low, StepWord(cur.Step)), 0)
	case fixCounts:
		v.add("better", "fix", "pass", "a fixed copy of the same step", 0)
	case idx > curIdx && curIdx < stepIndex(rules, rules.GoodEnoughAt):
		v.add("better", "higher", "pass", "better than the current file", 0)
	case idx > curIdx:
		v.add("better", "good_enough_already", "fail", "the current file's step is already good enough", 0)
	case rules.GoodEnoughPoints != nil && cur.Points >= *rules.GoodEnoughPoints:
		v.add("better", "good_enough_already", "fail", "the current file's points are already good enough", 0)
	case points > cur.Points && gainOver(points, cur.Points, rules.UpgradeMinPoints):
		v.add("better", "points", "pass", fmt.Sprintf("%d points over the current %d", points, cur.Points), 0)
	default:
		v.add("better", "not_better", "fail", "not better than the current file", 0)
	}
}
