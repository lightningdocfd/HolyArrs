package plugins

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
)

// Start enables id and starts it after the start checks.
func (e *Engine) Start(ctx context.Context, id string) error {
	if err := e.init(); err != nil {
		return err
	}
	if e.Runner == nil {
		return ErrNotLinux
	}
	e.opMu.Lock()
	defer e.opMu.Unlock()
	if err := e.store.SetEnabled(id, true, ""); err != nil {
		return err
	}
	return e.start(id)
}

// start runs id with the cached lists. The process lives with the app, not
// with the request that started it. A failed start disables the plugin with
// the reason.
func (e *Engine) start(id string) error {
	if outbound.Offline() {
		return ErrOfflineNotStarted // stays enabled: it starts once offline mode is off
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if _, ok := e.procs[id]; ok {
		return nil
	}
	var in StartInput
	if st, _ := e.store.Load(); st == nil || st.Plugins[id] == nil || !st.Plugins[id].Dev {
		var err error
		if in, err = e.startInput(); err != nil {
			_ = e.store.SetEnabled(id, false, err.Error())
			return err
		}
	}
	e.backfillKey(id, in.PublicKey)
	var env []string
	if e.Env != nil {
		env = e.Env(id)
	}
	env = append(env, e.tokenEnv(id, env)...)
	env = append(env, e.settingsEnv(id)...)
	acc, err := e.startAccess(id, env)
	if err != nil {
		e.revoke(id)
		_ = e.store.SetEnabled(id, false, err.Error())
		return err
	}
	fd, after, err := e.prepareFeed(id, &acc)
	if err != nil {
		for _, f := range acc.Folders {
			f.File.Close()
		}
		if acc.Proxy != nil {
			acc.Proxy.Close()
		}
		return err
	}
	p, err := e.store.Start(context.Background(), e.Runner, id, in, nil, env, acc)
	for _, f := range acc.Folders {
		f.File.Close() // the plugin has its own copy
	}
	if err != nil {
		e.abandonFeed(fd, acc)
		if acc.Proxy != nil {
			acc.Proxy.Close()
		}
		e.revoke(id)
		_ = e.store.SetEnabled(id, false, err.Error())
		return err
	}
	if acc.Proxy != nil && e.NoNetLock {
		log.Printf("plugins: %s started WITHOUT the network lock (%s): the owner allowed it on the Plugins page; UDP and raw sockets stay blocked", id, e.NetLockReason)
	}
	if e.NoFileLock {
		log.Printf("plugins: %s started WITHOUT the file lock (%s): the owner allowed it on the Plugins page", id, e.FileLockReason)
	}
	e.procs[id] = p
	e.attachFeed(id, fd, after)
	go func() {
		werr := p.Wait()
		e.dropFeed(id, fd)
		if acc.Proxy != nil {
			acc.Proxy.Close()
		}
		e.mu.Lock()
		own := e.procs[id] == p // still listed: it ended on its own, not by Stop
		if own {
			delete(e.procs, id)
			e.revoke(id)
		}
		e.mu.Unlock()
		if own {
			e.exited(id, werr)
		}
	}()
	return nil
}

// exited records a plugin that ended on its own: it is logged and turned
// off with the reason, so the page shows why and offers Start. It is not
// restarted, so a crashing plugin never loops.
func (e *Engine) exited(id string, err error) {
	why := "stopped on its own"
	if err != nil {
		why += " (" + err.Error() + ")"
	}
	log.Printf("plugins: %s %s", id, why)
	e.opMu.Lock()
	defer e.opMu.Unlock()
	e.mu.Lock()
	_, again := e.procs[id] // started again meanwhile
	e.mu.Unlock()
	if !again {
		_ = e.store.SetEnabled(id, false, why)
	}
}

// Stop ends id and keeps it disabled until started again.
func (e *Engine) Stop(id string) error {
	if err := e.init(); err != nil {
		return err
	}
	e.opMu.Lock()
	defer e.opMu.Unlock()
	if err := e.stopProc(id); err != nil {
		return err
	}
	return e.store.SetEnabled(id, false, stoppedByOwner)
}

// Remove stops id and deletes it with its settings and data.
func (e *Engine) Remove(id string) error {
	if err := e.init(); err != nil {
		return err
	}
	e.opMu.Lock()
	defer e.opMu.Unlock()
	if _, err := e.installed(id); err != nil {
		return err
	}
	// Stop before Remove takes the store lock: start holds e.mu then the
	// store lock, so the other order could deadlock.
	if err := e.stopProc(id); err != nil {
		return fmt.Errorf("stopping plugin: %w", err)
	}
	if err := e.store.Remove(id, RemoveDelete); err != nil {
		return err
	}
	e.dropSaved(id)
	if e.Removed != nil {
		e.Removed(id)
	}
	return nil
}

// dropKept wipes plugins an earlier build removed but kept the data of, so
// they show as not installed and can be installed again.
func (e *Engine) dropKept() {
	st, err := e.store.Load()
	if err != nil {
		return
	}
	for id, p := range st.Plugins {
		if p.Enabled || p.DisabledReason != keptReason {
			continue
		}
		if err := e.store.Remove(id, RemoveDelete); err != nil {
			log.Printf("plugins: clearing removed %s: %v", id, err)
			continue
		}
		os.Remove(filepath.Join(e.Dir, manifestDir, id+".json"))
	}
}

// StartEnabled starts every enabled plugin at app start. A plugin that
// fails its start checks is disabled by them and logged. One that is off only
// because its folder was missing is started by Run (see watchFolders).
func (e *Engine) StartEnabled() {
	if e.AutoUpdatesOn() {
		e.prefetchStats() // the Plugins page shows the numbers on its first view
	}
	if _, err := os.Stat(e.Dir); errors.Is(err, os.ErrNotExist) {
		return // nothing installed yet
	}
	if err := e.init(); err != nil {
		log.Printf("plugins: %v", err)
		return
	}
	if outbound.Offline() {
		// Nothing starts and the lists can't be checked: leave every plugin
		// as it is, so all start again once offline mode is off.
		log.Printf("plugins: %v", ErrOfflineNotStarted)
		return
	}
	cacheOK := e.cacheOK()
	st, err := e.store.Load()
	if err != nil {
		log.Printf("plugins: %v", err)
		return
	}
	for id, p := range st.Plugins {
		if !p.Enabled {
			continue
		}
		if e.Runner == nil {
			log.Printf("plugins: %s not started: %v", id, ErrNotLinux)
			continue
		}
		if err := e.start(id); errors.Is(err, ErrOfflineNotStarted) {
			log.Printf("plugins: %s %v", id, err)
		} else if err != nil {
			log.Printf("plugins: %s not started, disabled: %v", id, err)
		}
	}
	if cacheOK {
		e.startAfterCheck() // ones an earlier build left off for the cached lists
	}
}
