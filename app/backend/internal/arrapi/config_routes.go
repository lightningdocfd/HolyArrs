package arrapi

import (
	"context"
	"net/http"
	"slices"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
)

// configRoutes adds the settings routes both sides answer (see config.go).
func (h *handler) configRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /delayprofile", h.listDelay)
	mux.HandleFunc("GET /delayprofile/{id}", h.getDelay)
	mux.HandleFunc("POST /delayprofile", h.addDelay)
	mux.HandleFunc("PUT /delayprofile/{id}", h.putDelay)
	mux.HandleFunc("DELETE /delayprofile/{id}", h.deleteDelay)
	mux.HandleFunc("GET /qualitydefinition", h.listSizes)
	mux.HandleFunc("GET /qualitydefinition/{id}", h.getSize)
	mux.HandleFunc("PUT /qualitydefinition/update", h.putSizes)
	mux.HandleFunc("PUT /qualitydefinition/{id}", h.putSize)
	mux.HandleFunc("GET /config/mediamanagement", h.getMedia)
	mux.HandleFunc("GET /config/mediamanagement/{id}", h.getMedia)
	mux.HandleFunc("PUT /config/mediamanagement", h.putMedia)
	mux.HandleFunc("PUT /config/mediamanagement/{id}", h.putMedia)
	mux.HandleFunc("GET /config/downloadclient", h.getDownloadConfig)
	mux.HandleFunc("GET /config/downloadclient/{id}", h.getDownloadConfig)
	mux.HandleFunc("GET /config/naming", h.getNaming)
	mux.HandleFunc("GET /config/naming/{id}", h.getNaming)
	mux.HandleFunc("PUT /config/naming", h.putNaming)
	mux.HandleFunc("PUT /config/naming/{id}", h.putNaming)
}

// Delay rules. Id 1 is the default rule every app has and cannot be removed.

func defaultDelay() obj {
	return obj{"id": 1, "enableUsenet": true, "enableTorrent": true, "preferredProtocol": "usenet", "usenetDelay": 0, "torrentDelay": 0,
		"bypassIfHighestQuality": false, "bypassIfAboveCustomFormatScore": false, "minimumCustomFormatScore": 0, "order": 2147483647, "tags": []any{}}
}

func (h *handler) delayRules(w http.ResponseWriter, r *http.Request) ([]obj, bool) {
	var l []obj
	if _, err := readConfig(r.Context(), h.Store, h.side, "delay", &l); err != nil {
		internalError(w, err)
		return nil, false
	}
	if !slices.ContainsFunc(l, func(o obj) bool { return sameID(o, 1) }) {
		l = append([]obj{defaultDelay()}, l...)
	}
	return l, true
}

// saveDelay stores the delay rules. A default rule that no app sent
// (sentDefault) is only listed, never stored: once stored it would count as
// sent and change the preferred protocol of the Pick rules.
func (h *handler) saveDelay(w http.ResponseWriter, r *http.Request, l []obj, sentDefault bool) bool {
	isDefault := func(o obj) bool { return sameID(o, 1) }
	var was []obj
	if _, err := readConfig(r.Context(), h.Store, h.side, "delay", &was); err != nil {
		internalError(w, err)
		return false
	}
	if !sentDefault && !slices.ContainsFunc(was, isDefault) {
		l = slices.DeleteFunc(l, isDefault)
	}
	return h.saveAndFold(w, r, "delay", l)
}

func (h *handler) listDelay(w http.ResponseWriter, r *http.Request) {
	if l, ok := h.delayRules(w, r); ok {
		writeJSON(w, http.StatusOK, l)
	}
}

func (h *handler) getDelay(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	l, ok2 := h.delayRules(w, r)
	if !ok || !ok2 {
		return
	}
	if i := slices.IndexFunc(l, func(o obj) bool { return sameID(o, id) }); i >= 0 {
		writeJSON(w, http.StatusOK, l[i])
		return
	}
	notFound(w)
}

