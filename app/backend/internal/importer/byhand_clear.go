package importer

import (
	"context"
	"log"
	"path/filepath"
	"slices"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// notFilledWhy ends the reason of a file whose episode or track is known but
// was not asked of this download.
const notFilledWhy = " is not filled by this download; left alone"

// clearByHand reports each download these files came from as imported, once
// nothing of it waits any more. The automatic import could not: it left a
// video no episode fits, or an episode for a person.
func (im *Importer) clearByHand(ctx context.Context, rs []ByHandResult) {
	if im.OnImported == nil {
		return
	}
	// The files are in the Library: a page closed now must not leave the job.
	ctx = context.WithoutCancel(ctx)
	var placed []string
	for _, r := range rs {
		if r.Outcome != "placed" {
			continue
		}
		if r.Error != "" {
			return // the original was kept, and it may be the better copy
		}
		placed = append(placed, r.Path)
	}
	ids, err := mediafiles.DownloadsOfFiles(ctx, im.Store.Read(), placed)
	if err != nil {
		log.Printf("importer: by hand: finding the downloads of the placed files: %v", err)
		return
	}
	for _, id := range ids {
		over, err := im.nothingWaits(ctx, id)
		if err != nil {
			log.Printf("importer: by hand: reading what still waits of download %d: %v", id, err)
		} else if over {
			im.dropKeptUnpack(ctx, id)
			im.OnImported(ctx, id)
		}
	}
}

// dropKeptUnpack removes the unpack an import kept for the files in it that
// waited for a person, once none does.
func (im *Importer) dropKeptUnpack(ctx context.Context, id int64) {
	if over, err := im.nothingWaits(ctx, id); err != nil || !over {
		return
	}
	var d domain.Download
	var dr domain.Downloader
	if database.Get(ctx, im.Store.Read(), "downloads", id, &d) != nil || database.Get(ctx, im.Store.Read(), "downloaders", d.DownloaderID, &dr) != nil {
		return
	}
	if root, ok := domain.MapPath(d.SavePath, dr.PathMap); ok {
		dropUnpack(root, id)
	}
}

// nothingWaits says whether a person needs nothing more of the download: each
// Slot it was grabbed for has a file, and so has each video and song an import
// of it left. A sample, or a file of something it was not asked for, does not
// count. A file whose name says nothing does, as it may be the better copy.
func (im *Importer) nothingWaits(ctx context.Context, id int64) (bool, error) {
	db := im.Store.Read()
	var d domain.Download
	if err := database.Get(ctx, db, "downloads", id, &d); err != nil {
		return false, err
	}
	if open, err := mediafiles.SlotsUnfilled(ctx, db, id, d.SlotIDs); err != nil || open {
		return false, err
	}
	if ok, err := mediafiles.ImportSettled(ctx, db, id, d.SlotIDs); err != nil || !ok {
		return false, err
	}
	imps, err := database.Select[mediafiles.Import](ctx, db, "imports", "download_id = ? ORDER BY id", id)
	if err != nil || len(imps) == 0 {
		return false, err
	}
	// A file placed from a plugin's copy counts by the Slot it filled.
	filled := map[int64]bool{}
	for _, imp := range imps {
		for i, st := range imp.Plan {
			if i < len(imp.Result) && imp.Result[i].Outcome == "placed" {
				for _, s := range st.TargetSlotIDs {
					filled[s] = true
				}
			}
		}
	}
	names := im.downloadNames(ctx, d)
	var left []string
	for _, imp := range imps {
		for _, st := range imp.Plan {
			ext := candidateExt(st.SourceFile)
			if !videoExt[ext] && !audioExt[ext] || isSample(st.SourceFile, releasename.Parse(filepath.Base(st.SourceFile), releasename.Hints{}), names...) ||
				slices.ContainsFunc(st.Why, func(w string) bool { return strings.HasSuffix(w, notFilledWhy) }) ||
				slices.ContainsFunc(st.TargetSlotIDs, func(s int64) bool { return filled[s] }) {
				continue
			}
			left = append(left, st.SourceFile)
		}
	}
	got, err := mediafiles.PlacedSince(ctx, db, imps[0].ID, left)
	if err != nil {
		return false, err
	}
	return !slices.ContainsFunc(left, func(p string) bool { return !got[p] }), nil
}

// downloadNames are the names of a download's title and of its episodes, whose
// "sample" does not make a left file a sample clip.
func (im *Importer) downloadNames(ctx context.Context, d domain.Download) []string {
	if len(d.SlotIDs) == 0 {
		return nil
	}
	db := im.Store.Read()
	title := mediafiles.ShowOfSlot(ctx, db, d.SlotIDs[0])
	names := title.Names()
	its, err := mediafiles.EpisodesOfTitle(ctx, db, title.ID)
	if err != nil {
		return names
	}
	for _, it := range its {
		names = append(names, mediafiles.RefOf(it).Name)
	}
	return names
}
