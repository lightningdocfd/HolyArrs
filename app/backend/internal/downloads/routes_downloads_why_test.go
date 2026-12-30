package downloads

import (
	"context"
	"path/filepath"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
)

// An unpack that falls short is a stuck import on the Needs a decision
// card, not "ran out of Releases".
func TestWhyCountsUnpackReasonsAsAStuckImport(t *testing.T) {
	t.Parallel()
	for _, r := range []string{
		"Packed in password-protected archive files; they cannot be unpacked",
		"The archive files look damaged or incomplete, so they could not be unpacked",
		"An archive file holds a path that is not safe, so it was not unpacked",
		"Not enough free space to unpack the archive files next to the download",
		"The archive files could not be unpacked safely",
		"The archive files would unpack to more than is allowed",
		"Packed in a RAR format from before RAR 1.5, which HolyArrs cannot unpack",
		"The disk filled up while the archive files were being unpacked; nothing was imported",
	} {
		if got := why(r); got != "conflict" {
			t.Errorf("%q: %s, want conflict", r, got)
		}
	}
	if got := why("not sent: no torrent Downloader has this title's tags (kids); add one of them to a Downloader, or take them off the title"); got != "not_sent" {
		t.Errorf("tags: %s", got)
	}
	if got := why("no other Release passed the Pick rules"); got != "ran_out" {
		t.Errorf("ran out: %s", got)
	}
}

// Half a movie, or a file of another length, arrived and waits for a person.
func TestWhyCountsAMovieInPartsAsAStuckImport(t *testing.T) {
	t.Parallel()
	for _, r := range []string{
		"the movie came in 2 files, and HolyArrs keeps one file for a movie; pick another release, or join them yourself and use Import files by hand",
		"it plays 49 min but the title runs 98 min; check it is the right one",
	} {
		if got := why(r); got != "conflict" {
			t.Errorf("%q: %s, want conflict", r, got)
		}
	}
}

// A file that matched but could not be placed waits for a person with its own
// plain line, never as "ran out of Releases".
func TestWhyCountsPlacingReasonsAsAStuckImport(t *testing.T) {
	t.Parallel()
	for _, r := range []string{
		"a file with the same name that HolyArrs did not place is already in the folder; move it out of the folder, then import again",
		"HolyArrs may not write to the folder this file goes to in the Library; give the user HolyArrs runs as (PUID and PGID) write access to it, then import again",
		"the file could not be placed: hardlink failed (x), copy failed (y)",
		"HolyArrs can't find the downloaded file where the Downloader says it is; check the path pair in Settings › Downloaders and that the download folder is mounted, then import again",
	} {
		if got := why(r); got != "conflict" {
			t.Errorf("%q: %s, want conflict", r, got)
		}
	}
}

// A movie whose file is gone while its download folder is still there is an
// import that could not finish, as Sonarr and Radarr show it: never blamed on
// another app, in today's words and the system's words older imports left.
func TestWhyCountsAMovieFileGoneFromItsFolderAsStuck(t *testing.T) {
	t.Parallel()
	for _, r := range []string{
		"the file could not be placed: the file is not in the download folder any more",
		"the file could not be placed: lstat /data/downloads/x.mkv: no such file or directory",
	} {
		if got := why(r); got != "conflict" {
			t.Errorf("%q: %s, want conflict", r, got)
		}
	}
}

// An episode whose file is missing from the download is an import that could
// not finish, like a Library folder that is not there.
func TestWhyMissingEpisodeFileIsStuck(t *testing.T) {
	t.Parallel()
	for _, r := range []string{
		"the file could not be placed: lstat /mnt/Torrents/holyarrs/Show.S01/Show.S01E01.mkv: no such file or directory",
		"the file could not be placed: CreateFile D:/dl/Show.S01E01.mkv: The system cannot find the file specified.",
		"the file for S01E01 could not be placed: Copper Valley by clean name; holds S01E01; the file is not in the download folder any more",
	} {
		if got := why(r); got != "conflict" {
			t.Errorf("%q: %s, want conflict", r, got)
		}
	}
	// A Library folder that is not there, or a placing that failed with the file still in the download, is a stuck import.
	for _, r := range []string{
		"the file could not be placed: hardlink failed (x), copy failed (y)",
		`the file could not be placed: mkdir Z:\Movies\Dune (2021): The system cannot find the path specified.`,
		"the file could not be placed: hardlink failed (link /dl/x.mkv /movies/x.mkv: no such file or directory), copy failed (open /movies/.holyarrs-1.part: no such file or directory)",
	} {
		if got := why(r); got != "conflict" {
			t.Errorf("%q: %s, want conflict", r, got)
		}
	}
}

