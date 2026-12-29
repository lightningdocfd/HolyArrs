package downloads

import "context"

// TorrentReader reads what the Files, Peers and Trackers tabs show. It is kept
// apart from the controls, so an engine that cannot change a torrent, or choose
// its files, can still show them.
type TorrentReader interface {
	TorrentFiles(ctx context.Context, id string) ([]TorrentFile, error)
	Peers(ctx context.Context, id string) ([]Peer, error)
	Trackers(ctx context.Context, id string) ([]Tracker, error)
}

func asReader(e Engine, f func(TorrentReader) error) error {
	t, ok := e.(TorrentReader)
	if !ok {
		return ErrNotSupported
	}
	return f(t)
}
