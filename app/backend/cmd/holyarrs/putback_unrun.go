package main

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/HolyArrs/holyarrs/app/backend/internal/backups"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/updates"
)

// putBackUnrun puts the data from before an update back by itself when the
// newer version changed it but never got to work on it, so nothing is lost.
// The data it replaces stays in backups. The caller holds the config folder's
// lock; hold says slow work begins and returns how to end it.
func putBackUnrun(dir string, refused error, hold func() (release func())) bool {
	var nd *database.NewerDataError
	if !errors.As(refused, &nd) {
		return false
	}
	defer hold()()
	bm, err := backups.OpenHeld(dir, version)
	if err != nil {
		log.Printf("holyarrs: cannot look for a pre-update backup: %v", err)
		return false
	}
	b, err := bm.NewestPreUpdate()
	if err != nil || !bm.HoldsAll(b) {
		return false
	}
	log.Printf("holyarrs: a newer version changed the data but never got to work on it, so the data from before that update goes back (%s)", b.Name)
	err = bm.StageFor(b.Name, func(staged string) error {
		_, err := readable(staged, dir)
		return err
	})
	if err == nil {
		_, err = backups.ApplyStaged(dir)
	}
	if err != nil {
		log.Printf("holyarrs: the data from before the update could not be put back: %v", err)
		return false
	}
	return true
}

// waitForPerson keeps the page of a version older than its data open.
func waitForPerson(refused error) {
	var nd *database.NewerDataError
	if errors.As(refused, &nd) {
		waitIsNoFailedStart()
	}
}

// waitIsNoFailedStart stops the check of a downloaded version's start while a
// page waits for something outside the app: that is no failed start, however
// the wait ends.
func waitIsNoFailedStart() {
	if updateRun != nil {
		updateRun.Hold()
		updateRun.CleanStop()
	}
}

// readable checks, read-only, that this build reads both databases, each
// taken from the first of dirs that has it. One that is nowhere passes.
func readable(dirs ...string) (tooNew bool, err error) {
	mainV, eventsV := database.SchemaVersions()
	for _, x := range []struct {
		name string
		know int
	}{{database.MainFile, mainV}, {database.EventsFile, eventsV}} {
		for _, dir := range dirs {
			p := filepath.Join(dir, x.name)
			if _, err := os.Stat(p); err != nil {
				continue
			}
			db, err := sql.Open("sqlite", database.FileURI(p)+"?mode=ro")
			if err != nil {
				return false, fmt.Errorf("%s: %w", x.name, err)
			}
			have, err := database.SchemaVersion(db)
			db.Close()
			if err != nil {
				return false, fmt.Errorf("%s: %w", x.name, err)
			}
			if have > x.know {
				return true, errors.New(updates.TooNewLine(x.name, have, x.know))
			}
			break
		}
	}
	return false, nil
}
