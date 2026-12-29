package downloads

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// refusal returns the Downloader's words when err means it will never do the
// removal as asked: it does not offer it, or turned the request down as
// invalid. Asking the same again cannot help then. It is "" for any other
// failure, which is worth another try later.
func refusal(err error) string {
	var status adapterHTTPError
	if errors.Is(err, ErrNotSupported) || errors.As(err, &status) && (status.status == 400 || status.status == 405 || status.status == 501) {
		return firstLine(err.Error())
	}
	return ""
}

// removalRefused records a removal the Downloader refused outright (see
// refusal): no more timed tries, and History says once what the person can
// do. It returns that line.
func (m *Manager) removalRefused(ctx context.Context, d *domain.Download, dr domain.Downloader, why string, deleteFiles bool) string {
	m.removalLater(ctx, d.ID, why)
	summary := fmt.Sprintf("%s refused to remove the download: %s. HolyArrs stops asking: remove it again keeping its files, or cancel the removal", dr.Name, why)
	m.eventWith(ctx, d, "download_not_removed", summary, map[string]any{"removal_refused": true, "delete_files": deleteFiles})
	return summary
}

// retryRemovals repeats client removals that failed earlier, once each one's
// wait is over. A missing client row or a download the client no longer has
// ends the retry.
func (m *Manager) retryRemovals(ctx context.Context) {
	for _, p := range m.dueRemovals(ctx) {
		if ctx.Err() != nil {
			return
		}
		m.retryRemoval(ctx, p, false)
	}
}

// retryRemoval asks the Downloader again for one removal. A failure on a
// person's own try goes in History; on the timed tries only a refusal does,
// once. It returns the failure in words, or "".
func (m *Manager) retryRemoval(ctx context.Context, p pendingRemoval, byPerson bool) string {
	var d domain.Download
	if err := database.Get(ctx, m.Store.Read(), "downloads", p.id, &d); err != nil {
		return ""
	}
	var dr domain.Downloader
	if err := database.Get(ctx, m.Store.Read(), "downloaders", p.downloader, &dr); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			m.removalDone(ctx, p.id)
		}
		return ""
	}
	notAnswering := dr.Name + " is not answering right now; HolyArrs tries again on the next sync"
	e, left, err := m.engineToRemove(ctx, dr, &d)
	if err != nil {
		m.removalLater(ctx, p.id, "")
		return notAnswering
	}
	if left != "" {
		m.removalDone(ctx, p.id)
		return left
	}
	deleteFiles, kept := p.pending != 0, ""
	if p.pending == removalCheckLater {
		var ok bool
		if kept, ok = m.laterKeepWhy(ctx, e, dr, p.external); !ok {
			m.removalLater(ctx, p.id, "")
			return notAnswering
		}
		deleteFiles = kept == ""
	} else if deleteFiles {
		// A twin may have come since the removal was asked.
		if kept = m.sharedKeep(ctx, e, dr, []string{p.external})[p.external]; kept != "" {
			deleteFiles = false
		}
	}
	// A refusal (a read only Downloader) also ends once the Downloader no
	// longer has the job, removed there by hand.
	err = e.Remove(ctx, p.external, deleteFiles)
	byHand := err != nil && !errors.Is(err, ErrNotFound) && goneFromClient(ctx, e, dr, p.external)
	if err != nil && !errors.Is(err, ErrNotFound) && !byHand {
		if why := refusal(err); why != "" {
			return m.removalRefused(ctx, &d, dr, why, deleteFiles)
		}
		m.removalLater(ctx, p.id, "")
		said := fmt.Sprintf("Could not remove the download from %s: %v; HolyArrs tries again on the next sync", dr.Name, firstLine(err.Error()))
		if byPerson {
			m.event(ctx, &d, "download_not_removed", said)
		}
		return said
	}
	m.removalDone(ctx, p.id)
	said, extra := "Removed from "+dr.Name+" on a later try", map[string]any{"delete_files": deleteFiles, "retried": true}
	if byHand {
		said, extra = "No longer in "+dr.Name+"; it was removed there", map[string]any{"retried": true}
	} else if kept != "" {
		said += "; its files were kept: " + kept
		extra["kept"] = kept
	}
	m.eventWith(ctx, &d, "download_removed", said, extra)
	return ""
}

// ErrNoRemoval means the download has no removal from its Downloader waiting.
var ErrNoRemoval = errors.New("this download is not waiting to be removed from its Downloader")

// RetryRemoval asks the Downloader at once for a removal still waiting, with
// or without the files as the person now chose. It returns the failure in
// words, or "".
func (m *Manager) RetryRemoval(ctx context.Context, id int64, deleteFiles bool) (string, error) {
	p, ok := m.waitingRemoval(ctx, id)
	if !ok || !m.removalAsked(ctx, id, deleteFiles) {
		return "", ErrNoRemoval
	}
	p.pending = 0
	if deleteFiles {
		p.pending = 1
	}
	return m.retryRemoval(ctx, p, true), nil
}

// CancelRemoval drops a removal still waiting: the download stays in its
// Downloader, which shows it as its own again.
func (m *Manager) CancelRemoval(ctx context.Context, id int64) error {
	p, ok := m.waitingRemoval(ctx, id)
	if !ok {
		return ErrNoRemoval
	}
	m.removalDone(ctx, id)
	var d domain.Download
	var dr domain.Downloader
	if database.Get(ctx, m.Store.Read(), "downloads", id, &d) == nil && database.Get(ctx, m.Store.Read(), "downloaders", p.downloader, &dr) == nil {
		m.event(ctx, &d, "download_changed", "Removal cancelled; the download stays in "+dr.Name)
	}
	return nil
}
