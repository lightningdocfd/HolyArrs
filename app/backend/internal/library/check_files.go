package library

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// maxCheckFiles is how many files one check reads, so the answer comes soon on a slow share.
const maxCheckFiles = 10

// CheckedFile is what a check found out about one file.
type CheckedFile struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	Path  string `json:"path"`
	// Result is read, unsupported (a type HolyArrs does not read), failed or missing.
	Result string `json:"result"`
	// Facts are what was read, such as 1080p or flac; Reason is why a read failed.
	Facts  []string `json:"facts"`
	Reason string   `json:"reason,omitempty"`
}

// withTagEdition returns a file's facts with the edition its tag gives (see
// mediafiles.EditionOf), and whether that changed them.
func withTagEdition(relative string, info map[string]any) (map[string]any, bool) {
	if stored, _ := info["edition"].(string); stored == mediafiles.EditionOf(relative, info) {
		return info, false
	}
	return mediafiles.WithEdition(relative, info), true
}

// inspectFile reads a video file's details and stores them when they changed.
// It gives the file's details now (nil when the file cannot be reached) and whether they were stored.
func (s *Service) inspectFile(ctx context.Context, lf mediafiles.LibraryFolder, f mediafiles.File, again bool, original string, by domain.Actor) (map[string]any, bool, error) {
	info, changed := InspectLibraryVideo(lf.Path, f.RelativePath, f.MediaInfo, again, original)
	replaced := changed && fileReplacedInPlace(f, info) || info != nil && namesOtherResolution(f, info)
	if !changed && !replaced {
		return info, false, nil
	}
	update := s.updateFileInspection
	if replaced {
		update = s.updateReplacedFile
	}
	return info, true, update(ctx, f.ID, info, by)
}

// CheckFiles reads the details of Library files again now, also when they did not change.
func (s *Service) CheckFiles(ctx context.Context, ids []int64, by domain.Actor) ([]CheckedFile, error) {
	unlock := s.Store.LockFiles()
	defer unlock()
	out := []CheckedFile{}
	for _, id := range ids {
		c, err := s.checkFile(ctx, id, by)
		if errors.Is(err, database.ErrNotFound) {
			continue // gone since it was listed
		}
		if err != nil {
			return out, err
		}
		out = append(out, c)
	}
	return out, nil
}

func (s *Service) checkFile(ctx context.Context, id int64, by domain.Actor) (CheckedFile, error) {
	c := CheckedFile{ID: id, Facts: []string{}}
	var f mediafiles.File
	var v mediafiles.Version
	var lf mediafiles.LibraryFolder
	var ti mediafiles.Title
	db := s.Store.Read()
	if err := database.Get(ctx, db, "files", id, &f); err != nil {
		return c, err
	}
	if f.State != "present" || f.Role != "main" {
		return c, database.ErrNotFound
	}
	if err := database.Get(ctx, db, "versions", f.VersionID, &v); err != nil {
		return c, err
	}
	if err := database.Get(ctx, db, "library_folders", v.LibraryFolderID, &lf); err != nil {
		return c, err
	}
	if err := database.Get(ctx, db, "titles", v.TitleID, &ti); err != nil {
		return c, err
	}
	c.Title, c.Path = ti.Name, filepath.Join(lf.Path, filepath.FromSlash(f.RelativePath))
	if _, err := os.Stat(c.Path); errors.Is(err, os.ErrNotExist) {
		c.Result = "missing"
		return c, nil
	}
	if _, fi := libraryFile(lf.Path, f.RelativePath); fi == nil {
		c.Result, c.Reason = "failed", "not a regular file inside its library folder"
		return c, nil
	}
	var info map[string]any
	var err error
	if lf.Kind == "music" {
		info, c.Reason, err = s.inspectMusic(ctx, c.Path, f, by)
	} else if info, _, err = s.inspectFile(ctx, lf, f, true, ti.Original(), by); err == nil {
		c.Reason = videoReason(info, c.Path)
	}
	if err != nil {
		return c, err
	}
	for _, k := range factKeys {
		if x, _ := info[k].(string); x != "" {
			c.Facts = append(c.Facts, x)
		}
	}
	switch {
	case c.Reason != "":
		c.Result = "failed"
	case info["inspection_status"] == "unsupported":
		c.Result = "unsupported"
	default:
		c.Result = "read"
	}
	return c, nil
}

// factKeys are the details a check reports.
var factKeys = []string{"resolution", "video_codec", "audio_codec", "audio_channels"}

// inspectMusic reads a music file's codec and channels and stores them, with why a read failed.
func (s *Service) inspectMusic(ctx context.Context, full string, f mediafiles.File, by domain.Actor) (map[string]any, string, error) {
	info, reason := readMusicFacts(full, f.MediaInfo)
	f.MediaInfo = info
	return info, reason, s.Store.Write(ctx, func(tx *sql.Tx) error { return mediafiles.SetFileFactsTx(ctx, tx, f, s.now(), by) })
}

// readMusicFacts gives old with the codec and channels the file has now, and why a read failed.
func readMusicFacts(full string, old map[string]any) (map[string]any, string) {
	info := maps.Clone(old)
	if info == nil {
		info = map[string]any{}
	}
	delete(info, "audio_codec")
	delete(info, "audio_channels")
	reason := ""
	codec, channels, err := importer.AudioFormat(full)
	switch {
	case err == nil:
		info["inspection_status"], info["audio_codec"] = "complete", codec
		info["container"] = strings.ToLower(strings.TrimPrefix(filepath.Ext(full), "."))
		if info["container"] == "m4b" {
			info["container"] = "m4a"
		}
		if channels == "" {
			reason = "not recognised: audio channels"
		} else {
			info["audio_channels"] = channels
		}
	case errors.Is(err, importer.ErrNoFormat):
		info["inspection_status"] = "unsupported"
	default:
		info["inspection_status"], reason = "error", readReason(err)
	}
	return info, reason
}

// videoReason is why a video's details are not all known after a read; "" when they are.
func videoReason(info map[string]any, full string) string {
	i, err := mediafiles.Inspect(full)
	if err != nil {
		return readReason(err)
	}
	if i.Status == "unsupported" {
		return ""
	}
	var missing, codecs []string
	for _, k := range factKeys {
		if x, _ := info[k].(string); x == "" {
			missing = append(missing, strings.ReplaceAll(k, "_", " "))
		}
	}
	if missing == nil {
		return ""
	}
	for _, t := range i.Tracks {
		if t.Kind != "subtitle" {
			codecs = append(codecs, t.Codec)
		}
	}
	return "not recognised: " + strings.Join(missing, ", ") + " (tracks: " + strings.Join(codecs, ", ") + ")"
}

// readReason is why a file could not be read, without its path (shown beside it).
func readReason(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return err.Error()
}

// checkFiles reads the details of the files named now.
func (h *OrganiseHandlers) checkFiles(w http.ResponseWriter, r *http.Request) {
	var body struct {
		FileIDs []int64 `json:"file_ids"`
	}
	if !webserver.Decode(w, r, &body, `send {"file_ids": [<id>, ...]}`) {
		return
	}
	if len(body.FileIDs) == 0 || len(body.FileIDs) > maxCheckFiles {
		webserver.Fail(w, http.StatusBadRequest, `send {"file_ids": [<id>, ...]}`)
		return
	}
	res, err := h.Lib.CheckFiles(r.Context(), body.FileIDs, h.actor(r))
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"files": res})
}