func (h *handler) addDelay(w http.ResponseWriter, r *http.Request) {
	var in obj
	if !mayWriteRules(w, r) || !readJSONBody(w, r, &in) {
		return
	}
	l, ok := h.delayRules(w, r)
	if !ok {
		return
	}
	next := int64(1)
	for _, o := range l {
		next = max(next, int64(num(o["id"])))
	}
	in["id"] = next + 1
	if !h.saveDelay(w, r, append(l, in), false) {
		return
	}
	writeJSON(w, http.StatusCreated, in)
}

func (h *handler) putDelay(w http.ResponseWriter, r *http.Request) {
	if !mayWriteRules(w, r) {
		return
	}
	id, ok := pathID(w, r)
	var in obj
	if !ok || !readJSONBody(w, r, &in) {
		return
	}
	l, ok := h.delayRules(w, r)
	if !ok {
		return
	}
	i := slices.IndexFunc(l, func(o obj) bool { return sameID(o, id) })
	if i < 0 {
		notFound(w)
		return
	}
	in["id"] = id
	l[i] = in
	if h.saveDelay(w, r, l, id == 1) {
		writeJSON(w, http.StatusAccepted, in)
	}
}

func (h *handler) deleteDelay(w http.ResponseWriter, r *http.Request) {
	if !mayWriteRules(w, r) {
		return
	}
	id, ok := pathID(w, r)
	l, ok2 := h.delayRules(w, r)
	if !ok || !ok2 {
		return
	}
	if id == 1 {
		message(w, http.StatusBadRequest, "the default delay profile cannot be removed")
		return
	}
	i := slices.IndexFunc(l, func(o obj) bool { return sameID(o, id) })
	if i < 0 {
		notFound(w)
		return
	}
	if h.saveDelay(w, r, slices.Delete(l, i, i+1), false) {
		writeJSON(w, http.StatusOK, obj{})
	}
}

// The size table: one row per quality of the side, MB a minute.

func (h *handler) sizeRows(w http.ResponseWriter, r *http.Request) ([]obj, bool) {
	l, err := h.currentSizes(r.Context())
	if err != nil {
		internalError(w, err)
		return nil, false
	}
	return l, true
}

// currentSizes is the size table as stored, or the untouched one (every row
// 0 and open) when this side was never sent one.
func (h *handler) currentSizes(ctx context.Context) ([]obj, error) {
	var l []obj
	found, err := readConfig(ctx, h.Store, h.side, "sizes", &l)
	if err != nil {
		return nil, err
	}
	if !found {
		for i, q := range sideQualities[h.side] {
			l = append(l, obj{"id": i + 1, "quality": obj{"id": q.ID, "name": q.Name}, "title": q.Name, "weight": i + 1,
				"minSize": 0, "maxSize": nil, "preferredSize": nil})
		}
	}
	return l, nil
}

func (h *handler) listSizes(w http.ResponseWriter, r *http.Request) {
	if l, ok := h.sizeRows(w, r); ok {
		writeJSON(w, http.StatusOK, l)
	}
}

func (h *handler) getSize(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	l, ok2 := h.sizeRows(w, r)
	if !ok || !ok2 {
		return
	}
	if i := slices.IndexFunc(l, func(o obj) bool { return sameID(o, id) }); i >= 0 {
		writeJSON(w, http.StatusOK, l[i])
		return
	}
	notFound(w)
}

// takeSizes copies the sent sizes and title onto the matching row, by id
// and then by quality name; -1 when no row matches.
func takeSizes(l []obj, in obj) int {
	q, _ := in["quality"].(obj)
	name := strOf(q["name"])
	i := slices.IndexFunc(l, func(o obj) bool { return in["id"] != nil && sameID(o, int64(num(in["id"]))) })
	if i < 0 && name != "" {
		i = slices.IndexFunc(l, func(o obj) bool { oq, _ := o["quality"].(obj); return strOf(oq["name"]) == name })
	}
	if i < 0 {
		return -1
	}
	for _, k := range []string{"minSize", "maxSize", "preferredSize", "title"} {
		if v, ok := in[k]; ok {
			l[i][k] = v
		}
	}
	return i
}