// A file the importer would not put in place of the copy, or whose edition it could not settle, is a stuck import, not "ran out of Releases".
func TestWhyCountsCopyRefusalsAsAStuckImport(t *testing.T) {
	t.Parallel()
	for _, r := range []string{
		"the copy in place is protected; choose another Version for an upgrade",
		"the new edition differs from the copy in place; choose another Version",
		"edition is unknown; confirm the edition or choose an unconstrained Version",
	} {
		if got := why(r); got != "conflict" {
			t.Errorf("%q: %s, want conflict", r, got)
		}
	}
}

// The reasons a Slot can wait in Review with, and the way each is sorted. A reason why does not know counts as other, and the Why box shows it as it is.
func TestWhyOfEveryReviewReason(t *testing.T) {
	t.Parallel()
	for want, reasons := range map[string][]string{
		"conflict": {
			// A plugin or a check held the files (importer/check.go, unread_reason.go, copyfacts.go, file_checks.go).
			importer.ReviewHeldPrefix,
			importer.ReviewHeldPrefix + ": the picture is upside down",
			// A plugin's own words never sort the hold.
			importer.ReviewHeldPrefix + ": checker: not replaced (setting)",
			importer.ReviewHeldPrefix + ": checker: no other Release passed the Pick rules",
			"HolyArrs refused movie.mkv: the Downloader reported a file outside the download folder",
			"inspected audio does not establish every language required by this Version; choose a suitable copy or review the requirement",
			"edition is ambiguous; confirm it explicitly",
			"edition is unknown; confirm the edition or choose an unconstrained Version",
			"edition does not match the selected Version",
			"file and release name disagree about the edition; confirm it explicitly",
			"the copy in place is protected; choose another Version for an upgrade",
			"the new edition differs from the copy in place; choose another Version",
			"the file holds no video track",
			"the file holds no audio track",
			unreadLine("/data/downloads"),
			"it plays 12 min but the title runs 116 min; check it is the right one",
			"the first audio track is FR, not the title's EN",
			// The files could not be read, matched or placed (importer/place_why.go, files_pending.go, unread_reason.go).
			importer.SlowReadWhy,
			importer.NotPresentYetWhy,
			importer.CopyingWhy,
			"no file in the download matched this movie; match the files by hand",
			"no file in the download matched an episode; match the files by hand",
			"no file in the download matched a track; match the files by hand",
			"a file with the same name that HolyArrs did not place is already in the folder; move it out of the folder, then import again",
			"HolyArrs may not write to the folder this file goes to in the Library; give the user HolyArrs runs as (PUID and PGID) write access to it, then import again",
			"HolyArrs may not read the downloaded file; give the user HolyArrs runs as (PUID and PGID) read access to the file and the folder it is in, then import again",
			"HolyArrs can't find the downloaded file where the Downloader says it is; check the path pair in Settings › Downloaders and that the download folder is mounted, then import again",
			"HolyArrs can't read this download's files: HOLYARRS_SAVE_PATH is not set and Lab has no path pair. Set HOLYARRS_SAVE_PATH if both apps see the same download folder, or add a path pair in Settings › Downloaders, then import again",
			"the downloaded file is a link to a file that is not there; check that the drive it points to is mounted in HolyArrs, then import again",
			"the file could not be placed: something went wrong; see the log",
			"the file for S01E01 could not be placed: a bigger file in the same download holds the same episode",
			"nothing could be placed: not enough free space in the Library folder",
			// The archives could not be unpacked (importer/unpack.go).
			"Packed in password-protected archive files; they cannot be unpacked",
			"The archive files look damaged or incomplete, so they could not be unpacked",
			"An archive file holds a path that is not safe, so it was not unpacked",
			"Not enough free space to unpack the archive files next to the download",
			"The archive files could not be unpacked safely",
			"The archive files would unpack to more than is allowed",
			"Packed in a RAR format from before RAR 1.5, which HolyArrs cannot unpack",
			"The disk filled up while the archive files were being unpacked; nothing was imported",
		},
		// A Release was found and went to no Downloader (grab.go, sources/no_downloader.go).
		"not_sent": {
			(&TagsError{Protocol: "torrent", Title: []string{"kids"}}).Error(),
			ErrOutsideTorrent.Error(),
			sources.NoDownloader("usenet"),
			sources.NoDownloader("torrent"),
			"automatic downloads are off",
		},
		"not_replaced": {"Removed outside HolyArrs; not replaced (setting)"},
		"ran_out": {
			"the download failed and no other Release passed the Pick rules (3 found, 3 refused)",
			"searched again and no Release passed the Pick rules (0 found, 0 refused)",
			"",
		},
		"other": {
			"send abandoned; inspect the Downloader before choosing another Release",
			"the search stopped before it finished",
			"a reason no one sorted yet",
			// An Indexer's name or error never sorts the search.
			"no Source answered: Important Indexer: could not import the answer",
			"no Source takes this title's tags: Important Indexer: its tags are not on this title",
			"Indexer Important" + mediafiles.LimitWords + "5 of 5 in the last day",
		},
	} {
		for _, r := range reasons {
			if got := why(r); got != want {
				t.Errorf("%q: %s, want %s", r, got, want)
			}
		}
	}
}

