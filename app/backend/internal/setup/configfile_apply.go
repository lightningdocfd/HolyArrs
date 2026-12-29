package setup

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
)

// ConfigResult counts what applying a setup file did.
type ConfigResult struct {
	Added, Changed, Unchanged, Failed int
	// FailedSources are the places in the file of the Sources in Failed.
	FailedSources []int
}

// applier sends the file to the app's own API, so each value passes the same
// checks as one typed on a page.
type applier struct {
	file *ConfigFile
	api  http.Handler
	mem  Memory
	res  ConfigResult
}

// Memory keeps, per entry with a secret, a fingerprint of what the file last
// sent. A saved secret can't be read back, so this is how a start tells that
// nothing changed. Keep it sealed: a fingerprint of a short password can be
// guessed offline.
type Memory interface {
	Fingerprint(ctx context.Context, key string) string
	SetFingerprint(ctx context.Context, key, value string)
}

// Apply adds what the file has and HolyArrs lacks, and changes what differs.
// It never removes anything. A part that fails is logged and the rest still
// apply. api must serve the app's routes with the owner on ctx.
func (c *ConfigFile) Apply(ctx context.Context, api http.Handler, mem Memory) ConfigResult {
	a := &applier{file: c, api: api, mem: mem}
	for _, s := range settingsList {
		// Asks and title defaults point at folders and Pick rules.
		if s.name == "metadata" {
			a.setting(ctx, s)
		}
	}
	for _, s := range sections {
		if s.name != "outside_lists" {
			a.section(ctx, s)
		}
	}
	for _, s := range settingsList {
		if s.name != "metadata" {
			a.setting(ctx, s)
		}
	}
	for _, s := range sections {
		if s.name == "outside_lists" {
			a.section(ctx, s)
		}
	}
	return a.res
}

// SourceSite is the id of the site the file's nth Source is on, or "".
func (c *ConfigFile) SourceSite(n int) string {
	id, _ := c.lists["sources"][n]["site"].(string)
	return id
}

// SourceCount is how many Sources the file has.
func (c *ConfigFile) SourceCount() int { return len(c.lists["sources"]) }

// AddSources adds the file's Sources at these places. HolyArrs already runs,
// so one of that name somebody made meanwhile is left as it is.
func (c *ConfigFile) AddSources(ctx context.Context, api http.Handler, mem Memory, places []int) ConfigResult {
	a := &applier{file: c, api: api, mem: mem}
	for _, s := range sections {
		if s.name != "sources" {
			continue
		}
		for _, n := range places {
			item := c.lists[s.name][n]
			name, _ := item[s.match].(string)
			if cur, err := a.find(ctx, s.path, s.list, s.match, name); err == nil && cur != nil {
				a.res.Unchanged++
				continue
			}
			a.entry(ctx, s, n)
		}
	}
	return a.res
}

func (a *applier) fail(what string, err error) {
	a.res.Failed++
	log.Printf("config file: %s: %s", a.file.Redact(what), a.file.Redact(err.Error()))
}

func (a *applier) setting(ctx context.Context, s setting) {
	body, ok := a.file.settings[s.name]
	if !ok {
		return
	}
	what := "settings." + s.name
	resolved, err := a.resolve(ctx, body)
	if err != nil {
		a.fail(what, err)
		return
	}
	send := resolved.(map[string]any)
	var cur map[string]any
	read := a.call(ctx, http.MethodGet, s.readAddress(), nil, &cur) == nil
	if s.whole {
		if !read {
			a.fail(what, errors.New("the saved values could not be read"))
			return
		}
		merged := kept(cur, nil)
		for k, v := range send {
			merged[k] = v
		}
		send = merged
	}
	key, sum := "settings/"+s.name, fingerprint(send)
	if read && (covers(cur, jsonCopy(send)) || a.mem != nil && a.mem.Fingerprint(ctx, key) == sum+":"+fingerprint(cur)) {
		return
	}
	if err := a.call(ctx, http.MethodPut, s.address(), send, nil); err != nil {
		a.fail(what, err)
		return
	}
	var after map[string]any
	if a.mem != nil && read && a.call(ctx, http.MethodGet, s.readAddress(), nil, &after) == nil {
		a.mem.SetFingerprint(ctx, key, sum+":"+fingerprint(after))
	}
	log.Printf("config file: %s saved", what)
}

func (a *applier) section(ctx context.Context, s section) {
	for n := range a.file.lists[s.name] {
		a.entry(ctx, s, n)
	}
}

func (a *applier) entry(ctx context.Context, s section, n int) {
	item := a.file.lists[s.name][n]
	what := fmt.Sprintf("%s %q", s.name, item[s.match])
	if err := a.item(ctx, s, what, item, a.file.secretItems[itemKey(s.name, n)]); err != nil {
		a.fail(what, err)
		if s.name == "sources" {
			a.res.FailedSources = append(a.res.FailedSources, n)
		}
	}
}

