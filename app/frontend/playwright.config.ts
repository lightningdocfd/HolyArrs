import { defineConfig, devices } from '@playwright/test';

const port = process.env.HOLYARRS_E2E_PORT ?? '18741';
// The first-run test, run alone as the setup project.
const firstRun = /first run makes the owner, adds the key and folder, then returns Home/;

// The tests drive a real HolyArrs (built from this repo, fresh config) that
// serves the built app from app/frontend/dist; run `npm run build` first.
export default defineConfig({
	testDir: '../tests',
	fullyParallel: false,
	workers: 1,
	retries: 0,
	reporter: [['list']],
	use: {
		baseURL: `http://127.0.0.1:${port}`,
		trace: 'retain-on-failure'
	},
	webServer: [
		{
			command: 'node ../tests/setups/server.mjs',
			url: `http://127.0.0.1:${port}/readyz`,
			reuseExistingServer: false,
			timeout: 180_000,
			stdout: 'ignore',
			stderr: 'pipe'
		},
		// The same app under /holyarrs behind a small reverse proxy (3.5.10).
		{
			command: 'node ../tests/setups/urlbase-server.mjs',
			url: `http://127.0.0.1:${process.env.HOLYARRS_E2E_BASE_PROXY_PORT ?? '18735'}/holyarrs/readyz`,
			reuseExistingServer: false,
			timeout: 180_000,
			stdout: 'ignore',
			stderr: 'pipe'
		}
	],
	projects: [
		// setup is the first app.spec test alone (first run: the owner, the parts, the Movies folder); every project builds on it.
		{ name: 'setup', testMatch: '**/whole-app/app.spec.ts', grep: firstRun, use: { ...devices['Desktop Chrome'] } },
		{ name: 'pluginnetworks', testMatch: '**/downloads/plugin-networks.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		{ name: 'desktop', testMatch: '**/whole-app/app.spec.ts', grepInvert: firstRun, use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// A Library title opens from its stored record while the metadata server is down.
		{ name: 'metadatadown', testMatch: '**/discover/title-metadata-down.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// Controls stay where they are when one is pressed, and phone pages do not jump as they load.
		{ name: 'steadylayout', testMatch: '**/whole-app/steady-layout.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		{ name: 'musicplaceholder', testMatch: '**/music/music-placeholder.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		{ name: 'phone', testMatch: '**/whole-app/phone.spec.ts', use: { ...devices['Pixel 7'] }, dependencies: ['desktop'] },
		{ name: 'accounts', testMatch: '**/accounts/accounts.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// Themes: pick, no flash on reload, the account's pick on another browser, owner against member.
		{ name: 'themes', testMatch: '**/accounts/themes.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		{ name: 'plexwatchlist', testMatch: '**/mediaservers/plex-watchlist.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		{ name: 'plexplayback', testMatch: '**/mediaservers/plex-playback.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// Open in Jellyfin: a Library movie the fake Jellyfin has gets a button to its details page at the browser address; a phone.
		{ name: 'openin', testMatch: '**/mediaservers/open-in.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		{ name: 'serverquality', testMatch: '**/mediaservers/server-quality.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		{ name: 'a11y', testMatch: 'a11y.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		{ name: 'movies', testMatch: '**/movies/movies.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// Explore owned marks: a movie with its file reads In your library by genre and on the main page, desktop and phone.
		{ name: 'ownedmarks', testMatch: '**/discover/explore-owned-marks.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// Explore's streaming row: picking a service leaves the chips scrolled where they were, at phone width.
		{ name: 'servicechips', testMatch: '**/discover/service-chips.spec.ts', use: { ...devices['Pixel 7'] }, dependencies: ['setup'] },
		// Calendar with nothing from today on: Today goes to the end of the list, desktop and phone.
		{ name: 'calendartoday', testMatch: '**/discover/calendar-today.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		{ name: 'lists', testMatch: '**/requests/lists.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// The Requests page at phone width: a member asks, the owner approves from a phone.
		{ name: 'requests', testMatch: ['**/requests/asking.spec.ts', '**/requests/decisions.spec.ts'], use: { ...devices['Pixel 7'] }, dependencies: ['setup'] },
		// A long Downloads list with rows of different heights stays usable; desktop and phone.
		{ name: 'longlist', testMatch: '**/downloads/long-list.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// Sources: add, test, a wrong key, pause, the health page, an rss feed.
		{ name: 'sources', testMatch: '**/sources/sources.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// IRC announce: a network, channel and rule added against a fake IRC network, joined, an announce read, Restart, the held-back page, a phone and accessibility.
		{ name: 'irc', testMatch: '**/sources/irc.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// Search: Choose a release, Held and Turned down, Home, Settings > Search.
		{ name: 'search', testMatch: '**/downloads/search.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['movies', 'downloads'] },
		{ name: 'ai', testMatch: '**/ai/ai.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// Reported problems: a member reports a problem from a phone, the owner marks it fixed with a reply, the member sees it fixed.
		{ name: 'reports', testMatch: '**/requests/reports.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// Downloaders: SABnzbd and qBittorrent fakes, the settings, Mark failed on a movie, phone width and accessibility.
		{ name: 'downloaders', testMatch: '**/downloads/downloaders.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['sources'] },
		// Downloads screen and Needs a decision: live progress, Remove with its choices, the badge, phone width and accessibility.
		{ name: 'downloads', testMatch: '**/downloads/downloads.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['downloaders'] },
		// Organise: import an existing library, rename, delete, naming settings; phone width, accessibility, members see none of it.
		// Watched by anyone: the owner's Library filter.
		{ name: 'librarysort', testMatch: '**/mediafiles/library-sort.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		{ name: 'watchedanyone', testMatch: '**/mediafiles/watched-anyone.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// #2853: the progress of a long import stays on screen, and its end opens at the results; desktop and phone.
		{ name: 'importprogress', testMatch: '**/mediafiles/import-progress.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// Clean-up rules: a rule previewed right after saving can be turned on.
		{ name: 'cleanuppreview', testMatch: '**/mediafiles/cleanup-preview.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		{ name: 'organise', testMatch: '**/mediafiles/organise.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// Change match: a wrong movie, show and artist become the right one with their files.
		{ name: 'changematch', testMatch: '**/mediafiles/change-match.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		{ name: 'folderextras', testMatch: '**/mediafiles/folder-extras.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// A plugin changes new files after import: the folder's default audio settings.
		{ name: 'folderprocess', testMatch: '**/mediafiles/folder-process.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		{ name: 'folderrestyle', testMatch: '**/mediafiles/folder-restyle.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// Settings > Folders: the Add a folder sheet, centred on a desktop and a phone, and the folder cards.
		{ name: 'folderadd', testMatch: '**/mediafiles/folder-add-sheet.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// #1733: the storage group editor's folder tabs, per-kind order and a drag across its edge.
		{ name: 'storagetabs', testMatch: '**/mediafiles/storage-groups-editor.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// History, health, the calendar and its phone feed, webhook Alerts and media servers; phone width and accessibility.
		{ name: 'history', testMatch: '**/downloads/history.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['organise'] },
		// History's weekly failed strip groups faked Events: a file smaller than its name said apart from other rejections.
		{ name: 'historyfailed', testMatch: '**/downloads/history-failed.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// Shows: a show folder, add a show, seasons and episodes on and off, shows in the Library, a member asks for seasons from a phone and the owner approves from a phone.
		{ name: 'shows', testMatch: '**/shows/shows.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['movies'] },
		// Show search: Choose a release for a season (one pack fills both episodes), an episode turned down and searched again, Home and the Turned down list name the episode, a phone.
		{ name: 'showsearch', testMatch: '**/shows/show-search.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['shows', 'downloaders'] },
		// Show downloads: the Downloads screen names the episodes a download covers, an episode imports, a stuck pack waits on Needs a decision as one card and is settled with one choice, a phone, the episode naming settings.
		{ name: 'showdownloads', testMatch: '**/shows/show-downloads.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['showsearch', 'search'] },
		// Organise for shows: import a show folder (nothing moves), rename its episodes, delete an episode of a multi-episode file and a season, an episode's History, this week's episode on the Calendar, pack Alerts, a phone.
		{ name: 'showorganise', testMatch: '**/shows/show-organise.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['showdownloads'] },
		// Music: a music folder, Settings > Music, add an artist from Search, its albums, kinds and Pressings, artists in the Library, a member asks for one single from a phone and the owner approves from a phone.
		{ name: 'music', testMatch: '**/music/music.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// Music defaults for artists already added: Settings > Music applies widened kinds without wanting the new albums, the select bar does it for picked artists, a phone.
		{ name: 'musicapply', testMatch: '**/music/music-apply-defaults.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['music'] },
		// Music search: Choose a release on the album page (verdicts, one turned down, FLAC chosen for every track), Home and the Turned down list name Artist – Album, Search now on the artist page, the music settings, a phone.
		{ name: 'musicsearch', testMatch: '**/music/music-search.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['music', 'downloaders'] },
		// Music downloads: the Downloads screen names Artist – Album and its tracks, an album is placed track by track, a stuck track waits on Needs a decision, a phone.
		{ name: 'musicdownloads', testMatch: '**/music/music-downloads.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['musicsearch', 'search'] },
		// Organise for music: music naming with a live example, rename an album's tracks from its page, import an artist folder (nothing moves, a single left out), delete a track to the holding folder, an album's History, album days on the Calendar, a phone, delete an artist with Never-add.
		{ name: 'musicorganise', testMatch: '**/music/music-organise.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['musicdownloads'] },
		// Requests: a member follows a Library artist. After the music projects, so it uses their music folder.
		{ name: 'requestsmusic', testMatch: '**/requests/follows-library-artist.spec.ts', use: { ...devices['Pixel 7'] }, dependencies: ['musicorganise'] },
		// Subtitles: English and Spanish as the default languages, the Pass marks, Subtitle sites (the lab's fake site, one that needs your account), every movie missing Spanish with Search all, a movie's and an episode's subtitles (languages, Choose a subtitle, Sync fix, Turn down), History, a phone, accessibility, members see none of it.
		{ name: 'subtitles', testMatch: '**/subtitles/subtitles.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['shows'] },
		// Several Versions per show: add a show with a 4K Version, both Versions searched with their own pack, History names the Version, change, add and remove Versions, a busy Version stays, a phone.
		{ name: 'showversions', testMatch: '**/shows/show-versions.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['shows', 'downloaders'] },
		// Main's files deleted, then Main removed: the 4K Version takes over, for a movie and for a show on a phone.
		{ name: 'removemain', testMatch: '**/mediafiles/remove-main-version.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// Parts: Requests and Music turned off hide their menu entries and Settings tiles, a direct link says the part is off, its routes answer 409, and on again everything is back.
		{ name: 'parts', testMatch: '**/whole-app/parts.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// Move from other apps: read a fake old Radarr and Seerr, the plan with a suggested path rule, a dry run, the move and its report, a second try adds nothing, undo, a phone and accessibility.
		{ name: 'move', testMatch: '**/migrate/move.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// #3214: a Downloader an import brings stays paused, on the Import screen and in Setup, until Resume.
		{ name: 'importpaused', testMatch: '**/migrate/import-paused.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// #3433: Settings asks for the password in a pop-up: Import, and a sheet.
		{ name: 'importpassword', testMatch: '**/migrate/import-password.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// Parts and controls, and the first-run step: a part off and on with the confirm step, a refused switch, a stage paused and resumed, a linked app reconnected, the whole-app restart asked and cancelled, "Just movies" in one click, a phone and accessibility.
		{ name: 'controls', testMatch: '**/whole-app/controls.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// The rest of the app frame: signed-in devices, This app, Schedules, the log viewer, the API page and the update notice; a phone and accessibility.
		// The whole app under a URL base behind a reverse proxy: its own HolyArrs, no other project needed.
		{ name: 'urlbase', testMatch: '**/whole-app/urlbase.spec.ts', use: { ...devices['Desktop Chrome'] } },
		// Live news replaces the open record with a fresh copy: scroll, ticks, open panels and questions stay.
		{ name: 'liverefresh', testMatch: '**/whole-app/live-refresh.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		{ name: 'schedules', testMatch: '**/health/schedules.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		{ name: 'copychoices', testMatch: '**/whole-app/copy-choices.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// Explore memory: heap, DOM nodes and listeners back to the start after 20 Home, Explore and title rounds.
		{ name: 'home', testMatch: '**/whole-app/home.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['desktop'] },
		{ name: 'exploremem', testMatch: '**/discover/explore-memory.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['desktop'] },
		{ name: 'catalogback', testMatch: '**/discover/catalog-back.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		{ name: 'rowarrows', testMatch: '**/discover/row-arrows.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		{ name: 'communitybrowse', testMatch: '**/discover/community-browse.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// Explore's hero on the first visit: a placeholder, then the hero without a reload.
		{ name: 'herofirst', testMatch: '**/discover/hero-first-load.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		{ name: 'appframe', testMatch: '**/whole-app/appframe.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// Settings: the seven groups, setting search with a deep link and highlight, the save bar and its leave guard, Advanced kept per person, Danger zone, a phone and accessibility.
		{ name: 'settings', testMatch: '**/whole-app/settings.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// Settings layout: button fills, help lines, long choices, frosted Glass (#2224).
		{ name: 'settingslayout', testMatch: '**/whole-app/settings-layout.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// Settings pop-up forms: focus in and back, typed words kept until you say so, one frame on frosted Glass, a phone.
		{ name: 'settingsforms', testMatch: '**/whole-app/settings-forms.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// Pick rules: copy Standard, change a step and a trait, save and reload, a mistake named on its field, remove the copy (asked first), a ready-made set cannot be removed, the music steps, a phone and accessibility.
		{ name: 'pickrules', testMatch: '**/downloads/pick-rules.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// Pick rules tags: the Sources card saves tags and fits at every width in en, de and ar.
		{ name: 'pickrulestags', testMatch: '**/downloads/pick-rules-tags.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// Kid accounts: invite a Kid (PG), join, the Library shows only titles rated up to PG, an R title and an ask for it are refused in plain words, no Music.
		{ name: 'kid', testMatch: '**/whole-app/kid.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['desktop'] },
		{ name: 'invitebars', testMatch: '**/whole-app/invite-bars.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// Trailers: the trailer pass looks titles up on a fake YouTube; the title hero plays the kept address, an age-restricted trailer gives way to the next, removed ones say so on screen, a title not looked up yet plays in YouTube's player.
		// Check releases: other Pick rules keep the same window open; desktop and a 390-wide phone.
		{ name: 'checkreleases', testMatch: '**/discover/check-releases.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// #1972: a long custom quality set name keeps Lite, Standard and Best readable, desktop and phone.
		{ name: 'qualityrow', testMatch: '**/discover/title-quality-row.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		{ name: 'checkreleases-phone', testMatch: '**/discover/check-releases.spec.ts', use: { ...devices['Pixel 7'], viewport: { width: 390, height: 844 } }, dependencies: ['setup'] },
		{ name: 'trailers', testMatch: '**/metadata/trailers.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// A router or VPN in fake-IP mode: Settings > Metadata names 198.18.x.x and the host to add, at desktop and phone width.
		{ name: 'fakeip', testMatch: '**/metadata/fake-ip.spec.ts', use: { ...devices['Desktop Chrome'] }, dependencies: ['setup'] },
		// Library tools: Movie series, Recently deleted and Import files by hand from the Add menu; a phone.
		{ name: 'librarytools', testMatch: /[\\/]library-[a-z0-9-]+\.spec\.ts$/, use: { ...devices['Desktop Chrome'] }, dependencies: ['search', 'kid'] }
	]
});