// A movie, an episode or a track a plugin held is a stuck import on its card,
// and Import again places it without asking the plugin once more.
func TestImportAgainPlacesAHeldDownload(t *testing.T) {
	for _, k := range unreadKinds {
		t.Run(k.name, func(t *testing.T) {
			done := completed(t)
			src := filepath.Join(done, k.folder, k.file)
			writeJobFile(t, src)
			u := unreadJob(t, k, t.TempDir(), "sabnzbd", sabDone(filepath.Dir(src), k.folder))
			u.addPair(t, done)
			asks := 0
			im := &importer.Importer{Store: u.w.s, SavePath: u.m.SavePath, Check: func(context.Context, importer.CheckAsk) importer.CheckAnswer {
				asks++
				return importer.CheckAnswer{Answer: importer.CheckReview, Reason: "checker: look at this"}
			}}
			u.m.OnFinished = func(ctx context.Context, id int64) {
				if _, err := im.Import(ctx, id, false, domain.System); err != nil {
					t.Errorf("import: %v", err)
				}
			}
			u.importAgain(t)
			if got := u.reason(t); why(got) != "conflict" || asks != 1 {
				t.Fatalf("held as %q (%s), asked %d times", got, why(got), asks)
			}
			u.importAgain(t)
			u.wantImported(t, src)
			if asks != 1 {
				t.Fatalf("asked %d times", asks)
			}
		})
	}
}

// A Pick rules name in a reason is a person's own words: rules named for an
// import or for the copy in place do not make a size refusal a stuck import.
func TestWhyLeavesTheRulesNameOut(t *testing.T) {
	plain := "file is 1440p (2560x1440), the Release name said 2160p"
	for _, name := range []string{"4K", "Import 4K", "import 4K", "copy in place"} {
		line := plain + `; as 1080p web it is not allowed by the Pick rules "` + name + `"`
		if got := why(line); got != "other" {
			t.Errorf("%q: %s", line, got)
		}
	}
	if got := why(plain); got != "other" {
		t.Errorf("%q: %s", plain, got)
	}
	if got := why("file is 1080p web, lower than the copy in place (4K web (2160p))"); got != "conflict" {
		t.Errorf("copy in place: %s", got)
	}
}