func (h *handler) putSizes(w http.ResponseWriter, r *http.Request) {
	var in []obj
	if !mayWriteRules(w, r) || !readJSONBody(w, r, &in) {
		return
	}
	l, ok := h.sizeRows(w, r)
	if !ok {
		return
	}
	for _, row := range in {
		takeSizes(l, row)
	}
	if h.saveAndFold(w, r, "sizes", l) {
		writeJSON(w, http.StatusAccepted, l)
	}
}

func (h *handler) putSize(w http.ResponseWriter, r *http.Request) {
	if !mayWriteRules(w, r) {
		return
	}
	id, ok := pathID(w, r)
	var in obj
	if !ok || !readJSONBody(w, r, &in) {
		return
	}
	l, ok := h.sizeRows(w, r)
	if !ok {
		return
	}
	in["id"] = id
	i := takeSizes(l, in)
	if i < 0 {
		notFound(w)
		return
	}
	if h.saveAndFold(w, r, "sizes", l) {
		writeJSON(w, http.StatusAccepted, l[i])
	}
}

// Media switches: the repack choice maps; the rest is kept as sent.

func defaultMedia() obj {
	return obj{"id": 1, "downloadPropersAndRepacks": "preferAndUpgrade", "enableMediaInfo": true, "copyUsingHardlinks": true,
		"deleteEmptyFolders": false, "importExtraFiles": false, "extraFileExtensions": "srt", "fileDate": "none", "recycleBin": "",
		"recycleBinCleanupDays": 7, "setPermissionsLinux": false, "skipFreeSpaceCheckWhenImporting": false,
		"minimumFreeSpaceWhenImporting": 100, "rescanAfterRefresh": "always"}
}

