package importer

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// unreadReason says why a download gave nothing to import when HolyArrs could
// not read its files at all: the Downloader gave no file list, and with no
// save folder (HOLYARRS_SAVE_PATH) and no path pair a finished job's folder is
// never read. The save folder is HolyArrs's own setting, so the line names both
// ways to set it up rather than a setting the Downloader lacks.
// It is "" when that is not the reason.
func (im *Importer) unreadReason(dr domain.Downloader, files []domain.SeenFile) string {
	if len(files) > 0 || strings.TrimSpace(im.SavePath) != "" {
		return ""
	}
	for _, pm := range dr.PathMap {
		if strings.TrimSpace(pm.Ours) != "" {
			return ""
		}
	}
	name := strings.TrimSpace(dr.Name)
	if name == "" {
		name = "the Downloader"
	}
	return "HolyArrs can't read this download's files: HOLYARRS_SAVE_PATH is not set and " + name + " has no path pair. " +
		"Set HOLYARRS_SAVE_PATH if both apps see the same download folder, or add a path pair in Settings › Downloaders, then import again"
}

// unreadFolderLead starts the reason of a download saved in a folder outside
// the save folder and every path pair, which HolyArrs never reads.
const unreadFolderLead = "HolyArrs doesn't read the folder this download is saved in: "

// NeedsPathPair reports whether an import stopped for want of a path pair (or
// a save folder), so new pairs are worth a try.
func NeedsPathPair(reason string) bool {
	return strings.HasPrefix(reason, unreadFolderLead) || strings.Contains(reason, "HOLYARRS_SAVE_PATH")
}

// unreadFolderWhy says that the download's folder is not one HolyArrs reads,
// when the folder is there (root, as HolyArrs sees it) but outside the save
// folder and every path pair. It names the folder as the Downloader does
// (theirs, or the one the jobs share when theirs is the job's own) and is ""
// when that is not the reason. Test is offered only where it can keep a path
// pair (downloads LearnSaveRoot).
func (im *Importer) unreadFolderWhy(dr domain.Downloader, theirs, release, root string) string {
	if !filepath.IsAbs(root) {
		return ""
	}
	save, _ := domain.MapPath(im.SavePath, dr.PathMap)
	roots := []string{save}
	for _, pm := range dr.PathMap {
		roots = append(roots, pm.Ours)
	}
	if UnderAny(filepath.Clean(root), roots) {
		return ""
	}
	if fi, err := os.Stat(root); err != nil || !fi.IsDir() {
		return ""
	}
	theirs = JobsFolder(theirs, release)
	if len(dr.PathMap) == 0 && (dr.Adapter == "sabnzbd" || dr.Adapter == "nzbget" || dr.Adapter == "holyarrs-usenet") {
		return unreadFolderLead + theirs + "; add a path pair for it or for a folder above it in Settings › Downloaders, or press Test there, then import again"
	}
	return unreadFolderLead + theirs + "; add a path pair for it or for a folder above it in Settings › Downloaders, then import again"
}

// copyMark is what a Downloader puts after a folder name that is taken.
var copyMark = regexp.MustCompile(`[._]#?[0-9]+$`)

// JobsFolder is the folder to name for a path pair: theirs, or the one above
// while theirs is the job's own folder, named like its Release. NZBGet gives
// that as the download's folder, and SABnzbd's one-file job sits in one.
func JobsFolder(theirs, release string) string {
	// Letters and digits only: Downloaders change the other characters.
	plain := func(s string) string {
		return strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				return unicode.ToLower(r)
			}
			return -1
		}, s)
	}
	want := plain(release)
	for want != "" {
		p := strings.TrimRight(theirs, `/\`)
		i := strings.LastIndexAny(p, `/\`)
		if i <= 0 || plain(p[i+1:]) != want && plain(copyMark.ReplaceAllString(p[i+1:], "")) != want {
			break
		}
		if strings.HasSuffix(p[:i], ":") {
			return p[:i+1] // a drive's root keeps its separator
		}
		theirs = p[:i]
	}
	return theirs
}

// UnderAny reports whether p is inside any of the roots. Comparing relative
// paths avoids the prefix trap where /data2 would match /data.
func UnderAny(p string, roots []string) bool {
	for _, r := range roots {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		r = filepath.Clean(r)
		if p == r {
			return true
		}
		if rel, err := filepath.Rel(r, p); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
			return true
		}
	}
	return false
}

// The reasons of an import that matched no file. The download may be imported
// again as it is: its files are still there, and what kept them from matching
// (a name HolyArrs could not read, archives it could not unpack) may be gone.
const (
	noMovieWhy   = "no file in the download matched this movie; match the files by hand"
	noTrackWhy   = "no file in the download matched a track; match the files by hand"
	noEpisodeWhy = "no file in the download matched an episode; match the files by hand"
)

// nothingPlaced is a movie import's reason when nothing could be placed.
func (im *Importer) nothingPlaced(dr domain.Downloader, files []domain.SeenFile, plan []mediafiles.PlanStep) string {
	if why := im.unreadReason(dr, files); why != "" {
		return why
	}
	if why := refusedMedia(plan); why != "" {
		return why
	}
	return noMovieWhy
}

// nothingMatched is an episode or album import's reason when no file
// matched an episode or a track.
func (im *Importer) nothingMatched(dr domain.Downloader, files []domain.SeenFile, music bool, plan []mediafiles.PlanStep) string {
	if why := im.unreadReason(dr, files); why != "" {
		return why
	}
	if why := refusedMedia(plan); why != "" {
		return why
	}
	if music {
		return noTrackWhy
	}
	return noEpisodeWhy
}

// whyOutsideFolder is the refusal for a reported file that would leave the
// download folder.
const whyOutsideFolder = "the Downloader reported a file outside the download folder"

// refusedMedia names the first video or audio file refused for being outside
// the download folder. Other refusals (no match, sample) keep the no-match
// lines. It is "" when none was.
func refusedMedia(plan []mediafiles.PlanStep) string {
	for _, st := range plan {
		if st.Method == "refuse" && IsMedia(filepath.Ext(st.SourceFile)) && len(st.Why) > 0 && st.Why[0] == whyOutsideFolder {
			return "HolyArrs refused " + filepath.Base(filepath.FromSlash(st.SourceFile)) + ": " + strings.Join(st.Why, "; ")
		}
	}
	return ""
}

// filesWait is how long after a download finished an empty folder read is
// taken as files still on their way rather than an empty download.
const filesWait = 10 * time.Minute

// waitForFiles turns a no-match reason into a wait when no file of the download
// is in root and it finished a short while ago: on a network
// share the job's folder can show up a moment after the Downloader is done.
// The wait tries again on its own and reads the folder again; after
// filesWait an empty read is the plain no-match decision again.
func waitForFiles(d domain.Download, root, reason string, now time.Time) string {
	if len(d.FilesSeen) > 0 && !NoneHere(root, d.FilesSeen) || d.FinishedAt == nil || now.Sub(*d.FinishedAt) >= filesWait {
		return reason
	}
	if reason == noMovieWhy || reason == noEpisodeWhy || reason == noTrackWhy {
		return NotPresentYetWhy
	}
	return reason
}
