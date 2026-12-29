package startup

import (
	"sync"
)

// The held-back features, by switch name.
const (
	UnpackSpace       = "unpack_space"       // Reserve space through unpacking and import
	AIApps            = "ai_apps"            // AI connector (MCP) and AI keys
	RowTitleStats     = "row_title_stats"    // Explore row titles statistics (owner table)
	GoBack            = "go_back"            // Go back to the previous version steps
	ProcessFiles      = "process_files"      // A plugin changes new files after import
	PluginLists       = "plugin_lists"       // Outside lists read by a plugin
	DownloaderPlugins = "downloader_plugins" // A plugin serves a built-in Downloader kind
	IRCAnnounce       = "irc_announce"       // Sources that read release announcements from IRC channels
)

// Register adds the held-back feature names to the registry. The program
// wiring calls it once; calling it again does nothing.
func RegisterHeldFeatures() {
	registerOnce.Do(func() {
		for _, n := range []string{AIApps, RowTitleStats, GoBack, ProcessFiles, PluginLists, UnpackSpace, DownloaderPlugins, IRCAnnounce} {
			RegisterFeature(n)
		}
	})
}

var registerOnce sync.Once