func (h *handler) getMedia(w http.ResponseWriter, r *http.Request) {
	m := defaultMedia()
	if _, err := readConfig(r.Context(), h.Store, h.side, "media", &m); err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

// getDownloadConfig answers the download handling settings, which HolyArrs
// has under other names. A finished download is imported unless hands-off
// mode is on. A failed one is replaced unless automatic downloads or the
// Sources part are off, also when a person picked it. Read only. The old
// apps keep these settings under id 1.
func (h *handler) getDownloadConfig(w http.ResponseWriter, r *http.Request) {
	if v := r.PathValue("id"); v != "" && v != "1" {
		notFound(w)
		return
	}
	db := h.Store.Read()
	again := sources.Setting(r.Context(), db, sources.SettingAutoDownloads) != "false" &&
		(h.Search == nil || h.Search.SourcesOn == nil || h.Search.SourcesOn())
	m := obj{"id": 1, "downloadClientWorkingFolders": "_UNPACK_|_FAILED_", "enableCompletedDownloadHandling": !parts.HandsOff(r.Context(), db),
		"autoRedownloadFailed": again, "autoRedownloadFailedFromInteractiveSearch": again}
	if h.side == "radarr" {
		m["checkForFinishedDownloadInterval"] = 1 // minutes; only Radarr has it
	}
	writeJSON(w, http.StatusOK, m)
}

func (h *handler) putMedia(w http.ResponseWriter, r *http.Request) {
	var in obj
	if !mayWriteRules(w, r) || !readJSONBody(w, r, &in) {
		return
	}
	in["id"] = 1
	if h.saveAndFold(w, r, "media", in) {
		writeJSON(w, http.StatusAccepted, in)
	}
}

// Naming. Colon handling is a word on Radarr and a number on Sonarr.

var colonWords = []string{"delete", "dash", "spaceDash", "spaceDashSpace", "smart"}

var colonOurs = []string{mediafiles.ColonRemove, mediafiles.ColonDash, mediafiles.ColonSpaceDash, mediafiles.ColonSpaceDashSpace, mediafiles.ColonSmart}

// multiOurs is our multi-episode style for each Sonarr number: extend,
// duplicate (none here), repeat, scene, range, prefixed range.
var multiOurs = []string{mediafiles.MultiShortRange, "", mediafiles.MultiEach, mediafiles.MultiEachDash, mediafiles.MultiShortRange, mediafiles.MultiRange}

func (h *handler) getNaming(w http.ResponseWriter, r *http.Request) {
	n, err := mediafiles.ReadNaming(r.Context(), h.Store.Read())
	if err != nil {
		internalError(w, err)
		return
	}
	m := obj{"id": 1, "replaceIllegalCharacters": true}
	if h.side == "radarr" {
		m["standardMovieFormat"], m["movieFolderFormat"] = n.FilePattern, n.FolderPattern
	} else {
		m["standardEpisodeFormat"], m["dailyEpisodeFormat"], m["animeEpisodeFormat"] = n.EpisodePattern, n.DailyPattern, n.AnimePattern
		m["seriesFolderFormat"], m["seasonFolderFormat"], m["specialsFolderFormat"] = n.ShowFolderPattern, n.SeasonFolderPattern, n.SpecialsFolder
		m["customColonReplacementFormat"] = ""
	}
	if _, err := readConfig(r.Context(), h.Store, h.side, "naming", &m); err != nil {
		internalError(w, err)
		return
	}
	// What HolyArrs uses wins over what was sent: the Sonarr side shows the
	// show rules, the Radarr side the movie rules.
	n = n.For(sidePart[h.side])
	m[map[string]string{"radarr": "renameMovies", "sonarr": "renameEpisodes"}[h.side]] = n.RenameOnImport
	m["replaceIllegalCharacters"] = n.Illegal == mediafiles.IllegalReplace
	if c := slices.Index(colonOurs, n.Colon); c >= 0 {
		if h.side == "radarr" {
			m["colonReplacementFormat"] = colonWords[c]
		} else if num(m["colonReplacementFormat"]) != 5 { // 5 is a custom text, kept as sent
			m["colonReplacementFormat"] = c
		}
	}
	if h.side == "sonarr" {
		if s := int(num(m["multiEpisodeStyle"])); s < 0 || s >= len(multiOurs) || multiOurs[s] != n.MultiEpisodeStyle {
			m["multiEpisodeStyle"] = map[string]int{mediafiles.MultiShortRange: 4, mediafiles.MultiRange: 5,
				mediafiles.MultiEach: 2, mediafiles.MultiEachDash: 3}[n.MultiEpisodeStyle]
		}
	}
	writeJSON(w, http.StatusOK, m)
}

// sidePart is the HolyArrs part whose naming rules each old-app side uses.
var sidePart = map[string]string{"sonarr": mediafiles.PartShows, "radarr": mediafiles.PartMovies}

func (h *handler) putNaming(w http.ResponseWriter, r *http.Request) {
	var in obj
	if !mayWriteRules(w, r) || !readJSONBody(w, r, &in) {
		return
	}
	in["id"] = 1
	ctx := r.Context()
	n, err := mediafiles.ReadNaming(ctx, h.Store.Read())
	if err != nil {
		internalError(w, err)
		return
	}
	// Each side changes only its own part's rules.
	rename, colon, illegal := &n.RenameOnImport, &n.Colon, &n.Illegal
	if h.side == "sonarr" {
		rename, colon, illegal = &n.ShowRenameOnImport, &n.ShowColon, &n.ShowIllegal
	}
	if v, ok := in[map[string]string{"radarr": "renameMovies", "sonarr": "renameEpisodes"}[h.side]].(bool); ok {
		*rename = v
	}
	if v, ok := in["replaceIllegalCharacters"].(bool); ok {
		*illegal = map[bool]string{true: mediafiles.IllegalReplace, false: mediafiles.IllegalRemove}[v]
	}
	switch c := in["colonReplacementFormat"].(type) {
	case string:
		if i := slices.Index(colonWords, c); i >= 0 {
			*colon = colonOurs[i]
		}
	case float64:
		if i := int(c); i >= 0 && i < len(colonOurs) {
			*colon = colonOurs[i]
		}
	}
	if s, ok := in["multiEpisodeStyle"].(float64); ok && h.side == "sonarr" && s >= 0 && int(s) < len(multiOurs) && multiOurs[int(s)] != "" {
		n.MultiEpisodeStyle = multiOurs[int(s)]
	}
	if err := library.SaveNamingAndRepoint(ctx, h.Store, n, actor(r)); err != nil {
		internalError(w, err)
		return
	}
	if err := saveConfig(ctx, h.Store, h.side, "naming", in, actor(r)); err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, in)
}