// item adds one entry, or changes the one with the same match value.
func (a *applier) item(ctx context.Context, s section, what string, item map[string]any, hasSecret bool) error {
	resolved, err := a.resolve(ctx, item)
	if err != nil {
		return err
	}
	want := resolved.(map[string]any)
	name := want[s.match].(string)
	shape := s.in
	if s.edit != nil {
		shape = s.edit
	}
	fields := jsonKeys(shape)
	// What the file sent, and the entry as it read right after: when both
	// still hold, nobody changed it since, even where HolyArrs stores a value
	// in its own way or keeps a secret it never gives back.
	memKey, sum := s.name+"/"+name, fingerprint(want)
	seen := func(cur map[string]any) string { return idText(cur) + ":" + sum + ":" + fingerprint(kept(cur, fields)) }
	remember := func() {
		if a.mem == nil {
			return
		}
		if cur, err := a.find(ctx, s.path, s.list, s.match, name); err == nil && cur != nil {
			a.mem.SetFingerprint(ctx, memKey, seen(cur))
		}
	}
	cur, err := a.find(ctx, s.path, s.list, s.match, name)
	if err != nil {
		return err
	}
	if cur == nil {
		if err := a.call(ctx, http.MethodPost, s.path, want, nil); err != nil {
			return err
		}
		remember()
		a.res.Added++
		log.Printf("config file: added %s", a.file.Redact(what))
		return nil
	}
	have := kept(cur, fields)
	send := map[string]any{}
	// A change that takes only some fields keeps the others by itself.
	if s.edit == nil {
		for k, v := range have {
			send[k] = v
		}
	}
	covered := !hasSecret
	for k, v := range want {
		if !fields[k] {
			continue // set when added only, such as a folder's path
		}
		send[k] = v
		if !contains(have[k], v) {
			covered = false
		}
	}
	if covered || a.mem != nil && a.mem.Fingerprint(ctx, memKey) == seen(cur) {
		a.res.Unchanged++
		return nil
	}
	if err := a.call(ctx, http.MethodPut, s.path+"/"+idText(cur), send, nil); err != nil {
		return err
	}
	remember()
	a.res.Changed++
	log.Printf("config file: saved %s", a.file.Redact(what))
	return nil
}

// find returns the listed item whose match field is value, or nil.
func (a *applier) find(ctx context.Context, path, list, match, value string) (map[string]any, error) {
	var out map[string]any
	if err := a.call(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	items, _ := out[list].([]any)
	for _, v := range items {
		if m, ok := v.(map[string]any); ok && same(match, m[match], value) {
			return m, nil
		}
	}
	return nil, nil
}

// same compares a match value; folder paths are saved cleaned, so
// "/movies/" is "/movies".
func same(match string, saved any, value string) bool {
	s, ok := saved.(string)
	if match == "path" {
		return ok && filepath.Clean(s) == filepath.Clean(value)
	}
	return ok && s == value
}

// resolve puts the ids of folders and Pick rules where the file names them.
func (a *applier) resolve(ctx context.Context, v any) (any, error) {
	switch x := v.(type) {
	case map[string]any:
		if len(x) == 1 {
			if path, ok := x[refFolder].(string); ok {
				return a.idOf(ctx, "/api/v1/library-folders", "library_folders", "path", path, "Library folder")
			}
			if name, ok := x[refPickRules].(string); ok {
				return a.idOf(ctx, "/api/v1/pick-rules", "pick_rules", "name", name, "Pick rules")
			}
		}
		out := map[string]any{}
		for k, v := range x {
			r, err := a.resolve(ctx, v)
			if err != nil {
				return nil, err
			}
			out[k] = r
		}
		return out, nil
	case []any:
		out := make([]any, len(x))
		for i, v := range x {
			r, err := a.resolve(ctx, v)
			if err != nil {
				return nil, err
			}
			out[i] = r
		}
		return out, nil
	}
	return v, nil
}

func (a *applier) idOf(ctx context.Context, path, list, match, value, noun string) (any, error) {
	m, err := a.find(ctx, path, list, match, value)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, fmt.Errorf("there is no %s with the %s %q", noun, match, value)
	}
	return json.Number(idText(m)), nil
}

// idText is a listed item's id; some lists call it ID.
func idText(m map[string]any) string {
	id, ok := m["id"].(float64)
	if !ok {
		id, _ = m["ID"].(float64)
	}
	return strconv.FormatInt(int64(id), 10)
}

// call sends one request to the app and reads its JSON answer into out.
func (a *applier) call(ctx context.Context, method, path string, body, out any) error {
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			return errors.New("the values cannot be sent")
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://config-file"+path, &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	a.api.ServeHTTP(w, req)
	if w.Code >= 300 {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &e)
		if e.Error == "" {
			e.Error = strings.TrimSpace(w.Body.String())
		}
		return fmt.Errorf("refused (%d): %s", w.Code, e.Error)
	}
	if out != nil {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			return fmt.Errorf("unreadable answer from %s", path)
		}
	}
	return nil
}

// fingerprint sums an entry as the file sends it.
func fingerprint(v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// kept is the part of a saved item that can be sent back: the fields a save
// takes (all when fields is nil), without empty ones and hidden secrets.
func kept(cur map[string]any, fields map[string]bool) map[string]any {
	out := map[string]any{}
	for k, v := range cur {
		if v == nil || v == secrets.Masked || fields != nil && !fields[k] {
			continue
		}
		out[k] = v
	}
	return out
}

// jsonKeys lists the JSON names of a struct's fields.
func jsonKeys(shape any) map[string]bool {
	out := map[string]bool{}
	for _, f := range reflect.VisibleFields(reflect.TypeOf(shape)) {
		if name, _, _ := strings.Cut(f.Tag.Get("json"), ","); name != "" && name != "-" {
			out[name] = true
		}
	}
	return out
}

// contains reports whether have already says everything want does.
func contains(have, want any) bool { return covers(have, jsonCopy(want)) }

// jsonCopy is v as JSON reads it back, so numbers compare as the answers'.
func jsonCopy(v any) any {
	b, _ := json.Marshal(v)
	var out any
	_ = json.Unmarshal(b, &out)
	return out
}

func covers(have, want any) bool {
	if w, ok := want.(map[string]any); ok {
		h, ok := have.(map[string]any)
		if !ok {
			return false
		}
		for k, v := range w {
			if !covers(h[k], v) {
				return false
			}
		}
		return true
	}
	return reflect.DeepEqual(have, want)
}
