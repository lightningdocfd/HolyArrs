# Changelog

All notable changes to HolyArrs are listed here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [1.4.26] - 2026-12-30
### Added
- Single sign-on fills in an empty email in My account. ([#3070](https://github.com/HolyArrs/HolyArrs/pull/3070), [#3045](https://github.com/HolyArrs/HolyArrs/issues/3045)) [@mandopatriot]
- A plugin page is now told who opened it. ([#3591](https://github.com/HolyArrs/HolyArrs/pull/3591), [#3589](https://github.com/HolyArrs/HolyArrs/issues/3589), [#3577](https://github.com/HolyArrs/HolyArrs/issues/3577)) [@grandfso]
### Changed
- A movie that finds nothing is also searched one year before and after. ([#3477](https://github.com/HolyArrs/HolyArrs/pull/3477), [#3311](https://github.com/HolyArrs/HolyArrs/issues/3311)) [@zeezey] [@thomasdelaet]
- A season pack is found on Indexers that only list it by words. ([#3415](https://github.com/HolyArrs/HolyArrs/pull/3415), [#3414](https://github.com/HolyArrs/HolyArrs/issues/3414))
- Settings asks for your password in a pop-up where you press the button. ([#3482](https://github.com/HolyArrs/HolyArrs/pull/3482), [#3433](https://github.com/HolyArrs/HolyArrs/issues/3433)) [@damianoferrari]
- Hymnarr 0.1.12 is in the plugins list. ([HolyArrs-Plugins#24](https://github.com/HolyArrs/HolyArrs-Plugins/pull/24)) [@Y4JS0N]
### Fixed
- Library folders no longer warn about full copies when hardlinks work. ([#3461](https://github.com/HolyArrs/HolyArrs/pull/3461), [#3605](https://github.com/HolyArrs/HolyArrs/pull/3605), [#3334](https://github.com/HolyArrs/HolyArrs/issues/3334)) [@zeezey] [@gudvinr]
- Import: the unpacked copy of a packed download no longer stays behind after a plugin. ([#3343](https://github.com/HolyArrs/HolyArrs/pull/3343), [#3599](https://github.com/HolyArrs/HolyArrs/pull/3599), [#3316](https://github.com/HolyArrs/HolyArrs/issues/3316)) [@baptiste-gislot]
- Music: taking over an artist folder no longer says 0 tracks when files are there. ([#3285](https://github.com/HolyArrs/HolyArrs/pull/3285), [#3603](https://github.com/HolyArrs/HolyArrs/pull/3603), [#3284](https://github.com/HolyArrs/HolyArrs/issues/3284)) [@mandopatriot] [@zeezey]
- Alerts you cleared stay cleared on every device, with the time they happened. ([#2926](https://github.com/HolyArrs/HolyArrs/pull/2926), [#2789](https://github.com/HolyArrs/HolyArrs/issues/2789)) [@baptiste-gislot] [@egoodman79]
- Playback: a Plex play that copies picture and sound says Direct stream, not Transcode. ([#2808](https://github.com/HolyArrs/HolyArrs/pull/2808), [#2764](https://github.com/HolyArrs/HolyArrs/issues/2764)) [@wai-lau] [@Mike415]
- Plugins: reading a big Library hits the call limit later, and the wait is shown to the plugin. ([#2943](https://github.com/HolyArrs/HolyArrs/pull/2943), [#2940](https://github.com/HolyArrs/HolyArrs/issues/2940)) [@jcharette]
- Search: turned-down releases are checked much faster on big Libraries. ([#3434](https://github.com/HolyArrs/HolyArrs/pull/3434), [#3409](https://github.com/HolyArrs/HolyArrs/issues/3409)) [@jcharette]
- Subtitles: finding videos that need a check is much faster on big Libraries. ([#3441](https://github.com/HolyArrs/HolyArrs/pull/3441), [#3602](https://github.com/HolyArrs/HolyArrs/pull/3602), [#3440](https://github.com/HolyArrs/HolyArrs/issues/3440)) [@jcharette]
- Reports, season reloads and Library search do far less work. ([#3443](https://github.com/HolyArrs/HolyArrs/pull/3443), [#3442](https://github.com/HolyArrs/HolyArrs/issues/3442)) [@jcharette]
- Status, Logs and Alerts: broken posters, hidden buttons and screen reader faults are fixed. ([#3407](https://github.com/HolyArrs/HolyArrs/pull/3407), [#3406](https://github.com/HolyArrs/HolyArrs/issues/3406)) [@jcharette]
- Status on a phone: "Log level" and the update line are readable again. ([#3604](https://github.com/HolyArrs/HolyArrs/pull/3604), [#3600](https://github.com/HolyArrs/HolyArrs/issues/3600))
- Calendar: "Nothing from today on" is easier to read. ([#3310](https://github.com/HolyArrs/HolyArrs/pull/3310), [#3247](https://github.com/HolyArrs/HolyArrs/issues/3247)) [@baptiste-gislot]
- History has a main heading for screen readers. ([#3223](https://github.com/HolyArrs/HolyArrs/pull/3223), [#2963](https://github.com/HolyArrs/HolyArrs/issues/2963)) [@baptiste-gislot]

## [1.4.25] - 2026-12-29
### Added
- People: the owner can add or change a person's email, so they get email Alerts. ([#3067](https://github.com/HolyArrs/HolyArrs/pull/3067), [#3576](https://github.com/HolyArrs/HolyArrs/pull/3576), [#3050](https://github.com/HolyArrs/HolyArrs/issues/3050)) [@mandopatriot]
### Changed
- Integrity Check 0.4.3 is new in the plugins list: it finds damaged video files. ([HolyArrs-Plugins#25](https://github.com/HolyArrs/HolyArrs-Plugins/pull/25)) [@lightningdocfd]
- Postarr 1.0.5 is in the plugins list. ([HolyArrs-Plugins#23](https://github.com/HolyArrs/HolyArrs-Plugins/pull/23)) [@ArChAnG3LsFuRy]
### Fixed
- Search: a movie search is much faster on a big Library when releases give no year. ([#3341](https://github.com/HolyArrs/HolyArrs/pull/3341), [#3338](https://github.com/HolyArrs/HolyArrs/issues/3338)) [@jcharette]
- Search and Calendar: searching one show or artist, title pages and Requests are much faster on big Libraries. ([#3342](https://github.com/HolyArrs/HolyArrs/pull/3342), [#3569](https://github.com/HolyArrs/HolyArrs/pull/3569), [#3339](https://github.com/HolyArrs/HolyArrs/issues/3339)) [@jcharette]
- Explore: opening it no longer waits for, or fails on, another save. ([#3344](https://github.com/HolyArrs/HolyArrs/pull/3344), [#3570](https://github.com/HolyArrs/HolyArrs/pull/3570), [#3340](https://github.com/HolyArrs/HolyArrs/issues/3340)) [@jcharette]
- Shows: a failed Library read no longer lets another show's release through. ([#3581](https://github.com/HolyArrs/HolyArrs/pull/3581))
- Music: an artist's track count leaves out releases that are not included or no longer listed. ([#3216](https://github.com/HolyArrs/HolyArrs/pull/3216), [#3575](https://github.com/HolyArrs/HolyArrs/pull/3575), [#3082](https://github.com/HolyArrs/HolyArrs/issues/3082)) [@zeezey] [@mquestier1]
- Import a library: the progress stays on screen, and the page opens at the results when it ends. ([#3478](https://github.com/HolyArrs/HolyArrs/pull/3478), [#2853](https://github.com/HolyArrs/HolyArrs/issues/2853)) [@GrahamJenkins]
- Downloads: the filter and rows list the networks plugins bring, and the app no longer calls them Torrent. ([#2767](https://github.com/HolyArrs/HolyArrs/pull/2767), [#2766](https://github.com/HolyArrs/HolyArrs/issues/2766)) [@mbartsch]
- Plugins: a published plugin keeps its memory and processor limits, and shows them before you install it. ([#3270](https://github.com/HolyArrs/HolyArrs/pull/3270), [#3063](https://github.com/HolyArrs/HolyArrs/issues/3063)) [@zeezey]
- Plugins: a refused approval or failed update leaves the running version alone. ([#3583](https://github.com/HolyArrs/HolyArrs/pull/3583), [#3582](https://github.com/HolyArrs/HolyArrs/issues/3582))
- Library Stats: Who watched what shows profile pictures, from HolyArrs, Plex, Jellyfin or Emby. ([#2927](https://github.com/HolyArrs/HolyArrs/pull/2927), [#3566](https://github.com/HolyArrs/HolyArrs/pull/3566), [#2895](https://github.com/HolyArrs/HolyArrs/issues/2895)) [@baptiste-gislot] [@IonBazan]
- Explore: picking a streaming service keeps the chips where you scrolled them. ([#3392](https://github.com/HolyArrs/HolyArrs/pull/3392), [#3572](https://github.com/HolyArrs/HolyArrs/pull/3572), [#3391](https://github.com/HolyArrs/HolyArrs/issues/3391)) [@drn]
- Logs: the small area names are easy to read in every theme. ([#2858](https://github.com/HolyArrs/HolyArrs/pull/2858), [#3568](https://github.com/HolyArrs/HolyArrs/pull/3568), [#2837](https://github.com/HolyArrs/HolyArrs/issues/2837)) [@jcharette]
- The page no longer shifts sideways when the top bar hides or comes back. ([#3049](https://github.com/HolyArrs/HolyArrs/pull/3049), [#3579](https://github.com/HolyArrs/HolyArrs/pull/3579), [#3048](https://github.com/HolyArrs/HolyArrs/issues/3048)) [@roormonger] [@cinamo]
- Save to device says so when a file can't be saved, instead of doing nothing. ([#3480](https://github.com/HolyArrs/HolyArrs/pull/3480), [#3361](https://github.com/HolyArrs/HolyArrs/issues/3361))
### Docs
- The docs use the same Path mapping names as the Downloader settings. ([#3267](https://github.com/HolyArrs/HolyArrs/pull/3267), [#3574](https://github.com/HolyArrs/HolyArrs/pull/3574), [#2965](https://github.com/HolyArrs/HolyArrs/issues/2965)) [@zeezey]

## [1.4.24] - 2026-12-29
### Added
- Plugins: a plugin can offer its own page in an episode's menu. ([#3064](https://github.com/HolyArrs/HolyArrs/pull/3064), [#2516](https://github.com/HolyArrs/HolyArrs/issues/2516)) [@mandopatriot]
### Changed
- Downloads: a download waiting in Review says why on its row. ([#3325](https://github.com/HolyArrs/HolyArrs/pull/3325), [#3531](https://github.com/HolyArrs/HolyArrs/pull/3531), [#2971](https://github.com/HolyArrs/HolyArrs/issues/2971)) [@baptiste-gislot]
### Fixed
- Shows: a copied TMDB number no longer gives a show another show's name, trailers or age rating. ([#3449](https://github.com/HolyArrs/HolyArrs/pull/3449), [#3529](https://github.com/HolyArrs/HolyArrs/pull/3529), [#3399](https://github.com/HolyArrs/HolyArrs/issues/3399)) [@zeezey]
- Explore: a copied TMDB number no longer shows or follows another show. ([#3484](https://github.com/HolyArrs/HolyArrs/pull/3484), [#3552](https://github.com/HolyArrs/HolyArrs/pull/3552), [#3483](https://github.com/HolyArrs/HolyArrs/issues/3483)) [@zeezey]
- Subtitles: a copied TMDB number no longer fetches another show's subtitles. ([#3469](https://github.com/HolyArrs/HolyArrs/pull/3469), [#3468](https://github.com/HolyArrs/HolyArrs/issues/3468)) [@zeezey]
- Indexers: a season pack named like E01-E16 counts all its episodes, not only episode 1. ([#3498](https://github.com/HolyArrs/HolyArrs/pull/3498), [#3485](https://github.com/HolyArrs/HolyArrs/issues/3485)) [@jcharette]
- Downloads: the "Why" box names the real reason, and a download a plugin holds can be imported anyway. ([#3295](https://github.com/HolyArrs/HolyArrs/pull/3295), [#3538](https://github.com/HolyArrs/HolyArrs/pull/3538), [#3288](https://github.com/HolyArrs/HolyArrs/issues/3288)) [@zeezey]
- Downloads: finds a torrent Decypharr finished in a renamed folder. ([#3464](https://github.com/HolyArrs/HolyArrs/pull/3464), [#3533](https://github.com/HolyArrs/HolyArrs/pull/3533), [#3457](https://github.com/HolyArrs/HolyArrs/issues/3457)) [@NickWalters]
- Music: finds releases named with brackets, live albums and albums named by a number. ([#3472](https://github.com/HolyArrs/HolyArrs/pull/3472), [#3528](https://github.com/HolyArrs/HolyArrs/pull/3528), [#3458](https://github.com/HolyArrs/HolyArrs/issues/3458)) [@zeezey] [@brubakerjm]
- Import: episodes named only "Episode N" are matched when their date is a day off. ([#3476](https://github.com/HolyArrs/HolyArrs/pull/3476), [#3537](https://github.com/HolyArrs/HolyArrs/pull/3537), [#3426](https://github.com/HolyArrs/HolyArrs/issues/3426)) [@jasonkim] [@zeezey]
- Import: a movie split in parts waits for you in Review. ([#3475](https://github.com/HolyArrs/HolyArrs/pull/3475), [#3530](https://github.com/HolyArrs/HolyArrs/pull/3530), [#3398](https://github.com/HolyArrs/HolyArrs/issues/3398)) [@zeezey]
- Library: rename and delete take a sound file beside a video along. ([#3448](https://github.com/HolyArrs/HolyArrs/pull/3448), [#3486](https://github.com/HolyArrs/HolyArrs/pull/3486), [#3336](https://github.com/HolyArrs/HolyArrs/issues/3336)) [@zeezey]
- Library: a rescan stores the new size of music files changed outside HolyArrs, and clean-up keeps a held copy. ([#3408](https://github.com/HolyArrs/HolyArrs/pull/3408), [#3532](https://github.com/HolyArrs/HolyArrs/pull/3532), [#3401](https://github.com/HolyArrs/HolyArrs/issues/3401)) [@cinamo]
- Library: Video codecs no longer jumps back or loads twice when you page or filter. ([#3266](https://github.com/HolyArrs/HolyArrs/pull/3266), [#2962](https://github.com/HolyArrs/HolyArrs/issues/2962)) [@zeezey]
- Settings: a slow save only touches the window it came from. ([#3462](https://github.com/HolyArrs/HolyArrs/pull/3462), [#3527](https://github.com/HolyArrs/HolyArrs/pull/3527), [#3397](https://github.com/HolyArrs/HolyArrs/issues/3397)) [@zeezey]
- Settings: help text sits under its own controls on a phone. ([#3271](https://github.com/HolyArrs/HolyArrs/pull/3271), [#3536](https://github.com/HolyArrs/HolyArrs/pull/3536), [#2961](https://github.com/HolyArrs/HolyArrs/issues/2961)) [@zeezey]
- Updates: waiting for the master key file no longer sends a new version back. ([#3465](https://github.com/HolyArrs/HolyArrs/pull/3465), [#3534](https://github.com/HolyArrs/HolyArrs/pull/3534), [#3400](https://github.com/HolyArrs/HolyArrs/issues/3400)) [@zeezey]
- Requests: shutting down no longer hangs when a followed show arrives at that moment. ([#3555](https://github.com/HolyArrs/HolyArrs/pull/3555))

## [1.4.23] - 2026-12-29
### Changed
- AI apps: the calendar includes the last day asked for, uses your server's time zone, and no longer stops at 25 dates. ([#3251](https://github.com/HolyArrs/HolyArrs/pull/3251), [#3454](https://github.com/HolyArrs/HolyArrs/pull/3454), [#3211](https://github.com/HolyArrs/HolyArrs/issues/3211)) [@SparshKesari] [@zeezey]
### Fixed
- Music: an artist you add, or add again, uses the folder it already has, and never one tagged for another artist. ([#3429](https://github.com/HolyArrs/HolyArrs/pull/3429), [#3362](https://github.com/HolyArrs/HolyArrs/issues/3362)) [@zeezey]
- Import: titles no longer come in without files while the Library folder's share is not mounted. ([#3460](https://github.com/HolyArrs/HolyArrs/pull/3460), [#3459](https://github.com/HolyArrs/HolyArrs/issues/3459))
- Import from old apps: an import cut off by a restart now finishes in hands-off mode, and stops holding back searches. ([#3389](https://github.com/HolyArrs/HolyArrs/pull/3389), [#3265](https://github.com/HolyArrs/HolyArrs/issues/3265)) [@zeezey]
- Indexers: one odd name in a feed no longer hides all its other releases. A web page sent in place of a feed counts as a failed answer. ([#3451](https://github.com/HolyArrs/HolyArrs/pull/3451), [#3312](https://github.com/HolyArrs/HolyArrs/issues/3312)) [@thomasdelaet]
- Requests: a tab shows every request it counts. With a filter on, Clear removes only those. ([#3405](https://github.com/HolyArrs/HolyArrs/pull/3405), [#3390](https://github.com/HolyArrs/HolyArrs/issues/3390)) [chesh]
- Subtitles: Clean works on a subtitle from another app that ends in .SRT. ([#3276](https://github.com/HolyArrs/HolyArrs/pull/3276), [#3275](https://github.com/HolyArrs/HolyArrs/issues/3275)) [@mandopatriot]
- Subtitles: Clean keeps Polish, Russian, Greek and other letters in older subtitles. ([#3453](https://github.com/HolyArrs/HolyArrs/pull/3453))
- Clean-up rules: a rule previewed right after saving can be turned on without a reload. ([#3246](https://github.com/HolyArrs/HolyArrs/pull/3246), [#3245](https://github.com/HolyArrs/HolyArrs/issues/3245)) [@cademsmith]
- Clean-up rules: a preview counts only for the rule it looked at. ([#3455](https://github.com/HolyArrs/HolyArrs/pull/3455))
- Home: each slide in the picture carousel shows its own badge. ([#3221](https://github.com/HolyArrs/HolyArrs/pull/3221), [#3219](https://github.com/HolyArrs/HolyArrs/issues/3219)) [@drn]
- Custom CSS keeps working after you move between pages. ([#3374](https://github.com/HolyArrs/HolyArrs/pull/3374), [#3320](https://github.com/HolyArrs/HolyArrs/issues/3320)) [@zeezey] [@baptiste-gislot]
- Media servers: importing a secrets file keeps the Address for browsers. ([#3218](https://github.com/HolyArrs/HolyArrs/pull/3218), [#2960](https://github.com/HolyArrs/HolyArrs/issues/2960)) [@baptiste-gislot]
- Alerts: importing a secrets file keeps the email Alert's staff addresses. ([#3450](https://github.com/HolyArrs/HolyArrs/pull/3450))
### Plugins
- A plugin can run your Transmission Downloader, behind a switch that is off for now. ([#2371](https://github.com/HolyArrs/HolyArrs/pull/2371)) [@baptiste-gislot]
- A site that is only down no longer looks like a refused sign-in, and a job given up on no longer runs later. ([#2371](https://github.com/HolyArrs/HolyArrs/pull/2371)) [@baptiste-gislot]
- A plugin asking for a title's files no longer hangs while a network share is away. ([#3404](https://github.com/HolyArrs/HolyArrs/pull/3404), [#3372](https://github.com/HolyArrs/HolyArrs/issues/3372)) [@ArChAnG3LsFuRy]

## [1.4.22] - 2026-12-29

### Added
- Everyone can make, see and revoke their own API keys in My account. A key never does more than its person may, and the owner can revoke them all. ([#311](https://github.com/HolyArrs/HolyArrs/issues/311) [#2474](https://github.com/HolyArrs/HolyArrs/pull/2474) [#3431](https://github.com/HolyArrs/HolyArrs/pull/3431)) [@maaximal]
- Quality Rules can score indexer flags like freeleech and internal, and TRaSH Guides sync takes formats that test language, release type, year or edition. Files moved over from Sonarr or Radarr keep their flags. ([#457](https://github.com/HolyArrs/HolyArrs/issues/457) [#2806](https://github.com/HolyArrs/HolyArrs/pull/2806) [#3436](https://github.com/HolyArrs/HolyArrs/pull/3436)) [@IonBazan] [@zeezey] [@Harybo]

### Changed
- On a phone, the Library's top row has Movies, TV shows and Music buttons. The view choices and Columns moved into the ⋯ menu. ([#3182](https://github.com/HolyArrs/HolyArrs/issues/3182)) [PCSD]
- After "Sync again", TRaSH language formats count. A French film with an unlabelled English dub can score very low and be replaced if upgrades are allowed. ([#2806](https://github.com/HolyArrs/HolyArrs/pull/2806))

### Fixed
- Remove clears finished and failed jobs of a read-only Downloader from the page, and says how many were removed and hidden. ([#2547](https://github.com/HolyArrs/HolyArrs/issues/2547)) [chesh]
- A new Downloader no longer takes other apps' categories, like sonarr or radarr, when Show only HolyArrs items is on. ([#3350](https://github.com/HolyArrs/HolyArrs/issues/3350)) [@NickWalters] [@zeezey]
- The Files, Peers and Trackers tabs work with Transmission. ([#3348](https://github.com/HolyArrs/HolyArrs/issues/3348)) [@thomasdelaet] [@baptiste-gislot]
- French titles no longer take the Canadian name, also in file names. ([#3346](https://github.com/HolyArrs/HolyArrs/issues/3346)) [@tifredfr]
- Music in .opus and .ogg files is matched by its tags, and a whole album in one file is no longer taken for a single track. ([#3249](https://github.com/HolyArrs/HolyArrs/issues/3249)) [@Y4JS0N]
- An extra song in the middle of an album no longer takes another track's place. ([#3351](https://github.com/HolyArrs/HolyArrs/issues/3351)) [@zeezey]
- Import: the preview no longer says artists are left out when their music folder comes along. ([#3013](https://github.com/HolyArrs/HolyArrs/issues/3013)) [@Y4JS0N]
- Import: artists come over as wanted when their old folder is gone, and importing again links the real files. ([#3430](https://github.com/HolyArrs/HolyArrs/pull/3430)) [@Y4JS0N]
- Home no longer calls a better copy of something you already had new. ([#2948](https://github.com/HolyArrs/HolyArrs/issues/2948)) [@wai-lau] [zeppu1]
- Subtitles: the old Moldavian codes mo and mol are read as Romanian. ([#2862](https://github.com/HolyArrs/HolyArrs/issues/2862)) [@jcharette]
- A word in a film's title no longer sets an imported subtitle's language. ([#3445](https://github.com/HolyArrs/HolyArrs/pull/3445))
- Files that reach your good enough points with their audio tracks or size are no longer marked "Below good enough". Files marked wrong are corrected once after the update. ([#3289](https://github.com/HolyArrs/HolyArrs/issues/3289) [#3466](https://github.com/HolyArrs/HolyArrs/pull/3466)) [@zeezey]
- Make a trait: "Conditions" is no longer cut off. ([#3444](https://github.com/HolyArrs/HolyArrs/issues/3444))
- Themes with Square controls show a crisp edge around the picked choice. ([#3452](https://github.com/HolyArrs/HolyArrs/issues/3452))

### Docs
- The old-app API page says which settings apps like Profilarr and Recyclarr can read and change. An extra wait rule sent by an app no longer makes Quality Rules prefer Usenet. ([#2873](https://github.com/HolyArrs/HolyArrs/issues/2873)) [@zeezey]
- The file save test now runs on Windows. ([#2664](https://github.com/HolyArrs/HolyArrs/issues/2664)) [@Trauma-Mama] [@wai-lau]

## [1.4.21] - 2026-12-29
### Added
- Indexers: many more sites can be picked by name, such as NZBgeek, DrunkenSlug, NZBFinder, SceneTime, SpeedApp, Redacted and Orpheus. Paste your key and HolyArrs fills in the rest. Most are experimental, so tell us how they work for you. ([#3395](https://github.com/HolyArrs/HolyArrs/pull/3395), [#3410](https://github.com/HolyArrs/HolyArrs/pull/3410), [#3425](https://github.com/HolyArrs/HolyArrs/pull/3425), [#3373](https://github.com/HolyArrs/HolyArrs/issues/3373), [#3384](https://github.com/HolyArrs/HolyArrs/issues/3384), [#3424](https://github.com/HolyArrs/HolyArrs/issues/3424))
- Indexers: HolyArrs can sign in to a site with your user name and password, and shows you the site's picture check. It can also read AvistaZ, CinemaZ and PrivateHD. No site on the list uses this yet. ([#3432](https://github.com/HolyArrs/HolyArrs/pull/3432), [#3447](https://github.com/HolyArrs/HolyArrs/pull/3447), [#3385](https://github.com/HolyArrs/HolyArrs/issues/3385), [#3386](https://github.com/HolyArrs/HolyArrs/issues/3386))
- Old-app API: Qui and cross-seed can match a release name to a show or movie in your Library. ([#2788](https://github.com/HolyArrs/HolyArrs/pull/2788), [#3364](https://github.com/HolyArrs/HolyArrs/issues/3364)) [@AplAddict]
- Old-app API: InfiniDysk can test HolyArrs and ask for a damaged episode or movie to be replaced. ([#2385](https://github.com/HolyArrs/HolyArrs/pull/2385), [#3363](https://github.com/HolyArrs/HolyArrs/issues/3363)) [@maaximal]
### Changed
- Indexers: every site now comes from the online list, so one can be fixed or added without a new version. After this update, sites that were built in wait until the new list is fetched, so HolyArrs needs the internet once. IPTorrents with a cookie is its own site now, and saved ones move over. An old one-line IPTorrents key must be entered again as just the passkey. ([#3463](https://github.com/HolyArrs/HolyArrs/pull/3463), [#3387](https://github.com/HolyArrs/HolyArrs/issues/3387))
- Import: a Downloader brought over from your old apps stays paused, with its password or key saved, until you press Resume. ([#3371](https://github.com/HolyArrs/HolyArrs/pull/3371), [#3214](https://github.com/HolyArrs/HolyArrs/issues/3214)) [@albyp] [@baptiste-gislot]
### Fixed
- Indexers: fake torrent listings, like those of the hacked EZTV, are no longer picked by themselves. You can still pick one by hand. ([#3370](https://github.com/HolyArrs/HolyArrs/pull/3370), [#3383](https://github.com/HolyArrs/HolyArrs/pull/3383), [#3317](https://github.com/HolyArrs/HolyArrs/issues/3317)) [Wideground]
- Indexers: a missing, wrong or expired key now says so, and leechers are shown for more sites. ([#3411](https://github.com/HolyArrs/HolyArrs/pull/3411), [#3421](https://github.com/HolyArrs/HolyArrs/pull/3421), [#3423](https://github.com/HolyArrs/HolyArrs/pull/3423), [#3347](https://github.com/HolyArrs/HolyArrs/issues/3347), [#3420](https://github.com/HolyArrs/HolyArrs/issues/3420), [#3422](https://github.com/HolyArrs/HolyArrs/issues/3422)) [@swagner]
- Hands-off mode: approving a request or adding a title with search turned on starts the search right away. ([#3269](https://github.com/HolyArrs/HolyArrs/pull/3269), [#3260](https://github.com/HolyArrs/HolyArrs/issues/3260)) [@zeezey] [@Profane]
- Downloads: a season pack that an indexer lists once per episode is downloaded once and fills every missing episode in it. ([#3253](https://github.com/HolyArrs/HolyArrs/pull/3253), [#3388](https://github.com/HolyArrs/HolyArrs/pull/3388), [#3237](https://github.com/HolyArrs/HolyArrs/issues/3237)) [@uniextra] [@zeezey]
- Downloads: an archive that holds only programs fails and is searched again, instead of seeding on. ([#3257](https://github.com/HolyArrs/HolyArrs/pull/3257), [#3226](https://github.com/HolyArrs/HolyArrs/issues/3226)) [@zeezey] [Wideground]
- Downloads: a send that was never confirmed shows on Status, Home and the bell, and one qBittorrent never added is no longer called removed. ([#3258](https://github.com/HolyArrs/HolyArrs/pull/3258), [#3259](https://github.com/HolyArrs/HolyArrs/pull/3259), [#3380](https://github.com/HolyArrs/HolyArrs/pull/3380), [#3226](https://github.com/HolyArrs/HolyArrs/issues/3226)) [@zeezey] [Wideground]
- Downloads: "Leave it there" really leaves the download in the download app. Other apps that ask for this get it too. ([#3366](https://github.com/HolyArrs/HolyArrs/pull/3366), [#3413](https://github.com/HolyArrs/HolyArrs/pull/3413), [#3360](https://github.com/HolyArrs/HolyArrs/issues/3360), [#3394](https://github.com/HolyArrs/HolyArrs/issues/3394))
- Downloads: removing a download no longer breaks a Library file that is a link into it (Decypharr). A linked Usenet download stays in its Downloader, and History says why. ([#3367](https://github.com/HolyArrs/HolyArrs/pull/3367), [#3376](https://github.com/HolyArrs/HolyArrs/pull/3376), [#3467](https://github.com/HolyArrs/HolyArrs/pull/3467), [#3473](https://github.com/HolyArrs/HolyArrs/pull/3473), [#3349](https://github.com/HolyArrs/HolyArrs/issues/3349)) [@NickWalters] [@zeezey]
- Downloads: a download removed outside HolyArrs waits for you when replacing those is turned off. ([#3382](https://github.com/HolyArrs/HolyArrs/pull/3382), [#3378](https://github.com/HolyArrs/HolyArrs/issues/3378))
- Downloads: a list of more than 100 rows no longer freezes the page. ([#3353](https://github.com/HolyArrs/HolyArrs/pull/3353), [#3352](https://github.com/HolyArrs/HolyArrs/issues/3352)) [@zeezey]
- Import: files that really are 540p, 1440p or 4320p are no longer refused as if their name lied, and a refusal shows the real picture size. History groups these. ([#3318](https://github.com/HolyArrs/HolyArrs/pull/3318), [#3323](https://github.com/HolyArrs/HolyArrs/pull/3323), [#3377](https://github.com/HolyArrs/HolyArrs/pull/3377), [#3379](https://github.com/HolyArrs/HolyArrs/pull/3379), [#2635](https://github.com/HolyArrs/HolyArrs/issues/2635)) [@zeezey] [@grtn91]
- Library: removing a movie, show or artist but keeping its files no longer loses a copy that an interrupted upgrade had moved aside. ([#3319](https://github.com/HolyArrs/HolyArrs/pull/3319), [#3381](https://github.com/HolyArrs/HolyArrs/pull/3381), [#3302](https://github.com/HolyArrs/HolyArrs/issues/3302)) [@baptiste-gislot]
- Library: a Version can be removed after its hands-off download, and old downloads no longer show up under another title. ([#3358](https://github.com/HolyArrs/HolyArrs/pull/3358), [#3375](https://github.com/HolyArrs/HolyArrs/pull/3375), [#3322](https://github.com/HolyArrs/HolyArrs/issues/3322)) [@zeezey]
- Library: Tidy my folders keeps trailers, samples and extras with their movie. ([#3256](https://github.com/HolyArrs/HolyArrs/pull/3256), [#3242](https://github.com/HolyArrs/HolyArrs/issues/3242)) [@zeezey] [@jcharette]
- Music: choosing another edition of an album keeps each file on its own song. ([#3356](https://github.com/HolyArrs/HolyArrs/pull/3356), [#3321](https://github.com/HolyArrs/HolyArrs/issues/3321)) [@zeezey]
- Music: Various Artists albums are found more often, also when a release calls them VA. ([#3428](https://github.com/HolyArrs/HolyArrs/pull/3428), [#3435](https://github.com/HolyArrs/HolyArrs/pull/3435))
- Import: undoing an import follows the same rules as the People page.
- Plugins: an open plugin page keeps loading its files past 10 minutes. ([#3365](https://github.com/HolyArrs/HolyArrs/pull/3365), [#3359](https://github.com/HolyArrs/HolyArrs/issues/3359))
### Plugins
- Media Toolbox 0.13.5 is new in the plugins list: it transcodes video and tidies audio and subtitles. ([HolyArrs-Plugins#19](https://github.com/HolyArrs/HolyArrs-Plugins/pull/19)) [@roormonger]
- Postarr 1.0.4 is in the plugins list. ([HolyArrs-Plugins#22](https://github.com/HolyArrs/HolyArrs-Plugins/pull/22)) [@ArChAnG3LsFuRy]

## [1.4.20] - 2026-12-28
### Added
- Two shows with the same name are told apart by the year, the posting day, the episode's name and the Indexer's id. A season can have its own search names, also for an arc that runs over two seasons. ([#3235](https://github.com/HolyArrs/HolyArrs/pull/3235), [#3078](https://github.com/HolyArrs/HolyArrs/issues/3078)) [@atrotter01] [@zeezey]
- Quality Rules can refuse 4K releases in H.264, which are often upscaled 1080p. Add "4K in H.264 (often upscaled)" under Never. ([#2745](https://github.com/HolyArrs/HolyArrs/pull/2745), [#3191](https://github.com/HolyArrs/HolyArrs/issues/3191)) [@AplAddict]
### Changed
- Settings: every page has the same card look. Forms to add or change something open in a window, and most ask before they close on words you typed. ([#2556](https://github.com/HolyArrs/HolyArrs/pull/2556), [#3190](https://github.com/HolyArrs/HolyArrs/issues/3190)) [@grtn91]
- Settings > Libraries: each folder is a card with its own window, and drive problems show at the top with their fix. ([#2527](https://github.com/HolyArrs/HolyArrs/pull/2527), [#3188](https://github.com/HolyArrs/HolyArrs/issues/3188)) [@grtn91]
- Sidebar: the settings menu matches the main menu, and every section folds and stays the way you left it. ([#2543](https://github.com/HolyArrs/HolyArrs/pull/2543), [#3189](https://github.com/HolyArrs/HolyArrs/issues/3189)) [@grtn91]
- Remove after import now works for plugin Downloaders such as Soulseek (slskd), and an album's download stays while it may hold a missing track. It is on by default, and turning it off for a plugin was never saved before, so check the switch. slskd needs remote_file_management on. ([#3215](https://github.com/HolyArrs/HolyArrs/pull/3215), [#3331](https://github.com/HolyArrs/HolyArrs/pull/3331), [#3062](https://github.com/HolyArrs/HolyArrs/issues/3062)) [@patillacode] [@baptiste-gislot]
- Importing from Radarr and Sonarr keeps naming patterns with words like {Custom Formats}, and Clean title words give the same names as in those apps (Law and Order, Pokemon). If you already use Clean words, new files and your next Rename get the new form. The update itself renames nothing. ([#3241](https://github.com/HolyArrs/HolyArrs/pull/3241), [#3327](https://github.com/HolyArrs/HolyArrs/pull/3327), [#2872](https://github.com/HolyArrs/HolyArrs/issues/2872)) [@zeezey]
### Fixed
- Import: a movie that comes in two files (CD1 and CD2) waits in Review and says so. Before, half of it could go into the Library as the whole movie. ([#3230](https://github.com/HolyArrs/HolyArrs/pull/3230), [#2970](https://github.com/HolyArrs/HolyArrs/issues/2970)) [Wideground]
- Import: movies, shows and episodes with "Sample" in their own name are no longer taken for sample clips. ([#2888](https://github.com/HolyArrs/HolyArrs/pull/2888), [#2887](https://github.com/HolyArrs/HolyArrs/issues/2887)) [@zeezey]
- Import: a download saved in a folder HolyArrs does not read says so and names the folder. Saving a path pair imports everything that waited for it. ([#3217](https://github.com/HolyArrs/HolyArrs/pull/3217), [#3330](https://github.com/HolyArrs/HolyArrs/pull/3330), [#3103](https://github.com/HolyArrs/HolyArrs/issues/3103)) [@zeezey] [cjannarbor]
- Shows: episode files named "Episode 1", "100" or "TBA" no longer stay in Leftovers, and a Rescan places the ones already there. Stories in parts go to the right part. ([#3232](https://github.com/HolyArrs/HolyArrs/pull/3232), [#2967](https://github.com/HolyArrs/HolyArrs/issues/2967)) [@padsiwono] [Wideground]
- Updates: when a new version never gets to work, the older one puts back the data from before the update by itself and opens. ([#3231](https://github.com/HolyArrs/HolyArrs/pull/3231), [#2785](https://github.com/HolyArrs/HolyArrs/issues/2785))
- Music search no longer turns down every result when an artist has several albums with the same name and you keep only one. ([#3227](https://github.com/HolyArrs/HolyArrs/pull/3227), [#2773](https://github.com/HolyArrs/HolyArrs/issues/2773)) [rkon88]
- Search finds a Library title by its name in your language, and shows it with that name and logo. ([#2792](https://github.com/HolyArrs/HolyArrs/pull/2792), [#3326](https://github.com/HolyArrs/HolyArrs/pull/3326), [#2791](https://github.com/HolyArrs/HolyArrs/issues/2791)) [@NiftyMule]
- Plex, Jellyfin and the other media servers drop the old place right away when a title moves or its folder gets a new name. ([#3213](https://github.com/HolyArrs/HolyArrs/pull/3213), [#3328](https://github.com/HolyArrs/HolyArrs/pull/3328), [#2959](https://github.com/HolyArrs/HolyArrs/issues/2959)) [@baptiste-gislot]
- Artist pictures and movie and show posters come back by themselves when the picture cache dropped them, also in Bazarr and phone apps. ([#2810](https://github.com/HolyArrs/HolyArrs/pull/2810), [#3329](https://github.com/HolyArrs/HolyArrs/pull/3329), [#2809](https://github.com/HolyArrs/HolyArrs/issues/2809)) [@mbartsch]
- Indexers: releases from Russian trackers named like [H.265/2160p] are read with their real size, and no longer refused as SD. ([#3233](https://github.com/HolyArrs/HolyArrs/pull/3233), [#3184](https://github.com/HolyArrs/HolyArrs/issues/3184)) [@OleksiyPenkov]
- A movie kept only as an ISO in a Look only folder counts as that movie's copy. ([#3236](https://github.com/HolyArrs/HolyArrs/pull/3236), [#2441](https://github.com/HolyArrs/HolyArrs/issues/2441)) [@iNeXcf]
- Lists: a title from a Simkl list that could not be added is tried again at the next syncs. ([#3252](https://github.com/HolyArrs/HolyArrs/pull/3252), [#2896](https://github.com/HolyArrs/HolyArrs/issues/2896)) [@zeezey]
### Plugins
- Hymnarr 0.1.6 is new in the plugins list: it downloads the music from your Spotify and YouTube links. ([HolyArrs-Plugins#21](https://github.com/HolyArrs/HolyArrs-Plugins/pull/21)) [@Y4JS0N]

## [1.4.19] - 2026-12-28
### Changed
- A commentary track no longer counts as one of a movie's or episode's languages. A file that has your language only as commentary counts as missing it, so HolyArrs looks for a better copy. Files in your Library are read again bit by bit after updating. ([#2936](https://github.com/HolyArrs/HolyArrs/pull/2936), [#2933](https://github.com/HolyArrs/HolyArrs/issues/2933)) [@jcharette]
- "Titles to search each night" counts a whole season or album as one, so 20 covers up to 20 of them instead of one big album, and HD and 4K copies take turns. If you raised the number for this, lower it again. ([#3203](https://github.com/HolyArrs/HolyArrs/pull/3203), [#3031](https://github.com/HolyArrs/HolyArrs/issues/3031)) [rkon88]
### Fixed
- Save to device works for files linked to a streaming mount. ([#2708](https://github.com/HolyArrs/HolyArrs/pull/2708), [#3307](https://github.com/HolyArrs/HolyArrs/issues/3307)) [@maaximal]
- LimeTorrents finds shows again, also for an Indexer saved with its old address. ([#3108](https://github.com/HolyArrs/HolyArrs/pull/3108), [#2932](https://github.com/HolyArrs/HolyArrs/issues/2932)) [@iboros445] [@6spiderman]
- Import by hand and watched folders find the show when only a folder above the season folder names it, and no longer take an episode for a movie of the same name. ([#3022](https://github.com/HolyArrs/HolyArrs/pull/3022), [#3309](https://github.com/HolyArrs/HolyArrs/pull/3309), [#3021](https://github.com/HolyArrs/HolyArrs/issues/3021)) [@alexneo2003] [@jcharette]
- Import: Norwegian and Danish names match when a release writes ø and å as oe and aa. A "Boe" release stays with "Boe" when "Bø" is in the Library too. ([#3047](https://github.com/HolyArrs/HolyArrs/pull/3047), [#3313](https://github.com/HolyArrs/HolyArrs/pull/3313), [#3046](https://github.com/HolyArrs/HolyArrs/issues/3046)) [@mathiash98]
- Library: a movie or show you deleted but kept the files of finds its old folder when you add it again. ([#3205](https://github.com/HolyArrs/HolyArrs/pull/3205), [#3004](https://github.com/HolyArrs/HolyArrs/issues/3004))
- Shows without a TVDB or IMDb id are matched to releases by their TMDB id, and other apps can add a show with only that id. ([#2929](https://github.com/HolyArrs/HolyArrs/pull/2929), [#2928](https://github.com/HolyArrs/HolyArrs/issues/2928)) [@jcharette]
- Music: a server with only movies and shows no longer downloads music covers. They load once you have a music folder or open a music page. ([#3029](https://github.com/HolyArrs/HolyArrs/pull/3029), [#3017](https://github.com/HolyArrs/HolyArrs/issues/3017)) [@jcharette] [@jasonkim]
- Music pages keep all their rows while covers load for the first time, and switching Music on or off no longer needs a restart. ([#3029](https://github.com/HolyArrs/HolyArrs/pull/3029)) [@jcharette]
- Music: built-in sites find artists like AC/DC, Jay-Z and R.E.M. ([#3195](https://github.com/HolyArrs/HolyArrs/pull/3195), [#3165](https://github.com/HolyArrs/HolyArrs/issues/3165)) [@zeezey]
- Transmission takes magnets with a base32 hash, and magnets from sites that give no hash. ([#3132](https://github.com/HolyArrs/HolyArrs/pull/3132), [#3228](https://github.com/HolyArrs/HolyArrs/pull/3228), [#3129](https://github.com/HolyArrs/HolyArrs/issues/3129)) [@baptiste-gislot]
- Downloads: Remove works on a torrent right after its Version gets a new category, and leaves another app's torrent alone. ([#3225](https://github.com/HolyArrs/HolyArrs/pull/3225), [#3057](https://github.com/HolyArrs/HolyArrs/issues/3057))
- Email alerts work through mail relays that refuse a sender called localhost, such as Google Workspace's. ([#3229](https://github.com/HolyArrs/HolyArrs/pull/3229), [#3069](https://github.com/HolyArrs/HolyArrs/issues/3069)) [@cisxxc]
- Profilarr, TRaSH and imports: formats with a long list of release groups (up to 2,000 bytes) are no longer skipped. Sync or import again to get the skipped ones. ([#3157](https://github.com/HolyArrs/HolyArrs/pull/3157), [#3088](https://github.com/HolyArrs/HolyArrs/issues/3088)) [@zeezey] [@filippobaroni]
- Quality Rules: "Unsaved changes" only shows after a real change, and goes away when you put it back. ([#3234](https://github.com/HolyArrs/HolyArrs/pull/3234), [#3058](https://github.com/HolyArrs/HolyArrs/issues/3058))
- Backups: restoring checks the right file when the config folder has a # or ? in its path. ([#2990](https://github.com/HolyArrs/HolyArrs/pull/2990), [#2989](https://github.com/HolyArrs/HolyArrs/issues/2989)) [@zeezey]
- Indexers: a site that answers over https is no longer said to speak http. ([#3108](https://github.com/HolyArrs/HolyArrs/pull/3108)) [@iboros445]
### Plugins
- Soulseek (slskd) is updated to 0.2.8. ([HolyArrs-Plugins#3](https://github.com/HolyArrs/HolyArrs-Plugins/pull/3)) [@mbartsch]

## [1.4.18] - 2026-12-28
### Added
- Importing from Radarr turns on Keep complete for the movie collections it monitors, so their new movies keep coming. ([#2914](https://github.com/HolyArrs/HolyArrs/pull/2914), [#3291](https://github.com/HolyArrs/HolyArrs/pull/3291), [#2913](https://github.com/HolyArrs/HolyArrs/issues/2913)) [@zeezey]
- Import: a Sonarr alert set to On Import Complete comes over as an import alert. ([#2910](https://github.com/HolyArrs/HolyArrs/pull/2910), [#2909](https://github.com/HolyArrs/HolyArrs/issues/2909)) [@zeezey]
- arr API: connected apps hear which file was imported, with its path, release, languages, download and the files it replaced. The message for a sent download has its download id, which was always empty. ([#2912](https://github.com/HolyArrs/HolyArrs/pull/2912), [#3282](https://github.com/HolyArrs/HolyArrs/pull/3282), [#2911](https://github.com/HolyArrs/HolyArrs/issues/2911)) [@zeezey]
- A plugin that stopped because its folder was missing, for example a network share that came up late, starts by itself once the folder is back. ([#3292](https://github.com/HolyArrs/HolyArrs/pull/3292))
### Changed
- A movie or episode without any sound waits in Review, and the copy you have stays. Files already in the Library are checked once more after updating. A video with its sound in a file beside it is left alone. ([#3200](https://github.com/HolyArrs/HolyArrs/pull/3200), [#3332](https://github.com/HolyArrs/HolyArrs/pull/3332), [#3089](https://github.com/HolyArrs/HolyArrs/issues/3089)) [@filippobaroni] [@zeezey]
- Library import: a folder without a year whose title is already in the Library waits for you to pick the title. ([#3208](https://github.com/HolyArrs/HolyArrs/pull/3208), [#2968](https://github.com/HolyArrs/HolyArrs/issues/2968)) [Wideground]
- arr API: importing by hand over a file is sent as an upgrade, so apps with upgrades off, like Pulsarr, no longer announce it as new. ([#3282](https://github.com/HolyArrs/HolyArrs/pull/3282), [#2911](https://github.com/HolyArrs/HolyArrs/issues/2911)) [@zeezey]
### Fixed
- Music: importing an artist folder, or approving a request for another edition, no longer moves or deletes your files. ([#3274](https://github.com/HolyArrs/HolyArrs/pull/3274), [#3301](https://github.com/HolyArrs/HolyArrs/pull/3301), [#3273](https://github.com/HolyArrs/HolyArrs/issues/3273)) [@zeezey]
- A movie, episode or track you deleted by hand reads "Missing file" everywhere, and "Look for it" or "Get missing" fetches a new copy. ([#3180](https://github.com/HolyArrs/HolyArrs/pull/3180), [#3277](https://github.com/HolyArrs/HolyArrs/pull/3277), [#3104](https://github.com/HolyArrs/HolyArrs/issues/3104)) [@shandshellin] [@zeezey]
- Import: a file you switch off in qBittorrent, Transmission, Deluge or rTorrent before it has finished is no longer imported as complete, and no longer replaces a good copy. ([#3280](https://github.com/HolyArrs/HolyArrs/pull/3280), [#3294](https://github.com/HolyArrs/HolyArrs/pull/3294))
- Shows: episodes an Indexer lists under another season or number are found. When a search comes up empty, HolyArrs asks again by words and by running number. ([#3204](https://github.com/HolyArrs/HolyArrs/pull/3204), [#3096](https://github.com/HolyArrs/HolyArrs/issues/3096)) [@atrotter01]
- Shows: a pack you pick from one episode also imports the other missing episodes its files hold. ([#3209](https://github.com/HolyArrs/HolyArrs/pull/3209), [#3185](https://github.com/HolyArrs/HolyArrs/issues/3185)) [@OleksiyPenkov]
- Search no longer downloads a movie release that the import would refuse for its name or language. Releases you pick by hand import even when the name is off. ([#3206](https://github.com/HolyArrs/HolyArrs/pull/3206), [#2843](https://github.com/HolyArrs/HolyArrs/issues/2843)) [@AplAddict]
- Library import: a second copy of a movie or show is no longer matched to another title, and an ID like {tmdb-78} in a movie's file name counts. ([#3208](https://github.com/HolyArrs/HolyArrs/pull/3208), [#2968](https://github.com/HolyArrs/HolyArrs/issues/2968)) [Wideground]
- Movie files with a Plex tag like {edition-Final Cut} get that edition, also files already in your Library, and renaming keeps the tag. ([#3196](https://github.com/HolyArrs/HolyArrs/pull/3196), [#3007](https://github.com/HolyArrs/HolyArrs/issues/3007)) [@hunkydoris]
- Movies with a hyphen in the title and no year in the file name, like Spider-Man, keep their whole title. ([#3298](https://github.com/HolyArrs/HolyArrs/pull/3298), [#3297](https://github.com/HolyArrs/HolyArrs/issues/3297))
- A TMDB, IMDb or TVDB tag at the end of a file name is no longer read as the release group. ([#3293](https://github.com/HolyArrs/HolyArrs/pull/3293), [#3290](https://github.com/HolyArrs/HolyArrs/issues/3290))
- arr API: searching a show by title, for example from Doplarr, returns its TVDB id and seasons, so it can be requested. ([#3197](https://github.com/HolyArrs/HolyArrs/pull/3197), [#3043](https://github.com/HolyArrs/HolyArrs/issues/3043)) [@JyriLampio]
- The subtitle translator works with newer Claude and OpenAI models that refuse some settings or think before they answer. ([#2868](https://github.com/HolyArrs/HolyArrs/pull/2868), [#3281](https://github.com/HolyArrs/HolyArrs/pull/3281), [#2811](https://github.com/HolyArrs/HolyArrs/issues/2811)) [@stanleykinkelaar] [@jcharette]
- Plugins: a folder on a network share (NFS or SMB) stays chosen after a server restart or a move to another host. If a plugin is already stopped for this, open it and select Save once. ([#2756](https://github.com/HolyArrs/HolyArrs/pull/2756), [#3283](https://github.com/HolyArrs/HolyArrs/pull/3283), [#2742](https://github.com/HolyArrs/HolyArrs/issues/2742)) [@SpyrosPsarras]
- Import: a Sonarr that names folders like "Abandons, The (2025) - Season 1" keeps that naming, and one pattern HolyArrs can't use no longer stops the rest. ([#2876](https://github.com/HolyArrs/HolyArrs/pull/2876), [#3286](https://github.com/HolyArrs/HolyArrs/pull/3286), [#2875](https://github.com/HolyArrs/HolyArrs/issues/2875)) [@zeezey]
- Import: people from Seerr with both the movie and the show request permission, and old admins who come over as members, can request titles again. ([#2952](https://github.com/HolyArrs/HolyArrs/pull/2952), [#2951](https://github.com/HolyArrs/HolyArrs/issues/2951)) [@zeezey]
- Import: the lists on the import page are readable on phones again. ([#3291](https://github.com/HolyArrs/HolyArrs/pull/3291))

## [1.4.17] - 2026-12-28
### Added
- Shows moved from Sonarr: double-length episodes and specials that Sonarr numbers differently find their files, also when you move again, and searches ask for Sonarr's number too. ([#2721](https://github.com/HolyArrs/HolyArrs/pull/2721)) [@AplAddict]
- Import: a torrent indexer's seeding goal comes over from Sonarr, Radarr, Lidarr and Prowlarr. Season packs and discographies can have their own ratio. An Indexer with a goal only for packs leaves single files on the Downloader's goal. ([#2886](https://github.com/HolyArrs/HolyArrs/pull/2886), [#2885](https://github.com/HolyArrs/HolyArrs/issues/2885)) [@zeezey]
- Import: Prowlarr's search and grab limits, its RSS and search switches and its fewest seeders come along, from the app or a backup. A daily search limit still counts after a restart. ([#3030](https://github.com/HolyArrs/HolyArrs/pull/3030), [#3018](https://github.com/HolyArrs/HolyArrs/issues/3018)) [@jcharette] [@jasonkim]
### Changed
- Library: after HolyArrs deletes your Main copy's file, you can remove Main and your other Version takes its place, for movies and shows. ([#3210](https://github.com/HolyArrs/HolyArrs/pull/3210), [#1553](https://github.com/HolyArrs/HolyArrs/issues/1553), [#3261](https://github.com/HolyArrs/HolyArrs/issues/3261)) [@lantura] [MJ-83] [@Profane]
### Fixed
- A first start no longer fails on older Synology boxes (kernel 3.2). ([#3201](https://github.com/HolyArrs/HolyArrs/pull/3201), [#3086](https://github.com/HolyArrs/HolyArrs/issues/3086)) [@sergezai-data]
- Jellyfin: a watched show that is in a collection, or in two libraries, counts as watched again, so clean-up rules leave it alone. "Finished by" and "Last watched" rules now see plays they missed, so they may pick more titles. ([#3027](https://github.com/HolyArrs/HolyArrs/pull/3027), [#3243](https://github.com/HolyArrs/HolyArrs/pull/3243), [#3016](https://github.com/HolyArrs/HolyArrs/issues/3016)) [@jasonkim] [@jcharette]
- Tidy my folders leaves movies the Library already has where they are, with their trailers, subtitles and other copies. The import page only offers movies that would move. ([#3199](https://github.com/HolyArrs/HolyArrs/pull/3199), [#3114](https://github.com/HolyArrs/HolyArrs/issues/3114)) [@zeezey]
- Undo last tidy leaves movies you have since adopted where they are, and tells you why. ([#2918](https://github.com/HolyArrs/HolyArrs/pull/2918), [#2917](https://github.com/HolyArrs/HolyArrs/issues/2917)) [@zeezey]
- Deleting a season, album, show, movie or artist that stops part way, for example on a locked file, no longer leaves the deleted files listed. Delete again to finish. ([#2925](https://github.com/HolyArrs/HolyArrs/pull/2925), [#2924](https://github.com/HolyArrs/HolyArrs/issues/2924)) [@zeezey]
- Shows: a file that holds two episodes fills both when you pick it for one, and isn't downloaded twice. Episodes missed this way are repaired once after updating. ([#3094](https://github.com/HolyArrs/HolyArrs/pull/3094), [#2941](https://github.com/HolyArrs/HolyArrs/issues/2941)) [@andrewdunndev]
- Shows: changing Details from no longer puts files on the wrong episode, and shows moved from Sonarr keep the numbers Sonarr used. ([#3272](https://github.com/HolyArrs/HolyArrs/pull/3272))
- Live updates no longer reset what you are doing: the Downloads sheet keeps its scroll, seasons and episodes you left out of a request stay out, and open panels stay open. ([#2856](https://github.com/HolyArrs/HolyArrs/pull/2856), [#3263](https://github.com/HolyArrs/HolyArrs/pull/3263), [#2855](https://github.com/HolyArrs/HolyArrs/issues/2855)) [@SpyrosPsarras]
- Indexers: a pick limit now holds for every automatic download. Other indexers are still asked, and a title waiting for room says so. ([#3212](https://github.com/HolyArrs/HolyArrs/pull/3212), [#3056](https://github.com/HolyArrs/HolyArrs/issues/3056))
- Downloads: a pack is no longer removed while one of its episodes is still wanted and its file may only be in that pack. ([#3268](https://github.com/HolyArrs/HolyArrs/pull/3268))
- Import: a season pack keeps its download when a plugin hands it back with a video the show doesn't list, so the only copy isn't removed. ([#3192](https://github.com/HolyArrs/HolyArrs/pull/3192), [#3187](https://github.com/HolyArrs/HolyArrs/issues/3187))
- Import by hand: placing the last waiting video or episode of a Usenet download now clears it from the Downloader, with its files. ([#3262](https://github.com/HolyArrs/HolyArrs/pull/3262))
- Import: a movie you downloaded now imports when the release writes the two parts of its title the other way round. ([#3194](https://github.com/HolyArrs/HolyArrs/pull/3194), [#2969](https://github.com/HolyArrs/HolyArrs/issues/2969)) [Wideground]
- Music: albums with dotted names or HTML codes are found again, and an album is no longer refused because a single has the same name and year. ([#3198](https://github.com/HolyArrs/HolyArrs/pull/3198), [#2976](https://github.com/HolyArrs/HolyArrs/issues/2976)) [LucasSOUCHET]
- Shows and music: an upgrade that was cut off no longer gets stuck when the old copy can't go back. The import finishes, and the old copy waits in Recently deleted. ([#3207](https://github.com/HolyArrs/HolyArrs/pull/3207), [#3055](https://github.com/HolyArrs/HolyArrs/issues/3055))
- Downloads: the column headers show again on a wide screen, so you can sort, resize, reorder and pick columns. ([#3238](https://github.com/HolyArrs/HolyArrs/pull/3238), [#3303](https://github.com/HolyArrs/HolyArrs/pull/3303), [#3224](https://github.com/HolyArrs/HolyArrs/issues/3224)) [@TomasGalvao] [@wai-lau]
- Downloads: the status tabs have no grey strip behind them and line up with the table. ([#3304](https://github.com/HolyArrs/HolyArrs/pull/3304))
- Custom CSS now loads, applies as soon as you save it, and stays off in safe mode. ([#3278](https://github.com/HolyArrs/HolyArrs/pull/3278), [#3300](https://github.com/HolyArrs/HolyArrs/pull/3300), [#3264](https://github.com/HolyArrs/HolyArrs/issues/3264)) [@diegope] [@penica]
### Security
- Import: only the owner can keep somebody as admin in an import from Seerr or Overseerr, and an admin can't hand out permissions they don't have. ([GHSA-h35f-gj2x-6q62](https://github.com/HolyArrs/HolyArrs/security/advisories/GHSA-h35f-gj2x-6q62)) [@mandopatriot]
- Accounts: only the owner can change the request limits, qualities and folders of an admin or the owner. ([GHSA-x87c-php2-83g9](https://github.com/HolyArrs/HolyArrs/security/advisories/GHSA-x87c-php2-83g9)) [@mandopatriot]
### Plugins
- Fidelity is updated to 1.4.0. ([HolyArrs-Plugins#12](https://github.com/HolyArrs/HolyArrs-Plugins/pull/12)) [@atocqueville]
- Postarr is updated to 1.0.2. ([HolyArrs-Plugins#13](https://github.com/HolyArrs/HolyArrs-Plugins/pull/13)) [@ArChAnG3LsFuRy]
- Music Checks is updated to 0.18.4. ([HolyArrs-Plugins#14](https://github.com/HolyArrs/HolyArrs-Plugins/pull/14)) [@futureaeons]
- HolySubtitles is updated to 2.2.1. ([HolyArrs-Plugins#15](https://github.com/HolyArrs/HolyArrs-Plugins/pull/15)) [@mandopatriot]
- Jemplex is updated to 1.6.5. ([HolyArrs-Plugins#16](https://github.com/HolyArrs/HolyArrs-Plugins/pull/16)) [@jwiese997]
- Home Assistant Sync is updated to 0.4.8. ([HolyArrs-Plugins#17](https://github.com/HolyArrs/HolyArrs-Plugins/pull/17)) [@philliml74]

## [1.4.16] - 2026-12-27
### Added
- 20 more languages, for 100 in all: Assamese, Cebuano, Esperanto, Haitian Creole, Hausa, Igbo, Javanese, Kurdish (Kurmanji and Sorani), Kyrgyz, Lao, Malagasy, Odia, Scottish Gaelic, Sindhi, Somali, Sundanese, Tajik, Xhosa and Yoruba. No native speaker has read them yet, so corrections are welcome. ([#3090](https://github.com/HolyArrs/HolyArrs/pull/3090), [#3071](https://github.com/HolyArrs/HolyArrs/pull/3071), [#3072](https://github.com/HolyArrs/HolyArrs/pull/3072), [#3074](https://github.com/HolyArrs/HolyArrs/pull/3074), [#2955](https://github.com/HolyArrs/HolyArrs/issues/2955), [#2956](https://github.com/HolyArrs/HolyArrs/issues/2956), [#2957](https://github.com/HolyArrs/HolyArrs/issues/2957), [#2958](https://github.com/HolyArrs/HolyArrs/issues/2958))
- Status > About: the Why HolyArrs note says the name out loud, and a pirate tells you how. Crypto is a new way to support HolyArrs. ([#3158](https://github.com/HolyArrs/HolyArrs/pull/3158))
- Sign-in: friends can get [an address of their own](https://github.com/HolyArrs/HolyArrs/blob/main/docs/run/reverse-proxy.md#an-address-for-requests-only) with only Explore and requests. Set `HOLYARRS_REQUESTS_ADDR` and point your reverse proxy at it. ([#3163](https://github.com/HolyArrs/HolyArrs/pull/3163)) [@jcharette]
- Indexers: new built-in sites show up by themselves within minutes, without a HolyArrs update. ([#3176](https://github.com/HolyArrs/HolyArrs/pull/3176), [#3173](https://github.com/HolyArrs/HolyArrs/issues/3173))
- Indexers: ImmortalSeed and HD-Space are new built-in sites. They are experimental, so tell us if they work. ([#3177](https://github.com/HolyArrs/HolyArrs/pull/3177), [#3164](https://github.com/HolyArrs/HolyArrs/issues/3164)) [@sry9681]
### Changed
- Updates: pressing Update asks once, shows the real steps and reloads the page by itself on the new version. Going back uses the same screen, and a version you went back from can be installed again by hand. You see the new screen from the update after 1.4.16 on. ([#3160](https://github.com/HolyArrs/HolyArrs/pull/3160), [#3159](https://github.com/HolyArrs/HolyArrs/issues/3159))
- Skip sign-in at home goes by each device's own address. If HolyArrs asks you to sign in again, it can't tell your devices apart: use your password, or Forgot password? as the owner. Then open Settings > Sign-in > Local network, which says how to fix it. ([#3066](https://github.com/HolyArrs/HolyArrs/pull/3066))
- Going back to 1.4.15 needs the backup HolyArrs makes right before this update. With Settings > Backups > How often on Off it isn't kept, so select Back up now first. ([#3075](https://github.com/HolyArrs/HolyArrs/pull/3075))
- HolyArrs keeps a small hidden file, .holyarrs-folder-..., in your Library folders to notice a drive that is not mounted. Leave it there. If you put in a new, empty drive, select Use this drive in Settings > Libraries > Folders. ([#3075](https://github.com/HolyArrs/HolyArrs/pull/3075), [#1848](https://github.com/HolyArrs/HolyArrs/issues/1848)) [@sittingmongoose]
- Settings: saving the proxy asks for your password like the other sensitive settings, and a new type, host or port needs the proxy password typed again. An API key now needs the admin or all scope for it. Import can ask for your password too. ([#3102](https://github.com/HolyArrs/HolyArrs/pull/3102))
- Backups are much smaller on a large Library. They leave out details HolyArrs can fetch again, and jobs that finished more than 30 days ago are cleaned up once a day. ([#3142](https://github.com/HolyArrs/HolyArrs/pull/3142), [#2780](https://github.com/HolyArrs/HolyArrs/issues/2780)) [@misterdohl]
- Shows: adopting a show folder from a network drive can be 2 to 3 times faster, because HolyArrs reads four files at once. ([#2480](https://github.com/HolyArrs/HolyArrs/pull/2480), [#2479](https://github.com/HolyArrs/HolyArrs/issues/2479)) [@espensgr]
- Music: with your own MusicBrainz server (HOLYARRS_MUSICBRAINZ_URL), you can shorten the pause between lookups with HOLYARRS_MUSICBRAINZ_INTERVAL, for example 100ms. Adopting artists then goes much faster. musicbrainz.org itself always keeps one request a second. ([#2871](https://github.com/HolyArrs/HolyArrs/pull/2871), [#3146](https://github.com/HolyArrs/HolyArrs/pull/3146), [#2854](https://github.com/HolyArrs/HolyArrs/issues/2854)) [@GrahamJenkins]
### Fixed
- Clean-up rules: a rule for one Library folder no longer deletes a title that also has files in another. For such titles, use one rule for Every Library folder. A rule held back for picking too many titles may run now, so look at Leaving soon. ([#3024](https://github.com/HolyArrs/HolyArrs/pull/3024), [#3095](https://github.com/HolyArrs/HolyArrs/pull/3095), [#3008](https://github.com/HolyArrs/HolyArrs/issues/3008)) [@jcharette]
- Clean-up rules: a title stays while its files can't be seen, as on unmounted shares. Rules using watch history wait when a media server was not read for 48 hours, or none is left. If a server is gone for good, switch it off in Settings > Media servers. ([#3023](https://github.com/HolyArrs/HolyArrs/pull/3023), [#3105](https://github.com/HolyArrs/HolyArrs/pull/3105), [#3026](https://github.com/HolyArrs/HolyArrs/pull/3026), [#3113](https://github.com/HolyArrs/HolyArrs/pull/3113), [#3120](https://github.com/HolyArrs/HolyArrs/pull/3120), [#3009](https://github.com/HolyArrs/HolyArrs/issues/3009), [#3011](https://github.com/HolyArrs/HolyArrs/issues/3011)) [@jcharette]
- Clean-up rules: a movie or show that a rule deleted and you restored is no longer picked again. It comes back marked Never clean up this title, which you can turn off on its page. Episodes you restore are left alone by episode rules. ([#3025](https://github.com/HolyArrs/HolyArrs/pull/3025), [#3097](https://github.com/HolyArrs/HolyArrs/pull/3097), [#3120](https://github.com/HolyArrs/HolyArrs/pull/3120), [#3010](https://github.com/HolyArrs/HolyArrs/issues/3010)) [@jcharette]
- Library folders: nothing is put in a folder while its drive or share is not mounted, also when you just added it. Moves leave every file in its old place, and imports go on once the drive is back. In Docker, restart the container after you mount it. ([#3075](https://github.com/HolyArrs/HolyArrs/pull/3075), [#3131](https://github.com/HolyArrs/HolyArrs/pull/3131), [#1848](https://github.com/HolyArrs/HolyArrs/issues/1848)) [@sittingmongoose]
- Library: moving a movie out of a folder it shares with other movies no longer takes the others along. If an older version took one along, move that movie to the same Library folder too, and HolyArrs finds its files again. ([#3076](https://github.com/HolyArrs/HolyArrs/pull/3076), [#3003](https://github.com/HolyArrs/HolyArrs/issues/3003))
- Updates: an import that was cut off no longer stops every update with "still busy with 1 imports", and Remove works again for it. If you are stuck now, update once from outside the app: on Docker, pull the new image and start the container again. ([#3084](https://github.com/HolyArrs/HolyArrs/pull/3084), [#3054](https://github.com/HolyArrs/HolyArrs/issues/3054))
- Downloads: a restart mid-import no longer leaves a half copy that blocks the next try on a nearly full disk. An import refused for lack of space goes on once there is room. A Usenet season pack is no longer removed while an episode still waits for you. ([#3068](https://github.com/HolyArrs/HolyArrs/pull/3068), [#3119](https://github.com/HolyArrs/HolyArrs/pull/3119), [#3053](https://github.com/HolyArrs/HolyArrs/issues/3053))
- Themes show who really made them, with their description, and the right light and dark mark before you install them. The maker's name opens their GitHub profile, and Contact copies their email. Looking at the page no longer counts as a download of every theme. ([#3161](https://github.com/HolyArrs/HolyArrs/pull/3161), [#3171](https://github.com/HolyArrs/HolyArrs/pull/3171), [#3170](https://github.com/HolyArrs/HolyArrs/pull/3170), [#3175](https://github.com/HolyArrs/HolyArrs/pull/3175), [#3059](https://github.com/HolyArrs/HolyArrs/issues/3059), [#3167](https://github.com/HolyArrs/HolyArrs/issues/3167), [#3166](https://github.com/HolyArrs/HolyArrs/issues/3166), [#3174](https://github.com/HolyArrs/HolyArrs/issues/3174))
- Plugins: one whose details can't be loaded no longer shows HolyArrs as its author. ([#3172](https://github.com/HolyArrs/HolyArrs/pull/3172), [#3168](https://github.com/HolyArrs/HolyArrs/issues/3168))
- Sign-in: confirming your password no longer signs you out now and then. ([#3160](https://github.com/HolyArrs/HolyArrs/pull/3160))
- Import: a request from Seerr, Overseerr or Jellyseerr for a season that hasn't arrived stays open, and requests for other seasons of that show are no longer lost. If one came over as done before, remove it, read the app again and import again. ([#2999](https://github.com/HolyArrs/HolyArrs/pull/2999), [#3101](https://github.com/HolyArrs/HolyArrs/pull/3101), [#2998](https://github.com/HolyArrs/HolyArrs/issues/2998)) [@zeezey]
- Turned down releases stay turned down when an Indexer writes the name with other dots, spaces or capitals, also from an imported blocklist. Import finds the right episodes for a Sonarr blocklist and brings over movies TMDB merged. Those TMDB removed stay in Radarr, listed under Not imported. ([#2720](https://github.com/HolyArrs/HolyArrs/pull/2720), [#3111](https://github.com/HolyArrs/HolyArrs/pull/3111), [#3118](https://github.com/HolyArrs/HolyArrs/pull/3118)) [@AplAddict]
- Requests: shows already on disk are no longer requested again, for example from a Plex watchlist, unless a season is still airing. An anime request no longer runs without end, or crashes HolyArrs, when someone always gets both copies and the anime 4K copy is on Never. ([#3001](https://github.com/HolyArrs/HolyArrs/pull/3001), [#3110](https://github.com/HolyArrs/HolyArrs/pull/3110), [#3120](https://github.com/HolyArrs/HolyArrs/pull/3120), [#3080](https://github.com/HolyArrs/HolyArrs/pull/3080), [#3107](https://github.com/HolyArrs/HolyArrs/pull/3107), [#2981](https://github.com/HolyArrs/HolyArrs/issues/2981), [#3085](https://github.com/HolyArrs/HolyArrs/issues/3085)) [@wai-lau] [chesh]
- Requests: approved titles no longer go back to Waiting when the Library folder is slow to list (up to 5 minutes), and imports no longer wait for it. Approving some seasons of a show leaves waiting requests for its other seasons alone. ([#2822](https://github.com/HolyArrs/HolyArrs/pull/2822), [#3099](https://github.com/HolyArrs/HolyArrs/pull/3099), [#3101](https://github.com/HolyArrs/HolyArrs/pull/3101), [#2821](https://github.com/HolyArrs/HolyArrs/issues/2821)) [@jakedev796]
- Shows: when two episodes air on the same day, a release named by that date fills only the one it holds. Its episode name or "Part 2" decides; without either, you pick. If a file wrongly counts for both already, delete it and pick a release for each. ([#2950](https://github.com/HolyArrs/HolyArrs/pull/2950), [#3106](https://github.com/HolyArrs/HolyArrs/pull/3106), [#2949](https://github.com/HolyArrs/HolyArrs/issues/2949)) [@zeezey]
- Search: the nightly search no longer gets stuck on the same titles, such as episodes held by a leftover file or titles with tags no Indexer has. For shows set to Get a few episodes at a time, later episodes wait until the next are found. ([#3000](https://github.com/HolyArrs/HolyArrs/pull/3000), [#3112](https://github.com/HolyArrs/HolyArrs/pull/3112), [#2966](https://github.com/HolyArrs/HolyArrs/issues/2966)) [@wai-lau] [Wideground]
- Very large Libraries: Settings > Indexers opens much faster (it could fail after 20 seconds), Downloads shows posters almost at once, and Settings shows sooner what needs attention. On machines with over 3 GB of memory, busy moments take less processor time but up to about 400 MB more. ([#3140](https://github.com/HolyArrs/HolyArrs/pull/3140), [#3138](https://github.com/HolyArrs/HolyArrs/pull/3138), [#2759](https://github.com/HolyArrs/HolyArrs/pull/2759), [#3144](https://github.com/HolyArrs/HolyArrs/pull/3144), [#2781](https://github.com/HolyArrs/HolyArrs/issues/2781), [#2713](https://github.com/HolyArrs/HolyArrs/issues/2713), [#2412](https://github.com/HolyArrs/HolyArrs/issues/2412), [#2975](https://github.com/HolyArrs/HolyArrs/issues/2975)) [@misterdohl] [@sittingmongoose] [@jcharette] [Wideground]
- Without a graphics card, Home, Library, Requests and Settings scroll smoothly again in Chrome and similar browsers. Settings stays slower with a poster wall, particles or a backdrop. With transparency effects off in Windows or macOS, Chrome and Edge show no blur, making the Glass theme smooth too. ([#3083](https://github.com/HolyArrs/HolyArrs/pull/3083), [#3148](https://github.com/HolyArrs/HolyArrs/pull/3148), [#3116](https://github.com/HolyArrs/HolyArrs/pull/3116), [#3081](https://github.com/HolyArrs/HolyArrs/issues/3081), [#3126](https://github.com/HolyArrs/HolyArrs/issues/3126), [#3115](https://github.com/HolyArrs/HolyArrs/issues/3115)) [@SpyrosPsarras] [@jcharette]
- Long lists scroll better on slow computers: Requests, Reports, Explore with a filter, long seasons and artists with many albums draw only the rows on screen. Music loads smaller pictures where it shows them small. ([#3125](https://github.com/HolyArrs/HolyArrs/pull/3125), [#3137](https://github.com/HolyArrs/HolyArrs/pull/3137), [#3124](https://github.com/HolyArrs/HolyArrs/issues/3124)) [@jcharette]
- Import: while HolyArrs unpacks a movie that came as an archive, deleting, adding or importing by hand no longer has to wait. The preview for removing several titles opens without waiting too. ([#3150](https://github.com/HolyArrs/HolyArrs/pull/3150), [#3149](https://github.com/HolyArrs/HolyArrs/issues/3149)) [@jcharette]
- Large Libraries: the daily clean-up of stored details no longer holds up everything else, and works again on slow machines. A movie or show that starts playing no longer does either. The update page answers while HolyArrs checks for a new version. ([#3145](https://github.com/HolyArrs/HolyArrs/pull/3145), [#3143](https://github.com/HolyArrs/HolyArrs/issues/3143)) [@jcharette]
- Requests opens faster for people with long Plex watchlists, and the regular subtitle clean-up no longer holds up everything else. ([#3152](https://github.com/HolyArrs/HolyArrs/pull/3152), [#3151](https://github.com/HolyArrs/HolyArrs/issues/3151)) [@jcharette]
- Explore and New Music open right away while HolyArrs is saving something else. In other languages, Explore gets its row names faster on a large Library. ([#3154](https://github.com/HolyArrs/HolyArrs/pull/3154), [#3153](https://github.com/HolyArrs/HolyArrs/issues/3153)) [@jcharette]
- The web app does less needless work: in English it skips the translation lists when it opens, the first page is less work for the server, music covers you already saw are not downloaded again the next day, and Playback stops refreshing while its tab is hidden. ([#3123](https://github.com/HolyArrs/HolyArrs/pull/3123), [#3135](https://github.com/HolyArrs/HolyArrs/pull/3135), [#3121](https://github.com/HolyArrs/HolyArrs/pull/3121), [#3122](https://github.com/HolyArrs/HolyArrs/issues/3122), [#3134](https://github.com/HolyArrs/HolyArrs/issues/3134), [#3117](https://github.com/HolyArrs/HolyArrs/issues/3117)) [@jcharette]
- Web app: moving between pages asks the server for less, and a person's page loads only the pictures you can see instead of every film's. ([#3156](https://github.com/HolyArrs/HolyArrs/pull/3156), [#3155](https://github.com/HolyArrs/HolyArrs/issues/3155)) [@jcharette]
- Plugins: large plugin pages open again instead of showing "no such file". A plugin can send up to 20 MB at once; it was held to 1 MB. Pages with light text no longer turn white in the default dark theme. ([#3128](https://github.com/HolyArrs/HolyArrs/pull/3128), [#3139](https://github.com/HolyArrs/HolyArrs/pull/3139), [#3136](https://github.com/HolyArrs/HolyArrs/pull/3136))
- Small things: toolbars and tabs stay in place, phones show free space and time left on Downloads again, letters with marks above them (as in Hindi and Bangla) are no longer cut off, and Be or Mt in a title no longer makes a subtitle Belarusian or Maltese. ([#3083](https://github.com/HolyArrs/HolyArrs/pull/3083), [#3071](https://github.com/HolyArrs/HolyArrs/pull/3071), [#3090](https://github.com/HolyArrs/HolyArrs/pull/3090), [#2803](https://github.com/HolyArrs/HolyArrs/issues/2803)) [@SpyrosPsarras] [@mbartsch]
### Security
- Settings: the proxy can't be changed without confirming your password, and its saved password no longer goes along to another address. ([GHSA-8cjv-42hh-658p](https://github.com/HolyArrs/HolyArrs/security/advisories/GHSA-8cjv-42hh-658p), [#3102](https://github.com/HolyArrs/HolyArrs/pull/3102)) [@alexalex89]
- Sign-in: a home range no longer covers the container's own gateway address, so visitors from outside aren't taken as home. ([GHSA-4r62-x8r3-7gpr](https://github.com/HolyArrs/HolyArrs/security/advisories/GHSA-4r62-x8r3-7gpr), [#3066](https://github.com/HolyArrs/HolyArrs/pull/3066)) [@alexalex89]
- Downloads: removing a download with its files can no longer delete HolyArrs's own data folder. ([GHSA-6pj3-vvh3-734w](https://github.com/HolyArrs/HolyArrs/security/advisories/GHSA-6pj3-vvh3-734w), [#3073](https://github.com/HolyArrs/HolyArrs/pull/3073)) [@alexalex89]
- Subtitles: the subdl API key is no longer part of saved subtitles and jobs. If you use subdl, make a new key on its website after the update. ([GHSA-756x-8g29-mw6j](https://github.com/HolyArrs/HolyArrs/security/advisories/GHSA-756x-8g29-mw6j), [#3162](https://github.com/HolyArrs/HolyArrs/pull/3162)) [@SpyrosPsarras]

## [1.4.15] - 2026-12-25
### Added
- Five new languages: Belarusian, Irish, Luxembourgish, Maltese and Norwegian Nynorsk, 80 in all. No native speaker has read them yet, so corrections are welcome. ([#3006](https://github.com/HolyArrs/HolyArrs/pull/3006), [#2954](https://github.com/HolyArrs/HolyArrs/issues/2954))
### Changed
- HolyArrs opens in the first installed language your browser asks for, not in English. ([#3006](https://github.com/HolyArrs/HolyArrs/pull/3006), [#2954](https://github.com/HolyArrs/HolyArrs/issues/2954))
- Moving a title also moves its copies in Recently deleted, so the new drive needs room for them too. ([#3005](https://github.com/HolyArrs/HolyArrs/pull/3005), [#3038](https://github.com/HolyArrs/HolyArrs/pull/3038), [#2893](https://github.com/HolyArrs/HolyArrs/issues/2893)) [@zeezey]
- When the files of several titles are gone at once, rescanning one of them no longer marks it missing, because its drive may be away. Mark as missing in Check files against disk still does. ([#3039](https://github.com/HolyArrs/HolyArrs/pull/3039), [#2919](https://github.com/HolyArrs/HolyArrs/issues/2919)) [@zeezey]
### Fixed
- A move to another Library folder that fails puts the files back, and one that was cut off goes on after the start. ([#2892](https://github.com/HolyArrs/HolyArrs/pull/2892), [#3002](https://github.com/HolyArrs/HolyArrs/pull/3002), [#2891](https://github.com/HolyArrs/HolyArrs/issues/2891)) [@zeezey]
- A move between a pool and one of its own disks is refused. It used to delete the files. ([#3002](https://github.com/HolyArrs/HolyArrs/pull/3002))
- Copies in Recently deleted can still be restored after their title moved. ([#3005](https://github.com/HolyArrs/HolyArrs/pull/3005), [#3038](https://github.com/HolyArrs/HolyArrs/pull/3038), [#2893](https://github.com/HolyArrs/HolyArrs/issues/2893)) [@zeezey]
- An upgrade that was cut off no longer loses your old copy. ([#2900](https://github.com/HolyArrs/HolyArrs/pull/2900), [#3040](https://github.com/HolyArrs/HolyArrs/pull/3040), [#2899](https://github.com/HolyArrs/HolyArrs/issues/2899)) [@zeezey]
- A title stays in the Library when its other copy is on a share that is away. ([#2920](https://github.com/HolyArrs/HolyArrs/pull/2920), [#3039](https://github.com/HolyArrs/HolyArrs/pull/3039), [#2919](https://github.com/HolyArrs/HolyArrs/issues/2919)) [@zeezey]
- Clean-up rules: Never watched counts from the day the file arrived, not the day you added the title. Some titles can come off Leaving soon because of it, and a rule that was held back for picking too many titles can start to run. ([#2898](https://github.com/HolyArrs/HolyArrs/pull/2898), [#3012](https://github.com/HolyArrs/HolyArrs/pull/3012), [#2897](https://github.com/HolyArrs/HolyArrs/issues/2897)) [@zeezey]
- Clean-up rules: a longer wait also counts for titles already on Leaving soon. ([#2922](https://github.com/HolyArrs/HolyArrs/pull/2922), [#2994](https://github.com/HolyArrs/HolyArrs/pull/2994), [#2921](https://github.com/HolyArrs/HolyArrs/issues/2921)) [@zeezey]
- Clean-up rules: an empty wait no longer saves as 0 days. If a rule of yours says 0 days and you never typed that, set the days again. ([#2994](https://github.com/HolyArrs/HolyArrs/pull/2994))
- Season packs: files with plain names get the quality of their pack. If episodes you already have still say Better copy, save your Quality Rules once. ([#2906](https://github.com/HolyArrs/HolyArrs/pull/2906), [#3034](https://github.com/HolyArrs/HolyArrs/pull/3034), [#2905](https://github.com/HolyArrs/HolyArrs/issues/2905)) [@zeezey]
- Episodes like "The Real Thing" and "The Trailer" are read right, and 1920x800 in a movie's name is no season. ([#2908](https://github.com/HolyArrs/HolyArrs/pull/2908), [#2907](https://github.com/HolyArrs/HolyArrs/issues/2907)) [@zeezey]
- One show or music search keeps to an Indexer's limit. ([#2902](https://github.com/HolyArrs/HolyArrs/pull/2902), [#2901](https://github.com/HolyArrs/HolyArrs/issues/2901)) [@zeezey]
- A torrent no longer fails as too slow, or as stuck, because the computer slept or its Downloader was off. ([#2904](https://github.com/HolyArrs/HolyArrs/pull/2904), [#3037](https://github.com/HolyArrs/HolyArrs/pull/3037), [#2903](https://github.com/HolyArrs/HolyArrs/issues/2903)) [@zeezey]
- Deluge: categories with capital letters work. If an older version left a torrent there without its label, set the label in Deluge. ([#2807](https://github.com/HolyArrs/HolyArrs/pull/2807), [#3036](https://github.com/HolyArrs/HolyArrs/pull/3036), [#2778](https://github.com/HolyArrs/HolyArrs/issues/2778)) [@lvhaojie456] [@wai-lau]
- A broken NZB or torrent file is turned down at the first try, and HolyArrs searches again right away. ([#2935](https://github.com/HolyArrs/HolyArrs/pull/2935), [#2934](https://github.com/HolyArrs/HolyArrs/issues/2934)) [@jcharette]
- Dates no longer look like "2026 M09 9" in a language your browser doesn't know. ([#3006](https://github.com/HolyArrs/HolyArrs/pull/3006), [#2954](https://github.com/HolyArrs/HolyArrs/issues/2954))
### Security
- When one person searches a lot, everyone else's searches and title pages no longer wait behind them. ([GHSA-mj7m-p4fw-26r8](https://github.com/HolyArrs/HolyArrs/security/advisories/GHSA-mj7m-p4fw-26r8), [#3015](https://github.com/HolyArrs/HolyArrs/pull/3015)) [@Alien0ne]
- Plugin pages: an open page ends when you sign out or when the owner changes who may open it. ([GHSA-3gcf-q63q-gg29](https://github.com/HolyArrs/HolyArrs/security/advisories/GHSA-3gcf-q63q-gg29), [#3019](https://github.com/HolyArrs/HolyArrs/pull/3019)) [@deranjer]
- One person can send at most 120 requests a minute. People who approve requests have no limit. ([GHSA-8h23-7344-v84v](https://github.com/HolyArrs/HolyArrs/security/advisories/GHSA-8h23-7344-v84v), [#3020](https://github.com/HolyArrs/HolyArrs/pull/3020)) [@jcharette]
- Pages in another language load with less work, and health checks share one answer for a second. ([GHSA-8h23-7344-v84v](https://github.com/HolyArrs/HolyArrs/security/advisories/GHSA-8h23-7344-v84v), [#3020](https://github.com/HolyArrs/HolyArrs/pull/3020)) [@jcharette]
### Docs
- How to open HolyArrs to family and friends behind Caddy, Traefik, Nginx or Cloudflare Tunnel. ([#2946](https://github.com/HolyArrs/HolyArrs/pull/2946), [#3035](https://github.com/HolyArrs/HolyArrs/pull/3035), [#2945](https://github.com/HolyArrs/HolyArrs/issues/2945)) [@jcharette]

## [1.4.14] - 2026-12-24
### Added
- Change match: pick another movie, show or artist for a title. Your files, settings and history stay. ([#2842](https://github.com/HolyArrs/HolyArrs/pull/2842), [#2636](https://github.com/HolyArrs/HolyArrs/issues/2636)) [@oteissonniere]
- Media servers can have several path pairs, for libraries on more than one folder. ([#2388](https://github.com/HolyArrs/HolyArrs/pull/2388), [#2784](https://github.com/HolyArrs/HolyArrs/pull/2784), [#2337](https://github.com/HolyArrs/HolyArrs/issues/2337)) [@grtn91]
- Check files against disk also lists files marked missing earlier, with a button to look for them again. ([#2881](https://github.com/HolyArrs/HolyArrs/pull/2881), [#2709](https://github.com/HolyArrs/HolyArrs/issues/2709)) [@maaximal]
- The Match window in Downloads has a search box when more than 50 files wait. ([#2763](https://github.com/HolyArrs/HolyArrs/pull/2763), [#2890](https://github.com/HolyArrs/HolyArrs/pull/2890), [#2495](https://github.com/HolyArrs/HolyArrs/issues/2495)) [@sittingmongoose] [@jcharette]
- Plugins can use the graphics card in rootless Docker. ([#2509](https://github.com/HolyArrs/HolyArrs/pull/2509), [#2500](https://github.com/HolyArrs/HolyArrs/issues/2500)) [@roormonger]
### Changed
- A rescan skips unchanged files much faster. ([#2697](https://github.com/HolyArrs/HolyArrs/pull/2697), [#2688](https://github.com/HolyArrs/HolyArrs/issues/2688)) [@jcharette]
- Home and Library Stats count your Library again only when it changes. ([#2847](https://github.com/HolyArrs/HolyArrs/pull/2847), [#2939](https://github.com/HolyArrs/HolyArrs/pull/2939), [#2227](https://github.com/HolyArrs/HolyArrs/issues/2227), [#2713](https://github.com/HolyArrs/HolyArrs/issues/2713)) [@sittingmongoose] [@wai-lau]
- Settings opens faster on a big library. ([#2938](https://github.com/HolyArrs/HolyArrs/pull/2938), [#2359](https://github.com/HolyArrs/HolyArrs/issues/2359)) [@sittingmongoose]
- Title lists that didn't change load at once. ([#2761](https://github.com/HolyArrs/HolyArrs/pull/2761), [#2420](https://github.com/HolyArrs/HolyArrs/issues/2420)) [@jcharette]
- Season packs import faster, and the check for stuck imports stays quick with a long download history. ([#2700](https://github.com/HolyArrs/HolyArrs/pull/2700), [#2923](https://github.com/HolyArrs/HolyArrs/pull/2923), [#2688](https://github.com/HolyArrs/HolyArrs/issues/2688)) [@jcharette]
- The rename preview is faster. ([#2757](https://github.com/HolyArrs/HolyArrs/pull/2757), [#2398](https://github.com/HolyArrs/HolyArrs/issues/2398)) [@jcharette]
- Downloads, History, Storage and Video Codecs open faster on a big library. ([#2686](https://github.com/HolyArrs/HolyArrs/pull/2686), [#2698](https://github.com/HolyArrs/HolyArrs/pull/2698), [#2937](https://github.com/HolyArrs/HolyArrs/pull/2937), [#2699](https://github.com/HolyArrs/HolyArrs/pull/2699), [#2687](https://github.com/HolyArrs/HolyArrs/issues/2687), [#2397](https://github.com/HolyArrs/HolyArrs/issues/2397), [#2688](https://github.com/HolyArrs/HolyArrs/issues/2688)) [@jcharette]
- Music: Finish the set loads faster, and new files found on disk are saved faster. ([#2696](https://github.com/HolyArrs/HolyArrs/pull/2696), [#2703](https://github.com/HolyArrs/HolyArrs/pull/2703), [#2688](https://github.com/HolyArrs/HolyArrs/issues/2688)) [@jcharette]
- Pages for people with many credits load faster. ([#2697](https://github.com/HolyArrs/HolyArrs/pull/2697), [#2688](https://github.com/HolyArrs/HolyArrs/issues/2688)) [@jcharette]
- A hidden browser tab no longer keeps asking the server for news. ([#2692](https://github.com/HolyArrs/HolyArrs/pull/2692), [#2889](https://github.com/HolyArrs/HolyArrs/pull/2889), [#2693](https://github.com/HolyArrs/HolyArrs/pull/2693), [#2688](https://github.com/HolyArrs/HolyArrs/issues/2688)) [@jcharette]
- Checks for ready requests, file lookups and Downloader health need less work. ([#2702](https://github.com/HolyArrs/HolyArrs/pull/2702), [#2689](https://github.com/HolyArrs/HolyArrs/pull/2689), [#2691](https://github.com/HolyArrs/HolyArrs/pull/2691), [#2688](https://github.com/HolyArrs/HolyArrs/issues/2688)) [@jcharette]
- Trailers for different titles save side by side, up to three at once. ([#2696](https://github.com/HolyArrs/HolyArrs/pull/2696), [#2688](https://github.com/HolyArrs/HolyArrs/issues/2688)) [@jcharette]
- Test on Silo names the folders it can't find, so it can fail where it passed before. ([#2829](https://github.com/HolyArrs/HolyArrs/pull/2829), [#2497](https://github.com/HolyArrs/HolyArrs/issues/2497)) [@jparker80]
- File names and Library Stats use the main audio track, not the first one. Files you already have are read again bit by bit. ([#2832](https://github.com/HolyArrs/HolyArrs/pull/2832), [#2869](https://github.com/HolyArrs/HolyArrs/pull/2869), [#2549](https://github.com/HolyArrs/HolyArrs/issues/2549)) [@psykix] [@baptiste-gislot]
- arr API and HolyArrs API: saving a media server without its path pair keeps the pair. ([#2388](https://github.com/HolyArrs/HolyArrs/pull/2388)) [@grtn91]
### Fixed
- Many texts that stayed English now show in your language. ([#2878](https://github.com/HolyArrs/HolyArrs/pull/2878), [#2637](https://github.com/HolyArrs/HolyArrs/issues/2637)) [@nisodex]
- Files that name a season by its name land on the right episode, common in anime packs. ([#2849](https://github.com/HolyArrs/HolyArrs/pull/2849))
- A group named inside the last tag of a release, like "English - HONE)", is read. ([#2732](https://github.com/HolyArrs/HolyArrs/pull/2732)) [@AplAddict]
- Import: Raw-HD in a Sonarr or Radarr profile counts as 1080p TV. ([#2706](https://github.com/HolyArrs/HolyArrs/pull/2706)) [@AplAddict]
- A watched folder with thousands of files it leaves alone still imports new ones. ([#2697](https://github.com/HolyArrs/HolyArrs/pull/2697), [#2688](https://github.com/HolyArrs/HolyArrs/issues/2688)) [@jcharette]
- Downloads no longer wait forever for unpack space on Windows drives in WSL2 and on network shares. ([#2825](https://github.com/HolyArrs/HolyArrs/pull/2825), [#2712](https://github.com/HolyArrs/HolyArrs/issues/2712)) [@grtn91]
- Room for the import copy is kept on the Library drive, where the copy lands. ([#2836](https://github.com/HolyArrs/HolyArrs/pull/2836), [#2714](https://github.com/HolyArrs/HolyArrs/issues/2714)) [@grtn91]
- Music: linked tracks no longer show as unmatched. ([#2814](https://github.com/HolyArrs/HolyArrs/pull/2814), [#2648](https://github.com/HolyArrs/HolyArrs/issues/2648)) [@rkon88]
- Calendar no longer freezes when you switch to Whole Library. ([#2890](https://github.com/HolyArrs/HolyArrs/pull/2890), [#2495](https://github.com/HolyArrs/HolyArrs/issues/2495)) [@sittingmongoose]
- Download progress no longer throws away pages loaded ahead. ([#2693](https://github.com/HolyArrs/HolyArrs/pull/2693), [#2688](https://github.com/HolyArrs/HolyArrs/issues/2688)) [@jcharette]
- Missing Subtitles: the title search keeps up after a lost connection. ([#2851](https://github.com/HolyArrs/HolyArrs/pull/2851), [#2713](https://github.com/HolyArrs/HolyArrs/issues/2713)) [@sittingmongoose] [@wai-lau]
- Filter bars: even spacing, and they no longer scroll up and down. ([#2666](https://github.com/HolyArrs/HolyArrs/pull/2666), [#2870](https://github.com/HolyArrs/HolyArrs/pull/2870), [#2665](https://github.com/HolyArrs/HolyArrs/issues/2665)) [@ahatzz11]
- Users: Library access says that it also covers Explore and requests. ([#2860](https://github.com/HolyArrs/HolyArrs/pull/2860)) [@wlatic]
- The daily clean-up of saved lookups never replaces a newer one. ([#2819](https://github.com/HolyArrs/HolyArrs/pull/2819))

## [1.4.13] - 2026-12-24
### Added
- Music: a discography found by a search fills every wanted album, not just the first. ([#2824](https://github.com/HolyArrs/HolyArrs/pull/2824), [#2823](https://github.com/HolyArrs/HolyArrs/issues/2823))
- Missing Subtitles has a search box for titles instead of a long list. ([#2734](https://github.com/HolyArrs/HolyArrs/pull/2734)) [@wai-lau]
- A movie's page can change the audio languages of a Version you already have. ([#2800](https://github.com/HolyArrs/HolyArrs/pull/2800))
### Changed
- A large library opens much sooner after an update. ([#2744](https://github.com/HolyArrs/HolyArrs/pull/2744), [#2762](https://github.com/HolyArrs/HolyArrs/pull/2762), [#2606](https://github.com/HolyArrs/HolyArrs/issues/2606)) [@misterdohl] [@jcharette]
- Home, the Movies counts and Library Stats are rebuilt less often on big libraries. ([#2716](https://github.com/HolyArrs/HolyArrs/pull/2716), [#2723](https://github.com/HolyArrs/HolyArrs/pull/2723), [#2826](https://github.com/HolyArrs/HolyArrs/pull/2826), [#2713](https://github.com/HolyArrs/HolyArrs/issues/2713)) [@sittingmongoose] [@wai-lau]
- Explore and New & Popular check what is in your Library faster when you come back. ([#2724](https://github.com/HolyArrs/HolyArrs/pull/2724)) [@wai-lau]
- Missing Subtitles and Video Codecs load posters only for the rows on screen. ([#2729](https://github.com/HolyArrs/HolyArrs/pull/2729)) [@wai-lau]
- A file in none of your wanted languages is replaced by a release that has one, when Keep up to date is on. This also counts for imported Radarr rules with upgrades off. Turn Keep up to date off to stop it. ([#2668](https://github.com/HolyArrs/HolyArrs/pull/2668), [#2797](https://github.com/HolyArrs/HolyArrs/pull/2797), [#2653](https://github.com/HolyArrs/HolyArrs/issues/2653)) [@lantura] [@jcharette]
- When a Usenet release and a torrent are equal, Usenet wins. ([#2799](https://github.com/HolyArrs/HolyArrs/pull/2799), [#2641](https://github.com/HolyArrs/HolyArrs/issues/2641)) [@flaggz]
### Fixed
- An update installed from inside the app stays installed. It used to go back by itself after 90 seconds. ([#2833](https://github.com/HolyArrs/HolyArrs/pull/2833), [#2776](https://github.com/HolyArrs/HolyArrs/issues/2776))
- Going back to an older version brings your data from before the update back, after asking you. ([#2835](https://github.com/HolyArrs/HolyArrs/pull/2835), [#2774](https://github.com/HolyArrs/HolyArrs/issues/2774))
- Your own Release feed address decides the update notice. ([#2834](https://github.com/HolyArrs/HolyArrs/pull/2834), [#2775](https://github.com/HolyArrs/HolyArrs/issues/2775))
- The audio languages in your Quality Rules count when a release name shows only DUAL or MULTI. ([#2800](https://github.com/HolyArrs/HolyArrs/pull/2800), [#2541](https://github.com/HolyArrs/HolyArrs/issues/2541)) [@buonhobo]
- A copy named Criterion, Remastered or Theatrical no longer stops an upgrade. ([#2645](https://github.com/HolyArrs/HolyArrs/pull/2645), [#2817](https://github.com/HolyArrs/HolyArrs/pull/2817), [#2617](https://github.com/HolyArrs/HolyArrs/issues/2617)) [@psykix] [@baptiste-gislot]
- A file named like E42v2 keeps its version, so another group's v2 no longer replaces it. ([#2830](https://github.com/HolyArrs/HolyArrs/pull/2830))
- When a download fails, a release from an RSS Indexer that lost the pick earlier gets its turn. ([#2848](https://github.com/HolyArrs/HolyArrs/pull/2848))
- A release you already have is no longer downloaded again as a fixed version. ([#2733](https://github.com/HolyArrs/HolyArrs/pull/2733), [#2740](https://github.com/HolyArrs/HolyArrs/issues/2740)) [@AplAddict]
- A release you turn down is no longer sent or picked again, season packs too. ([#2816](https://github.com/HolyArrs/HolyArrs/pull/2816))
- An album keeps its wait when another album by the same artist is wanted too. ([#2796](https://github.com/HolyArrs/HolyArrs/pull/2796), [#2795](https://github.com/HolyArrs/HolyArrs/issues/2795))
- A 4K copy no longer downloads the same 1080p release as the title's other copy. ([#2657](https://github.com/HolyArrs/HolyArrs/pull/2657), [#2749](https://github.com/HolyArrs/HolyArrs/pull/2749), [#2655](https://github.com/HolyArrs/HolyArrs/issues/2655)) [@NotCavnfox]
- A search no longer sends a torrent that is already downloading. ([#2672](https://github.com/HolyArrs/HolyArrs/pull/2672), [#2750](https://github.com/HolyArrs/HolyArrs/pull/2750), [#2670](https://github.com/HolyArrs/HolyArrs/issues/2670)) [@art804] [@jcharette]
- A deleted movie or show no longer comes back on its own. ([#2671](https://github.com/HolyArrs/HolyArrs/pull/2671), [#2667](https://github.com/HolyArrs/HolyArrs/issues/2667)) [@oteissonniere] [@jcharette]
- A waiting show request keeps its seasons when someone adds an episode. ([#2728](https://github.com/HolyArrs/HolyArrs/pull/2728), [#2727](https://github.com/HolyArrs/HolyArrs/issues/2727)) [@andrewdunndev]
- Adding artists works while music requests are open. ([#2802](https://github.com/HolyArrs/HolyArrs/pull/2802))
- Usenet grabs from a home Prowlarr reach Decypharr. ([#2695](https://github.com/HolyArrs/HolyArrs/pull/2695), [#2690](https://github.com/HolyArrs/HolyArrs/issues/2690)) [@aravind598]
- Decypharr: a finished download clears without a false error, and Import again works the first time. ([#2798](https://github.com/HolyArrs/HolyArrs/pull/2798))
- Check releases: Pick and Files use the release you clicked. ([#2738](https://github.com/HolyArrs/HolyArrs/pull/2738), [#2718](https://github.com/HolyArrs/HolyArrs/pull/2718), [#2737](https://github.com/HolyArrs/HolyArrs/issues/2737), [#2711](https://github.com/HolyArrs/HolyArrs/issues/2711)) [@wai-lau] [@NightWinkle]
- Check releases: a good release no longer says it broke the rules. ([#2828](https://github.com/HolyArrs/HolyArrs/pull/2828), [#2827](https://github.com/HolyArrs/HolyArrs/issues/2827))
- Title page: the sections below no longer jump while a download runs. ([#2644](https://github.com/HolyArrs/HolyArrs/pull/2644), [#2815](https://github.com/HolyArrs/HolyArrs/pull/2815), [#2625](https://github.com/HolyArrs/HolyArrs/issues/2625)) [@psykix] [@baptiste-gislot]
- Subtitle languages removed from a video no longer stay listed after a rescan. ([#2680](https://github.com/HolyArrs/HolyArrs/pull/2680), [#2801](https://github.com/HolyArrs/HolyArrs/pull/2801), [#2679](https://github.com/HolyArrs/HolyArrs/issues/2679)) [@ahatzz11]
- Recyclarr and Profilarr can update Quality Rules that came from Import. ([#2719](https://github.com/HolyArrs/HolyArrs/pull/2719), [#2813](https://github.com/HolyArrs/HolyArrs/pull/2813), [#2704](https://github.com/HolyArrs/HolyArrs/issues/2704)) [@AplAddict]
- arr API: one language by its id and the download handling settings answer. ([#2656](https://github.com/HolyArrs/HolyArrs/pull/2656), [#2820](https://github.com/HolyArrs/HolyArrs/pull/2820), [#2654](https://github.com/HolyArrs/HolyArrs/issues/2654)) [@NotCavnfox]
- Single sign-on and connecting AI apps work under a URL base. ([#2685](https://github.com/HolyArrs/HolyArrs/pull/2685), [#2743](https://github.com/HolyArrs/HolyArrs/pull/2743), [#2684](https://github.com/HolyArrs/HolyArrs/issues/2684)) [@s17t] [@jcharette]
- Setup: Get started and Continue are in view and work in short windows. ([#2717](https://github.com/HolyArrs/HolyArrs/pull/2717), [#2760](https://github.com/HolyArrs/HolyArrs/pull/2760), [#2790](https://github.com/HolyArrs/HolyArrs/pull/2790), [#2620](https://github.com/HolyArrs/HolyArrs/issues/2620)) [@Syn1134] [@wai-lau]
- Setup: small text is easier to read in both themes. ([#2768](https://github.com/HolyArrs/HolyArrs/pull/2768), [#2790](https://github.com/HolyArrs/HolyArrs/pull/2790))
- Buttons over artwork blur what is behind them in Chrome and Edge. ([#2794](https://github.com/HolyArrs/HolyArrs/pull/2794))
- Saved artist data is no longer fetched again every day. ([#2818](https://github.com/HolyArrs/HolyArrs/pull/2818))
- Add a language: the guide and the word list open again. ([#2770](https://github.com/HolyArrs/HolyArrs/pull/2770))
### Security
- An indexer could see your Prowlarr address and API key when HolyArrs fetched an NZB through Prowlarr. It no longer can. If your Prowlarr can be opened from the internet, make a new API key there. ([#2793](https://github.com/HolyArrs/HolyArrs/pull/2793))
### Docs
- Why more files are below Good enough than on Sonarr's and Radarr's own list. ([#2812](https://github.com/HolyArrs/HolyArrs/pull/2812), [#2674](https://github.com/HolyArrs/HolyArrs/issues/2674)) [@AplAddict]

## [1.4.12] - 2026-12-20
### Added
- Built-in downloaders can be picked when you add a Downloader. ([#2611](https://github.com/HolyArrs/HolyArrs/pull/2611))
### Changed
- Home keeps your Library counts between changes, so Home opens faster. ([#2440](https://github.com/HolyArrs/HolyArrs/pull/2440)) [@jcharette]
- Explore loads artwork and backdrops only for titles that are ready. ([#2443](https://github.com/HolyArrs/HolyArrs/pull/2443)) [@jcharette]
- A Source's seed goal now reaches qBittorrent, Transmission and Deluge. ([#2460](https://github.com/HolyArrs/HolyArrs/pull/2460)) [@jcharette]
- An upgrade checks the edition of the copy you already have before it downloads. ([#2383](https://github.com/HolyArrs/HolyArrs/pull/2383)) [@jcharette]
- Downloads wait for free space to unpack, and say so while they wait. ([#2461](https://github.com/HolyArrs/HolyArrs/pull/2461)) [@grtn91]
- Download Handling hides settings for Downloader kinds you have not added. ([#2515](https://github.com/HolyArrs/HolyArrs/pull/2515)) [@sparecycles-dev]
- The missing-subtitles list can return ids only, for faster checks on TV shows. ([#2506](https://github.com/HolyArrs/HolyArrs/pull/2506)) [@jcharette]
### Fixed
- Long column headings in the music list wrap instead of overlapping. ([#2523](https://github.com/HolyArrs/HolyArrs/pull/2523), [#2522](https://github.com/HolyArrs/HolyArrs/pull/2522)) [@igno2k]
- Sort buttons over Indexers and Languages are big enough to tap on a phone. ([#2377](https://github.com/HolyArrs/HolyArrs/pull/2377), [#2376](https://github.com/HolyArrs/HolyArrs/pull/2376)) [@baptiste-gislot]
- A plugin's pages show in the order it registered them. ([#2590](https://github.com/HolyArrs/HolyArrs/pull/2590))
- Plugin details buttons wrap on a phone. ([#2585](https://github.com/HolyArrs/HolyArrs/pull/2585))
- The Explore trailer fills the hero to its edge. ([#2603](https://github.com/HolyArrs/HolyArrs/pull/2603))
- The file lock card folds as soon as Allow is saved. ([#2608](https://github.com/HolyArrs/HolyArrs/pull/2608))
- The network lock warning says the check failed instead of blaming an old kernel. ([#2598](https://github.com/HolyArrs/HolyArrs/pull/2598))
- Joined text keeps the space before its dot. ([#2587](https://github.com/HolyArrs/HolyArrs/pull/2587))
### Docs
- The plugin docs say a page `sidebar` is refused before 1.4.1. ([#2382](https://github.com/HolyArrs/HolyArrs/pull/2382)) [@mandopatriot]

## [1.4.11] - 2026-12-20
### Changed
- Big libraries open much faster. The Movies filter counts are kept between sorts and visits, and the Home counts, Explore art, Just arrived row, New & Popular page and Playback history load far quicker. ([#2451](https://github.com/HolyArrs/HolyArrs/pull/2451), [#2447](https://github.com/HolyArrs/HolyArrs/pull/2447), [#2450](https://github.com/HolyArrs/HolyArrs/pull/2450), [#2501](https://github.com/HolyArrs/HolyArrs/pull/2501), [#2503](https://github.com/HolyArrs/HolyArrs/pull/2503)) [@jcharette] [@sittingmongoose]
- Settings opens without reading every title when no source searches on its own. ([#2599](https://github.com/HolyArrs/HolyArrs/pull/2599))
- The Calendar List view draws only the days you see, and the calendar reads dates faster. ([#2507](https://github.com/HolyArrs/HolyArrs/pull/2507), [#2508](https://github.com/HolyArrs/HolyArrs/pull/2508)) [@jcharette]
- Pages switch and sort faster. The top bar no longer makes the browser recheck the whole page, and Home keeps its System board quiet until you open it. ([#2496](https://github.com/HolyArrs/HolyArrs/pull/2496)) [@sittingmongoose] [@jcharette]
- First run fills in your Library folders from the folders HolyArrs can see. ([#2613](https://github.com/HolyArrs/HolyArrs/pull/2613))
### Fixed
- Library numbers are right: trailers no longer count as movie files, shared file sizes are added once, and missing files are not counted. ([#2601](https://github.com/HolyArrs/HolyArrs/pull/2601))
- "More than one copy" finds every TV show with extra copies. ([#2600](https://github.com/HolyArrs/HolyArrs/pull/2600))
- Plugin buttons wrap on a phone and no longer cover the plugin's name. ([#2530](https://github.com/HolyArrs/HolyArrs/pull/2530)) [@atocqueville] [@mandopatriot] [@baptiste-gislot]
- The Downloads details sheet scrolls as a whole on a phone. ([#2532](https://github.com/HolyArrs/HolyArrs/pull/2532)) [@golgoth85] [@baptiste-gislot]
- Appearance no longer scrolls sideways on a phone. ([#2373](https://github.com/HolyArrs/HolyArrs/pull/2373)) [@baptiste-gislot]
- About windows on person and artist pages are readable in light mode. ([#2570](https://github.com/HolyArrs/HolyArrs/pull/2570)) [@wlatic]
- Installed plugins keep running when they leave the plugin list. Changed files and blocked plugins still stop them. ([#2651](https://github.com/HolyArrs/HolyArrs/pull/2651))

## [1.4.10] - 2026-12-19
### Added
- Admins can now see Currently Playing. Only the owner can change or clear it. ([#2471](https://github.com/HolyArrs/HolyArrs/issues/2471)) [@revog]
- Remove on finished and failed jobs of a read-only downloader now hides them from Downloads. The downloader keeps them. ([#2547](https://github.com/HolyArrs/HolyArrs/issues/2547))
### Fixed
- French titles are found when you search by name. ([#2526](https://github.com/HolyArrs/HolyArrs/issues/2526)) [@alexbaril1410-stack] [@wlatic]
- Saving a pick rule that matches by specs works again. ([#2350](https://github.com/HolyArrs/HolyArrs/issues/2350)) [@PipeSick]
- German releases on Newznab indexers with language sections are found. ([#2483](https://github.com/HolyArrs/HolyArrs/issues/2483)) [@david-stefan-hermann]
- Dolby Digital Plus, TrueHD, DTS and Atmos pick rules score releases whose indexer lists the audio. ([#2374](https://github.com/HolyArrs/HolyArrs/issues/2374)) [@lantura]
- A batch with its episode range right after the title is read correctly. ([#2465](https://github.com/HolyArrs/HolyArrs/issues/2465)) [@wai-lau]
- Season and episode numbers written with the Cyrillic letter х are read. ([#2362](https://github.com/HolyArrs/HolyArrs/issues/2362)) [@hateitwtf] [@wai-lau]
- Plex watch history keeps reading past music entries. ([#2475](https://github.com/HolyArrs/HolyArrs/issues/2475)) [@igno2k]
- Calendar hides albums, shows and movies of a part that is turned off. ([#2409](https://github.com/HolyArrs/HolyArrs/issues/2409)) [@kabatp]
- Home says "No files in your Library yet" instead of a bare 0 B. ([#2499](https://github.com/HolyArrs/HolyArrs/issues/2499)) [@cjannarbor]
- The account page no longer crashes in dev mode. ([#2554](https://github.com/HolyArrs/HolyArrs/issues/2554)) [@grtn91]

## [1.4.9] - 2026-12-19
### Added
- Skip Releases that don't name the audio language is a new Search setting. Off by default, names that show the language still rank first. ([#2541](https://github.com/HolyArrs/HolyArrs/issues/2541)) [@buonhobo]
- Music has a Deleted tracks choice: leave, stop looking or look again. Look again is the default. ([#2525](https://github.com/HolyArrs/HolyArrs/issues/2525)) [@rkon88]
- Kodi shows in the People account picker as the owner's, with its profile name. ([#2535](https://github.com/HolyArrs/HolyArrs/issues/2535)) [@flaggz]
### Fixed
- Deleting a title moves its files instead of copying them. ([#2435](https://github.com/HolyArrs/HolyArrs/issues/2435)) [@mrinkognito76]
- A title search no longer waits out a dead connection to the metadata server. ([#2469](https://github.com/HolyArrs/HolyArrs/issues/2469)) [@wai-lau]
- subdl finds normal subtitles again, not only hearing-impaired ones. ([#2445](https://github.com/HolyArrs/HolyArrs/issues/2445)) [@Blasg2]
- A movie from the release group Extra is the movie, not an extra. ([#2356](https://github.com/HolyArrs/HolyArrs/issues/2356)) [@sittingmongoose]
- Releases tagged .heb keep their group and no longer read as Hebrew audio. ([#2550](https://github.com/HolyArrs/HolyArrs/issues/2550)) [@psykix] [@wlatic]
- File names keep Atmos for E-AC-3 and TrueHD audio. ([#2549](https://github.com/HolyArrs/HolyArrs/issues/2549)) [@wlatic]
- Media servers hear about imports, renames and deletes in a flat movie Library folder. ([#2403](https://github.com/HolyArrs/HolyArrs/issues/2403)) [@igno2k]
- A stalled season pack or album is paused once its replacement shows. ([#2581](https://github.com/HolyArrs/HolyArrs/issues/2581))
- Kodi library updates no longer cancel each other or go to folders Kodi doesn't know. ([#2534](https://github.com/HolyArrs/HolyArrs/issues/2534)) [@flaggz]
- An artist's expanded edition albums are found, and a song links back to its album. ([#2484](https://github.com/HolyArrs/HolyArrs/issues/2484)) [@LordGennai]
- OIDC setup says when the callback address is not https://, and Sign-in settings warn about an http:// one. ([#2478](https://github.com/HolyArrs/HolyArrs/issues/2478)) [@santi8ago8] [@grtn91] [@jcharette]

## [1.4.8] - 2026-12-19
### Changed
- The app now calls the metadata server's /metadata/v1/ address directly, with no old addresses left. ([#2582](https://github.com/HolyArrs/HolyArrs/pull/2582))
### Fixed
- A dead torrent no longer holds every new download. ([#2473](https://github.com/HolyArrs/HolyArrs/pull/2473)) [@wai-lau]
- Torrents that died partway no longer hold every stall clock. ([#2492](https://github.com/HolyArrs/HolyArrs/pull/2492)) [@Nviviri] [@wai-lau]
- A stalled download that pauses or queues still imports when it finishes. ([#2454](https://github.com/HolyArrs/HolyArrs/pull/2454)) [@jcharette]
- Failed attempts replaced by a newer one leave Problems. ([#2457](https://github.com/HolyArrs/HolyArrs/pull/2457)) [@jcharette]
- SABnzbd waiting, paused and forced jobs show the right state. ([#2576](https://github.com/HolyArrs/HolyArrs/pull/2576))
- A stalled qBittorrent job is paused once its replacement shows. ([#2511](https://github.com/HolyArrs/HolyArrs/pull/2511)) [@Trauma-Mama]
- qBittorrent 5.3 accepts the seed goal again. ([#2521](https://github.com/HolyArrs/HolyArrs/pull/2521)) [@SpyrosPsarras]
- Failed Usenet jobs are removed with their files. ([#2513](https://github.com/HolyArrs/HolyArrs/pull/2513)) [@jcharette]
- Single-file torrents from Decypharr import. ([#2577](https://github.com/HolyArrs/HolyArrs/pull/2577))
- Usenet videos with scrambled names import. ([#2564](https://github.com/HolyArrs/HolyArrs/pull/2564)) [@wlatic]
- A season pack with an extra file keeps its download. ([#2580](https://github.com/HolyArrs/HolyArrs/pull/2580))
- A Remastered or Theatrical copy no longer stops an upgrade. ([#2519](https://github.com/HolyArrs/HolyArrs/pull/2519)) [@SpyrosPsarras]
- Season packs fetch episode 1 before episode 2. ([#2468](https://github.com/HolyArrs/HolyArrs/pull/2468)) [@wai-lau]
- The false "Metadata server is down" banner and blank music genre tiles are fixed. ([#2582](https://github.com/HolyArrs/HolyArrs/pull/2582))

## [1.4.7] - 2026-12-18
### Changed
- HolyArrs now reads metadata from api.holyarrs.com/metadata/v1. Every version before 1.4.7 must update to keep getting names, pictures and charts. ([#2560](https://github.com/HolyArrs/HolyArrs/pull/2560))
### Fixed
- Music genre tiles open again with the new metadata address. ([#2562](https://github.com/HolyArrs/HolyArrs/pull/2562))
- The saved indexer list is now indexers.json, matching the add-on name. ([#2569](https://github.com/HolyArrs/HolyArrs/pull/2569))

## [1.4.6] - 2026-12-18
### Added
- `HOLYARRS_OFFLINE=on` stops every call to HolyArrs's own servers: metadata, add-on and app updates, the install count and the public address check. Plugins don't start while it is on. Install, Update and Refresh on Plugins, Themes and Languages are turned off and say why. Your indexers, download clients and media servers keep working. ([#2539](https://github.com/HolyArrs/HolyArrs/pull/2539))
- `HOLYARRS_ADDON_UPDATES=off` stops the automatic plugin, language and indexer list checks; the blocklist is still checked. **Refresh** on Add-ons still checks. ([#2539](https://github.com/HolyArrs/HolyArrs/pull/2539))
- **Status** shows whether Metadata, Add-on updates and App update checks are on. ([#2539](https://github.com/HolyArrs/HolyArrs/pull/2539))
### Changed
- Add-ons (plugins, themes, languages and indexers) now all download from one address, api.holyarrs.com/addons. ([#2531](https://github.com/HolyArrs/HolyArrs/pull/2531))
### Fixed
- Offline mode and the Languages page work as described. ([#2546](https://github.com/HolyArrs/HolyArrs/pull/2546))
## [1.4.5] - 2026-12-17
### Changed
- A big look-and-feel pass: every page is cleaner, calmer and finally consistent. ([#2464](https://github.com/HolyArrs/HolyArrs/issues/2464))
- One calm top bar on every page, blended into the sidebar. ([#2464](https://github.com/HolyArrs/HolyArrs/issues/2464))
- Boxes, buttons and corners match, so the app feels like one piece. ([#2464](https://github.com/HolyArrs/HolyArrs/issues/2464))
- History reads cleaner, with details right where you click. ([#2464](https://github.com/HolyArrs/HolyArrs/issues/2464))
- History details open right inside the row. ([#2482](https://github.com/HolyArrs/HolyArrs/issues/2482))
- Sign-ins fold by the hour and open in place. ([#2482](https://github.com/HolyArrs/HolyArrs/issues/2482))
- Failed History rows say what went wrong in plain words. ([#2482](https://github.com/HolyArrs/HolyArrs/issues/2482))
- Downloads has a taller header, even spacing and counts inline. ([#2482](https://github.com/HolyArrs/HolyArrs/issues/2482))
- Movies, TV shows and Music share one toolbar look. ([#2482](https://github.com/HolyArrs/HolyArrs/issues/2482))
- Calendar cards are all the same width. ([#2482](https://github.com/HolyArrs/HolyArrs/issues/2482))
- Status and Requests tabs use the same shapes. ([#2482](https://github.com/HolyArrs/HolyArrs/issues/2482))
- Plugin pages scroll like the rest of the app. ([#2482](https://github.com/HolyArrs/HolyArrs/issues/2482))
### Fixed
- Versions stays hidden on a movie with no file yet. ([#2482](https://github.com/HolyArrs/HolyArrs/issues/2482))
- Explore and Popular type bars no longer jump on load. ([#2482](https://github.com/HolyArrs/HolyArrs/issues/2482))
## [1.4.4] - 2026-12-16
### Added
- A Kid account's series search follows its age limit. ([#2389](https://github.com/HolyArrs/HolyArrs/issues/2389)) [@antoinegaubil]
- An import check only lets in the files it looked at. ([#2391](https://github.com/HolyArrs/HolyArrs/issues/2391)) [@PipeSick]
- A required import check holds downloads while its plugin is off. ([#2393](https://github.com/HolyArrs/HolyArrs/issues/2393)) [@PipeSick]
### Fixed
- One member's lookups and searches no longer hold up everyone else's. ([#2390](https://github.com/HolyArrs/HolyArrs/issues/2390)) [@antoinegaubil]
- Previewing a big rename no longer freezes the browser. ([#2425](https://github.com/HolyArrs/HolyArrs/issues/2425))
- Apps using the arr API get History pages much faster. ([#2415](https://github.com/HolyArrs/HolyArrs/issues/2415))
- Calendar opens faster on big libraries. ([#2417](https://github.com/HolyArrs/HolyArrs/issues/2417))
- Import check plugins can read files unpacked from zip and 7z. ([#2410](https://github.com/HolyArrs/HolyArrs/issues/2410))
- A title's search list opens fast with a long job history. ([#2424](https://github.com/HolyArrs/HolyArrs/issues/2424))
- Live Downloads updates do less work. ([#2416](https://github.com/HolyArrs/HolyArrs/issues/2416))

## [1.4.3] - 2026-12-16
### Added
- Bring your Plex playback history over from Tautulli. ([#1128](https://github.com/HolyArrs/HolyArrs/issues/1128)) [@spupuz]
- Filter Explore by country of origin. ([#2162](https://github.com/HolyArrs/HolyArrs/issues/2162)) [@w4rc0n]
- Tick several values in one Downloads filter. ([#2284](https://github.com/HolyArrs/HolyArrs/issues/2284)) [@Harybo]
- TorrentLeech is built in. ([#2313](https://github.com/HolyArrs/HolyArrs/issues/2313)) [@lightningdocfd]
### Fixed
- Movies loads faster on very big Libraries. ([#2227](https://github.com/HolyArrs/HolyArrs/issues/2227)) [@sittingmongoose] [@jcharette]
- Approved requests and Below good enough read as what they are. ([#2297](https://github.com/HolyArrs/HolyArrs/issues/2297)) [@grtn91]
- Adopted files are checked against imported Pick rules. Some titles may now look for a better copy. ([#2295](https://github.com/HolyArrs/HolyArrs/issues/2295)) [@grtn91]
- Renaming uses the audio codec found in the file. ([#2290](https://github.com/HolyArrs/HolyArrs/issues/2290)) [@ahatzz11]
- Files with more than 128 tracks are read. ([#2286](https://github.com/HolyArrs/HolyArrs/issues/2286)) [@lantura]
- Import works on NFS shares that refuse the system file copy. ([#2261](https://github.com/HolyArrs/HolyArrs/issues/2261)) [@Rodgorth]
- A finished torrent imports even when Deluge removes it at its ratio. ([#1751](https://github.com/HolyArrs/HolyArrs/issues/1751)) [chesh]
- NZBGet 21.1 finds the download HolyArrs just added. ([#2331](https://github.com/HolyArrs/HolyArrs/issues/2331))
- A file that is not an NZB is read once, and NZBGet takes .nzb.gz. ([#2312](https://github.com/HolyArrs/HolyArrs/issues/2312)) [@almostepic89]
- Chosen albums are sent before queued searches. ([#2236](https://github.com/HolyArrs/HolyArrs/issues/2236)) [@vapermonkey]
- A site cookie is never sent over plain http. ([#2346](https://github.com/HolyArrs/HolyArrs/issues/2346)) [@wai-lau]
- Settings show dangerous downloads are always turned down. ([#2353](https://github.com/HolyArrs/HolyArrs/issues/2353))
- Packs named S01 & S02 count as both seasons. ([#2326](https://github.com/HolyArrs/HolyArrs/issues/2326)) [@wai-lau]
- An episode whose download failed is searched again. ([#2329](https://github.com/HolyArrs/HolyArrs/issues/2329)) [@wai-lau]
- A second season takes the next pack when one is taken. ([#2332](https://github.com/HolyArrs/HolyArrs/issues/2332)) [@wai-lau]
- Previously chosen releases no longer show as Chosen and Sent. ([#2296](https://github.com/HolyArrs/HolyArrs/issues/2296)) [@grtn91]
- Each Silo profile is its own watch account. ([#2289](https://github.com/HolyArrs/HolyArrs/issues/2289)) [@sparecycles-dev]
- History says when Silo rejects a folder scan. ([#2336](https://github.com/HolyArrs/HolyArrs/issues/2336)) [@grtn91]
- More text is translated, and age ratings follow your country. ([#2220](https://github.com/HolyArrs/HolyArrs/issues/2220)) [@nisodex]
- A removed theme no longer overrides other themes. ([#2301](https://github.com/HolyArrs/HolyArrs/issues/2301)) [@ArChAnG3LsFuRy]
- A plugin's version link opens its real release page. ([#2293](https://github.com/HolyArrs/HolyArrs/issues/2293))
### Changed
- Advanced sections say what is inside. ([#2305](https://github.com/HolyArrs/HolyArrs/issues/2305)) [@sparecycles-dev]

## [1.4.2] - 2026-12-15
### Added
- TorrentDay is built in, and signs in with your browser cookie. ([#2245](https://github.com/HolyArrs/HolyArrs/issues/2245)) [@lightningdocfd]
- Playback counts per Library for Plex, Jellyfin and Emby. ([#1128](https://github.com/HolyArrs/HolyArrs/issues/1128)) [@spupuz]
- Plugins can use your graphics card, once you approve it. ([#2268](https://github.com/HolyArrs/HolyArrs/issues/2268)) [@roormonger]
- Shows list their episodes and how many are in the Library. ([#1990](https://github.com/HolyArrs/HolyArrs/issues/1990)) [@thommonz]
- Personal view: request status on Home, watch history in picks. ([#1280](https://github.com/HolyArrs/HolyArrs/issues/1280)) [@NotCavnfox]
- Plugins can work on a download before it is imported. ([#2273](https://github.com/HolyArrs/HolyArrs/issues/2273)) [@roormonger]
- Plugins can change new files after import. ([#2256](https://github.com/HolyArrs/HolyArrs/issues/2256)) [@baptiste-gislot]
### Fixed
- Movies and Home load faster on very big Libraries. ([#2227](https://github.com/HolyArrs/HolyArrs/issues/2227)) [@jcharette] [@sittingmongoose]
- A title on the Never-add list can be allowed again. ([#2258](https://github.com/HolyArrs/HolyArrs/issues/2258)) [@jt196]
- Removed titles no longer block deleting a Pick rule. ([#2257](https://github.com/HolyArrs/HolyArrs/issues/2257)) [@daviddu26]
- Sonarr imports place files that TMDB names only Episode N. ([#2274](https://github.com/HolyArrs/HolyArrs/issues/2274)) [@tydude001]
- A qBittorrent Fails answer turns the release down. ([#2259](https://github.com/HolyArrs/HolyArrs/issues/2259)) [@espensgr]
- A download's Log shows only its own events. ([#2265](https://github.com/HolyArrs/HolyArrs/issues/2265))
- A healthy Indexer no longer shows Needs attention. ([#2232](https://github.com/HolyArrs/HolyArrs/issues/2232)) [@grtn91]
- RSS monitoring is explained and its warning is translated. ([#2234](https://github.com/HolyArrs/HolyArrs/issues/2234)) [@grtn91]
- Folders and Storage show in Settings navigation. ([#2233](https://github.com/HolyArrs/HolyArrs/issues/2233)) [@grtn91]
- The top bar reaches the edges on very wide screens. ([#2235](https://github.com/HolyArrs/HolyArrs/issues/2235)) [@grtn91]
- TheTVDB can be picked in Details from without an own key. ([#2254](https://github.com/HolyArrs/HolyArrs/issues/2254)) [@BuzzMoody]
- Language and type pickers are readable in Settings. ([#2231](https://github.com/HolyArrs/HolyArrs/issues/2231)) [@grtn91]
- Unmatched files name the closest song and offer a next step. ([#2266](https://github.com/HolyArrs/HolyArrs/issues/2266))
- A plugin's version link opens its real release page. ([#2293](https://github.com/HolyArrs/HolyArrs/issues/2293))

## [1.4.1] - 2026-12-14
### Added
- Built-in sites can sign in with your browser cookie, like TorrentDay. ([#2245](https://github.com/HolyArrs/HolyArrs/issues/2245)) [@lightningdocfd]
- Season packs can import each episode as soon as it finishes. ([#993](https://github.com/HolyArrs/HolyArrs/issues/993)) [@wai-lau] [@misterdohl]
- Watch playback from Jellyfin and Emby, with all servers together. ([#1128](https://github.com/HolyArrs/HolyArrs/issues/1128)) [@spupuz]
- Owners can pin plugin pages to the sidebar and pick where. ([#2147](https://github.com/HolyArrs/HolyArrs/issues/2147)) [@merlinmarijn]
- The list stays fast, even with many jobs waiting. ([#2182](https://github.com/HolyArrs/HolyArrs/issues/2182)) [@jcharette]
- My Stuff filter, and an optional personal Calendar for members. ([#1280](https://github.com/HolyArrs/HolyArrs/issues/1280)) [@NotCavnfox]
- ntfy alerts show the poster; topic readers see who asked. ([#2166](https://github.com/HolyArrs/HolyArrs/issues/2166)) [@maiis]
- AI apps can see why a download or Source is failing. ([#1872](https://github.com/HolyArrs/HolyArrs/issues/1872)) [@NotCavnfox]
### Changed
- Update the Christmas theme to keep its Santa hat. ([#2252](https://github.com/HolyArrs/HolyArrs/pull/2252))
### Fixed
- Sites keep their built-in card if the daily list's fails. ([#2249](https://github.com/HolyArrs/HolyArrs/pull/2249))
- Rename preview is faster on big Libraries. ([#2201](https://github.com/HolyArrs/HolyArrs/issues/2201)) [@jcharette]
- Storage counts a large picture cache faster. ([#2199](https://github.com/HolyArrs/HolyArrs/issues/2199)) [@jcharette]
- Opening title pages no longer makes other work wait. ([#2179](https://github.com/HolyArrs/HolyArrs/issues/2179)) [@jcharette]
- Grabs through RundfunkArr work. ([#2164](https://github.com/HolyArrs/HolyArrs/issues/2164)) [@kerniger]
- Remove plugin downloads, or several on any Downloader. ([#2203](https://github.com/HolyArrs/HolyArrs/issues/2203)) [@alanwcurry-dev]
- Live updates stop copying the whole download list. ([#2187](https://github.com/HolyArrs/HolyArrs/issues/2187)) [@jcharette]
- Downloads and Calendar stay quick with big lists. ([#2193](https://github.com/HolyArrs/HolyArrs/issues/2193)) [@jcharette]
- A long job queue no longer slows the next job. ([#2185](https://github.com/HolyArrs/HolyArrs/issues/2185)) [@jcharette]
- A language in the release name beats the Source's tag. ([#2161](https://github.com/HolyArrs/HolyArrs/issues/2161)) [@NotCavnfox]
- Show, album and feed searches are faster. ([#2190](https://github.com/HolyArrs/HolyArrs/issues/2190)) [@jcharette]
- The schedules list loads fast with a long history. ([#2174](https://github.com/HolyArrs/HolyArrs/issues/2174)) [@jcharette]
- Missed searches retry when the network comes up late. ([#2204](https://github.com/HolyArrs/HolyArrs/issues/2204)) [@flaggz]
- Settings buttons, help lines and Glass themes lay out right. ([#2224](https://github.com/HolyArrs/HolyArrs/issues/2224)) [@sittingmongoose] [@grtn91] [@jcharette]
- An added artist picks up files already in its folder. ([#2210](https://github.com/HolyArrs/HolyArrs/issues/2210)) [@JamesSallee]
- Albums with very many editions load their Pressings. ([#2211](https://github.com/HolyArrs/HolyArrs/issues/2211)) [@JamesSallee]
- Edited quality sets say what they really pick. ([#2209](https://github.com/HolyArrs/HolyArrs/issues/2209)) [@JamesSallee]
- A title's subtitle list loads faster. ([#2176](https://github.com/HolyArrs/HolyArrs/issues/2176)) [@jcharette]
- Plugins keep folder access after the Unraid mover runs. ([#2165](https://github.com/HolyArrs/HolyArrs/issues/2165)) [@futureaeons]
- Small fixes to the plugin window and phone search. ([#2198](https://github.com/HolyArrs/HolyArrs/issues/2198))
- Add-ons alert titles follow your language. ([#2207](https://github.com/HolyArrs/HolyArrs/issues/2207))
- More leftover English lines show in your language. ([#2220](https://github.com/HolyArrs/HolyArrs/issues/2220)) [@nisodex]
### Security
- Plex sign-in no longer sends your Plex token to another address. ([#2195](https://github.com/HolyArrs/HolyArrs/issues/2195)) [@jcharette]
### Known issues
- Older versions may not read plugin folders saved by this one. ([#2165](https://github.com/HolyArrs/HolyArrs/issues/2165)) [@futureaeons]
### Thanks
Thanks to [@jcharette](https://github.com/HolyArrs/HolyArrs/issues/2182), [@lightningdocfd](https://github.com/HolyArrs/HolyArrs/issues/2245), [@JamesSallee](https://github.com/HolyArrs/HolyArrs/issues/2210), [@NotCavnfox](https://github.com/HolyArrs/HolyArrs/issues/1280), [@alanwcurry-dev](https://github.com/HolyArrs/HolyArrs/issues/2203), [@flaggz](https://github.com/HolyArrs/HolyArrs/issues/2204), [@futureaeons](https://github.com/HolyArrs/HolyArrs/issues/2165), [@grtn91](https://github.com/HolyArrs/HolyArrs/issues/2224), [@kerniger](https://github.com/HolyArrs/HolyArrs/issues/2164), [@maiis](https://github.com/HolyArrs/HolyArrs/issues/2166), [@merlinmarijn](https://github.com/HolyArrs/HolyArrs/issues/2147), [@nisodex](https://github.com/HolyArrs/HolyArrs/issues/2220), [@sittingmongoose](https://github.com/HolyArrs/HolyArrs/issues/2224), [@spupuz](https://github.com/HolyArrs/HolyArrs/issues/1128), [@wai-lau](https://github.com/HolyArrs/HolyArrs/issues/993), [misterdohl (forum)](https://community.holyarrs.com/t/411) for the reports, ideas and fixes.

## [1.4.0] - 2026-12-14
### Added
- Settings has a side panel, clear sections and search. ([#2154](https://github.com/HolyArrs/HolyArrs/pull/2154))
- Themes: pick one, edit it, or build your own, with animated effects. ([#1944](https://github.com/HolyArrs/HolyArrs/issues/1944)) ([#1945](https://github.com/HolyArrs/HolyArrs/issues/1945)) ([#1946](https://github.com/HolyArrs/HolyArrs/issues/1946)) ([#2030](https://github.com/HolyArrs/HolyArrs/issues/2030)) ([#2031](https://github.com/HolyArrs/HolyArrs/issues/2031)) ([#2032](https://github.com/HolyArrs/HolyArrs/issues/2032)) ([#2033](https://github.com/HolyArrs/HolyArrs/issues/2033)) ([#1948](https://github.com/HolyArrs/HolyArrs/issues/1948))
- Keep a 1080p and a 4K copy; anime gets its own quality. ([#1887](https://github.com/HolyArrs/HolyArrs/issues/1887)) [@sittingmongoose]
- Explore Filters: genres, dates, score and languages in an endless poster grid. ([#2107](https://github.com/HolyArrs/HolyArrs/issues/2107)) [@alexneo2003]
- Approve a request with its quality, copies and folder in one sheet. ([#1959](https://github.com/HolyArrs/HolyArrs/issues/1959)) [@sittingmongoose]
- Movie and show requests each have their own auto-approve switch. ([#1958](https://github.com/HolyArrs/HolyArrs/issues/1958)) [@sittingmongoose]
- A person can always get both the standard and the 4K copy. ([#492](https://github.com/HolyArrs/HolyArrs/issues/492))
- Outside lists can make Requests instead of adding to the Library. ([#2037](https://github.com/HolyArrs/HolyArrs/issues/2037))
- Requests sync with a WeTrakr watchlist. ([#1987](https://github.com/HolyArrs/HolyArrs/issues/1987)) [@alexbaril1410-stack]
- Simkl lists and watched marks. ([#1469](https://github.com/HolyArrs/HolyArrs/issues/1469)) [@hvolkaert]
- Arrived requests become the person's Jellyfin or Emby favourites. ([#774](https://github.com/HolyArrs/HolyArrs/issues/774)) [@sittingmongoose]
- Lists and watchlists skip titles already on your media server. ([#1067](https://github.com/HolyArrs/HolyArrs/issues/1067)) [@espensgr]
- Add for later: add a title without downloading it. ([#1527](https://github.com/HolyArrs/HolyArrs/issues/1527)) [@JulianAtkins]
- Search by year, rating range, and genres in or out. ([#1222](https://github.com/HolyArrs/HolyArrs/issues/1222)) [@JulianAtkins]
- Plex posters and backgrounds stay the same in Plex and HolyArrs. ([#140](https://github.com/HolyArrs/HolyArrs/issues/140))
- File details show bitrate, HDR, Atmos and runtime; shows get badges. ([#1886](https://github.com/HolyArrs/HolyArrs/issues/1886)) [@sittingmongoose]
- Filter by Library folder, resolution, or more than one copy. ([#1632](https://github.com/HolyArrs/HolyArrs/issues/1632)) ([#1626](https://github.com/HolyArrs/HolyArrs/issues/1626)) ([#1631](https://github.com/HolyArrs/HolyArrs/issues/1631)) [@jcharette]
- Each Library folder shows as its own row. ([#1808](https://github.com/HolyArrs/HolyArrs/issues/1808)) [@almostepic89]
- Letter folders can keep The, A and An. ([#1288](https://github.com/HolyArrs/HolyArrs/issues/1288)) [@Yakouaho]
- Storage groups: clearer choices and a folder tab per kind. ([#1733](https://github.com/HolyArrs/HolyArrs/issues/1733)) [@grtn91]
- Remove several titles and their files at once. ([#1645](https://github.com/HolyArrs/HolyArrs/issues/1645))
- Relink several renamed folders at once. ([#1282](https://github.com/HolyArrs/HolyArrs/issues/1282))
- Remove titles whose files were deleted outside HolyArrs. ([#1781](https://github.com/HolyArrs/HolyArrs/issues/1781)) [@jcharette]
- Keep two cuts of a movie in one folder. ([#1790](https://github.com/HolyArrs/HolyArrs/issues/1790)) [@lantura]
- Find movie files whose length doesn't match the movie. ([#2011](https://github.com/HolyArrs/HolyArrs/issues/2011))
- Collections show their missing movies, with Add all missing. ([#1203](https://github.com/HolyArrs/HolyArrs/issues/1203))
- Save trailers beside movies and shows, in 4K if you like. ([#1803](https://github.com/HolyArrs/HolyArrs/issues/1803)) [@Yakouaho]
- Check your Library against the files on disk. ([#1244](https://github.com/HolyArrs/HolyArrs/issues/1244)) [@NLWildcard]
- Give a movie or show its own title. ([#794](https://github.com/HolyArrs/HolyArrs/issues/794))
- Rename traits brought from your old apps. ([#1980](https://github.com/HolyArrs/HolyArrs/issues/1980)) [@lantura]
- Choose where titles open from the Library. ([#1701](https://github.com/HolyArrs/HolyArrs/issues/1701)) [@hateitwtf]
- Clearer kept status, and keep single episodes. ([#1431](https://github.com/HolyArrs/HolyArrs/issues/1431)) [@AdmiralJunkie]
- Replace or keep a file HolyArrs did not place. ([#1236](https://github.com/HolyArrs/HolyArrs/issues/1236)) [@Froghut]
- One switch stops all automatic downloads. ([#1501](https://github.com/HolyArrs/HolyArrs/issues/1501))
- A Refresh button reads every Downloader now. ([#1256](https://github.com/HolyArrs/HolyArrs/issues/1256)) [@wai-lau]
- Filter downloads by who asked, category and tag. ([#799](https://github.com/HolyArrs/HolyArrs/issues/799)) [@Harybo]
- Cross-seeds show as one row; shared files are never deleted. ([#800](https://github.com/HolyArrs/HolyArrs/issues/800)) [@Harybo]
- Set the category and Downloader per Version. ([#1934](https://github.com/HolyArrs/HolyArrs/issues/1934))
- Needs a decision shows the copy on disk beside the download. ([#1938](https://github.com/HolyArrs/HolyArrs/issues/1938)) [@jcharette]
- Get a held better copy from the title page, side by side. ([#1937](https://github.com/HolyArrs/HolyArrs/issues/1937)) [@grtn91]
- Keep stalled torrents seeding, or tag one holyarrs-keep. ([#1867](https://github.com/HolyArrs/HolyArrs/issues/1867)) [@jcharette]
- Import matched torrents added outside HolyArrs, if you like. ([#1728](https://github.com/HolyArrs/HolyArrs/issues/1728)) [@BKoers]
- Decypharr works as a qBittorrent or SABnzbd Downloader. ([#444](https://github.com/HolyArrs/HolyArrs/issues/444)) ([#2067](https://github.com/HolyArrs/HolyArrs/issues/2067)) [@NickWalters]
- Turn down and search again when the audio language is wrong. ([#1253](https://github.com/HolyArrs/HolyArrs/issues/1253)) [@JRud52]
- Set a torrent's piece order from the API and plugins. ([#1625](https://github.com/HolyArrs/HolyArrs/issues/1625)) [@alexbaril1410-stack]
- Fixed and new indexer sites arrive daily, without an app update. ([#2104](https://github.com/HolyArrs/HolyArrs/issues/2104))
- New built-in sites: ACG.RIP, EZTV, Internet Archive and Mikan. ([#2072](https://github.com/HolyArrs/HolyArrs/issues/2072))
- More built-in sites: 1337x, The Pirate Bay, LimeTorrents, Torrent9, TorrentDownload. ([#1900](https://github.com/HolyArrs/HolyArrs/issues/1900)) ([#1894](https://github.com/HolyArrs/HolyArrs/issues/1894)) ([#1895](https://github.com/HolyArrs/HolyArrs/issues/1895)) ([#1901](https://github.com/HolyArrs/HolyArrs/issues/1901)) ([#1899](https://github.com/HolyArrs/HolyArrs/issues/1899)) [@jcharette]
- Anime and more: Bangumi Moe, Tokyo Toshokan and BigFANGroup. ([#1898](https://github.com/HolyArrs/HolyArrs/issues/1898)) ([#1897](https://github.com/HolyArrs/HolyArrs/issues/1897)) ([#1902](https://github.com/HolyArrs/HolyArrs/issues/1902)) [@jcharette]
- Add any UNIT3D tracker; audio languages come from its MediaInfo. ([#467](https://github.com/HolyArrs/HolyArrs/issues/467)) [@snizhock]
- Sources suggests sites to add and lists every built-in site. ([#1103](https://github.com/HolyArrs/HolyArrs/issues/1103)) [@slukedev]
- A freeleech-only option for a Source. ([#1289](https://github.com/HolyArrs/HolyArrs/issues/1289)) [@Ullas-Aithal]
- Keep a Source back until the others find nothing. ([#1041](https://github.com/HolyArrs/HolyArrs/issues/1041)) [@George-RD]
- Follow release groups and see their new releases. ([#1623](https://github.com/HolyArrs/HolyArrs/issues/1623))
- Filter releases by the audio languages the indexer reports. ([#1789](https://github.com/HolyArrs/HolyArrs/issues/1789)) [@Krangh1337]
- Search asks a category's sub-categories too. ([#715](https://github.com/HolyArrs/HolyArrs/issues/715)) [@JulianAtkins]
- Release age shows in hours for the first 72 hours. ([#1322](https://github.com/HolyArrs/HolyArrs/issues/1322)) [@wai-lau] [@Harybo]
- Invites can share Plex libraries or copy an account's settings. ([#502](https://github.com/HolyArrs/HolyArrs/issues/502)) [@NotCavnfox]
- Library access per person: hide Movies, TV shows or Music. ([#1346](https://github.com/HolyArrs/HolyArrs/issues/1346)) [@samAnnisBrown]
- Trakt for each person: their own sign-in and watched marks. ([#941](https://github.com/HolyArrs/HolyArrs/issues/941)) [@wozniakpawel]
- Phone and TV apps can stay signed in. ([#1676](https://github.com/HolyArrs/HolyArrs/issues/1676)) [@sajadabedi]
- Status shows the public address HolyArrs, qBittorrent and Deluge use. ([#1787](https://github.com/HolyArrs/HolyArrs/issues/1787)) [@koalalorenzo]
- A Prometheus /metrics endpoint. ([#1310](https://github.com/HolyArrs/HolyArrs/issues/1310)) [@baptiste-gislot]
- See the date each Library disk will be full. ([#2019](https://github.com/HolyArrs/HolyArrs/issues/2019)) [@baptiste-gislot]
- A daily summary Alert of what came in and what failed. ([#1557](https://github.com/HolyArrs/HolyArrs/issues/1557))
- Pushover alerts go to each person who asked. ([#1028](https://github.com/HolyArrs/HolyArrs/issues/1028)) [@art804]
- History filters by date range and event type. ([#2034](https://github.com/HolyArrs/HolyArrs/issues/2034))
- Status names the import from your old apps. ([#2010](https://github.com/HolyArrs/HolyArrs/issues/2010)) [@sittingmongoose]
- The container log shows each step of a data update. ([#1324](https://github.com/HolyArrs/HolyArrs/issues/1324))
- Set up HolyArrs from a config file. ([#1115](https://github.com/HolyArrs/HolyArrs/issues/1115)) [@aaronkyriesenbach]
- Your own keys can still use the HolyArrs server's extras. ([#1325](https://github.com/HolyArrs/HolyArrs/issues/1325))
- Name your own fake-IP ranges for trusted hosts. ([#1508](https://github.com/HolyArrs/HolyArrs/issues/1508)) [@hateitwtf]
- Cloud AI apps can connect through Tailscale Funnel. ([#1604](https://github.com/HolyArrs/HolyArrs/issues/1604)) [@almostepic89]
- Unraid: the template no longer sets TZ; remove an old TZ entry. ([#2041](https://github.com/HolyArrs/HolyArrs/issues/2041))
- /config can sit on an SMB share, by opt-in. ([#2111](https://github.com/HolyArrs/HolyArrs/issues/2111))
- Hand-made conditions, like the old apps' custom formats. ([#457](https://github.com/HolyArrs/HolyArrs/issues/457)) [@Harybo]
- Castilian and Latino Spanish, and other dub choices. ([#627](https://github.com/HolyArrs/HolyArrs/issues/627)) [@parnedo]
- Join quality steps that rank equal. ([#1837](https://github.com/HolyArrs/HolyArrs/issues/1837)) [@lantura]
- Each quality set can have its own Library folder. ([#1961](https://github.com/HolyArrs/HolyArrs/issues/1961)) [@sittingmongoose]
- Import a pack's lower file when the rules allow it. ([#1180](https://github.com/HolyArrs/HolyArrs/issues/1180)) [@Sekaiji]
- Save extra search words on a title. ([#1978](https://github.com/HolyArrs/HolyArrs/issues/1978)) [@RoggerFabri]
- Subscribe to your Calendar from Google, Apple or Thunderbird. ([#1956](https://github.com/HolyArrs/HolyArrs/issues/1956)) [@baptiste-gislot]
- Date dots are coloured by cinema, digital, disc or TV. ([#2076](https://github.com/HolyArrs/HolyArrs/issues/2076)) [@Poncygit]
- See how much of each season is in your Library. ([#1990](https://github.com/HolyArrs/HolyArrs/issues/1990))
- Choose which movie release date the Calendar and Library use. ([#1802](https://github.com/HolyArrs/HolyArrs/issues/1802)) [@tim-bellette]
- Season folders on or off for each show. ([#1301](https://github.com/HolyArrs/HolyArrs/issues/1301)) [@baptiste-gislot]
- Season folders can use the show name. ([#1320](https://github.com/HolyArrs/HolyArrs/issues/1320))
- Rename files can rename show folders too. ([#1646](https://github.com/HolyArrs/HolyArrs/issues/1646))
- Get new seasons into another folder in one step. ([#1620](https://github.com/HolyArrs/HolyArrs/issues/1620))
- Switch a show's episodes to its 4K copy. ([#1973](https://github.com/HolyArrs/HolyArrs/issues/1973)) [@sittingmongoose]
- Episodes are searched from their air time, early posts included. ([#1700](https://github.com/HolyArrs/HolyArrs/issues/1700)) ([#1026](https://github.com/HolyArrs/HolyArrs/issues/1026)) [@hateitwtf] [@ptrmkr]
- Find missing episodes on shows not kept up to date. ([#1985](https://github.com/HolyArrs/HolyArrs/issues/1985))
- Shows on TheTVDB work without a key of your own. ([#482](https://github.com/HolyArrs/HolyArrs/issues/482)) [@Harybo]
- Stop or remove just one copy of a movie or show. ([#1960](https://github.com/HolyArrs/HolyArrs/issues/1960)) [@sittingmongoose]
- Search a language only with or without that audio. ([#1941](https://github.com/HolyArrs/HolyArrs/issues/1941)) [@lantura]
- Better scoring for hash matches, unknown details and timing. ([#2020](https://github.com/HolyArrs/HolyArrs/issues/2020)) [@lantura]
- New subtitle sites: SuperSubtitles and sous-titres.eu. ([#1869](https://github.com/HolyArrs/HolyArrs/issues/1869)) ([#1309](https://github.com/HolyArrs/HolyArrs/issues/1309)) [@jcharette] [@baptiste-gislot]
- Turn subtitle search off for all movies or all shows. ([#1027](https://github.com/HolyArrs/HolyArrs/issues/1027)) [@flaggz]
- Shows can have their own default subtitle languages. ([#804](https://github.com/HolyArrs/HolyArrs/issues/804))
- Copy details list external subtitle languages too. ([#2018](https://github.com/HolyArrs/HolyArrs/issues/2018)) [@lantura]
- Import picks the artist from MusicBrainz IDs in the tags. ([#742](https://github.com/HolyArrs/HolyArrs/issues/742))
- A disc format word for music folders. ([#1293](https://github.com/HolyArrs/HolyArrs/issues/1293)) [@stefleininger]
- Artist results show while you type. ([#1797](https://github.com/HolyArrs/HolyArrs/issues/1797)) [@mbartsch]
- Opt-in Plex playback monitoring. ([#853](https://github.com/HolyArrs/HolyArrs/issues/853)) [@lancewilhelm]
- Kodi watch history is read, and watched marks are sent back. ([#1993](https://github.com/HolyArrs/HolyArrs/issues/1993)) ([#1994](https://github.com/HolyArrs/HolyArrs/issues/1994)) [@TommasoAmici]
- Owned titles show their quality and can get better copies. ([#2006](https://github.com/HolyArrs/HolyArrs/issues/2006))
- Leaving soon shows in Jellyfin and Emby too. ([#1725](https://github.com/HolyArrs/HolyArrs/issues/1725)) [@biacz]
- Clean-up rules can pick titles in a media server collection. ([#1943](https://github.com/HolyArrs/HolyArrs/issues/1943)) [@Sekaiji]
- Add-ons page with Plugins, Themes, Languages and Indexers tabs. ([#1947](https://github.com/HolyArrs/HolyArrs/issues/1947))
- Plugins can add an action to a title's menu. ([#1788](https://github.com/HolyArrs/HolyArrs/issues/1788)) [@ArChAnG3LsFuRy]
- Plugin pages can open a HolyArrs page. ([#1730](https://github.com/HolyArrs/HolyArrs/issues/1730)) [@futureaeons]
- The owner can open a plugin page to members and kids. ([#1427](https://github.com/HolyArrs/HolyArrs/issues/1427)) [@redzacmx3]
- Plugins can fill title details from your media server. ([#1829](https://github.com/HolyArrs/HolyArrs/issues/1829))
- Plugin download events carry the download ID. ([#1627](https://github.com/HolyArrs/HolyArrs/issues/1627)) [@jcharette] [@alexbaril1410-stack]
- Plugin pages load their own scripts, styles, pictures and fonts. ([#1896](https://github.com/HolyArrs/HolyArrs/issues/1896)) [@mandopatriot]
- Plugin descriptions show in your language. ([#1970](https://github.com/HolyArrs/HolyArrs/issues/1970))
- arr API lists your Downloaders on /sonarr and /radarr. ([#1838](https://github.com/HolyArrs/HolyArrs/issues/1838)) [@TheCarrotStick]
- AI apps can ask for chosen seasons or episodes. ([#992](https://github.com/HolyArrs/HolyArrs/issues/992))
- HolyArrs is now in 75 languages, 25 of them new. ([#1932](https://github.com/HolyArrs/HolyArrs/issues/1932))
- Clearer words for Keep up to date and Not kept. ([#1413](https://github.com/HolyArrs/HolyArrs/issues/1413)) [@haroldnunez]
### Fixed
- Approved requests go to your default Library folder. ([#2055](https://github.com/HolyArrs/HolyArrs/issues/2055))
- Downloads that don't match a request stay off Requests. ([#1805](https://github.com/HolyArrs/HolyArrs/issues/1805)) [@mbartsch]
- Big Libraries open, switch and search much faster. ([#1975](https://github.com/HolyArrs/HolyArrs/issues/1975)) ([#1982](https://github.com/HolyArrs/HolyArrs/issues/1982)) ([#2109](https://github.com/HolyArrs/HolyArrs/issues/2109)) ([#1800](https://github.com/HolyArrs/HolyArrs/issues/1800)) ([#2002](https://github.com/HolyArrs/HolyArrs/issues/2002)) ([#2004](https://github.com/HolyArrs/HolyArrs/issues/2004)) ([#1930](https://github.com/HolyArrs/HolyArrs/issues/1930)) [@sittingmongoose] [@maaximal] [@jakedev796] [@jcharette]
- Files are judged by their real codec and resolution. ([#1814](https://github.com/HolyArrs/HolyArrs/issues/1814)) ([#2160](https://github.com/HolyArrs/HolyArrs/issues/2160)) [@lantura] [@chesh]
- Files you have no longer show as Missing. ([#1744](https://github.com/HolyArrs/HolyArrs/issues/1744)) [@mbartsch]
- A main copy that never held a file can be removed. ([#1855](https://github.com/HolyArrs/HolyArrs/issues/1855)) [@aritmp]
- Picking a holding folder no longer hangs without permission. ([#1782](https://github.com/HolyArrs/HolyArrs/issues/1782)) [@jcharette]
- An unmounted share no longer loses imports or deleted files. ([#1848](https://github.com/HolyArrs/HolyArrs/issues/1848)) ([#1849](https://github.com/HolyArrs/HolyArrs/issues/1849)) ([#1850](https://github.com/HolyArrs/HolyArrs/issues/1850)) [@sittingmongoose]
- A move on NFS no longer loses the file. ([#1847](https://github.com/HolyArrs/HolyArrs/issues/1847)) [@sittingmongoose]
- Deleting files takes the media server's artwork too. ([#2063](https://github.com/HolyArrs/HolyArrs/issues/2063)) [@lantura]
- Rescan finds names that changed only in letter case. ([#2057](https://github.com/HolyArrs/HolyArrs/issues/2057)) [@lantura]
- Saving Naming no longer times out on a big Library. ([#1880](https://github.com/HolyArrs/HolyArrs/issues/1880)) [@sittingmongoose]
- Long quality set names no longer overlap. ([#1972](https://github.com/HolyArrs/HolyArrs/issues/1972)) [@sittingmongoose]
- Renames keep the release group after an indexer tag. ([#1706](https://github.com/HolyArrs/HolyArrs/issues/1706)) [@ahatzz11]
- Small look fixes across many pages. ([#2027](https://github.com/HolyArrs/HolyArrs/issues/2027))
- After a stall, the next release skips that Downloader. ([#2046](https://github.com/HolyArrs/HolyArrs/issues/2046)) [@tydude001]
- A grab waits for a resting Downloader, and lost grabs resend. ([#1679](https://github.com/HolyArrs/HolyArrs/issues/1679)) ([#1678](https://github.com/HolyArrs/HolyArrs/issues/1678)) [@wai-lau]
- A torrent removed right as it finished still imports. ([#1751](https://github.com/HolyArrs/HolyArrs/issues/1751))
- Downloads counts the whole history, past the newest 100. ([#1942](https://github.com/HolyArrs/HolyArrs/issues/1942)) [@almostepic89]
- A finished download stays Done while its title upgrades. ([#1929](https://github.com/HolyArrs/HolyArrs/issues/1929)) [@grtn91]
- Clearing Held clears a stalled release too. ([#1976](https://github.com/HolyArrs/HolyArrs/issues/1976)) [@chesh1r3k]
- Queued SABnzbd jobs are no longer failed as stalled. ([#1986](https://github.com/HolyArrs/HolyArrs/issues/1986))
- The category after a replace covers cross-seeds too. ([#1989](https://github.com/HolyArrs/HolyArrs/issues/1989)) [@Harybo]
- Stalled after saves above Try the next Release. ([#1752](https://github.com/HolyArrs/HolyArrs/issues/1752)) [@chesh]
- The Downloads page is faster on big queues. ([#1999](https://github.com/HolyArrs/HolyArrs/issues/1999)) ([#2090](https://github.com/HolyArrs/HolyArrs/issues/2090)) [@jcharette]
- Searches no longer download .torrent files they can't use. ([#1719](https://github.com/HolyArrs/HolyArrs/issues/1719)) ([#2048](https://github.com/HolyArrs/HolyArrs/issues/2048)) [@benedjan] [@brydenryder1987-cyber]
- Prowlarr sites show once each. ([#1748](https://github.com/HolyArrs/HolyArrs/issues/1748))
- A failing Source says why in the log. ([#1871](https://github.com/HolyArrs/HolyArrs/issues/1871)) [@loadamasta]
- Deleted Source IDs are never reused. ([#1729](https://github.com/HolyArrs/HolyArrs/issues/1729)) ([#1741](https://github.com/HolyArrs/HolyArrs/issues/1741)) [@jcharette]
- A Usenet post with a torrent's name is kept. ([#1913](https://github.com/HolyArrs/HolyArrs/issues/1913)) [@iizotov]
- Names like (CZ/EN) keep every language. ([#1718](https://github.com/HolyArrs/HolyArrs/issues/1718)) [@benedjan]
- Check releases shows each quality rule once. ([#1713](https://github.com/HolyArrs/HolyArrs/issues/1713)) [@JulianAtkins]
- Sign-in works behind an Apache proxy at a sub-path. ([#1350](https://github.com/HolyArrs/HolyArrs/issues/1350))
- The single sign-on callback can change after setup. ([#1784](https://github.com/HolyArrs/HolyArrs/issues/1784)) [@koalalorenzo]
- Update logs show the backup's sha256. ([#1783](https://github.com/HolyArrs/HolyArrs/issues/1783)) [@koalalorenzo]
- Backups no longer hold up writes while they copy. ([#1852](https://github.com/HolyArrs/HolyArrs/issues/1852)) [@sittingmongoose]
- An empty HOLYARRS_URL_BASE counts as not set. ([#2040](https://github.com/HolyArrs/HolyArrs/issues/2040))
- Sonarr imports keep each file on the right episode. ([#2009](https://github.com/HolyArrs/HolyArrs/issues/2009)) [@sittingmongoose]
- Turned-off episodes no longer want a better copy. ([#2065](https://github.com/HolyArrs/HolyArrs/issues/2065)) [@lantura]
- "[Cap.101]" files match their episode. ([#1828](https://github.com/HolyArrs/HolyArrs/issues/1828)) [@danieltxok]
- Seasons named in Czech or Slovak read right. ([#1717](https://github.com/HolyArrs/HolyArrs/issues/1717)) [@benedjan]
- "Doctor Who (2005)" no longer gets the year twice. ([#1909](https://github.com/HolyArrs/HolyArrs/issues/1909)) [@jcharette] [@sittingmongoose]
- Beast no longer grabs The Beast. ([#1911](https://github.com/HolyArrs/HolyArrs/issues/1911)) [@levaib-git]
- Anime-group release names work for movies. ([#1977](https://github.com/HolyArrs/HolyArrs/issues/1977)) [@RoggerFabri]
- A release dropping a word after the colon imports. ([#1940](https://github.com/HolyArrs/HolyArrs/issues/1940)) [@RoggerFabri]
- Import by hand keeps the grabbed release name. ([#1841](https://github.com/HolyArrs/HolyArrs/issues/1841)) [@jfroy]
- A stopped copy no longer takes releases from the feed. ([#1854](https://github.com/HolyArrs/HolyArrs/issues/1854)) ([#1705](https://github.com/HolyArrs/HolyArrs/issues/1705)) [@aritmp] [@ahatzz11]
- Files adopted from disk get the play-length check. ([#1968](https://github.com/HolyArrs/HolyArrs/issues/1968)) [@tydude001]
- A site at its limit no longer marks titles as searched. ([#2101](https://github.com/HolyArrs/HolyArrs/issues/2101)) [@michaelmassoni]
- OpenSubtitles.com no longer rests 12 hours as a wrong login. ([#1963](https://github.com/HolyArrs/HolyArrs/issues/1963)) [@grtn91]
- Assrt, NapiProjekt and Napisy24 work again. ([#2028](https://github.com/HolyArrs/HolyArrs/issues/2028)) ([#1861](https://github.com/HolyArrs/HolyArrs/issues/1861)) ([#1912](https://github.com/HolyArrs/HolyArrs/issues/1912)) [@Sekaiji] [@kprega]
- The subtitle search is much faster when few titles are due. ([#1851](https://github.com/HolyArrs/HolyArrs/issues/1851)) [@sittingmongoose]
- Whole-album rips are turned down. ([#2043](https://github.com/HolyArrs/HolyArrs/issues/2043)) [@almostepic89]
- HolyArrs puts far less load on Plex. ([#1971](https://github.com/HolyArrs/HolyArrs/issues/1971)) ([#1799](https://github.com/HolyArrs/HolyArrs/issues/1799)) [@sittingmongoose] [@jakedev796]
- Titles added while an import runs get their files linked. ([#1884](https://github.com/HolyArrs/HolyArrs/issues/1884)) [@sittingmongoose]
- The old apps' Propers and Repacks choice comes across. ([#1935](https://github.com/HolyArrs/HolyArrs/issues/1935)) [@grtn91]
- Feed and search choices and monitored seasons come across. ([#1860](https://github.com/HolyArrs/HolyArrs/issues/1860)) [@jcharette]
- Unmonitored movies stay off; 4K Sonarr choices come across. ([#1965](https://github.com/HolyArrs/HolyArrs/issues/1965)) [@sittingmongoose]
- Requests from a Seerr backup keep their dates. ([#1964](https://github.com/HolyArrs/HolyArrs/issues/1964)) [@tydude001]
- NZBGet folders are read and existing titles aren't fetched again. ([#1906](https://github.com/HolyArrs/HolyArrs/issues/1906)) [@bakman2]
- Replace warnings say when the old file is deleted. ([#1816](https://github.com/HolyArrs/HolyArrs/issues/1816)) [@andrewdunndev]
- Plugin installs work behind some proxies. ([#1750](https://github.com/HolyArrs/HolyArrs/issues/1750))
- arr API keeps tags on a single-title save. ([#1865](https://github.com/HolyArrs/HolyArrs/issues/1865)) [@jcharette]
- The home screen app is named HolyArrs. ([#1859](https://github.com/HolyArrs/HolyArrs/issues/1859)) [@JefCurtis]
- Pages no longer mix English into other languages. ([#2053](https://github.com/HolyArrs/HolyArrs/issues/2053)) [@nisodex]
- A quick plugin restart no longer hangs. ([#2192](https://github.com/HolyArrs/HolyArrs/issues/2192))
### Community plugins
- [Whisper Subtitles 1.4.4](https://github.com/mandopatriot/whisper-subtitles) by [@mandopatriot](https://github.com/mandopatriot)
- [Discord 1.2.0](https://github.com/NotCavnfox/holyarrs-discord) by [@NotCavnfox](https://github.com/NotCavnfox)
- [Navidrome Now Playing](https://github.com/sysdumped/holyarrs-navidrome) by [@sysdumped](https://github.com/sysdumped)
- [Music Checks](https://github.com/futureaeons/holyarrs-music-checks) by [@futureaeons](https://github.com/futureaeons)
- [Fidelity 1.3.0](https://github.com/atocqueville/holyarrs-fidelity) by [@atocqueville](https://github.com/atocqueville)
- [Home Assistant Sync](https://github.com/philliml74/ha-sync) by [@philliml74](https://github.com/philliml74)
### Security
- Built with Go 1.27.5 and golang.org/x/net 0.64.0, which fix eight security advisories. ([#2098](https://github.com/HolyArrs/HolyArrs/issues/2098)) [@mandopatriot]
### Thanks
Thanks to [@sittingmongoose](https://github.com/HolyArrs/HolyArrs/issues/1887), [@jcharette](https://github.com/HolyArrs/HolyArrs/issues/1867), [@lantura](https://github.com/HolyArrs/HolyArrs/issues/1941), [@baptiste-gislot](https://github.com/HolyArrs/HolyArrs/issues/1956), [@grtn91](https://github.com/HolyArrs/HolyArrs/issues/1937), [@almostepic89](https://github.com/HolyArrs/HolyArrs/issues/1808), [@JulianAtkins](https://github.com/HolyArrs/HolyArrs/issues/1527), [@wai-lau](https://github.com/HolyArrs/HolyArrs/issues/1679), [@RoggerFabri](https://github.com/HolyArrs/HolyArrs/issues/1978), [@Sekaiji](https://github.com/HolyArrs/HolyArrs/issues/1943), [@tydude001](https://github.com/HolyArrs/HolyArrs/issues/2046), [@echamings](https://github.com/HolyArrs/HolyArrs/issues/444), [@espensgr](https://github.com/HolyArrs/HolyArrs/issues/1067), [@Jaylouisw](https://github.com/HolyArrs/HolyArrs/issues/1941), [@TommasoAmici](https://github.com/HolyArrs/HolyArrs/issues/1993), [@alexneo2003](https://github.com/HolyArrs/HolyArrs/issues/2107), [@ArChAnG3LsFuRy](https://github.com/HolyArrs/HolyArrs/issues/1788), [@brydenryder1987-cyber](https://github.com/HolyArrs/HolyArrs/issues/2048), [@Harybo](https://github.com/HolyArrs/HolyArrs/issues/457), [@JefCurtis](https://github.com/HolyArrs/HolyArrs/issues/1859), [@Krangh1337](https://github.com/HolyArrs/HolyArrs/issues/1789), [@lancewilhelm](https://github.com/HolyArrs/HolyArrs/issues/853), [@levaib-git](https://github.com/HolyArrs/HolyArrs/issues/1911), [@loadamasta](https://github.com/HolyArrs/HolyArrs/issues/1871), [@maaximal](https://github.com/HolyArrs/HolyArrs/issues/2109), [@mandopatriot](https://github.com/HolyArrs/HolyArrs/issues/2098), [@michaelmassoni](https://github.com/HolyArrs/HolyArrs/issues/2101), [@NickWalters](https://github.com/HolyArrs/HolyArrs/issues/444), [@nisodex](https://github.com/HolyArrs/HolyArrs/issues/2053), [@Poncygit](https://github.com/HolyArrs/HolyArrs/issues/2076), [@quinnuk](https://github.com/HolyArrs/HolyArrs/issues/1934), [@slukedev](https://github.com/HolyArrs/HolyArrs/issues/1103), [@TheCarrotStick](https://github.com/HolyArrs/HolyArrs/issues/1838), [@tim-bellette](https://github.com/HolyArrs/HolyArrs/issues/1802), [@wlatic](https://github.com/HolyArrs/HolyArrs/issues/1978), [@alexbaril1410-stack](https://github.com/alexbaril1410-stack), [@chesh](https://github.com/chesh), [@chesh1r3k](https://github.com/chesh1r3k), u/clayuk62, [@freemans32](https://github.com/freemans32), [@MJ-83](https://github.com/MJ-83), [@multinerd](https://github.com/multinerd), [@overeager](https://github.com/overeager), [@thommonz](https://github.com/thommonz) for the reports, ideas, fixes and plugins.

## [1.3.32] - 2026-12-08
### Added
- The desktop selection bar has a Tags menu: add, remove, replace. ([#1692](https://github.com/HolyArrs/HolyArrs/issues/1692)) [@hateitwtf]
### Fixed
- Rename files also renames movie folders to your folder pattern. ([#1633](https://github.com/HolyArrs/HolyArrs/issues/1633)) [kenzie.zero, @Jaylouisw]
- Albums of a removed artist no longer count as missing. ([#1561](https://github.com/HolyArrs/HolyArrs/issues/1561))
- A copy whose file is gone can be removed. ([#1553](https://github.com/HolyArrs/HolyArrs/issues/1553)) [MJ-83]
- Connecting Prowlarr no longer adds the same site twice. ([#1689](https://github.com/HolyArrs/HolyArrs/issues/1689)) [@VladyslavKochetkov]
- Import skips a Library folder it can't open instead of stopping. ([#1688](https://github.com/HolyArrs/HolyArrs/issues/1688)) [@VladyslavKochetkov] [@Jaylouisw]
- Search now on a Look only folder says why at once. ([#1687](https://github.com/HolyArrs/HolyArrs/issues/1687)) [@VladyslavKochetkov] [@Jaylouisw]
### Security
- Odd characters in one entry no longer break a whole answer from another app. (GHSA-3hg6-f6j6-8273) [@NurstarK]
- Very short values from an old app no longer stop an import. (GHSA-fxmv-4m7v-w29q) [@NurstarK]
- Plugin pre-release versions are ordered correctly. (GHSA-rjf2-vq5v-fm5c) [@NurstarK]
### Thanks
Thanks to [@NurstarK](https://github.com/NurstarK) for the security reports, and to [@VladyslavKochetkov](https://github.com/VladyslavKochetkov), [@Jaylouisw](https://github.com/Jaylouisw), [@hateitwtf](https://github.com/hateitwtf), kenzie.zero and MJ-83 for the fixes and reports.

## [1.3.31] - 2026-12-08
### Added
- Nyaa is a built-in site, for search and the newest list. ([#1183](https://github.com/HolyArrs/HolyArrs/issues/1183)) [@Sekaiji]
- A failed download can keep waiting when nothing else passes. ([#1179](https://github.com/HolyArrs/HolyArrs/issues/1179)) [@Sekaiji]
- Files can be deleted at once, skipping the holding folder. ([#1578](https://github.com/HolyArrs/HolyArrs/issues/1578)) [@andrewdunndev]
- Pick rules can keep a trait the current file has. ([#1577](https://github.com/HolyArrs/HolyArrs/issues/1577)) [@andrewdunndev]
- The hardlink warning offers "Copying is expected". ([#1579](https://github.com/HolyArrs/HolyArrs/issues/1579)) [@andrewdunndev]
- Asks API shows download progress on approved asks. ([#1593](https://github.com/HolyArrs/HolyArrs/issues/1593)) [@NotCavnfox]
- Telegram alerts send the poster as a photo. ([#1559](https://github.com/HolyArrs/HolyArrs/issues/1559)) [@JefCurtis]
- Fake-IP proxies can reach the built-in picture and detail hosts, opt-in. ([#1508](https://github.com/HolyArrs/HolyArrs/issues/1508)) [@hateitwtf]
### Fixed
- A single-episode release goes to the episode its name names. ([#1599](https://github.com/HolyArrs/HolyArrs/issues/1599)) [@wlatic] [@Jaylouisw]
### Changed
- Downloading is blue; Done and seeding stay green. ([#1528](https://github.com/HolyArrs/HolyArrs/issues/1528)) [@JulianAtkins]
### Thanks
Thanks to [@Sekaiji](https://github.com/Sekaiji), [@andrewdunndev](https://github.com/andrewdunndev), [@wlatic](https://github.com/wlatic), [@Jaylouisw](https://github.com/Jaylouisw), [@NotCavnfox](https://github.com/NotCavnfox), [@JefCurtis](https://github.com/JefCurtis), [@JulianAtkins](https://github.com/JulianAtkins) and [@hateitwtf](https://github.com/hateitwtf) for the fixes and reports.

New and updated community plugins since 1.3.30: the sources.import-check scope by [@futureaeons](https://github.com/futureaeons).

## [1.3.30] - 2026-12-08
### Added
- A show's settings let you change where its details come from. ([#1617](https://github.com/HolyArrs/HolyArrs/issues/1617)) [@tarasifua]
### Fixed
- Movie lookups by TMDB or IMDb id work in the arr API. ([#1585](https://github.com/HolyArrs/HolyArrs/issues/1585)) [@TechnicaVivunt] [@Jaylouisw] [@NotCavnfox]
- Banners already seen come back at once. ([#1540](https://github.com/HolyArrs/HolyArrs/issues/1540)) [@bakman2]
- A failed download that was replaced still reads Failed. ([#1591](https://github.com/HolyArrs/HolyArrs/issues/1591)) [@NotCavnfox]
- Search now says when there was nothing to search for. ([#1592](https://github.com/HolyArrs/HolyArrs/issues/1592)) [@NotCavnfox]
- Old double-episode files now count for both episodes. ([#1605](https://github.com/HolyArrs/HolyArrs/issues/1605)) [@golgoth85] [@Jaylouisw]
- Season packs with a split finale are no longer refused. ([#1616](https://github.com/HolyArrs/HolyArrs/issues/1616)) [@tarasifua]
- Grabs under local names or year ranges leave Review. ([#1618](https://github.com/HolyArrs/HolyArrs/issues/1618)) [@golgoth85] [@mbartsch] [@Jaylouisw]
- Files named .mkv.ts are imported as .mkv. ([#1615](https://github.com/HolyArrs/HolyArrs/issues/1615)) [@elminpl] [@mbartsch]
- Home counts all your requests, past the first 200. ([#1619](https://github.com/HolyArrs/HolyArrs/issues/1619)) [@almostepic89]
- No tracker warning while one tracker still answers. ([#1643](https://github.com/HolyArrs/HolyArrs/issues/1643)) [@NotCavnfox]
- Chinese and Cantonese releases match Chinese-language titles. ([#1675](https://github.com/HolyArrs/HolyArrs/issues/1675)) [@wai-lau] [@Jaylouisw]
- History shows warnings as Warning, not Failed. ([#1554](https://github.com/HolyArrs/HolyArrs/issues/1554)) [MJ-83, @mbartsch]
- Settings search finds Clean-up rules and Leaving soon. ([#1555](https://github.com/HolyArrs/HolyArrs/issues/1555)) [@jcharette]
- Library filter counts and title searches are faster. ([#1682](https://github.com/HolyArrs/HolyArrs/issues/1682), [#1683](https://github.com/HolyArrs/HolyArrs/issues/1683)) [@jcharette]
### Thanks
Thanks to [@NotCavnfox](https://github.com/NotCavnfox), [@mbartsch](https://github.com/mbartsch), [@jcharette](https://github.com/jcharette), [@golgoth85](https://github.com/golgoth85), [@tarasifua](https://github.com/tarasifua), [@Jaylouisw](https://github.com/Jaylouisw), [@wai-lau](https://github.com/wai-lau), [@TechnicaVivunt](https://github.com/TechnicaVivunt), [@bakman2](https://github.com/bakman2), [@elminpl](https://github.com/elminpl) and [@almostepic89](https://github.com/almostepic89), and MJ-83, for the fixes and reports.

## [1.3.29] - 2026-12-07
### Added
- Storage groups spread new titles over Library folders on several drives. ([#1535](https://github.com/HolyArrs/HolyArrs/issues/1535)) [@grtn91]
- A Storage page shows what fills the data folder, with limits. ([#1262](https://github.com/HolyArrs/HolyArrs/issues/1262)) [@JulianAtkins]
- Discreet sign-in hides the logo, artwork and remembered accounts. ([#1570](https://github.com/HolyArrs/HolyArrs/issues/1570)) [@SeerKan]
- A plugin you choose can advise which release to grab. ([#1566](https://github.com/HolyArrs/HolyArrs/issues/1566)) [@mrijke]
- Files deleted from disk can now be looked for again. ([#1609](https://github.com/HolyArrs/HolyArrs/issues/1609)) [@aritmp]
- Shows that only TheTVDB or TVmaze lists can be added. ([#1487](https://github.com/HolyArrs/HolyArrs/issues/1487)) [@coffbr01]
- arr API can delete one episode or movie file. ([#1601](https://github.com/HolyArrs/HolyArrs/issues/1601)) [@wlatic]
### Fixed
- Recyclarr can sync formats and profiles through the arr API. ([#1563](https://github.com/HolyArrs/HolyArrs/issues/1563)) [@ahatzz11]
- arr API answers the Lidarr calls Homepage and others use. ([#1545](https://github.com/HolyArrs/HolyArrs/issues/1545)) [@laurie71]
- Sources and Downloaders turn green soon after a late start. ([#711](https://github.com/HolyArrs/HolyArrs/issues/711)) [@JulianAtkins]
- A read-only download row says why it has no Pause. ([#1376](https://github.com/HolyArrs/HolyArrs/issues/1376)) [@JulianAtkins]
- A hand pick into a Look only folder says why at once. ([#1556](https://github.com/HolyArrs/HolyArrs/issues/1556)) [MJ-83, @andrewdunndev]
- A release whose grab gave up no longer shows Sent. ([#1581](https://github.com/HolyArrs/HolyArrs/issues/1581)) [@andrewdunndev]
- Adopted files follow your saved Keep up to date default. ([#1582](https://github.com/HolyArrs/HolyArrs/issues/1582)) [@andrewdunndev]
- Files named without audio are scored with what's inside. ([#1576](https://github.com/HolyArrs/HolyArrs/issues/1576)) [@andrewdunndev]
- Searching an episode whose file is gone works again. ([#1607](https://github.com/HolyArrs/HolyArrs/issues/1607)) [@aritmp] [@Jaylouisw]
- Searches always include the original title. ([#1635](https://github.com/HolyArrs/HolyArrs/issues/1635)) [@redragor]
- Jellyfin refreshes only what changed after an import. ([#1600](https://github.com/HolyArrs/HolyArrs/issues/1600)) [@wlatic]
- A wrong OpenSubtitles.com login is now reported as one. ([#1586](https://github.com/HolyArrs/HolyArrs/issues/1586)) [@riquecouto]
- rdt-client files in a same-named folder import again. ([#1544](https://github.com/HolyArrs/HolyArrs/issues/1544)) [@pju51]
- Automatic downloads show who requested them. ([#1546](https://github.com/HolyArrs/HolyArrs/issues/1546)) [@fizzlepoof]
- SABnzbd's own reason shows when it refuses an NZB. ([#932](https://github.com/HolyArrs/HolyArrs/issues/932)) [@neno20st]
- The red bell count only shows when something needs fixing. ([#1536](https://github.com/HolyArrs/HolyArrs/issues/1536)) [@badgumby]
- Artists and albums get pictures with Your own keys. ([#1489](https://github.com/HolyArrs/HolyArrs/issues/1489)) [@coffbr01]
- TheTVDB shows get their posters. ([#1488](https://github.com/HolyArrs/HolyArrs/issues/1488)) [@coffbr01]
- Lidarr import no longer adds the same artist twice. ([#1552](https://github.com/HolyArrs/HolyArrs/issues/1552)) [@numbleski]
- A 4K Radarr's copies import from its own folder. ([#1257](https://github.com/HolyArrs/HolyArrs/issues/1257)) [@NotCavnfox] [huuva]
- A season with missing episodes is asked for again. ([#1642](https://github.com/HolyArrs/HolyArrs/issues/1642)) [Ion, @Jaylouisw]
- Single sign-on's callback follows your new domain. ([#1641](https://github.com/HolyArrs/HolyArrs/issues/1641)) [mt, @Jaylouisw]
- Single sign-on logs why a sign-in failed. ([#1047](https://github.com/HolyArrs/HolyArrs/issues/1047)) [@MeikelLP]
- Calendar's Today works when nothing is coming up. ([#929](https://github.com/HolyArrs/HolyArrs/issues/929)) [@AdmiralJunkie]
- Cards in See all popups play their trailer on hover. ([#756](https://github.com/HolyArrs/HolyArrs/issues/756)) [tradithen]
### Changed
- Check releases moved into the More menu, with a list icon. ([#456](https://github.com/HolyArrs/HolyArrs/issues/456)) [@JulianAtkins]
- Removing a Version asks "Remove" and says files stay. ([#1630](https://github.com/HolyArrs/HolyArrs/issues/1630)) [MJ-83]
### Docs
- Setup steps for connecting Agregarr. ([#1507](https://github.com/HolyArrs/HolyArrs/issues/1507)) [wagalan]
- A short AGENTS.md for contributors using coding agents. ([#1588](https://github.com/HolyArrs/HolyArrs/issues/1588)) [@magnus919]
### Thanks
Thanks to [@aritmp](https://github.com/aritmp), [@andrewdunndev](https://github.com/andrewdunndev), [@mbartsch](https://github.com/mbartsch), [@wlatic](https://github.com/wlatic), [@JulianAtkins](https://github.com/JulianAtkins), [@coffbr01](https://github.com/coffbr01), [@Jaylouisw](https://github.com/Jaylouisw), [@grtn91](https://github.com/grtn91), [@SeerKan](https://github.com/SeerKan), [@mrijke](https://github.com/mrijke), [@magnus919](https://github.com/magnus919), [@ahatzz11](https://github.com/ahatzz11), [@laurie71](https://github.com/laurie71), [@redragor](https://github.com/redragor), [@riquecouto](https://github.com/riquecouto), [@pju51](https://github.com/pju51), [@fizzlepoof](https://github.com/fizzlepoof), [@neno20st](https://github.com/neno20st), [@badgumby](https://github.com/badgumby), [@numbleski](https://github.com/numbleski), [@MeikelLP](https://github.com/MeikelLP), [@AdmiralJunkie](https://github.com/AdmiralJunkie), MJ-83, huuva, Ion, mt, tradithen and wagalan for the fixes and reports.

New and updated community plugins since 1.3.28: Home Assistant Sync by [@philliml74](https://github.com/philliml74), Whisper Subtitles by [@mandopatriot](https://github.com/mandopatriot), Fidelity by [@atocqueville](https://github.com/atocqueville), Jemplex by [@jwiese997](https://github.com/jwiese997), and Soulseek and Internet Archive Music by [@mbartsch](https://github.com/mbartsch).

## [1.3.28] - 2026-12-05
### Added
- Silo can be added as a media server, as a preview. ([#1202](https://github.com/HolyArrs/HolyArrs/issues/1202)) [@grtn91]
- Sign in with Silo, and link people to their Silo accounts. ([#1202](https://github.com/HolyArrs/HolyArrs/issues/1202)) [@grtn91]
- Silo watched titles, owned libraries and an Open in Silo button. ([#1202](https://github.com/HolyArrs/HolyArrs/issues/1202)) [@grtn91]
- Silo leaves out plays by deleted accounts when it marks titles watched. ([#1202](https://github.com/HolyArrs/HolyArrs/issues/1202)) [@jparker80] [@grtn91]
- Import lets you pick which seasons of a show stay up to date. ([#1492](https://github.com/HolyArrs/HolyArrs/issues/1492)) [@aritmp]
- Import can keep upgrading the episodes you have and add new ones. ([#1509](https://github.com/HolyArrs/HolyArrs/issues/1509)) [@aritmp]
- AI apps can list your movies, shows, episodes, artists, albums and tracks. ([#1532](https://github.com/HolyArrs/HolyArrs/issues/1532)) [@mbartsch]
- AI apps can open trailers by TMDB id. ([#1290](https://github.com/HolyArrs/HolyArrs/issues/1290)) [@MayankTahil]
- AI apps can list stuck imports and decide them. ([#1291](https://github.com/HolyArrs/HolyArrs/issues/1291)) [@MayankTahil]
- Plugin home widgets can link to websites you approve. ([#1292](https://github.com/HolyArrs/HolyArrs/issues/1292)) [@MayankTahil]
- Library stats: Check now re-reads just the files you picked. ([#1480](https://github.com/HolyArrs/HolyArrs/issues/1480)) [@mbartsch]
- Users: 4K choices grey out until Request 4K is on. ([#1511](https://github.com/HolyArrs/HolyArrs/issues/1511)) [@NotCavnfox]

### Fixed
- Search finds shows again when TVDB is the default and no TVDB key is set. ([#989](https://github.com/HolyArrs/HolyArrs/issues/989)) [@JulianAtkins]
- Hand searches list releases your Source did not tag with the id. ([#715](https://github.com/HolyArrs/HolyArrs/issues/715)) [@JulianAtkins]
- Genres pages show results when TV shows are off. ([#713](https://github.com/HolyArrs/HolyArrs/issues/713)) [@JulianAtkins]
- Covers show the whole poster when there is no wide picture. ([#1174](https://github.com/HolyArrs/HolyArrs/issues/1174)) [@JulianAtkins]
- Follows and their notices keep working with Requests off. ([#1454](https://github.com/HolyArrs/HolyArrs/issues/1454)) [@flaggz]
- A one-short-word show like You is found by name. ([#1500](https://github.com/HolyArrs/HolyArrs/issues/1500)) [u/Striking-Regular-725]
- A movie folder moves with its extras on upgrade, and says why when it stays. ([#1502](https://github.com/HolyArrs/HolyArrs/issues/1502)) [chesh]
- Letter folders and sort titles follow the naming language. ([#1483](https://github.com/HolyArrs/HolyArrs/issues/1483)) [@Yakouaho]
- Plugin pages fill the window under the top bar. ([#1452](https://github.com/HolyArrs/HolyArrs/issues/1452)) [@atocqueville]
- A plugin's page opens from its card in Plugins, with no reload. ([#1453](https://github.com/HolyArrs/HolyArrs/issues/1453)) [@atocqueville]
- Choose it anyway on an album replaces tracks with a copy as good. ([#1529](https://github.com/HolyArrs/HolyArrs/issues/1529)) [@mbartsch]
- A Version's choices reach episodes listed later. ([#1493](https://github.com/HolyArrs/HolyArrs/issues/1493)) [@aritmp]
- Adopting a show with episode names in another language links every season. ([#1490](https://github.com/HolyArrs/HolyArrs/issues/1490)) [@aritmp]
- Automatic searches skip an episode a leftover file already names. ([#1491](https://github.com/HolyArrs/HolyArrs/issues/1491)) [@aritmp]
- Naming keeps the edition where your pattern puts it. ([#1504](https://github.com/HolyArrs/HolyArrs/pull/1504)) [@NotCavnfox]
- Downloads hides Remove on rows of a read-only Downloader. ([#1497](https://github.com/HolyArrs/HolyArrs/pull/1497)) [@NotCavnfox]

### Security
- The tool that publishes releases uses a fixed WebSocket library (GHSA-37g9-w4hg-h9qr). HolyArrs itself was not affected. ([#1525](https://github.com/HolyArrs/HolyArrs/pull/1525))

### Thanks
Thanks to [@JulianAtkins](https://github.com/JulianAtkins), [@atocqueville](https://github.com/atocqueville), [@aritmp](https://github.com/aritmp), [@NotCavnfox](https://github.com/NotCavnfox), [@mbartsch](https://github.com/mbartsch), [@grtn91](https://github.com/grtn91), [@MayankTahil](https://github.com/MayankTahil), [@Yakouaho](https://github.com/Yakouaho), [@flaggz](https://github.com/flaggz), chesh, jparker80 and u/Striking-Regular-725 for the fixes and reports.

## [1.3.27] - 2026-12-04
### Added
- Library stats lists the files behind every count, with sizes and links to each title. ([#1478](https://github.com/HolyArrs/HolyArrs/issues/1478))
- Subtitles: undo a Sync fix, and plugin subtitle jobs can be capped and paused. ([#1484](https://github.com/HolyArrs/HolyArrs/pull/1484))

### Fixed
- A plugin that stopped on its own can be started again, and Logs shows why it stopped. ([#1473](https://github.com/HolyArrs/HolyArrs/issues/1473))
- Choose a release filters by source across every page, for albums and episodes too. ([#1476](https://github.com/HolyArrs/HolyArrs/issues/1476))
- Downloads from streaming mounts import again; HOLYARRS_LINK_TARGETS trusts the folders links point into. ([#1471](https://github.com/HolyArrs/HolyArrs/issues/1471))
- A video with an embedded cover no longer shows as unreadable. ([#1467](https://github.com/HolyArrs/HolyArrs/issues/1467))
- Mono audio shows in file names, and the bracket around it stays closed. ([#1455](https://github.com/HolyArrs/HolyArrs/issues/1455))
- Import keeps both HDR kinds from the release name, like [DV HDR10Plus]. ([#1451](https://github.com/HolyArrs/HolyArrs/issues/1451))

### Plugins
- Whisper Subtitles 1.2.0, Jemplex 1.6.1 and Soulseek (slskd) 0.2.3 are in the plugin list. [@mbartsch] [@jwiese997] [@mandopatriot]

### Thanks
Thanks to @mbartsch, @maaximal, @NotCavnfox, @mandopatriot, @KasperHonore and @jwiese997 for the fixes, plugins and reports.

## [1.3.26] - 2026-12-04
### Fixed
- Import from Bazarr says why OpenSubtitles.com and other sites that need an account stay behind. ([#1457](https://github.com/HolyArrs/HolyArrs/issues/1457)) [@baptiste-gislot]
- Import from Sonarr brings each show's series type and its new-seasons choice over. ([#1456](https://github.com/HolyArrs/HolyArrs/issues/1456)) [@baptiste-gislot]
- Anime movies whose release names start with a [Group] tag are matched. ([#1461](https://github.com/HolyArrs/HolyArrs/issues/1461)) [@Sekaiji]
- Subtitle batches leave out files a search would skip. ([#1463](https://github.com/HolyArrs/HolyArrs/issues/1463)) [@Sekaiji]
- Downloads: Held files sits next to the speeds on wide screens and shows on an empty Downloads page. ([#1465](https://github.com/HolyArrs/HolyArrs/issues/1465)) [@Sekaiji]

### Thanks
Thanks to @baptiste-gislot and @Sekaiji for the fixes and the reports.

## [1.3.25] - 2026-12-04
### Fixed
- Library title pages open from the stored record while the metadata server is down, and fill in again without a reload. ([#1319](https://github.com/HolyArrs/HolyArrs/issues/1319))
- The episode list updates after matching leftover files, undoing, renaming or moving a folder, without reloading the page. ([#1323](https://github.com/HolyArrs/HolyArrs/issues/1323))
- Recently deleted: the badge counts only files still held, not ones already deleted with Delete now. ([#1348](https://github.com/HolyArrs/HolyArrs/issues/1348))
- Title page: the Keep switch sits under the banner. ([#1349](https://github.com/HolyArrs/HolyArrs/issues/1349)) [@almostepic89]
- Sign-in keeps the session behind a proxy that always says https (such as Apache at /holyarrs), explains a dropped cookie, and the docs gain an Apache example. ([#1350](https://github.com/HolyArrs/HolyArrs/issues/1350))
- A Library scan looks inside letter folders (A, B, ...) instead of matching them as movies. ([#1351](https://github.com/HolyArrs/HolyArrs/issues/1351))

### Thanks
Thanks to almostepic89, purewasabi, auskento and huuva on the forum for the reports.

## [1.3.24] - 2026-12-04
### Changed
- Pick rules: Preferred protocol first now wins over points, keeps its pick when a file arrives, and stops a second download of the same file on the other protocol. ([#1318](https://github.com/HolyArrs/HolyArrs/issues/1318)) [@NotCavnfox]

### Fixed
- Importing a large Lidarr library no longer fails as too big, and an answer Lidarr cuts off now stops the import instead of skipping every album. ([#188](https://github.com/HolyArrs/HolyArrs/issues/188))
- A Sonarr or Lidarr database over 1 GB can be imported, and a full temp folder gives a plain message. ([#1352](https://github.com/HolyArrs/HolyArrs/issues/1352))
- The first click on Import starts the import, even right after you change a folder. ([#1353](https://github.com/HolyArrs/HolyArrs/issues/1353))
- Lidarr import: one missing album or pressing no longer drops the artist's other choices, and the skipped ones are named. ([#1354](https://github.com/HolyArrs/HolyArrs/issues/1354))
- Sonarr import: shows outside Sonarr's root folders come over in the Library folder that holds their parent folder. ([#1355](https://github.com/HolyArrs/HolyArrs/issues/1355))
- A language word in a movie title, like "The Italian Job", no longer cuts the title and year. ([#1313](https://github.com/HolyArrs/HolyArrs/issues/1313))
- Subtitles: built-in tracks of linked videos are read, and you can translate from them. ([#1429](https://github.com/HolyArrs/HolyArrs/issues/1429)) [@Sekaiji] [@NotCavnfox]
- Plugins: one that only adds pages no longer says it can open HolyArrs to the internet, and Install opens the details first. ([#1425](https://github.com/HolyArrs/HolyArrs/issues/1425)) [@almostepic89]

### Thanks
Thanks to @NotCavnfox for three fixes, to AlmostEpic89, steprog, GreyJoshy94, Sekaiji and misterdohl for the reports, and to numbleski and u/flippage on the forum and Reddit.

## [1.3.23] - 2026-12-04
### Added
- Find better music copies from an artist's page and from Library > Music. ([#1405](https://github.com/HolyArrs/HolyArrs/issues/1405)) [@mbartsch]
- Calendar can hide shows you stopped keeping up to date. ([#1088](https://github.com/HolyArrs/HolyArrs/issues/1088)) [@LegendaryDrogan]
- Telegram alerts can post to a topic. ([#1035](https://github.com/HolyArrs/HolyArrs/issues/1035)) [@jordanhinks] [@NotCavnfox]
- Subtitle sync keeps breaks in a video in step. ([#1420](https://github.com/HolyArrs/HolyArrs/pull/1420)) [@mandopatriot]
### Fixed
- Search shows movies, shows and people like Explore, with whole covers. ([#1174](https://github.com/HolyArrs/HolyArrs/issues/1174)) [@JulianAtkins]
- A release picked by hand goes to the Version that still wants a copy. ([#1241](https://github.com/HolyArrs/HolyArrs/issues/1241)) [@IonBazan]
- Tagged .m4a files are matched after a rescan. ([#1316](https://github.com/HolyArrs/HolyArrs/issues/1316)) [@miket0813]
- Scheduled jobs that run long are named in the log. ([#917](https://github.com/HolyArrs/HolyArrs/issues/917)) [@albertojimenezgil]
- Explore shows titles you own as in your library. ([#1396](https://github.com/HolyArrs/HolyArrs/issues/1396)) [@samAnnisBrown]
- Approved asks no longer spin on Processing forever. ([#1398](https://github.com/HolyArrs/HolyArrs/issues/1398)) [@alexneo2003]
- A track with two copies in one download is no longer left out. ([#1401](https://github.com/HolyArrs/HolyArrs/issues/1401)) [@mbartsch]
- A stale answer from the metadata server no longer fails a search. ([#1402](https://github.com/HolyArrs/HolyArrs/issues/1402)) [@mbartsch]
- Downloads shows an album's folder as its path. ([#1403](https://github.com/HolyArrs/HolyArrs/issues/1403)) [@mbartsch]
- The image keeps /tmp writable whatever the build tools. ([#1404](https://github.com/HolyArrs/HolyArrs/issues/1404)) [@mbartsch]
- qBittorrent sends are looked up again after an error, never sent twice. ([#1177](https://github.com/HolyArrs/HolyArrs/issues/1177)) [@Sekaiji]
### Changed
- Single sign-on takes your join name from your email first. ([#1343](https://github.com/HolyArrs/HolyArrs/issues/1343)) [@samAnnisBrown] [@NotCavnfox]
### Security
- Imports check every file path stays inside your library folders.

### Thanks
Thanks to @mbartsch, @NotCavnfox, @alexneo2003 and @mandopatriot for the code, and to @JulianAtkins, @IonBazan, @miket0813, @albertojimenezgil, @samAnnisBrown, @LegendaryDrogan, @jordanhinks and @Sekaiji for the reports.

## [1.3.22] - 2026-12-03
### Fixed
- Library episode lists and History show episode and show names in your language. ([#1251](https://github.com/HolyArrs/HolyArrs/issues/1251)) [@redzacmx3]
- Renaming uses localized episode and movie titles, and German-original titles keep their German name. ([#1308](https://github.com/HolyArrs/HolyArrs/issues/1308)) [@revog]
- Renaming uses localized movie titles when you choose a name language. ([#1357](https://github.com/HolyArrs/HolyArrs/issues/1357)) [@revog]
- Settings > Library folders wraps its text properly in long languages like Russian. ([#1298](https://github.com/HolyArrs/HolyArrs/issues/1298)) [@OleksiyPenkov]
- Trakt sign-in no longer asks for a client secret that new Trakt apps do not have. ([#1259](https://github.com/HolyArrs/HolyArrs/issues/1259))
- A refused Trakt VIP read no longer signs you out of Trakt. ([#1258](https://github.com/HolyArrs/HolyArrs/issues/1258))
- Finish setup no longer jumps back home after opening the wizard. ([#1345](https://github.com/HolyArrs/HolyArrs/issues/1345)) [@tyleratk]
- Home no longer shows a far too high speed while NZBGet unpacks. ([#1204](https://github.com/HolyArrs/HolyArrs/issues/1204)) [@almostepic89]
- Plugins start again after an update, even when the saved blocklist was signed with an old key. ([#1205](https://github.com/HolyArrs/HolyArrs/issues/1205))
- Sources sent from Prowlarr arrive switched on. Ones added earlier: press Resume once. ([#1107](https://github.com/HolyArrs/HolyArrs/issues/1107))
- The movie folder pattern accepts file words. ([#1254](https://github.com/HolyArrs/HolyArrs/issues/1254))
- An episode whose name ends in an ellipsis is no longer left over. ([#1255](https://github.com/HolyArrs/HolyArrs/issues/1255))
- A remux release is read as a remux, and a refused import cleans up after itself. ([#1031](https://github.com/HolyArrs/HolyArrs/issues/1031)) [@Burner3212] [@NotCavnfox]
- Plugins show one Signed chip, and search is usable on phones. ([#1021](https://github.com/HolyArrs/HolyArrs/issues/1021)) [@mandopatriot]

### Thanks
Thanks to @redzacmx3, @revog, @OleksiyPenkov, @tyleratk, @Burner3212 and @mandopatriot for the reports, and to almostepic89, roychassi, userusernamename, chesh and purewasabi on the forum.

## [1.3.21] - 2026-12-03
### Fixed
- Import accepts grabs with umlauts, a German subtitle or a year one off. ([#1175](https://github.com/HolyArrs/HolyArrs/issues/1175))
- A new folder pattern now applies to titles already in the Library. ([#1178](https://github.com/HolyArrs/HolyArrs/issues/1178)) [@AlbertFlindt]
- Followed links are counted, Review accepts them and import by hand reads their size. ([#1182](https://github.com/HolyArrs/HolyArrs/issues/1182)) [@Sekaiji]
- Rescan updates the quality of a file swapped in place before 1.3.11. ([#1184](https://github.com/HolyArrs/HolyArrs/issues/1184)) [@ArBohe]
- A show the details source no longer finds keeps its fetch time. ([#1187](https://github.com/HolyArrs/HolyArrs/issues/1187))
- The red dot on your own Metadata keys clears. ([#1192](https://github.com/HolyArrs/HolyArrs/issues/1192)) [@badgumby]
- The Source test reports the real error when a Newznab Source answers 429. ([#1201](https://github.com/HolyArrs/HolyArrs/issues/1201)) [@ahatzz11]
- With your own keys, new albums show up and artists get a fresh music package. ([#1218](https://github.com/HolyArrs/HolyArrs/issues/1218)) [@mrjano]
- German "Subbed" and "OmU" releases are no longer read as German audio. ([#1242](https://github.com/HolyArrs/HolyArrs/issues/1242)) [@redzacmx3]
- A double-episode release picked by hand for one episode imports. ([#1247](https://github.com/HolyArrs/HolyArrs/issues/1247)) [@redzacmx3]
- Single sign-on keeps your issuer exactly as typed, so Authelia works. ([#1260](https://github.com/HolyArrs/HolyArrs/issues/1260)) [@s17t]
- The Library sort order is kept and saves with a custom filter. ([#1294](https://github.com/HolyArrs/HolyArrs/issues/1294)) [@kabatp]
- Review no longer holds a release when the wanted language is on another audio track. ([#1314](https://github.com/HolyArrs/HolyArrs/issues/1314)) [@Sekaiji]
- "Search when added" still runs if the metadata refresh fails. ([#1315](https://github.com/HolyArrs/HolyArrs/issues/1315)) [@Sekaiji]
- Search by ID also tries wanted-language names. ([#1327](https://github.com/HolyArrs/HolyArrs/issues/1327)) [@Patonon]

### Plugins
- Whisper Subtitles 1.0.1, Fidelity 1.0.0, Jemplex 1.6.0, Discord 1.1.0 and Soulseek (slskd) 0.2.2 are in the plugin list. Soulseek needs 1.3.17 or newer.

### Thanks
Thanks to @AlbertFlindt, @Sekaiji, @ArBohe, @badgumby, @ahatzz11, @mrjano, @redzacmx3, @s17t, @kabatp and @Patonon for the reports, and to @mandopatriot (Whisper Subtitles), @atocqueville (Fidelity), @jwiese997 (Jemplex), @NotCavnfox (Discord) and @mbartsch (Soulseek) for their plugins.

## [1.3.20] - 2026-12-03
### Security fixes
- Sign-in: the "skip local login" setting no longer trusts the Docker bridge gateway on its own. (GHSA-g93v-885m-26cr)
- An API key can no longer set up or turn on two-factor sign-in. (GHSA-jrcp-34mp-h878)
- AI apps now wait for your OK on the Approve page before actions run, including plugin tools that change things. (GHSA-q9fp-4hmv-gcv7)
- Downloads and imports check where a link points before following it. (GHSA-pvv8-4fhc-7p2p, GHSA-x98g-gcc2-6xfq, GHSA-9wpw-4xvw-fpww)
- Files added to a downloader by hand follow the same tracker filter. (GHSA-4v3r-3g24-qg37)
- Extra path checks when reading imports, tag files and the plugin manifest cache.
- Also fixed in 1.3.19: GHSA-4wvj-6j5f-pxqv, GHSA-5g2f-xq98-wmqm, GHSA-xrhm-798p-7rgm.
### Changed
- Contributor docs: the pull request template and CONTRIBUTING.md now say the same thing about issues first.

### Thanks
Thanks to @lml20000827, @get-fooby, @Sekaiji and @NurstarK for reporting security issues privately, and @wai-lau for the contributor-docs catch.

## [1.3.19] - 2026-12-03
### Added
- Keep, delete or add single albums from the Library, on phones too. ([#1335](https://github.com/HolyArrs/HolyArrs/issues/1335)) [@mbartsch]
- Search the whole Better copy list at once, after you confirm. ([#1333](https://github.com/HolyArrs/HolyArrs/issues/1333)) [@mbartsch]
- Add or remove tags on the titles you select. ([#1185](https://github.com/HolyArrs/HolyArrs/issues/1185)) [@alexneo2003]
- Add a show with only its pilot. ([#1060](https://github.com/HolyArrs/HolyArrs/issues/1060)) [@mbartsch]
- A title in a second Library folder comes in as another Version. ([#1257](https://github.com/HolyArrs/HolyArrs/issues/1257)) [@NotCavnfox]
- A show in a 1080p and a 4K Sonarr comes over as one title. ([#492](https://github.com/HolyArrs/HolyArrs/issues/492))
- Formats with up to 250 tests come over from Sonarr and Radarr. ([#1299](https://github.com/HolyArrs/HolyArrs/issues/1299)) [@baptiste-gislot]
- Use your own TMDB key while the metadata server is down. ([#1268](https://github.com/HolyArrs/HolyArrs/issues/1268)) [@johnschult] [@NotCavnfox]
- Used and expired invite links can be removed. ([#1061](https://github.com/HolyArrs/HolyArrs/issues/1061)) [@art804] [@NotCavnfox]
- Trusted proxy sign-in makes one account per Jellyfin user. ([#1286](https://github.com/HolyArrs/HolyArrs/issues/1286)) [@wai-lau]
- Shows whose release names a season by its name are found. ([#1283](https://github.com/HolyArrs/HolyArrs/issues/1283)) [@wai-lau]
- Album searches send the year, and retry without it. ([#1332](https://github.com/HolyArrs/HolyArrs/issues/1332)) [@mbartsch]
- qBittorrent with no sign-in can be added. ([#1302](https://github.com/HolyArrs/HolyArrs/issues/1302)) [@baptiste-gislot]
- A plugin widget row can show a figure like the Home tiles. ([#1295](https://github.com/HolyArrs/HolyArrs/issues/1295)) [@futureaeons]
### Fixed
- A removal the downloader refuses stops retrying and asks you. ([#1245](https://github.com/HolyArrs/HolyArrs/issues/1245)) [@mbartsch] [@NotCavnfox]
- Shows with a romaji name are searched by their English name first. ([#1284](https://github.com/HolyArrs/HolyArrs/issues/1284)) [@wai-lau]
- A year at the end of a name in brackets or after a dash is read as the year. ([#1279](https://github.com/HolyArrs/HolyArrs/issues/1279)) [@wai-lau]
- DVDip is read as a DVD source. ([#1281](https://github.com/HolyArrs/HolyArrs/issues/1281)) [@wai-lau]
- Episode versions like S01E01v2 are read. ([#1311](https://github.com/HolyArrs/HolyArrs/issues/1311)) [@wai-lau]
- JAP in a release name means Japanese audio. ([#1181](https://github.com/HolyArrs/HolyArrs/issues/1181)) [@Sekaiji] [@NotCavnfox]
- A file's own release is never offered as a better copy. ([#1188](https://github.com/HolyArrs/HolyArrs/issues/1188)) [@NotCavnfox]
- Choose a release no longer flashes while a search runs. ([#1198](https://github.com/HolyArrs/HolyArrs/issues/1198)) [@AdmiralJunkie] [@NotCavnfox]
- The title page logo no longer blinks on a live update. ([#1234](https://github.com/HolyArrs/HolyArrs/issues/1234)) [@AdmiralJunkie]
- Plugins reading downloads and requests get every row. ([#1126](https://github.com/HolyArrs/HolyArrs/issues/1126)) [@NotCavnfox]
- Choosing an album edition removes the extra audio files. ([#1196](https://github.com/HolyArrs/HolyArrs/issues/1196)) [@mbartsch]
- A hidden track 0 is kept in album editions. ([#1331](https://github.com/HolyArrs/HolyArrs/issues/1331)) [@mbartsch]
- Waiting-for-files rows keep their status and show Review only when ready. ([#1330](https://github.com/HolyArrs/HolyArrs/issues/1330)) [@mbartsch]
- YTS results get their .torrent file link. ([#1334](https://github.com/HolyArrs/HolyArrs/issues/1334)) [@mbartsch]
- Pasted keys and IDs lose stray spaces; passwords stay as typed. ([#1328](https://github.com/HolyArrs/HolyArrs/issues/1328)) [@andrewdunndev]
### Changed
- Normal releases are preferred over Audio Description, unless you want its language. ([#1063](https://github.com/HolyArrs/HolyArrs/issues/1063)) [@mbartsch]
- Server names with accents or other non-Latin letters must be typed in their xn-- form.
- Downloaders get links that HolyArrs fetched first when the Source is on your own network.
### Docs
- Sonarr and Radarr formats come over as traits, with every reason one is left out. ([#1303](https://github.com/HolyArrs/HolyArrs/issues/1303)) [@baptiste-gislot]
### Security
- Tightened how HolyArrs checks server names, plugin connections and download links. Thanks to Nurstar (Aeon.fun) for the reports.

### Thanks
Thanks to [@johnschult](https://github.com/HolyArrs/HolyArrs/issues/1268) for #1268, [@NotCavnfox](https://github.com/NotCavnfox) for #1245, #1061, #1257, #492, #1181, #1126, #1188 and #1198, [@wai-lau](https://github.com/wai-lau) for #1286, #1283, #1284, #1279, #1281 and #1311, [@mbartsch](https://github.com/mbartsch) for #1335, #1333, #1060, #1332, #1196, #1331, #1330, #1334 and #1063, [@alexneo2003](https://github.com/HolyArrs/HolyArrs/issues/1185) for #1185, [@AdmiralJunkie](https://github.com/HolyArrs/HolyArrs/issues/1234) for #1234, caltain on the [forum](https://community.holyarrs.com/t/433) for #1126, [@baptiste-gislot](https://github.com/baptiste-gislot) for #1299, #1302, #1303 and #1328, [@andrewdunndev](https://github.com/HolyArrs/HolyArrs/issues/1328) for #1328, [@futureaeons](https://github.com/HolyArrs/HolyArrs/issues/1295) for #1295, and Nurstar (Aeon.fun) for the security reports. New plugins: Fidelity 1.0.0 by [@atocqueville](https://github.com/atocqueville) and Whisper Subtitles 1.0.1 by [@mandopatriot](https://github.com/mandopatriot).

## [1.3.18] - 2026-12-01
### Added
- Library clean-up rules with a preview, a Leaving soon list and a Keep mark. ([#604](https://github.com/HolyArrs/HolyArrs/issues/604))
- Keep more than one edition of the same album. ([#737](https://github.com/HolyArrs/HolyArrs/issues/737))
- Plugins can learn the file linked to each track and episode. ([#1071](https://github.com/HolyArrs/HolyArrs/issues/1071)) [@futureaeons]
- Plugins can check a finished download before it is imported. ([#995](https://github.com/HolyArrs/HolyArrs/issues/995))
- A plugin's button can link an outside account in one click from My account. ([#828](https://github.com/HolyArrs/HolyArrs/issues/828)) [@NotCavnfox]
- The Add an app sheet can read an old app from a backup file. ([#674](https://github.com/HolyArrs/HolyArrs/issues/674)) [@diblaze]

### Thanks
Thanks to [@diblaze](https://github.com/HolyArrs/HolyArrs/issues/674) for #674, [@NotCavnfox](https://github.com/HolyArrs/HolyArrs/issues/828) for #828 and futureaeons on the [forum](https://community.holyarrs.com/t/419) for #1071.

## [1.3.17] - 2026-12-01
### Added
- Pick a different folder for each person's requests. ([#983](https://github.com/HolyArrs/HolyArrs/issues/983)) [@samAnnisBrown]
- Requested titles land on the person's Plex watchlist. ([#774](https://github.com/HolyArrs/HolyArrs/issues/774)) [@sittingmongoose]
- Subtitle cleanup catches ads mid-file and cleans other apps' subtitles. ([#825](https://github.com/HolyArrs/HolyArrs/issues/825)) [@mandopatriot]
- Added qualities can have their own folders and their own copy. ([#700](https://github.com/HolyArrs/HolyArrs/issues/700)) [@Nviviri]
- Members see a plainer account page and only their own media server. ([#694](https://github.com/HolyArrs/HolyArrs/issues/694)) [@jammin1911]
- Setup reads the Sonarr and Radarr variable names. ([#1115](https://github.com/HolyArrs/HolyArrs/issues/1115)) [@aaronkyriesenbach]
- New titles get their Plex label a minute after arriving. ([#759](https://github.com/HolyArrs/HolyArrs/issues/759))
- The Explore hover preview shows genres. ([#847](https://github.com/HolyArrs/HolyArrs/issues/847)) [@21omen]
- Every plugin can be allowed to reach your own servers. ([#1272](https://github.com/HolyArrs/HolyArrs/issues/1272))

## [1.3.16] - 2026-12-01
### Added
- Each Source can set its own seed goal, filled from Prowlarr. ([#948](https://github.com/HolyArrs/HolyArrs/issues/948)) [@MikP87]
- Choose a release shows each torrent's file count and file list. ([#958](https://github.com/HolyArrs/HolyArrs/issues/958))
- Recently deleted has a Delete now button. ([#693](https://github.com/HolyArrs/HolyArrs/issues/693)) [@tactilebiscuit4]
- Rename files also renames the movie folder, and so does an upgrade. ([#775](https://github.com/HolyArrs/HolyArrs/issues/775))
- A File missing filter and a relink for renamed folders. ([#1073](https://github.com/HolyArrs/HolyArrs/issues/1073))
- Import lists unsure matches from the surest down. ([#1074](https://github.com/HolyArrs/HolyArrs/issues/1074))
- The {release_torrent} naming word uses the torrent's own name. ([#1069](https://github.com/HolyArrs/HolyArrs/issues/1069))
- Pick rules can skip releases packed in RAR, ZIP or 7z. ([#959](https://github.com/HolyArrs/HolyArrs/issues/959))
- A replaced download moves to the category you choose in qBittorrent. ([#1068](https://github.com/HolyArrs/HolyArrs/issues/1068))
- Search other words when you choose a release by hand. ([#795](https://github.com/HolyArrs/HolyArrs/issues/795))
- Apply the music defaults to artists already in the Library. ([#738](https://github.com/HolyArrs/HolyArrs/issues/738))
- A Log level setting adds more detail to the event log. ([#991](https://github.com/HolyArrs/HolyArrs/issues/991))

## [1.3.15] - 2026-12-01
### Added
- Rename the movies you tick from one dialog. ([#1132](https://github.com/HolyArrs/HolyArrs/issues/1132)) [@Mo7y]
- A Reduce motion switch turns animations down. ([#727](https://github.com/HolyArrs/HolyArrs/issues/727)) [@sajadabedi]
- Language packs from older versions still translate. ([#1125](https://github.com/HolyArrs/HolyArrs/issues/1125)) [@Yakouaho]
- Allow a title on the Never-add list again from its page. ([#791](https://github.com/HolyArrs/HolyArrs/issues/791))
- Settings: the trailer autoplay hint names every place trailers play. ([#778](https://github.com/HolyArrs/HolyArrs/issues/778))
- Plugins stop with a warning; the log says when limits are off. ([#1072](https://github.com/HolyArrs/HolyArrs/issues/1072)) [@futureaeons]
- The Unraid template starts with one shared /data folder. ([#776](https://github.com/HolyArrs/HolyArrs/issues/776))
- Followed shows not yet in the Library show on the Calendar. ([#1106](https://github.com/HolyArrs/HolyArrs/issues/1106)) [@zeppu]
- Check releases works on shows too. ([#934](https://github.com/HolyArrs/HolyArrs/issues/934)) [@AdmiralJunkie]
- Plugins has a Refresh button that checks for new plugins right away.
### Fixed
- Moving a title moves its whole folder, rescan-found files too. ([#1079](https://github.com/HolyArrs/HolyArrs/issues/1079)) [@futureaeons]
- Rescanning one title marks its deleted files missing. ([#705](https://github.com/HolyArrs/HolyArrs/issues/705)) [@IonBazan]
- Single sign-on says why the provider could not be reached. ([#1047](https://github.com/HolyArrs/HolyArrs/issues/1047)) [@MeikelLP]
- Hands-off mode no longer asks for a Library folder. ([#710](https://github.com/HolyArrs/HolyArrs/issues/710)) [@JulianAtkins]
- Choosing an episode order rescans the show's folder. ([#1082](https://github.com/HolyArrs/HolyArrs/issues/1082))
- Movie folder patterns refuse words only a file can fill. ([#1077](https://github.com/HolyArrs/HolyArrs/issues/1077))
- Pages change without the fade in Firefox. ([#818](https://github.com/HolyArrs/HolyArrs/issues/818)) [@mandopatriot]
### Docs
- Keep a 3D copy of a movie as a second Version. ([#751](https://github.com/HolyArrs/HolyArrs/issues/751))

## [1.3.14] - 2026-12-01
### Added
- Searching with a year or an id finds the right title. ([#989](https://github.com/HolyArrs/HolyArrs/issues/989)) [@JulianAtkins] [@Jaylouisw]
- Check releases keeps every torrent, even ones sharing a name. ([#715](https://github.com/HolyArrs/HolyArrs/issues/715)) [@JulianAtkins]
- Sources and Downloaders turn green on their own after a slow start. ([#711](https://github.com/HolyArrs/HolyArrs/issues/711)) [@JulianAtkins]
- Pick rules can want every language HolyArrs reads, not just 26. ([#760](https://github.com/HolyArrs/HolyArrs/issues/760))
### Fixed
- Changing Pick rules keeps Check releases open. ([#714](https://github.com/HolyArrs/HolyArrs/issues/714)) [@JulianAtkins]
- An NZB a Source sends is checked before SABnzbd gets it. ([#932](https://github.com/HolyArrs/HolyArrs/issues/932)) [@neno20st]
- A plain website address points you to Prowlarr or Jackett. ([#1040](https://github.com/HolyArrs/HolyArrs/issues/1040)) [@flaggz]
- Cyrillic and other non-Latin show names are found on word-only Sources. ([#1066](https://github.com/HolyArrs/HolyArrs/issues/1066)) [@redragor]
- Releases named with a translated title match their movie or show. ([#820](https://github.com/HolyArrs/HolyArrs/issues/820))
- Genre and category pages retry instead of showing empty. ([#713](https://github.com/HolyArrs/HolyArrs/issues/713)) [@JulianAtkins]
- One title the metadata server refuses no longer stalls an import. ([#697](https://github.com/HolyArrs/HolyArrs/issues/697)) [@jammin1911]
- One failed lookup no longer pauses every background lookup. ([#787](https://github.com/HolyArrs/HolyArrs/issues/787)) [@Harybo]
- Adding a show with TVMaze finds it. ([#811](https://github.com/HolyArrs/HolyArrs/issues/811)) [@beliy1985]
- Add to library stays when shows use TheTVDB for details. ([#1075](https://github.com/HolyArrs/HolyArrs/issues/1075))
### Changed
- A Downloader that is down is logged once, not every minute. ([#807](https://github.com/HolyArrs/HolyArrs/issues/807))

## [1.3.13] - 2026-11-30
### Added
- Season packs on qBittorrent get a few episodes at a time again. ([#843](https://github.com/HolyArrs/HolyArrs/issues/843)) [@SSD2019]
- Removing a Downloader closes its failed downloads. ([#1133](https://github.com/HolyArrs/HolyArrs/issues/1133)) [@AlbertFlindt]
- Albums follow the Pressing your files' tags name. ([#736](https://github.com/HolyArrs/HolyArrs/issues/736))
- Unmatched music files say why, naming their Pressing. ([#739](https://github.com/HolyArrs/HolyArrs/issues/739))
### Fixed
- Download progress shows the downloader's own number, no flipping. ([#985](https://github.com/HolyArrs/HolyArrs/issues/985)) [@hemanth1986]
- A refused show or album import removes its download. ([#1031](https://github.com/HolyArrs/HolyArrs/issues/1031)) [@Burner3212] [@NotCavnfox]
- RuTracker music names with a [16/44] tag are read right. ([#1062](https://github.com/HolyArrs/HolyArrs/issues/1062)) [@futureaeons]
- Scans and imports skip macOS ._ files. ([#1118](https://github.com/HolyArrs/HolyArrs/issues/1118)) [@trentburke]
- Movie folders named like "Matrix, The (1999)" match on import. ([#1043](https://github.com/HolyArrs/HolyArrs/issues/1043)) [@reztierk]

## [1.3.12] - 2026-11-30
### Added
- Pick which seasons to add when adding a show. ([#994](https://github.com/HolyArrs/HolyArrs/issues/994))
- Invites can make the new person's Jellyfin or Emby account. ([#502](https://github.com/HolyArrs/HolyArrs/issues/502)) [@NotCavnfox]
- Titles you already have on Plex, Jellyfin or Emby show as owned. ([#1067](https://github.com/HolyArrs/HolyArrs/issues/1067)) [@espensgr]
- Write .plexmatch and NFO files so media servers match by id. ([#951](https://github.com/HolyArrs/HolyArrs/issues/951)) [@thatguy2130] [@NotCavnfox]
- Sources show their picks, last pick and last result. ([#743](https://github.com/HolyArrs/HolyArrs/issues/743))
- Asking for 4K is a permission the owner grants. ([#1102](https://github.com/HolyArrs/HolyArrs/issues/1102)) [@NotCavnfox]
- Downloader paths can be network shares like `\\server\share`. ([#875](https://github.com/HolyArrs/HolyArrs/issues/875)) [@ArChAnG3LsFuRy]
### Fixed
- Files with no HDR in the name get HDR from the file. ([#874](https://github.com/HolyArrs/HolyArrs/issues/874)) [@ArChAnG3LsFuRy]
- Failed downloads can be removed, even once the downloader dropped them. ([#695](https://github.com/HolyArrs/HolyArrs/issues/695)) [@tactilebiscuit4]
- Removing a download clears its Review rows. ([#1070](https://github.com/HolyArrs/HolyArrs/issues/1070))
- A refused torrent seeds before it is removed. ([#1031](https://github.com/HolyArrs/HolyArrs/issues/1031)) [@Burner3212] [@NotCavnfox]
- Imports match a grabbed file with a glued or re-scripted name. ([#1083](https://github.com/HolyArrs/HolyArrs/issues/1083)) [@biacz]
- Existing episode files link by episode name, not position. ([#1029](https://github.com/HolyArrs/HolyArrs/issues/1029)) [@Burner3212] [@NotCavnfox]
- Movie imports read quality from the grabbed release. ([#770](https://github.com/HolyArrs/HolyArrs/issues/770)) [@kusogejp] [@wlatic]
- Explore's + lets members pick a quality. ([#1090](https://github.com/HolyArrs/HolyArrs/issues/1090)) [@Nviviri]
- An adopted movie below good enough looks for a better copy. ([#1089](https://github.com/HolyArrs/HolyArrs/issues/1089)) [@Sekaiji]
- A bracketed site name in front is not the title. ([#1080](https://github.com/HolyArrs/HolyArrs/issues/1080))
- Tags and the group in one last bracket keep the source. ([#1095](https://github.com/HolyArrs/HolyArrs/issues/1095)) [@NotCavnfox]
- Plugin pages scroll once and are not clipped at the corners. ([#1012](https://github.com/HolyArrs/HolyArrs/issues/1012)) [@atocqueville]
- The tag box suggests tags in the app's own list. ([#1130](https://github.com/HolyArrs/HolyArrs/issues/1130)) [@alexneo2003]
- A music artist that can't be found is tried again later. ([#1096](https://github.com/HolyArrs/HolyArrs/issues/1096))

## [1.3.11] - 2026-11-29
### Added
- Plugins can add subtitle sites, even ones that write subtitles from the audio. ([#327](https://github.com/HolyArrs/HolyArrs/issues/327)) [@mandopatriot]
- Save a movie or episode file to your device. ([#784](https://github.com/HolyArrs/HolyArrs/issues/784)) [@wozniakpawel]
- Pick the page HolyArrs opens on: Home, Explore, New & Popular or Library. ([#785](https://github.com/HolyArrs/HolyArrs/issues/785)) [@wozniakpawel]
- Set tags on a title from its Library tab or when adding it. ([#1001](https://github.com/HolyArrs/HolyArrs/issues/1001)) [@alexneo2003]
- Want an episode in one Version only, like just the dub. ([#842](https://github.com/HolyArrs/HolyArrs/issues/842)) [@aritmp]
- qBittorrent can move imported torrents to one category or one per type. ([#1098](https://github.com/HolyArrs/HolyArrs/issues/1098))
### Fixed
- Releases rank by the seeder counts the trackers really see. ([#1059](https://github.com/HolyArrs/HolyArrs/issues/1059)) [@wai-lau]
- Symlinked downloads import when links are followed. ([#754](https://github.com/HolyArrs/HolyArrs/issues/754)) [@maaximal]
- A file replaced in place is read again on rescan. ([#832](https://github.com/HolyArrs/HolyArrs/issues/832)) [@ArBohe] [@wlatic]
### Community plugins
- [Whisper Subtitles](https://github.com/mandopatriot/whisper-subtitles) by [@mandopatriot](https://github.com/mandopatriot)
- [Discord](https://github.com/NotCavnfox/holyarrs-discord) by [@NotCavnfox](https://github.com/NotCavnfox)

## [1.3.10] - 2026-11-29
### Added
- Link an album to its folder by hand, with a preview. ([#898](https://github.com/HolyArrs/HolyArrs/issues/898)) [@ArBohe] [@Jaylouisw]
- Plugins pick their folders from your Library folders. ([#1030](https://github.com/HolyArrs/HolyArrs/issues/1030)) [@booooza] [@Jaylouisw]
- Settings warns when tags leave titles with no Source to search. ([#1003](https://github.com/HolyArrs/HolyArrs/issues/1003)) [@alexneo2003]
### Fixed
- Stall times go under an hour; dead grabs no longer block them. ([#1058](https://github.com/HolyArrs/HolyArrs/issues/1058)) [@wai-lau]
- Library shows titles in your language, like Explore. ([#1044](https://github.com/HolyArrs/HolyArrs/issues/1044)) [@NiftyMule]
- A refused movie download is cleared from its Downloader. ([#1053](https://github.com/HolyArrs/HolyArrs/pull/1053)) [@Burner3212] [@NotCavnfox]
### Thanks
Thanks to [@Jaylouisw](https://github.com/HolyArrs/HolyArrs/pull/1019), [@wai-lau](https://github.com/HolyArrs/HolyArrs/pull/1057), [@NiftyMule](https://github.com/HolyArrs/HolyArrs/pull/1045), [@NotCavnfox](https://github.com/HolyArrs/HolyArrs/pull/1053), [@alexneo2003](https://github.com/HolyArrs/HolyArrs/pull/1004), [@wlatic](https://github.com/HolyArrs/HolyArrs/pull/879), [@ArBohe](https://github.com/HolyArrs/HolyArrs/issues/898), [@booooza](https://github.com/HolyArrs/HolyArrs/issues/1030) and [@Burner3212](https://github.com/HolyArrs/HolyArrs/issues/1031).

## [1.3.9] - 2026-11-29
### Fixed
- Album tracks named with "&" or a shorter title import again. ([#1049](https://github.com/HolyArrs/HolyArrs/issues/1049)) [@futureaeons] [@NotCavnfox]
- Usenet albums are no longer refused for their file count. ([#1046](https://github.com/HolyArrs/HolyArrs/issues/1046)) [@futureaeons] [@NotCavnfox]
- An album grab that waits in the queue keeps all its tracks. ([#1048](https://github.com/HolyArrs/HolyArrs/issues/1048)) [@futureaeons] [@NotCavnfox]
- Sources work again through proxies like Gluetun. ([#718](https://github.com/HolyArrs/HolyArrs/issues/718)) [@AdmiralJunkie] [@Jaylouisw]
- A failed metadata lookup no longer counts as refreshed. ([#1013](https://github.com/HolyArrs/HolyArrs/pull/1013)) [@Jaylouisw]
- Plugins get their key when the owner allows running without the file lock. ([#746](https://github.com/HolyArrs/HolyArrs/issues/746)) [@atocqueville] [@Jaylouisw]
- A file matched by hand shows its quality right away. ([#1038](https://github.com/HolyArrs/HolyArrs/issues/1038)) [@mrijke]

## [1.3.8] - 2026-11-29
### Added
- Needs a decision alerts open the download they are about. ([#939](https://github.com/HolyArrs/HolyArrs/issues/939)) [@maaximal]
### Fixed
- Imports that worked on a retry show as imported in History. ([#1064](https://github.com/HolyArrs/HolyArrs/issues/1064)) [@mbartsch]
- Settings no longer stays blank after leaving My account. ([#1032](https://github.com/HolyArrs/HolyArrs/issues/1032)) [@AdmiralJunkie] [@Jaylouisw]
- The bell count matches the pinned alerts in the list. ([#909](https://github.com/HolyArrs/HolyArrs/issues/909)) [@mbartsch] [@Jaylouisw]
- Pinned alerts are no longer cut off at the bottom. ([#936](https://github.com/HolyArrs/HolyArrs/issues/936)) [@maaximal] [@Jaylouisw]
- Kodi picks up new shows and clears removed ones. ([#1024](https://github.com/HolyArrs/HolyArrs/issues/1024)) [@booooza]
- Single-file torrents from rdt-client import again. ([#984](https://github.com/HolyArrs/HolyArrs/issues/984)) [@hemanth1986] [@Jaylouisw]

## [1.3.7] - 2026-11-29
### Added
- The owner picks what new people can do when they join. ([#691](https://github.com/HolyArrs/HolyArrs/issues/691))
- History shows why a search failed. ([#999](https://github.com/HolyArrs/HolyArrs/issues/999)) [@alexneo2003]
### Fixed
- Searching a title with its year, like "Strike 2017", finds it. ([#989](https://github.com/HolyArrs/HolyArrs/issues/989)) [@JulianAtkins] [@Jaylouisw]
- Show files named by the show's letters, like "DBS", import again. ([#950](https://github.com/HolyArrs/HolyArrs/issues/950)) [@thatguy2130] [@Jaylouisw]
- Two Downloaders on one qBittorrent no longer share categories. ([#952](https://github.com/HolyArrs/HolyArrs/issues/952)) [@thatguy2130] [@Jaylouisw]
- IPTorrents added with a cookie shows sizes again. ([#930](https://github.com/HolyArrs/HolyArrs/pull/930)) [@mbartsch]
- The Plugins Refresh button fetches the lists right away. ([#1006](https://github.com/HolyArrs/HolyArrs/pull/1006))
### Community plugins
- [Discord](https://github.com/NotCavnfox/holyarrs-discord) by [@NotCavnfox](https://github.com/NotCavnfox)

## [1.3.6] - 2026-11-27
### Fixed
- Plugin lists update again after the signing key change.
### Community plugins
- [Discord](https://github.com/NotCavnfox/holyarrs-discord) by [@NotCavnfox](https://github.com/NotCavnfox)
- [FlareSolverr](https://github.com/wozniakpawel/holyarrs-flaresolverr) by [@wozniakpawel](https://github.com/wozniakpawel)
- [Language Checker](https://github.com/roychassi/language-checker) by [@roychassi](https://github.com/roychassi)

## [1.3.5] - 2026-11-27
### Fixed
- A missing movie file no longer blocks its new file. ([#798](https://github.com/HolyArrs/HolyArrs/issues/798)) [@Jaylouisw]
- Prowlarr music indexers now search for albums. ([#849](https://github.com/HolyArrs/HolyArrs/issues/849)) [@saltbo]
- Language packs install again on new versions. ([#767](https://github.com/HolyArrs/HolyArrs/issues/767)) [@denbdenb]
- One rescan marks a moved file missing. ([#809](https://github.com/HolyArrs/HolyArrs/issues/809))
- Movies with no poster get one in the scheduled refresh. ([#810](https://github.com/HolyArrs/HolyArrs/issues/810)) [@Jaylouisw]
- Long title pills clear the search bar; spacing fixes. ([#931](https://github.com/HolyArrs/HolyArrs/issues/931)) [@AdmiralJunkie]
- Show imports read quality from the grabbed release. ([#770](https://github.com/HolyArrs/HolyArrs/issues/770)) [@kusogejp] [@wlatic]
- Imports trust the grab when a file shortens the show name. ([#950](https://github.com/HolyArrs/HolyArrs/issues/950)) [@thatguy2130] [@Jaylouisw]
- Staff can change a show's only Version. ([#796](https://github.com/HolyArrs/HolyArrs/issues/796)) [@lunim]
- Show settings say Kept in part when some is kept. ([#927](https://github.com/HolyArrs/HolyArrs/issues/927)) [@AdmiralJunkie]
- The empty season note fits on one line. ([#928](https://github.com/HolyArrs/HolyArrs/issues/928)) [@AdmiralJunkie] [@Jaylouisw]
- Calendar jumps back to the current day again. ([#929](https://github.com/HolyArrs/HolyArrs/issues/929)) [@AdmiralJunkie]
- Found music files match after an artist refresh. ([#735](https://github.com/HolyArrs/HolyArrs/issues/735))
- Album folders like "5_55 [FLAC 24-96]" match their album. ([#898](https://github.com/HolyArrs/HolyArrs/issues/898)) [@ArBohe] [@Jaylouisw]
- Import by hand can pick the album's Pressing. ([#777](https://github.com/HolyArrs/HolyArrs/issues/777))
- Plugins get an API token without the file lock. ([#746](https://github.com/HolyArrs/HolyArrs/issues/746)) [@atocqueville] [@Jaylouisw]
- Newly published plugins show when none are installed. ([#924](https://github.com/HolyArrs/HolyArrs/issues/924))
- An empty number setting turns Save off. ([#922](https://github.com/HolyArrs/HolyArrs/issues/922))
- Developer plugins no longer show a Signed chip. ([#921](https://github.com/HolyArrs/HolyArrs/issues/921))
- The bell counts the same alerts the panel shows. ([#909](https://github.com/HolyArrs/HolyArrs/issues/909)) [@mbartsch] [@Jaylouisw]
- The alerts panel scrolls so pinned rows aren't cut off. ([#936](https://github.com/HolyArrs/HolyArrs/issues/936)) [@maaximal] [@Jaylouisw]
- The same Downloader warning names the shared category. ([#952](https://github.com/HolyArrs/HolyArrs/issues/952)) [@thatguy2130] [@Jaylouisw]
- Paused search-only Sources retry once their wait is over. ([#711](https://github.com/HolyArrs/HolyArrs/issues/711)) [@JulianAtkins]
- Home no longer waits for pictures on every visit. ([#758](https://github.com/HolyArrs/HolyArrs/issues/758)) [@lunim]
- Partly fixed: tvdb:<id> search without a TheTVDB key says why. ([#732](https://github.com/HolyArrs/HolyArrs/issues/732))
### Security
- Plugins trust a new main signing key and an offline backup key. ([#960](https://github.com/HolyArrs/HolyArrs/pull/960))

## [1.3.4] - 2026-11-26
### Added
- Outside links now sit higher on the title page. ([#745](https://github.com/HolyArrs/HolyArrs/issues/745))
- Music import shows which artist is which in the match list. ([#741](https://github.com/HolyArrs/HolyArrs/issues/741))
### Fixed
- 4K files with no quality in the name now show as 4K. ([#874](https://github.com/HolyArrs/HolyArrs/issues/874)) [@ArChAnG3LsFuRy]
- Episode names from TheTVDB come in your language. ([#769](https://github.com/HolyArrs/HolyArrs/issues/769)) [@kusogejp]
- Future-only show asks with nothing listed show Upcoming, not Processing. ([#716](https://github.com/HolyArrs/HolyArrs/issues/716)) [@art804]
- Deleted files leave the holding folder right on their keep time. ([#802](https://github.com/HolyArrs/HolyArrs/issues/802))
- Removing an artist stops its running refresh. ([#805](https://github.com/HolyArrs/HolyArrs/issues/805)) [@futureaeons]
- Sync fix only retimes subtitles HolyArrs saved. ([#837](https://github.com/HolyArrs/HolyArrs/issues/837)) [@mandopatriot]
- Who watched what opens when two accounts share a name. ([#734](https://github.com/HolyArrs/HolyArrs/issues/734))
### Security
- Thanks to Andreas DÃƒÂ¸hl for reporting the signing-key gap fixed in 1.3.2. ([#839](https://github.com/HolyArrs/HolyArrs/pull/839))

## [1.3.3] - 2026-11-26
### Fixed
- Sources work through an HTTP proxy like Gluetun again. ([#768](https://github.com/HolyArrs/HolyArrs/issues/768)) [@kusogejp]
- Pick rules in Check releases can be changed from Standard. ([#714](https://github.com/HolyArrs/HolyArrs/issues/714)) [@JulianAtkins]
- SABnzbd downloads import when the job folder is the save folder. ([#861](https://github.com/HolyArrs/HolyArrs/issues/861)) [@mikeruhl]
- Knaben feed checks ask only for the kinds you want. ([#806](https://github.com/HolyArrs/HolyArrs/issues/806)) [@art804]
- Developer plugins with settings show the Settings button. ([#834](https://github.com/HolyArrs/HolyArrs/issues/834)) [@mandopatriot]
- Install on a developer plugin's card uses its folder. ([#835](https://github.com/HolyArrs/HolyArrs/issues/835)) [@mandopatriot]
- Owner hosts keep every port saved for a host name. ([#836](https://github.com/HolyArrs/HolyArrs/issues/836)) [@mandopatriot]
- History shows subtitle and cleanup details. ([#823](https://github.com/HolyArrs/HolyArrs/issues/823)) [@mandopatriot]
- Import takes a release the Pick rules chose as equal. ([#826](https://github.com/HolyArrs/HolyArrs/issues/826)) [@atocqueville]
### Changed
- Cleanup says All languages, with a hint. ([#824](https://github.com/HolyArrs/HolyArrs/issues/824)) [@mandopatriot]

## [1.3.2] - 2026-11-26
### Added
- Import files by hand right from the Library Add menu. ([#692](https://github.com/HolyArrs/HolyArrs/issues/692)) [@Harybo]
- Movie files are checked before import: length, video and audio. ([#611](https://github.com/HolyArrs/HolyArrs/issues/611))
- Plugins can open a site's bot check for you. ([#865](https://github.com/HolyArrs/HolyArrs/issues/865)) ([#918](https://github.com/HolyArrs/HolyArrs/pull/918)) [@wozniakpawel]
- Approved anime can go to its own folder. ([#855](https://github.com/HolyArrs/HolyArrs/pull/855)) [@NotCavnfox]
- Delete a single movie file from the Library tab. ([#821](https://github.com/HolyArrs/HolyArrs/issues/821)) [@maaximal]
- Import a library keeps going with the page closed. ([#712](https://github.com/HolyArrs/HolyArrs/issues/712))
- Pick rules get an SDR 4K trait and catch more AI upscales. ([#610](https://github.com/HolyArrs/HolyArrs/issues/610))
- Pick anyway on a season search takes releases named for the show. ([#764](https://github.com/HolyArrs/HolyArrs/issues/764)) [@wai-lau]
- YTS is built in as a movie search and feed. ([#817](https://github.com/HolyArrs/HolyArrs/pull/817)) [@mbartsch]
- Titlovi joins the subtitle sites. ([#688](https://github.com/HolyArrs/HolyArrs/pull/688)) [@gorpet]
- The owner and an API key can come from files at start. ([#660](https://github.com/HolyArrs/HolyArrs/pull/660)) [@bobberb]
- Discord Alerts come as one card with the poster, and mark upgrades. ([#733](https://github.com/HolyArrs/HolyArrs/issues/733))
- The Alerts panel shows an alert's full text. ([#852](https://github.com/HolyArrs/HolyArrs/pull/852)) [@NotCavnfox]
- Library alerts open their title; search alerts name show and episode. ([#830](https://github.com/HolyArrs/HolyArrs/issues/830)) [@maaximal]
- A plugin can bring its own download type. ([#864](https://github.com/HolyArrs/HolyArrs/pull/864))
- A plugin can list and remove its own links. ([#854](https://github.com/HolyArrs/HolyArrs/pull/854)) [@NotCavnfox]
- The approve screen shows the remote-access warning. ([#699](https://github.com/HolyArrs/HolyArrs/issues/699)) [@almostepic89]
- The No file lock tag explains what it means. ([#698](https://github.com/HolyArrs/HolyArrs/issues/698)) [@almostepic89]
- Download counts show on first view and on Language Packs. ([#851](https://github.com/HolyArrs/HolyArrs/pull/851))
- A movie in a 1080p and a 4K Radarr becomes one title. ([#648](https://github.com/HolyArrs/HolyArrs/pull/648)) [@sittingmongoose]
- Files keep scene name and group, and score with the original language. ([#783](https://github.com/HolyArrs/HolyArrs/issues/783)) [@wlatic]
- One Source per site when Prowlarr, Sonarr and Radarr are imported. ([#669](https://github.com/HolyArrs/HolyArrs/pull/669)) [@wozniakpawel]
- Naming comes over with the Radarr-style words. ([#857](https://github.com/HolyArrs/HolyArrs/issues/857)) [@wlatic]
- Removing a copy's protection asks in the app's own dialog. ([#150](https://github.com/HolyArrs/HolyArrs/issues/150))
- Show settings get a Future seasons only option. ([#720](https://github.com/HolyArrs/HolyArrs/issues/720)) ([#721](https://github.com/HolyArrs/HolyArrs/issues/721)) [@prantzos]
### Fixed
- Back keeps you on the Explore or New & Popular tab. ([#753](https://github.com/HolyArrs/HolyArrs/pull/753)) [@lancewilhelm]
- Each watch link shows once when a server is added twice. ([#717](https://github.com/HolyArrs/HolyArrs/issues/717)) [@ansuehu]
- Rescan commands rescan the title, or the whole Library. ([#808](https://github.com/HolyArrs/HolyArrs/issues/808))
- Shows with hundreds of episodes on a network share now import. ([#682](https://github.com/HolyArrs/HolyArrs/issues/682)) [@toverux]
- A show no longer takes another show's picture or episodes. ([#342](https://github.com/HolyArrs/HolyArrs/issues/342))
- Feed checks no longer time out on big libraries. ([#747](https://github.com/HolyArrs/HolyArrs/issues/747)) [@diblaze]
- SABnzbd speed goes only to jobs that are downloading. ([#838](https://github.com/HolyArrs/HolyArrs/issues/838)) [@lancewilhelm]
- Empty Usenet job folders are deleted after a move import. ([#724](https://github.com/HolyArrs/HolyArrs/issues/724)) [@lancewilhelm]
- Imports retry when files from a remote downloader arrive late. ([#829](https://github.com/HolyArrs/HolyArrs/pull/829)) [@mbartsch]
- qBittorrent works behind proxies that compress answers, like qui. ([#846](https://github.com/HolyArrs/HolyArrs/pull/846)) [@NotCavnfox]
- DUAL or MULTi names now say audio is checked at import. ([#797](https://github.com/HolyArrs/HolyArrs/issues/797)) [@lunim]
- German DL keeps the original language in imported Pick rules. ([#858](https://github.com/HolyArrs/HolyArrs/issues/858)) [@wlatic]
- MULTi releases without your language are skipped before download. ([#750](https://github.com/HolyArrs/HolyArrs/pull/750)) [@aritmp]
- "amp" in a release name matches "&". ([#762](https://github.com/HolyArrs/HolyArrs/issues/762)) [@wai-lau]
- Anime names with alt-titles or [Group][Title][Episode] read right. ([#763](https://github.com/HolyArrs/HolyArrs/issues/763)) [@wai-lau]
- MKV audio with no language tag is read as English. ([#850](https://github.com/HolyArrs/HolyArrs/pull/850)) [@aguanitallc]
- IPTorrents sizes with odd spaces are read right. ([#833](https://github.com/HolyArrs/HolyArrs/pull/833)) [@mbartsch]
- Single sign-on started from another address goes through. ([#708](https://github.com/HolyArrs/HolyArrs/issues/708)) [@wozniakpawel]
- An expired sign-in goes to sign-in, not stuck on Reconnecting. ([#793](https://github.com/HolyArrs/HolyArrs/issues/793))
- Only warnings and errors light the Settings dot. ([#786](https://github.com/HolyArrs/HolyArrs/issues/786))
- Plugin limit labels stay whole and boxes stay on one line. ([#862](https://github.com/HolyArrs/HolyArrs/issues/862))
- The report says tags stay behind, not that HolyArrs has none. ([#672](https://github.com/HolyArrs/HolyArrs/issues/672)) [@diblaze]
- Forgetting saved keys while HolyArrs runs now says how. ([#676](https://github.com/HolyArrs/HolyArrs/issues/676)) [@diblaze]
- An empty show folder no longer breaks an import. ([#845](https://github.com/HolyArrs/HolyArrs/pull/845)) [@NotCavnfox]
- Who watched what no longer breaks on two same-name accounts. ([#734](https://github.com/HolyArrs/HolyArrs/issues/734))
- Old import reports open, and plugin screens drop garbled symbols. ([#925](https://github.com/HolyArrs/HolyArrs/pull/925))
### Changed
- The key icon's bar starts at the ring's edge. ([#683](https://github.com/HolyArrs/HolyArrs/issues/683)) [@sunboyy]
- Plain permission names, full-width own-server box, one-line TV shows button. ([#945](https://github.com/HolyArrs/HolyArrs/pull/945))
### Security
- Release builds keep signing keys apart and ship with provenance. ([#839](https://github.com/HolyArrs/HolyArrs/pull/839))

### Thanks

Thanks to [@dhruv1220](https://github.com/HolyArrs/HolyArrs/pull/812), [@NotCavnfox](https://github.com/HolyArrs/HolyArrs/pull/854), [@diblaze](https://github.com/HolyArrs/HolyArrs/pull/673), [@lancewilhelm](https://github.com/HolyArrs/HolyArrs/pull/840), [@mbartsch](https://github.com/HolyArrs/HolyArrs/pull/817), [@wai-lau](https://github.com/HolyArrs/HolyArrs/pull/772), [@wlatic](https://github.com/HolyArrs/HolyArrs/issues/783), [@wozniakpawel](https://github.com/HolyArrs/HolyArrs/pull/918), [u/Blegrand15](https://www.reddit.com/r/HolyArrs/), [@maaximal](https://github.com/HolyArrs/HolyArrs/pull/822), [@prantzos](https://github.com/HolyArrs/HolyArrs/pull/723), [@aguanitallc](https://github.com/HolyArrs/HolyArrs/pull/850), [@ansuehu](https://github.com/HolyArrs/HolyArrs/issues/717), [@aritmp](https://github.com/HolyArrs/HolyArrs/pull/750), [@bobberb](https://github.com/HolyArrs/HolyArrs/pull/660), [@gorpet](https://github.com/HolyArrs/HolyArrs/pull/688), [@sittingmongoose](https://github.com/HolyArrs/HolyArrs/pull/648), [@soybean-alien](https://github.com/HolyArrs/HolyArrs/pull/726), [@sunboyy](https://github.com/HolyArrs/HolyArrs/issues/683), [@toverux](https://github.com/HolyArrs/HolyArrs/issues/682), [@tydude001](https://github.com/HolyArrs/HolyArrs/issues/611), [@venzellucas](https://github.com/HolyArrs/HolyArrs/issues/611), to AlmostEpic89, chesh1r3k and Harybo on Discord, and to [xrandallx](https://community.holyarrs.com/t/398) on the forum.

## [1.3.1] - 2026-11-24
### Added
- Plugins can be told when titles are added, downloaded or requested. ([#707](https://github.com/HolyArrs/HolyArrs/issues/707))
- Developer mode runs the plugin you're building from a folder. ([#728](https://github.com/HolyArrs/HolyArrs/issues/728))
- Test versions let you try a plugin's next version first. ([#729](https://github.com/HolyArrs/HolyArrs/issues/729))
- A Cover art changed Alert, off until you turn it on. ([#730](https://github.com/HolyArrs/HolyArrs/issues/730))

## [1.3.0] - 2026-11-23
### Added
- A plugin system: add features in a sandbox. Tailscale is first. ([#114](https://github.com/HolyArrs/HolyArrs/issues/114))
- Sign in with Trakt, and see IMDb, Rotten Tomatoes and Metacritic scores. ([#556](https://github.com/HolyArrs/HolyArrs/issues/556)) ([#554](https://github.com/HolyArrs/HolyArrs/issues/554)) [@wozniakpawel]
- Hands-off mode: HolyArrs sends the download and never touches a single file. ([#224](https://github.com/HolyArrs/HolyArrs/issues/224)) [@JulianAtkins]
- Skip downloads on your streaming services, and spot ones to remove. ([#120](https://github.com/HolyArrs/HolyArrs/issues/120)) ([#143](https://github.com/HolyArrs/HolyArrs/issues/143))
- Requests say when releases were found but none fit the Pick rules. ([#501](https://github.com/HolyArrs/HolyArrs/issues/501)) [@NotCavnfox]
- Outside lists can follow Trakt charts like trending and box office. ([#153](https://github.com/HolyArrs/HolyArrs/issues/153))
- Pick more than one quality when you ask for a title. ([#335](https://github.com/HolyArrs/HolyArrs/issues/335))
- Request a whole movie series in one go. ([#104](https://github.com/HolyArrs/HolyArrs/issues/104))
- Bigger browse-row arrows, and a setting to turn hover previews off. ([#541](https://github.com/HolyArrs/HolyArrs/issues/541)) [@rrik]
- Rotating Home and Explore row titles in all 44 languages. ([#441](https://github.com/HolyArrs/HolyArrs/issues/441))
- Title pages list what a title contains, like nudity or gore. ([#122](https://github.com/HolyArrs/HolyArrs/issues/122))
- Owners and admins see which Explore rows get opened and requested. ([#155](https://github.com/HolyArrs/HolyArrs/issues/155))
- Library stats list watched titles you can clean up. ([#142](https://github.com/HolyArrs/HolyArrs/issues/142))
- Manual import: pick a folder, match files, then move or copy. ([#547](https://github.com/HolyArrs/HolyArrs/issues/547)) [@Harybo]
- Files on a streaming drive can be linked instead of copied. ([#548](https://github.com/HolyArrs/HolyArrs/issues/548)) [@firestaerter3]
- Movies can sit loose with no folders; Libraries can use letter folders. ([#379](https://github.com/HolyArrs/HolyArrs/issues/379)) ([#329](https://github.com/HolyArrs/HolyArrs/issues/329)) ([#419](https://github.com/HolyArrs/HolyArrs/issues/419)) [@jorgytim] [@tayzer522] [@Epic-dog]
- Watch a folder and import files dropped there. ([#133](https://github.com/HolyArrs/HolyArrs/issues/133))
- Default audio language for new titles, with bulk apply. ([#439](https://github.com/HolyArrs/HolyArrs/issues/439)) [@Oiligriv]
- Open a title in Plex, Jellyfin or Emby. ([#455](https://github.com/HolyArrs/HolyArrs/issues/455)) [@Harybo]
- {tmdb} and {tvdb} naming tokens, Plex-style braces and editions. ([#459](https://github.com/HolyArrs/HolyArrs/issues/459)) ([#514](https://github.com/HolyArrs/HolyArrs/issues/514)) [@Harybo] [@kenziezero]
- Full release dates on movie posters. ([#494](https://github.com/HolyArrs/HolyArrs/issues/494))
- Current file points shown next to good enough points. ([#465](https://github.com/HolyArrs/HolyArrs/issues/465)) [@nickbock]
- Library issues say what's wrong instead of To review. ([#517](https://github.com/HolyArrs/HolyArrs/issues/517)) [@bluescreenofwin]
- Big libraries can raise the write time limit with HOLYARRS_WRITE_CAP. ([#644](https://github.com/HolyArrs/HolyArrs/issues/644)) [@sittingmongoose]
- Failed downloads reuse the search results already found. ([#127](https://github.com/HolyArrs/HolyArrs/issues/127))
- Better download controls on the Calendar. ([#404](https://github.com/HolyArrs/HolyArrs/issues/404)) [@johngully]
- A close button on the Downloads detail pane. ([#588](https://github.com/HolyArrs/HolyArrs/issues/588))
- New guide: send downloads through a VPN with gluetun. ([#462](https://github.com/HolyArrs/HolyArrs/issues/462)) [@tydude001]
- Failed imports retry on their own, or tap Retry import. ([#602](https://github.com/HolyArrs/HolyArrs/issues/602))
- SABnzbd and NZBGet get a Remove after import switch. ([#662](https://github.com/HolyArrs/HolyArrs/issues/662)) [@snipah]
- Choose a release shows every release's points and reasons. ([#539](https://github.com/HolyArrs/HolyArrs/issues/539)) ([#456](https://github.com/HolyArrs/HolyArrs/issues/456)) [@Harybo] [@JulianAtkins]
- Choose a release says when Pick rules changed since the search. ([#574](https://github.com/HolyArrs/HolyArrs/issues/574))
- Check how a release name is read, from a card or API. ([#538](https://github.com/HolyArrs/HolyArrs/issues/538)) [@Harybo]
- Pick rules can reorder quality steps. ([#386](https://github.com/HolyArrs/HolyArrs/issues/386))
- Pick rules can wait for a dub in your language. ([#128](https://github.com/HolyArrs/HolyArrs/issues/128))
- Pick rules can ask for French versions: VFF, VFQ, VFI, VF2. ([#544](https://github.com/HolyArrs/HolyArrs/issues/544)) [@Harybo]
- Releases with a resolution but no source are allowed as TV quality. ([#493](https://github.com/HolyArrs/HolyArrs/issues/493))
- 4K quality names say 2160p too. ([#454](https://github.com/HolyArrs/HolyArrs/issues/454)) [@JulianAtkins]
- IPTorrents signs in with user ID and passkey. ([#522](https://github.com/HolyArrs/HolyArrs/issues/522)) [@chadouming]
- Alternative series titles are searched. ([#359](https://github.com/HolyArrs/HolyArrs/issues/359)) [@stormbyte]
- New people get a short welcome on Home on their first visit. ([#500](https://github.com/HolyArrs/HolyArrs/issues/500)) [@NotCavnfox]
- Single sign-on groups can set each person's role. ([#156](https://github.com/HolyArrs/HolyArrs/issues/156))
- Forgot password? gives a one-time code in the container log. ([#451](https://github.com/HolyArrs/HolyArrs/issues/451))
- Invite links can take several people, with no end date. ([#499](https://github.com/HolyArrs/HolyArrs/issues/499)) [@NotCavnfox]
- Each schedule row shows its last run, time taken and result. ([#518](https://github.com/HolyArrs/HolyArrs/issues/518))
- Setup picks language, media server, old apps and folders; import runs alongside. ([#606](https://github.com/HolyArrs/HolyArrs/issues/606))
- Folders step: one column per part, with each folder's found count. ([#606](https://github.com/HolyArrs/HolyArrs/issues/606))
- Sources and Downloads show as rows, like Parts. ([#606](https://github.com/HolyArrs/HolyArrs/issues/606))
- Prowlarr and Jackett forms find the app and fetch its key. ([#606](https://github.com/HolyArrs/HolyArrs/issues/606))
- Setup finds Seerr and Overseerr, and retries before saying none. ([#596](https://github.com/HolyArrs/HolyArrs/issues/596))
- A "Tell me about new versions" switch next to the install mode. ([#387](https://github.com/HolyArrs/HolyArrs/issues/387)) [@JulianAtkins]
- Unraid /config on /mnt/user starts on its own. ([#512](https://github.com/HolyArrs/HolyArrs/issues/512)) [@decairn]
- The Mac start-up page shows how to skip the /config check. ([#210](https://github.com/HolyArrs/HolyArrs/issues/210)) [@mshoe007]
- Release names in Choose a release open their page on the Source. ([#658](https://github.com/HolyArrs/HolyArrs/issues/658)) [@Harybo]
- Pick rules can block a release group, also from a release. ([#612](https://github.com/HolyArrs/HolyArrs/issues/612))
- Pick rules set a size per quality step, and replace files under the minimum. ([#614](https://github.com/HolyArrs/HolyArrs/issues/614))
- Pick rules can prefer releases your devices play without transcoding. ([#129](https://github.com/HolyArrs/HolyArrs/issues/129))
- Back from a movie keeps your Search words and results. ([#630](https://github.com/HolyArrs/HolyArrs/issues/630)) [@lancewilhelm]
- Search prefers a pack that covers more missing seasons. ([#520](https://github.com/HolyArrs/HolyArrs/issues/520))
- Search by hand works on unreleased and same-day episodes. ([#546](https://github.com/HolyArrs/HolyArrs/issues/546)) [@Harybo]
- Episode Search says when a found release could not be sent. ([#578](https://github.com/HolyArrs/HolyArrs/issues/578))
- Import asks whether to keep your file names or rename them. ([#609](https://github.com/HolyArrs/HolyArrs/issues/609))
- Add an app finds old apps on your network, through Overseerr too. ([#596](https://github.com/HolyArrs/HolyArrs/issues/596))
- Bring your download history over from Sonarr and Radarr. ([#157](https://github.com/HolyArrs/HolyArrs/issues/157))
- Import full quality profiles from Sonarr and Radarr. ([#382](https://github.com/HolyArrs/HolyArrs/issues/382)) [@arthurhov1985]
- Stop looking for deleted titles; the old apps' blocklist comes across. ([#562](https://github.com/HolyArrs/HolyArrs/issues/562)) [@wozniakpawel]
- Big imports wait out the metadata server's limits and show how long. ([#607](https://github.com/HolyArrs/HolyArrs/issues/607))
- The old-app API takes Kometa's bulk add, edit and delete calls. ([#646](https://github.com/HolyArrs/HolyArrs/issues/646)) [@sittingmongoose]
- Phone apps can search by hand and remove queue items. ([#650](https://github.com/HolyArrs/HolyArrs/issues/650))
- Clean subtitles after they're saved, per language, with Clean again. ([#331](https://github.com/HolyArrs/HolyArrs/issues/331)) [@mandopatriot]
- Polish and Chinese subtitle sites, and TVsubtitles finds results again. ([#560](https://github.com/HolyArrs/HolyArrs/issues/560)) [@wozniakpawel]
- Default audio and subtitle language set in Plex or Jellyfin. ([#126](https://github.com/HolyArrs/HolyArrs/issues/126))
- History says what happened to each subtitle, and media servers refresh after a save. ([#624](https://github.com/HolyArrs/HolyArrs/issues/624)) [@mshoe007]
- Navidrome and other Subsonic servers hear about new music. ([#125](https://github.com/HolyArrs/HolyArrs/issues/125))
- Each plugin gets only the access you approve when you install it. ([#431](https://github.com/HolyArrs/HolyArrs/issues/431))
- 87 permissions, and each one is refused outside its scope. ([#431](https://github.com/HolyArrs/HolyArrs/issues/431))
- Hands-off mode keeps plugins from changing, moving or deleting files. ([#431](https://github.com/HolyArrs/HolyArrs/issues/431))
- Link a plugin to your account to act for you. ([#431](https://github.com/HolyArrs/HolyArrs/issues/431))
- Requests and History show "via plugin" when a plugin made them. ([#431](https://github.com/HolyArrs/HolyArrs/issues/431))
- Download clients and Sources can be added "From a plugin". ([#431](https://github.com/HolyArrs/HolyArrs/issues/431))
- Plugin pages show on the plugin's card. ([#431](https://github.com/HolyArrs/HolyArrs/issues/431))
- A plugin update that asks for more waits for your approval. ([#431](https://github.com/HolyArrs/HolyArrs/issues/431))
- An activity log shows what each plugin did, allowed or refused. ([#431](https://github.com/HolyArrs/HolyArrs/issues/431))
- Remote access works for any tunnel plugin; change the address, or use plain http. ([#115](https://github.com/HolyArrs/HolyArrs/issues/115))
- arr API answers phone apps such as Helmarr. ([#552](https://github.com/HolyArrs/HolyArrs/issues/552)) [@wozniakpawel]
- Kodi refreshes its library after each import. ([#652](https://github.com/HolyArrs/HolyArrs/issues/652))
- Add a Plex server by picking it from your Plex account. ([#618](https://github.com/HolyArrs/HolyArrs/issues/618)) [@IonBazan]
- Automatic updates, and roll back an update in one click. ([#146](https://github.com/HolyArrs/HolyArrs/issues/146)) ([#154](https://github.com/HolyArrs/HolyArrs/issues/154))
- Title logos and taglines follow your display language. ([#513](https://github.com/HolyArrs/HolyArrs/issues/513)) [@Harybo]
- TheTVDB fields say which key to use, plus a Get a key link. ([#449](https://github.com/HolyArrs/HolyArrs/issues/449))
### Fixed
- hover previews no longer cover the row arrows. ([#542](https://github.com/HolyArrs/HolyArrs/issues/542)) [@rrik]
- the Explore Add box always finishes loading. ([#447](https://github.com/HolyArrs/HolyArrs/issues/447)) ([#600](https://github.com/HolyArrs/HolyArrs/issues/600)) [@aguanitallc]
- Add from a hover card loads its defaults. ([#525](https://github.com/HolyArrs/HolyArrs/issues/525)) [@rrik]
- request emails to several people go out one per person. ([#535](https://github.com/HolyArrs/HolyArrs/issues/535))
- Requests load past 200, and Approve all takes every one. ([#597](https://github.com/HolyArrs/HolyArrs/issues/597))
- Explore and Home fill in right after a fresh install. ([#586](https://github.com/HolyArrs/HolyArrs/issues/586))
- imports over a file row marked missing no longer fail. ([#670](https://github.com/HolyArrs/HolyArrs/issues/670)) [@chadouming]
- scans no longer freeze on two same-name folders. ([#452](https://github.com/HolyArrs/HolyArrs/issues/452)) ([#629](https://github.com/HolyArrs/HolyArrs/issues/629)) [@vidville] [@bluescreenofwin] [@almostepic89]
- collection packs import each movie in its own place. ([#505](https://github.com/HolyArrs/HolyArrs/issues/505)) ([#506](https://github.com/HolyArrs/HolyArrs/issues/506)) [@bluescreenofwin]
- moves check the whole file before removing the old one. ([#635](https://github.com/HolyArrs/HolyArrs/issues/635)) [@sittingmongoose]
- adopting a movie folder never takes a trailer as the movie. ([#639](https://github.com/HolyArrs/HolyArrs/issues/639)) [@sittingmongoose]
- a deleted title can be deleted again or added back. ([#613](https://github.com/HolyArrs/HolyArrs/issues/613)) [@Harybo]
- long Movies lists no longer hang Safari. ([#601](https://github.com/HolyArrs/HolyArrs/issues/601)) [@aritmp]
- the original-language chip shows a globe, not a speaker. ([#579](https://github.com/HolyArrs/HolyArrs/issues/579))
- files replaced by an upgrade show in Recently deleted. ([#489](https://github.com/HolyArrs/HolyArrs/issues/489))
- the Columns picker shows every column, Status included. ([#483](https://github.com/HolyArrs/HolyArrs/issues/483)) [@golgoth85]
- folders are found on Linux whatever their letter case. ([#437](https://github.com/HolyArrs/HolyArrs/issues/437)) [@Yakouaho]
- AVI and M2TS files are read, not marked unreadable. ([#496](https://github.com/HolyArrs/HolyArrs/issues/496)) [@xeonixo]
- big show imports no longer stop on "a write took too long". ([#446](https://github.com/HolyArrs/HolyArrs/issues/446))
- an https Downloader isn't switched to http by a 400 page. ([#667](https://github.com/HolyArrs/HolyArrs/issues/667)) [@wozniakpawel]
- hybrid torrents in qBittorrent are no longer called removed. ([#649](https://github.com/HolyArrs/HolyArrs/issues/649)) [@Cavamania]
- season packs no longer stick at Importing when an episode waits. ([#632](https://github.com/HolyArrs/HolyArrs/issues/632)) [@vidville]
- Test on a Downloader checks what you just typed, address and password included, before you save. ([#628](https://github.com/HolyArrs/HolyArrs/issues/628)) ([#666](https://github.com/HolyArrs/HolyArrs/issues/666)) [@laurentorban] [@SpencerFlow]
- other apps' downloads ask for a match only in your categories. ([#584](https://github.com/HolyArrs/HolyArrs/issues/584))
- long failure text stays inside its row. ([#585](https://github.com/HolyArrs/HolyArrs/issues/585))
- qBittorrent's temporary folder no longer breaks imports. ([#617](https://github.com/HolyArrs/HolyArrs/issues/617)) [@Harybo]
- aria2 magnets follow the real download, not the metadata step. ([#460](https://github.com/HolyArrs/HolyArrs/issues/460)) [@zhu327]
- rdt-client works again as a qBittorrent Downloader. ([#550](https://github.com/HolyArrs/HolyArrs/issues/550)) [@ogossiaux]
- qBittorrent closing an idle connection no longer stops grabs. ([#461](https://github.com/HolyArrs/HolyArrs/issues/461)) [@Jaylouisw]
- seeding cleanup waits for the goal on paused torrents. ([#469](https://github.com/HolyArrs/HolyArrs/issues/469)) [@snizhock]
- partly imported torrents show what they wait for, and never hang. ([#521](https://github.com/HolyArrs/HolyArrs/issues/521))
- removed downloads leave the Downloads page. ([#508](https://github.com/HolyArrs/HolyArrs/issues/508)) [@atocqueville]
- unpacked scene files named "group-title" import. ([#527](https://github.com/HolyArrs/HolyArrs/issues/527)) [@chadouming]
- a failed Move and Replace never puts the old file back. ([#637](https://github.com/HolyArrs/HolyArrs/issues/637)) [@sittingmongoose]
- tag-routed folders on two disks stop giving false warnings. ([#504](https://github.com/HolyArrs/HolyArrs/issues/504)) [@levaib-git]
- Movies and Shows on separate disks no longer warn about hardlinks. ([#664](https://github.com/HolyArrs/HolyArrs/issues/664)) [@uniextra]
- iPlayarr and other SABnzbd-like apps pass Test. ([#663](https://github.com/HolyArrs/HolyArrs/issues/663)) [@jt196]
- accented titles like "PokÃƒÂ©mon" find results. ([#440](https://github.com/HolyArrs/HolyArrs/issues/440)) ([#509](https://github.com/HolyArrs/HolyArrs/issues/509))
- apostrophes in show names no longer break Torznab searches. ([#271](https://github.com/HolyArrs/HolyArrs/issues/271)) [@Nviviri]
- shows with a non-Latin original name search their other names too. ([#537](https://github.com/HolyArrs/HolyArrs/issues/537)) [@coffbr01]
- releases with a local title plus the original title match. ([#484](https://github.com/HolyArrs/HolyArrs/issues/484)) [@intellectualpeaceful]
- BRRip, WebHD and UHDBD names read the right quality. ([#543](https://github.com/HolyArrs/HolyArrs/issues/543)) ([#497](https://github.com/HolyArrs/HolyArrs/issues/497)) ([#453](https://github.com/HolyArrs/HolyArrs/issues/453)) ([#575](https://github.com/HolyArrs/HolyArrs/issues/575)) [@Harybo] [@redzacmx3] [@xeonixo]
- French and Ukrainian language tags read right. ([#526](https://github.com/HolyArrs/HolyArrs/issues/526)) ([#468](https://github.com/HolyArrs/HolyArrs/issues/468)) [@jeremyhalin] [@snizhock]
- the all-reasons link no longer looks like a failure. ([#576](https://github.com/HolyArrs/HolyArrs/issues/576))
- the release sheet keeps its height while you filter. ([#577](https://github.com/HolyArrs/HolyArrs/issues/577))
- Choose a release with no Source says so at once. ([#530](https://github.com/HolyArrs/HolyArrs/issues/530)) [@jeremyhalin]
- Test spots Prowlarr or Jackett on any port. ([#533](https://github.com/HolyArrs/HolyArrs/issues/533)) [@helamonster]
- a big Source can be deleted. ([#573](https://github.com/HolyArrs/HolyArrs/issues/573)) [@danielbaercgn]
- big libraries open a title's release list fast. ([#470](https://github.com/HolyArrs/HolyArrs/issues/470)) [@chadouming]
- old search results are cleaned up daily. ([#532](https://github.com/HolyArrs/HolyArrs/issues/532))
- single sign-on with Google works. ([#568](https://github.com/HolyArrs/HolyArrs/issues/568)) [@wozniakpawel]
- no more sign-outs about an hour after signing in. ([#599](https://github.com/HolyArrs/HolyArrs/issues/599)) [@aguanitallc]
- owners who set up with single sign-on can make protected changes. ([#570](https://github.com/HolyArrs/HolyArrs/issues/570)) [@revog]
- profile pictures up to 5 MB are accepted. ([#619](https://github.com/HolyArrs/HolyArrs/issues/619)) [@IonBazan]
- the Plex sign-in window closes when sign-in ends. ([#595](https://github.com/HolyArrs/HolyArrs/issues/595))
- a new display name shows on Home. ([#540](https://github.com/HolyArrs/HolyArrs/issues/540)) [@volemont]
- Jellyfin sign-in only says "account turned off" when it is. ([#529](https://github.com/HolyArrs/HolyArrs/issues/529)) [@jeremyhalin]
- iPhone no longer zooms in when you tap a text field. ([#572](https://github.com/HolyArrs/HolyArrs/issues/572)) [@art804]
- container health checks pass with sign-in on, using the open /ping. ([#510](https://github.com/HolyArrs/HolyArrs/issues/510)) [@revog]
- coming back to a hidden tab reconnects at once. ([#480](https://github.com/HolyArrs/HolyArrs/issues/480)) [@intellectualpeaceful]
- an imported Prowlarr key is reused only by the owner. ([#606](https://github.com/HolyArrs/HolyArrs/issues/606))
- even spacing in setup; the warning no longer touches buttons. ([#594](https://github.com/HolyArrs/HolyArrs/issues/594))
- the welcome page has no white strip on the right. ([#598](https://github.com/HolyArrs/HolyArrs/issues/598))
- Change edits an item where it sits in Settings. ([#592](https://github.com/HolyArrs/HolyArrs/issues/592))
- Tab moves from Password straight to Confirm password. ([#606](https://github.com/HolyArrs/HolyArrs/issues/606))
- German-only Pick rules turn away untagged English releases. ([#589](https://github.com/HolyArrs/HolyArrs/issues/589)) [@Drak-dAmral]
- upgrades follow points-then-quality for files you already have. ([#571](https://github.com/HolyArrs/HolyArrs/issues/571)) [@Harybo]
- RuTracker names with [year, ...] read the right title. ([#620](https://github.com/HolyArrs/HolyArrs/issues/620)) [@semyonchetvertnyh]
- Choose a release compares releases for the same episode only. ([#590](https://github.com/HolyArrs/HolyArrs/issues/590)) [@Drak-dAmral]
- episodes are freed after a failed season pack grab. ([#625](https://github.com/HolyArrs/HolyArrs/issues/625)) ([#616](https://github.com/HolyArrs/HolyArrs/issues/616)) [@loki980] [@Harybo]
- SABnzbd season packs in nested folders import every episode. ([#608](https://github.com/HolyArrs/HolyArrs/issues/608)) [@Drak-dAmral]
- Check again on a failed season pack skips a fresh download. ([#603](https://github.com/HolyArrs/HolyArrs/issues/603))
- an old two-episode file stays when one new episode fails. ([#633](https://github.com/HolyArrs/HolyArrs/issues/633)) [@sittingmongoose]
- multi-episode files like 1x01-02 and S01E01-02 read as several episodes. ([#474](https://github.com/HolyArrs/HolyArrs/issues/474)) ([#495](https://github.com/HolyArrs/HolyArrs/issues/495)) [@golgoth85]
- new episodes reuse an existing season folder. ([#549](https://github.com/HolyArrs/HolyArrs/issues/549))
- folder import finds shows with release details in the name. ([#536](https://github.com/HolyArrs/HolyArrs/issues/536)) [@bluescreenofwin]
- import keeps a Downloader that is already there, no second copy. ([#593](https://github.com/HolyArrs/HolyArrs/issues/593))
- import names the old folders this server can't reach. ([#587](https://github.com/HolyArrs/HolyArrs/issues/587))
- approved Seerr requests no longer come over as Waiting. ([#583](https://github.com/HolyArrs/HolyArrs/issues/583))
- Sonarr's Range and Prefixed Range episode styles are no longer swapped. ([#655](https://github.com/HolyArrs/HolyArrs/issues/655)) [@diblaze]
- episodes switched off in Sonarr stay off after import. ([#661](https://github.com/HolyArrs/HolyArrs/issues/661)) [@jt196]
- format rules from Sonarr or Radarr backups keep their conditions. ([#654](https://github.com/HolyArrs/HolyArrs/issues/654)) [@diblaze]
- imported profiles with merged quality groups rank by points. ([#623](https://github.com/HolyArrs/HolyArrs/issues/623)) [@redzacmx3]
- Telegram, ntfy, Gotify and Pushover Alerts come across. ([#380](https://github.com/HolyArrs/HolyArrs/issues/380)) [@soccerzebra]
- shows, movies and music each keep their own naming. ([#485](https://github.com/HolyArrs/HolyArrs/issues/485)) [@intellectualpeaceful]
- large Sonarr libraries import. ([#503](https://github.com/HolyArrs/HolyArrs/issues/503)) [@angelgtc87]
- slow lookups no longer stop an import. ([#486](https://github.com/HolyArrs/HolyArrs/issues/486)) [@intellectualpeaceful]
- unmonitored Radarr movies get details and posters. ([#477](https://github.com/HolyArrs/HolyArrs/issues/477)) [@intellectualpeaceful]
- ITA in a file name sets the language of untagged audio. ([#476](https://github.com/HolyArrs/HolyArrs/issues/476)) [@intellectualpeaceful]
- imported SABnzbd and qBittorrent keep the right port and path. ([#375](https://github.com/HolyArrs/HolyArrs/issues/375))
- Chinese subtitles: pick Simplified, Traditional or Cantonese. ([#507](https://github.com/HolyArrs/HolyArrs/issues/507)) [@fasemix337]
- Choose a subtitle always lists results. ([#511](https://github.com/HolyArrs/HolyArrs/issues/511)) [@mandopatriot]
- trailers no longer log a subtitle error. ([#471](https://github.com/HolyArrs/HolyArrs/issues/471)) [@chadouming]
- scanned music matches your artists' tracks; the rest is listed. ([#519](https://github.com/HolyArrs/HolyArrs/issues/519))
- music files can be ticked in Import files by hand. ([#406](https://github.com/HolyArrs/HolyArrs/issues/406))
- adopting one artist works. ([#490](https://github.com/HolyArrs/HolyArrs/issues/490))
- "Lisa Lisa" no longer scores 100% for "Lisa Knapp". ([#545](https://github.com/HolyArrs/HolyArrs/issues/545)) [@futureaeons]
- backups over 2 GiB restore, and slow uploads finish. ([#642](https://github.com/HolyArrs/HolyArrs/issues/642)) [@sittingmongoose]
### Changed
- a view picked on Movies, Shows or All applies everywhere. ([#564](https://github.com/HolyArrs/HolyArrs/issues/564)) [@wozniakpawel]
- stalled downloads keep release and files; Status flags a stopped Downloader. ([#443](https://github.com/HolyArrs/HolyArrs/issues/443)) [@tydude001]
- a release that keeps stalling waits longer before each re-send. ([#580](https://github.com/HolyArrs/HolyArrs/issues/580))
- imported Downloaders keep the old apps' categories; missing ones are made. ([#591](https://github.com/HolyArrs/HolyArrs/issues/591))
- English is built in; Language packs adds the rest, picked in setup. ([#582](https://github.com/HolyArrs/HolyArrs/issues/582))

## 1.2.0

### Added

- Tap the red dot to see what needs attention. Fixed warnings clear. ([#409](https://github.com/HolyArrs/HolyArrs/issues/409)) ([#410](https://github.com/HolyArrs/HolyArrs/issues/410))
- Connection tests name the exact problem and what a name became. ([#411](https://github.com/HolyArrs/HolyArrs/issues/411)) ([#434](https://github.com/HolyArrs/HolyArrs/issues/434))
- Plex labels requested titles with your own label text. ([#407](https://github.com/HolyArrs/HolyArrs/issues/407))
- The owner's requests can wait for approval too. ([#421](https://github.com/HolyArrs/HolyArrs/issues/421))
- Add dialogs remember your last Search when added choice. ([#437](https://github.com/HolyArrs/HolyArrs/issues/437)) [@Yakouaho]
- New names can use your language, and {title_first} for first letters. ([#437](https://github.com/HolyArrs/HolyArrs/issues/437)) [@Yakouaho]
- File names can carry {audio} and {hdr}; dotted names lose double dots. ([#397](https://github.com/HolyArrs/HolyArrs/issues/397)) [@mrijke]
- Import files by hand works for music. ([#406](https://github.com/HolyArrs/HolyArrs/issues/406))
- Broken files are checked after download. ([#138](https://github.com/HolyArrs/HolyArrs/issues/138))
- See which Trakt list added a title. ([#124](https://github.com/HolyArrs/HolyArrs/issues/124))
- Shows can be kept apart from anime. ([#361](https://github.com/HolyArrs/HolyArrs/issues/361)) [@stormbyte]
- A Watched mark on titles, and a Watched by anyone filter. ([#385](https://github.com/HolyArrs/HolyArrs/issues/385))
- Big libraries scan in minutes on first import. ([#425](https://github.com/HolyArrs/HolyArrs/issues/425))
- Send a Source's grabs to one chosen Downloader. ([#402](https://github.com/HolyArrs/HolyArrs/issues/402)) [@irwinthetapemeasure]
- Delete a person from Users. ([#378](https://github.com/HolyArrs/HolyArrs/issues/378)) [@erichobson]
- Connect apps over MCP with keys you control. ([#81](https://github.com/HolyArrs/HolyArrs/issues/81))
- Badges, dates and row titles show in all 44 languages. ([#352](https://github.com/HolyArrs/HolyArrs/issues/352))
- Say so when a router's proxy sends lookups to a fake address. ([#432](https://github.com/HolyArrs/HolyArrs/issues/432))
- Saving says why when HolyArrs is opened by an unknown name. ([#436](https://github.com/HolyArrs/HolyArrs/issues/436))
- Add your own certificate authority to the container. ([#389](https://github.com/HolyArrs/HolyArrs/issues/389)) [@JulianAtkins]
- Run HolyArrs as a Proxmox LXC. ([#348](https://github.com/HolyArrs/HolyArrs/issues/348))
- Open a title in Jellyfin or Emby from its page. ([#415](https://github.com/HolyArrs/HolyArrs/issues/415)) [@biacz]
- Outside lists can read MDBList lists. ([#417](https://github.com/HolyArrs/HolyArrs/issues/417)) [@chadouming]
- arr API works with more dashboards and phone apps. ([#333](https://github.com/HolyArrs/HolyArrs/issues/333))

### Changed

- A bracket in a file name drops out when all its words are empty, such as `[imdbid-{imdb}]` with no IMDb id. ([#397](https://github.com/HolyArrs/HolyArrs/pull/397))
- A torrent whose files are gone from the download folder waits in Review and names the missing file.
- The menu groups Downloads and History under Activity, and Status and Settings under System.
- Status has a Support tab with ways to help HolyArrs, and Support HolyArrs sits in the account menu.
- Phone layouts fit better: tighter tops on Home, Explore and New & Popular, and long tile names wrap.
- Small polish across Home, Library, Downloads, History and Settings: long labels wrap instead of being cut, one button and count style, a 24px Downloads menu target, and the More actions menu opens above the top bar.

### Fixed

- Requests no longer stay Failed after a movie is added back. ([#408](https://github.com/HolyArrs/HolyArrs/issues/408))
- Requests that came from Seerr can be removed. ([#365](https://github.com/HolyArrs/HolyArrs/issues/365))
- Movies reuse a folder that differs only by case or accents. ([#437](https://github.com/HolyArrs/HolyArrs/issues/437))
- Import a library looks in subfolders. ([#379](https://github.com/HolyArrs/HolyArrs/issues/379))
- Import a library handles huge libraries. ([#374](https://github.com/HolyArrs/HolyArrs/issues/374))
- Radarr imports link the files already on disk. ([#391](https://github.com/HolyArrs/HolyArrs/issues/391))
- Movie import uses title aliases, and Review can import the file. ([#308](https://github.com/HolyArrs/HolyArrs/issues/308))
- The Movies page opens fast. ([#363](https://github.com/HolyArrs/HolyArrs/issues/363))
- Poster pictures use the URL base. ([#336](https://github.com/HolyArrs/HolyArrs/issues/336))
- Cunk on Earth and similar shows import. ([#339](https://github.com/HolyArrs/HolyArrs/issues/339))
- Pick anyway on a movie sends it, with no episode error. ([#438](https://github.com/HolyArrs/HolyArrs/issues/438))
- NZBGet grabs work when a link redirects to another host. ([#423](https://github.com/HolyArrs/HolyArrs/issues/423))
- NZBGet gets post-processing settings in the right form. ([#422](https://github.com/HolyArrs/HolyArrs/issues/422))
- rdt-client imports with a leading slash work. ([#377](https://github.com/HolyArrs/HolyArrs/issues/377))
- The ghost torrent Downloader is gone. ([#413](https://github.com/HolyArrs/HolyArrs/issues/413))
- Downloads buttons work right after you allow changes. ([#395](https://github.com/HolyArrs/HolyArrs/issues/395))
- SABnzbd episodes import when the file name hides the episode. ([#312](https://github.com/HolyArrs/HolyArrs/issues/312))
- Shows with a country tag, like The Office (US), match releases. ([#424](https://github.com/HolyArrs/HolyArrs/issues/424))
- A REPACK ranks above the plain copy. ([#412](https://github.com/HolyArrs/HolyArrs/issues/412))
- 720p is no longer read as UHD; HUN reads as Hungarian. ([#414](https://github.com/HolyArrs/HolyArrs/issues/414))
- Show searches send IMDb and TMDB ids. ([#390](https://github.com/HolyArrs/HolyArrs/issues/390))
- A repost marker after the group is no longer the group. ([#400](https://github.com/HolyArrs/HolyArrs/issues/400))
- User invite settings are clearer. ([#337](https://github.com/HolyArrs/HolyArrs/issues/337))
- Make key in Linked apps works on phones. ([#384](https://github.com/HolyArrs/HolyArrs/issues/384))
- Explore waits when the metadata server says it is busy. ([#420](https://github.com/HolyArrs/HolyArrs/issues/420))
- Your own TMDB v3 key works. ([#403](https://github.com/HolyArrs/HolyArrs/issues/403))
- Turned-off backups stop making backups. ([#388](https://github.com/HolyArrs/HolyArrs/issues/388))
- The master key no longer reads missing after a restart. ([#366](https://github.com/HolyArrs/HolyArrs/issues/366))
- First-run Sonarr and Radarr import no longer signs the owner out. ([#345](https://github.com/HolyArrs/HolyArrs/issues/345))
- Allow local network blocks only local addresses. ([#373](https://github.com/HolyArrs/HolyArrs/issues/373))
- Hover previews stay behind the More like this popup. ([#394](https://github.com/HolyArrs/HolyArrs/issues/394))
- Test-only subtitle sites are gone from Settings. ([#383](https://github.com/HolyArrs/HolyArrs/issues/383))

### Docs

- Why an app name works or not when connecting. ([#433](https://github.com/HolyArrs/HolyArrs/issues/433))

### Thanks

Thanks to [@Yakouaho](https://github.com/HolyArrs/HolyArrs/issues/437), [@mrijke](https://github.com/HolyArrs/HolyArrs/pull/397), [@Jaylouisw](https://github.com/HolyArrs/HolyArrs/pull/405), [@biacz](https://github.com/HolyArrs/HolyArrs/pull/415), [@chadouming](https://github.com/HolyArrs/HolyArrs/pull/417), [@danielbaercgn](https://github.com/HolyArrs/HolyArrs/issues/308), [@krayhons](https://github.com/HolyArrs/HolyArrs/issues/308#issuecomment-6862553238), [@JulianAtkins](https://github.com/HolyArrs/HolyArrs/issues/325), [@johngully](https://github.com/HolyArrs/HolyArrs/issues/336), [@zaldev](https://github.com/HolyArrs/HolyArrs/issues/339), [@mimedo](https://github.com/HolyArrs/HolyArrs/issues/348#issuecomment-6862124869), [@stormbyte](https://github.com/HolyArrs/HolyArrs/issues/361), [@ArChAnG3LsFuRy](https://github.com/HolyArrs/HolyArrs/issues/363#issuecomment-6872787622), [@Cavamania](https://github.com/HolyArrs/HolyArrs/issues/373), [@riquecouto](https://github.com/HolyArrs/HolyArrs/issues/377), [@Nviviri](https://github.com/HolyArrs/HolyArrs/issues/390), [@chevalierbenoit](https://github.com/HolyArrs/HolyArrs/issues/390#issuecomment-6912724999), [@irwinthetapemeasure](https://github.com/HolyArrs/HolyArrs/issues/402), [@atocqueville](https://github.com/HolyArrs/HolyArrs/issues/413), [@levaib-git](https://github.com/HolyArrs/HolyArrs/issues/414), [@erichobson](https://github.com/HolyArrs/HolyArrs/issues/378), [@jorgytim](https://github.com/HolyArrs/HolyArrs/issues/379), [@michaeljmcauliffe-ctrl](https://github.com/HolyArrs/HolyArrs/issues/391), and to Nippo, 405 left hands, tekhop, Tharkys and GreyJoshy94 on Discord.

## 1.1.4

### Added

- Remove a request in any state, or clear all failed or finished ones. ([#365](https://github.com/HolyArrs/HolyArrs/issues/365))
- Friends' Plex watchlists are read again. ([#343](https://github.com/HolyArrs/HolyArrs/issues/343))

### Changed

- A folder's quality is a row on its card that shows the real value. ([#344](https://github.com/HolyArrs/HolyArrs/issues/344)) [@lunim]
- Buttons, titles, switches and hints use one size across Settings, Explore and the Library.
- The image sizes in the README are the ones Docker Hub shows.

### Fixed

- An owner who set up with Plex, Jellyfin or Emby can make protected changes after signing in again. ([#364](https://github.com/HolyArrs/HolyArrs/issues/364))
- Setting a first password needs a fresh sign-in; an API key can no longer set one. ([#364](https://github.com/HolyArrs/HolyArrs/issues/364))
- Shows, movies and artists with an apostrophe in the name match their releases again. ([#369](https://github.com/HolyArrs/HolyArrs/issues/369)) [@Nviviri]
- An episode airing later today no longer reads Yesterday for viewers ahead of the show's time zone. ([#368](https://github.com/HolyArrs/HolyArrs/issues/368))

### Thanks

Thanks to [@Nviviri](https://github.com/HolyArrs/HolyArrs/issues/369), who found the cause, and to roychassi and Lunim on Discord.

## 1.1.3

### Added

- Each Library folder can have its own quality. ([#344](https://github.com/HolyArrs/HolyArrs/issues/344)) [@lunim]
- Import a library has Select all. ([#346](https://github.com/HolyArrs/HolyArrs/issues/346))

### Changed

- Library stats says "Unreadable files" and explains why.

### Fixed

- Skip sign-in at home: the password prompt has a way to a real sign-in. ([#353](https://github.com/HolyArrs/HolyArrs/issues/353))
- The size on the Library list drops when a smaller copy replaces a file. ([#347](https://github.com/HolyArrs/HolyArrs/issues/347))
- A show no longer picks up another show's picture, name or episodes. ([#342](https://github.com/HolyArrs/HolyArrs/issues/342))
- Shows from Sonarr with a wrong TMDB number import by their IMDb id or name. ([#339](https://github.com/HolyArrs/HolyArrs/issues/339)) [@zaldev]
- A season's Next date matches its episode in every time zone. ([#355](https://github.com/HolyArrs/HolyArrs/issues/355))
- A season counts every episode that has a file, and an episode with a file never says Not out yet. ([#358](https://github.com/HolyArrs/HolyArrs/issues/358)) [@stormbyte]
- Undo this import counts only what that import added. ([#349](https://github.com/HolyArrs/HolyArrs/issues/349))
- Downloads names the same person in the list and the side pane. ([#350](https://github.com/HolyArrs/HolyArrs/issues/350))
- A toast over an open sheet stays readable. ([#351](https://github.com/HolyArrs/HolyArrs/issues/351))
- Sort & filter on the Library works in Safari. ([#340](https://github.com/HolyArrs/HolyArrs/issues/340)) [@ArBohe]
- More toast and History lines show in your language. ([#352](https://github.com/HolyArrs/HolyArrs/issues/352))
- The request sheet turns off seasons that are already fully in the Library. ([#360](https://github.com/HolyArrs/HolyArrs/issues/360)) [@johngully]

### Thanks

Thanks to [@zaldev](https://github.com/HolyArrs/HolyArrs/issues/339), [@ArBohe](https://github.com/HolyArrs/HolyArrs/issues/340), [@stormbyte](https://github.com/HolyArrs/HolyArrs/issues/358), [@johngully](https://github.com/HolyArrs/HolyArrs/issues/360), Lunim, Killjoy.69 and Bastien on Discord, and u/Agreeable_Mirror2257 on Reddit.

## 1.1.2

### Changed

- The image is smaller to download: about 16.1 MB, down from 18.6 MB.

### Fixed

- Members can request seasons of a show that is already in the Library. ([#338](https://github.com/HolyArrs/HolyArrs/issues/338)) [@johngully]

### Thanks

Thanks to [@johngully](https://github.com/HolyArrs/HolyArrs/issues/338) for the report.

## 1.1.1

### Added

- Knaben, TorrentsCSV, SubsPlease and IPTorrents work without Prowlarr. ([#289](https://github.com/HolyArrs/HolyArrs/issues/289)) [@eddoww]
- Ask for shows in 4K, and pick a quality when you ask. ([#293](https://github.com/HolyArrs/HolyArrs/issues/293)) ([#335](https://github.com/HolyArrs/HolyArrs/issues/335)) [@eddoww]
- Profilarr can send its formats, profiles and settings to HolyArrs. ([#279](https://github.com/HolyArrs/HolyArrs/issues/279)) [@mandopatriot]
- Leftover files show up, and you can match them to episodes. ([#284](https://github.com/HolyArrs/HolyArrs/issues/284)) [@stormbyte]
- Import a library has the Library's four views and big posters. ([#324](https://github.com/HolyArrs/HolyArrs/issues/324)) [@nevpeek]
- Library stats sits in the Library menu. ([#321](https://github.com/HolyArrs/HolyArrs/issues/321))
- qBittorrent: category after import, others' torrents left alone, subtitles come along. ([#292](https://github.com/HolyArrs/HolyArrs/issues/292)) [@eddoww]
- Old-app formats come over with exact scores; tags pick each title's Sources. ([#291](https://github.com/HolyArrs/HolyArrs/issues/291)) [@eddoww]
- Set the listen port with HOLYARRS_PORT or HOLYARRS_ADDR. ([#322](https://github.com/HolyArrs/HolyArrs/issues/322))

### Fixed

- People from Seerr keep their Plex, Jellyfin or Emby sign-in. ([#334](https://github.com/HolyArrs/HolyArrs/issues/334))
- Import members reads people from Plex again. ([#341](https://github.com/HolyArrs/HolyArrs/issues/341)) [@lunim]
- Requests from Seerr show real names, years and posters. ([#322](https://github.com/HolyArrs/HolyArrs/issues/322))
- An approval that adds nothing says why. ([#322](https://github.com/HolyArrs/HolyArrs/issues/322))
- Posters view stays light in big libraries, Safari too. ([#328](https://github.com/HolyArrs/HolyArrs/issues/328)) [@p5y6ry52pt-hue]
- Rename files no longer reads every file first. ([#332](https://github.com/HolyArrs/HolyArrs/issues/332)) [@sparecycles-dev]
- Episodes count as missing only after they air. ([#320](https://github.com/HolyArrs/HolyArrs/issues/320)) [@stormbyte]
- Movies under a translated name import; by-hand import can replace files. ([#308](https://github.com/HolyArrs/HolyArrs/issues/308)) [@danielbaercgn]
- Downloads left on a removed Downloader re-link, or can be removed. ([#309](https://github.com/HolyArrs/HolyArrs/issues/309)) [@stevelucky]
- A grab that never reaches a Downloader says so, never Sent. ([#310](https://github.com/HolyArrs/HolyArrs/issues/310))
- SABnzbd downloads import with the episodes they were grabbed for. ([#312](https://github.com/HolyArrs/HolyArrs/issues/312))
- A path pair with the same folder twice gets a note. ([#265](https://github.com/HolyArrs/HolyArrs/issues/265))
- A torrent the client already holds is followed when picked. ([#322](https://github.com/HolyArrs/HolyArrs/issues/322))
- A refused import shows why and offers Import files by hand. ([#322](https://github.com/HolyArrs/HolyArrs/issues/322))
- Downloads keeps its bar and tabs while the list loads. ([#322](https://github.com/HolyArrs/HolyArrs/issues/322))
- Season packs are found, likely fakes skipped, stuck choices replaceable. ([#307](https://github.com/HolyArrs/HolyArrs/issues/307))
- Feed checks grab date-named daily episodes and say what they skip. ([#314](https://github.com/HolyArrs/HolyArrs/issues/314)) [@Nviviri]
- A failed Source test stays failed after a reload. ([#322](https://github.com/HolyArrs/HolyArrs/issues/322))
- Backup alerts stop once backups are off. ([#318](https://github.com/HolyArrs/HolyArrs/issues/318)) [@JulianAtkins]
- Metadata set to Off raises no alerts. ([#326](https://github.com/HolyArrs/HolyArrs/issues/326)) [@JulianAtkins]
- A slow metadata server reads as slow, not down. ([#325](https://github.com/HolyArrs/HolyArrs/issues/325)) [@JulianAtkins]
- Folders HolyArrs can't see come over as wanted, or stay behind. ([#238](https://github.com/HolyArrs/HolyArrs/issues/238))
- Confirming your password goes on with the import. ([#322](https://github.com/HolyArrs/HolyArrs/issues/322))
- Settings tabs wrap on phones instead of hiding. ([#322](https://github.com/HolyArrs/HolyArrs/issues/322))
- The sign-in language button is bigger on touch screens. ([#322](https://github.com/HolyArrs/HolyArrs/issues/322))
- Long toasts wrap instead of being cut off. ([#322](https://github.com/HolyArrs/HolyArrs/issues/322))
- Reworded hints are updated in all 44 languages. ([#322](https://github.com/HolyArrs/HolyArrs/issues/322))

### Changed

- Subtitle sites and subtitle searching start turned on. ([#322](https://github.com/HolyArrs/HolyArrs/issues/322))

### Thanks

Thanks to everyone who reported, tested and asked for these: [@eddoww](https://github.com/HolyArrs/HolyArrs/issues/289), [@JulianAtkins](https://github.com/HolyArrs/HolyArrs/issues/318), [@stormbyte](https://github.com/HolyArrs/HolyArrs/issues/284), GreyJoshy94 on Discord, [@mandopatriot](https://github.com/HolyArrs/HolyArrs/issues/279), [@mimedo](https://github.com/HolyArrs/HolyArrs/issues/291#issuecomment-6816138650), [@danielbaercgn](https://github.com/HolyArrs/HolyArrs/issues/308), [@stevelucky](https://github.com/HolyArrs/HolyArrs/issues/309), [@Nviviri](https://github.com/HolyArrs/HolyArrs/issues/314), [@zhu327](https://github.com/HolyArrs/HolyArrs/issues/325#issuecomment-6854023071), [@nevpeek](https://github.com/HolyArrs/HolyArrs/issues/324), [@p5y6ry52pt-hue](https://github.com/HolyArrs/HolyArrs/issues/328), [@sparecycles-dev](https://github.com/HolyArrs/HolyArrs/issues/332), Lunim, Mr_Mennens_Tech, roychassi and tekhop on Discord, and u/Blegrand15 on Reddit.

## 1.1.0

### Added

- HolyArrs speaks 44 languages, right-to-left included. ([#280](https://github.com/HolyArrs/HolyArrs/issues/280))
- aria2 works as a Downloader for torrents and magnets. ([#233](https://github.com/HolyArrs/HolyArrs/issues/233)) [@zhu327]
- Alerts reach Telegram, ntfy, Gotify, Pushover or a webhook. ([#151](https://github.com/HolyArrs/HolyArrs/issues/151)) ([#203](https://github.com/HolyArrs/HolyArrs/issues/203))
- Pulsarr and Plex friends' watchlists can become requests. ([#200](https://github.com/HolyArrs/HolyArrs/issues/200)) [@forkymcforkface]
- Hide titles and genres you pick from Explore and search. ([#121](https://github.com/HolyArrs/HolyArrs/issues/121))
- Titles and synopses show in each person's language. ([#270](https://github.com/HolyArrs/HolyArrs/issues/270)) [@xino222]
- Pick a show's episode order: aired, DVD or original. ([#204](https://github.com/HolyArrs/HolyArrs/issues/204))
- A Library stats page shows file types and who watched what. ([#214](https://github.com/HolyArrs/HolyArrs/issues/214))
- Change a Library folder's path without importing again. ([#275](https://github.com/HolyArrs/HolyArrs/issues/275))
- Library and Calendar views follow you to every device. ([#273](https://github.com/HolyArrs/HolyArrs/issues/273))
- Library import shows posters while it scans. ([#305](https://github.com/HolyArrs/HolyArrs/issues/305)) [@nevpeek]
- Season packs download a few episodes at a time, in order. ([#193](https://github.com/HolyArrs/HolyArrs/issues/193)) [@SSD2019]
- Remove torrents after seeding, with an optional dead torrent rule. ([#196](https://github.com/HolyArrs/HolyArrs/issues/196)) [@jt196]
- Search follows each Version's audio languages and reads 18 more. ([#202](https://github.com/HolyArrs/HolyArrs/issues/202)) [@Megamannen]
- Sources can be turned off if you add downloads by hand. ([#278](https://github.com/HolyArrs/HolyArrs/issues/278))
- Skip sign-in on your home network or listed addresses. ([#262](https://github.com/HolyArrs/HolyArrs/issues/262))
- Run without the HolyArrs metadata server. ([#206](https://github.com/HolyArrs/HolyArrs/issues/206)) [@pedrosousa13]
- Use your own metadata keys or server. ([#222](https://github.com/HolyArrs/HolyArrs/issues/222)) [@Greminn]
- Backups can be turned off. ([#261](https://github.com/HolyArrs/HolyArrs/issues/261)) [@JulianAtkins]
- The qBittorrent step takes an API key or a user name. ([#260](https://github.com/HolyArrs/HolyArrs/issues/260)) [@JulianAtkins]
- A smaller download, even with 44 languages. ([#281](https://github.com/HolyArrs/HolyArrs/issues/281))
- An experimental native Synology package is attached to this release. ([#294](https://github.com/HolyArrs/HolyArrs/issues/294)) [@jprisant]
- Three more subtitle sites: YIFY Subtitles, TVsubtitles and BSPlayer. ([#290](https://github.com/HolyArrs/HolyArrs/issues/290)) [@eddoww]
- Translate subtitles with your own AI key. ([#218](https://github.com/HolyArrs/HolyArrs/issues/218)) [@xfalcox]

### Fixed

- Tapping Explore on a phone no longer opens the keyboard. ([#282](https://github.com/HolyArrs/HolyArrs/issues/282)) [@arthurhov1985]
- Clearly named episode files import. ([#272](https://github.com/HolyArrs/HolyArrs/issues/272)) [@Drak-dAmral]
- A second movie copy by quality imports. ([#274](https://github.com/HolyArrs/HolyArrs/issues/274))
- Music releases with disc counts in the name are read right. ([#269](https://github.com/HolyArrs/HolyArrs/issues/269)) [@Drak-dAmral]
- Adding a show links the files already in its folder. ([#298](https://github.com/HolyArrs/HolyArrs/issues/298)) [@jidkj]
- Shows added from TVMaze work. ([#296](https://github.com/HolyArrs/HolyArrs/issues/296)) [@jidkj]
- TVMaze posters load. ([#297](https://github.com/HolyArrs/HolyArrs/issues/297)) [@jidkj]
- Big Library imports, 2,700+ folders, show their results. ([#306](https://github.com/HolyArrs/HolyArrs/issues/306)) [@nevpeek]
- RAR releases with a Sample folder are no longer called fake. ([#249](https://github.com/HolyArrs/HolyArrs/issues/249)) [@ir1141]
- Downloads let go once another app took the files. ([#257](https://github.com/HolyArrs/HolyArrs/issues/257))
- Failed Usenet clears after import are tried again. ([#276](https://github.com/HolyArrs/HolyArrs/issues/276))
- A by-hand move says copied when the file was copied. ([#277](https://github.com/HolyArrs/HolyArrs/issues/277))
- Searches drop apostrophes, so "Schitt's Creek" finds releases. ([#271](https://github.com/HolyArrs/HolyArrs/issues/271)) [@Nviviri]
- A search with no title never reaches a Source. ([#307](https://github.com/HolyArrs/HolyArrs/issues/307))
- Key kit and backup downloads explain a missing password. ([#283](https://github.com/HolyArrs/HolyArrs/issues/283)) [@lemsayblam]
- Placeholders and turned-off controls are easier to read. ([#300](https://github.com/HolyArrs/HolyArrs/issues/300)) [@eddoww]
- Settings pages no longer squeeze their columns. ([#304](https://github.com/HolyArrs/HolyArrs/issues/304)) [@rossreicks]
- Settings search no longer crashes. ([#268](https://github.com/HolyArrs/HolyArrs/issues/268)) [@Drak-dAmral]
- Subtitles stop looking for titles removed from the Library. ([#285](https://github.com/HolyArrs/HolyArrs/issues/285)) [@eddoww]

### Changed

- Big rTorrent seedboxes get much lighter background reads. ([#266](https://github.com/HolyArrs/HolyArrs/issues/266)) [@AldoLopez]

### Docs

- The install guide starts with one /data folder. ([#264](https://github.com/HolyArrs/HolyArrs/issues/264))
- Proxy variables and why HolyArrs ignores them. ([#267](https://github.com/HolyArrs/HolyArrs/issues/267)) [@rxolve]

## 1.0.19

### Added

- rTorrent and ruTorrent work as a Downloader, seedboxes too. ([#199](https://github.com/HolyArrs/HolyArrs/issues/199)) [@AldoLopez]

### Fixed

- Finished Usenet downloads move into the Library, and copies write each file once. ([#240](https://github.com/HolyArrs/HolyArrs/issues/240))
- Downloads tabs count every torrent, and Show more works under each filter. ([#245](https://github.com/HolyArrs/HolyArrs/issues/245))
- Free space on Downloads matches what qBittorrent and SABnzbd report. ([#246](https://github.com/HolyArrs/HolyArrs/issues/246))
- A shared SABnzbd no longer asks you to match other apps' downloads. ([#248](https://github.com/HolyArrs/HolyArrs/issues/248)) [@Greminn]

## 1.0.18

### Added

- A Minimal look with small posters and no big photos or autoplay. ([#119](https://github.com/HolyArrs/HolyArrs/issues/119))

### Fixed

- Anime that TMDB keeps as one long season gets its second half too. ([#234](https://github.com/HolyArrs/HolyArrs/issues/234))
- Grabs from sites behind Cloudflare, like NZBFinder, go through. ([#231](https://github.com/HolyArrs/HolyArrs/issues/231)) [@sparecycles-dev]
- A Library folder can be removed once no title uses it. ([#235](https://github.com/HolyArrs/HolyArrs/issues/235)) [@lunim]
- Changing good enough on a quality set re-checks your Library. ([#236](https://github.com/HolyArrs/HolyArrs/issues/236))
- The Home downloads card counts torrents your old apps added. ([#237](https://github.com/HolyArrs/HolyArrs/issues/237))
- Importing from old apps checks folder paths and brings over wanted titles. ([#238](https://github.com/HolyArrs/HolyArrs/issues/238))
- Rescan links files in a show's folder by season and episode. ([#241](https://github.com/HolyArrs/HolyArrs/issues/241))
- An empty Library shows the right add button on each page. ([#208](https://github.com/HolyArrs/HolyArrs/issues/208)) [@andrewdens]

## 1.0.17

### Added

- The Library sorts by Score, and shows each title's score while you do. ([#139](https://github.com/HolyArrs/HolyArrs/issues/139))

## 1.0.16

### Added

- Pick rules can score a release by its size, and TRaSH Guides size entries now sync. ([#201](https://github.com/HolyArrs/HolyArrs/issues/201)) [@AldoLopez]

### Fixed

- Importing two copies of the same app, like two Sonarrs, keeps both instead of replacing the first. ([#165](https://github.com/HolyArrs/HolyArrs/issues/165))

### Docs

- A new page lists every outside address HolyArrs contacts, what for, and how to turn it off or point it elsewhere. ([#222](https://github.com/HolyArrs/HolyArrs/issues/222)) [@Greminn]

## 1.0.15

### Added

- Library folders can mark copying as expected, so a setup without hardlinks stops asking for attention. ([#223](https://github.com/HolyArrs/HolyArrs/issues/223)) [@johnschult]

### Fixed

- Grabs from Newznab sites like NZBgeek keep the site's own download key. ([#216](https://github.com/HolyArrs/HolyArrs/issues/216)) [@sintacs]
- Sources send a HolyArrs User-Agent, so sites behind Cloudflare stop blocking searches. ([#209](https://github.com/HolyArrs/HolyArrs/issues/209)) [@johnschult]
- Torrents from magnet-only indexers through Prowlarr or Jackett reach the downloader as magnets. ([#194](https://github.com/HolyArrs/HolyArrs/issues/194)) [@naxed]
- The Docker Compose example uses a lowercase project name, so it starts. ([#195](https://github.com/HolyArrs/HolyArrs/issues/195)) [@jt196]

## 1.0.14

### Fixed

- Sources imported from Prowlarr get Prowlarr's API key, so they search instead of failing with 401. ([#221](https://github.com/HolyArrs/HolyArrs/issues/221))

## 1.0.13

### Fixed

- The Settings search box reads as an action in every language, for example "Cerca nelle impostazioni" in Italian.
- Card labels such as New movie, New show, New season and New episodes are translated in all 16 languages.
- Italian reads more naturally: word order and many literal translations fixed.

## 1.0.12

### Fixed

- Importing from other apps no longer stops with "the plan changed since its dry run". ([#205](https://github.com/HolyArrs/HolyArrs/issues/205))
- A download finishes when the same file is already in place, for example after Sonarr or Radarr got there first. ([#207](https://github.com/HolyArrs/HolyArrs/issues/207))
- The poster wall shows trending movies while your Library has no posters yet. ([#215](https://github.com/HolyArrs/HolyArrs/issues/215))

## 1.0.11

### Added

- HolyArrs now speaks 16 languages, the same as HolyArrs.com and the docs. Italian, Dutch, Polish and Turkish are new.
- More server messages show in your language: import results, History rows and Music row captions.

### Fixed

- Deleting a title never asks you to type its name; deleted files always go to the holding folder. ([#187](https://github.com/HolyArrs/HolyArrs/issues/187))

## 1.0.10

### Added

- Titles on a Plex watchlist become requests. The owner can turn it on for everyone who signs in with Plex. ([#30](https://github.com/HolyArrs/HolyArrs/issues/30))
- Each downloader can use its own category for movies, shows and music. ([#184](https://github.com/HolyArrs/HolyArrs/issues/184))

### Fixed

- A new install no longer logs "Metadata server is down" while Explore fills in. ([#191](https://github.com/HolyArrs/HolyArrs/issues/191))

## 1.0.9

### Added

- Library > Add > Import from a folder opens the page to match a title by hand. ([#183](https://github.com/HolyArrs/HolyArrs/issues/183))

### Fixed

- A Source that searches through Prowlarr or Jackett says when that app isn't answering. ([#179](https://github.com/HolyArrs/HolyArrs/issues/179))
- Sources from Prowlarr and Jackett read the right feed address. ([#180](https://github.com/HolyArrs/HolyArrs/issues/180))
- Settings > Subtitles no longer shows "404 page not found". ([#182](https://github.com/HolyArrs/HolyArrs/issues/182))
- Files a scan saved before the episodes were known can now be imported by hand. ([#185](https://github.com/HolyArrs/HolyArrs/issues/185))
- Home hides the Requests box while Requests is turned off. ([#186](https://github.com/HolyArrs/HolyArrs/issues/186))
- Deleting a title asks you to type its name only when the files go for good. ([#187](https://github.com/HolyArrs/HolyArrs/issues/187))
- Importing a large Lidarr library works. ([#188](https://github.com/HolyArrs/HolyArrs/issues/188))
- Drop-down lists are readable in dark mode. ([#190](https://github.com/HolyArrs/HolyArrs/issues/190))

## 1.0.8

### Added

- HolyArrs now speaks 12 languages; pick yours in Settings or on the sign-in screen. ([#106](https://github.com/HolyArrs/HolyArrs/issues/106))

### Changed

- "Move from other apps" is now "Import from other apps". Your files stay where they are.

## 1.0.7

### Added

- Pick rules can take their release scores from TRaSH Guides, and sync them again later without duplicates. ([#172](https://github.com/HolyArrs/HolyArrs/issues/172))

### Fixed

- Opening HolyArrs by a name it won't save on now shows how to allow that name, on every page, before you try to save. ([#178](https://github.com/HolyArrs/HolyArrs/issues/178))

## 1.0.6

### Added

- Moving over brings the quality Sonarr and Radarr recorded for each file. Already moved? Read the old app again and move again. ([#174](https://github.com/HolyArrs/HolyArrs/issues/174))

### Fixed

- The last step before a move now says your files stay where they are. ([#176](https://github.com/HolyArrs/HolyArrs/issues/176))
- A refused or unreachable metadata server is logged once every few minutes, not once per row. ([#175](https://github.com/HolyArrs/HolyArrs/issues/175))

## 1.0.5

### Fixed

- Movies moved over from Radarr keep their real quality: `WEBDL-1080p` and `Bluray-720p` names are read right. ([#171](https://github.com/HolyArrs/HolyArrs/issues/171))
- Words in titles, like "Charlotte's Web" or "Cam", are no longer read as quality. ([#171](https://github.com/HolyArrs/HolyArrs/issues/171))
- Episodes moved over from Sonarr with no quality in their names are judged by the file's own resolution, so they stop asking for a better copy. ([#171](https://github.com/HolyArrs/HolyArrs/issues/171))
- Libraries moved over before this version are checked again once after the update. ([#171](https://github.com/HolyArrs/HolyArrs/issues/171))

## 1.0.4

### Changed

- Build tools updated to clear a reported advisory; nothing in the app itself changes. ([#169](https://github.com/HolyArrs/HolyArrs/issues/169))

## 1.0.3

### Added

- Docker images are signed, with a build record and a contents list you can check yourself. ([#166](https://github.com/HolyArrs/HolyArrs/issues/166))

### Fixed

- Requests ready check no longer keeps retrying and using a CPU core on a large library. ([#168](https://github.com/HolyArrs/HolyArrs/issues/168))
- Security: updates the SSO sign-in library to fix a denial-of-service hole (CVE-2026-116587). ([#167](https://github.com/HolyArrs/HolyArrs/issues/167))

## 1.0.2

### Changed

- The metadata server's address is now `api.holyarrs.com`. The old one keeps working. ([#164](https://github.com/HolyArrs/HolyArrs/issues/164))

### Fixed

- First-run setup can be read in light mode. ([#161](https://github.com/HolyArrs/HolyArrs/issues/161))
- An install the metadata server no longer knows gets a new key by itself. ([#162](https://github.com/HolyArrs/HolyArrs/issues/162))
- Moving over: the screens now say your media files are never moved. ([#163](https://github.com/HolyArrs/HolyArrs/issues/163))

## 1.0.1

### Added

- Libraries and downloads made of symlinks work when you set `HOLYARRS_FOLLOW_LINKS=1`. Linked files are never read in full or copied. ([#158](https://github.com/HolyArrs/HolyArrs/issues/158))

### Fixed

- Setup no longer ends on an error page after moving over two downloaders of the same kind. ([#160](https://github.com/HolyArrs/HolyArrs/issues/160))
- A Newznab or Torznab Source works with just the site address, and its key field says **API key**. ([#159](https://github.com/HolyArrs/HolyArrs/issues/159))

## 1.0.0

First release. HolyArrs runs movies, shows and music requests, downloads and your library in one app.

### Explore and search

- A start page shows what's new, what's downloading and what needs you.
- Browse movies, shows and music like a streaming app (music rows are still being built). Pick a genre for its own rows, or hover a title for a quick look.
- Explore builds rows from your library and what your family and friends request. It all happens on your server.
- Popular page with the top new shows and movies, what's trending and what's coming soon, plus a Music tab with this week's biggest albums and tracks.
- Trailers play on cards and title pages and start fast.
- Search finds movies, shows, artists, albums and people as you type. You can also search only what you already have.
- Describe a title in your own words ("that space movie with the robot from 2014") and get the right one.

### Movies

- One page per movie with ratings, the trailer, details and what's already on disk, with a request button.
- Choose when a movie counts as out (announced, in theaters, digital or disc). HolyArrs starts looking from then, plus extra days if you want.
- Add a TMDB list and HolyArrs adds its movies and shows for you.
- Open an actor or director and request the movies you're missing.
- Remove a whole movie series in one step, after you review it. Files stay on disk unless you choose to delete them too.
- Keep HD, 4K, a dub or a director's cut of one title, each in its own folder.

### Shows

- One page per show with every season and episode, ratings and a request button.
- Keep only the seasons and episodes you want up to date, and choose which episode order a show follows.
- Long-running anime numbered straight through, like episode 1090, lands on the right season and episode.

### Music

- Artist pages with albums, top tracks, music videos and a follow button. Album pages list every track.
- Ask for an album from the same place you ask for a movie or show.
- A lossless album is never replaced by a worse copy.

### Requests

- Ask for a movie, a show or an album from one page.
- Approve only the seasons, episodes, albums or songs you want, or turn a request down with an optional reason. Undo any slip.
- Watch a request move from searching to downloading to importing as it happens.
- Get an alert when a request is approved, turned down or ready.
- Want 4K? It arrives as a second version of the same movie and you approve it on its own.
- Set a weekly request limit for each person.
- Report bad audio, wrong subtitles or a broken file.
- Follow a show, artist or upcoming movie and hear when something new reaches your library. Following never makes a request.

### Finding releases

- Add a source once and it serves movies, shows and music. HolyArrs watches it for new releases.
- Keep your Jackett or Prowlarr. HolyArrs finds it, checks your key once and adds every indexer as a source.
- Pick the quality, languages and file sizes you want for each title. Favor or rule out HDR, Atmos, release groups or words in the name. HolyArrs swaps in better copies until it's good enough.
- Hold a release for a set time so a better copy that shows up in the meantime gets picked.
- See why each release won or lost. Releases HolyArrs turned down are listed too, and you can clear them to try again.
- Fake releases and malware are blocked: posted before the title came out, too small, or carrying a file like .exe or .lnk.

### Downloads

- Keep the downloader you already run: qBittorrent, SABnzbd, NZBGet, Transmission or Deluge.
- Tag titles to choose which downloader or source they use.
- See every download on one page and set seeding rules for each qBittorrent torrent.
- A download with no progress for 6 hours is marked stalled. After 24 hours HolyArrs grabs the next best release. You can change both.
- RAR, 7z and zip archives are unpacked and imported on their own.
- Finished files are hardlinked so they don't take space twice. Library folders warns you first when a folder can't.
- Map a downloader's folder to the one HolyArrs sees, as in Docker.
- Once a Usenet download is in your library, HolyArrs clears it from SABnzbd or NZBGet.

### Library

- Your movies, shows and music on one page with posters, filters and search.
- Movies, shows and music each get their own folders. Move titles between folders later.
- Point HolyArrs at the folders you already have. Nothing is moved or renamed.
- Choose how files and folders are named and preview every change before anything is renamed.
- Select a batch of titles and change their quality or folder, search for them or remove them in one go.
- Search for everything you're still waiting on at once.
- Import a download by hand when HolyArrs couldn't match it.
- Deleted files wait in a holding folder for 7 days by default, so you can get them back.
- See why anything happened: every search, pick, download, import, rename and delete, with the reason.
- A calendar shows upcoming episodes, movies and albums as cards or a list.
- Plex, Jellyfin and Emby hear about every file HolyArrs adds, renames or removes, so new titles show up without a manual scan.

### Accounts

- Sign in with a Plex or Jellyfin account. Import the people already on your server, or let them join on first sign-in.
- Single sign-on through a login service you already run, like Authentik or Authelia.
- Two-factor sign-in with an authenticator app.
- Invite family and friends. If someone forgets a password, you set a new one for them.
- Kid accounts only see and ask for titles at or under the age limit you set. Restricted Plex and Jellyfin accounts join as kids.
- On a shared TV or tablet, the sign-in page remembers who used it, so switching person is a tap and a password.
- Movie and show artwork fills the screen behind the sign-in panel.
- Each person gets their own account page for their password, two-factor sign-in, profile picture, alerts, follows and signed-in devices.
- Skip sign-in on the home networks you list. Everywhere else still asks.

### Settings and alerts

- Search every setting by typing a word.
- Every setting has a clear name, a sensible default and a one-line explanation.
- Get alerts on Discord or by email.
- Turn off Movies, Shows, Music or Requests and they disappear from view. Turn them back on anytime.
- An API for your scripts and other apps. Each key gets only the access you give it.

### Status and updates

- Health checks for library folders, free space, sources, downloaders, media servers and backups, plus a heads-up when an update is out.
- Download a log you can post for help, with keys and passwords already hidden. See every timed job and run any of them now.
- HolyArrs backs up your data before every update. Back up and restore any time from Settings.

### Moving over

- Bring your library and setup from Sonarr, Radarr, Lidarr, Prowlarr, Bazarr, Seerr or Overseerr. Try it first and undo it later. No file is moved or renamed.
- Seerr, Prowlarr, Bazarr, Unpackerr and Homepage's Sonarr widget keep working, because HolyArrs answers them at /sonarr and /radarr. This stays off until you turn it on.

### Install

- A step-by-step guide for Docker and common NAS boxes.
- A guided first run: pick movies, shows or music and choose your library folder.
- Run HolyArrs behind a reverse proxy at a path like /holyarrs.
- Works on your phone. Every page fits and works at phone width.
- The app download is about 15 MB.

### Privacy and security

- Metadata (titles, posters, cast, ratings, music details) works with no keys to set up.
- A plain page lists what HolyArrs sends to the metadata server. Your files and accounts stay on your server.
- Every page asks for a sign-in. Passwords are hashed with Argon2id and keys are kept in an AES-256-GCM vault.
- Sources on your home network stay blocked unless you allow them.
- Wrong passwords and codes are slowed down. Setting a new password stops that person's old keys and linked sign-ins.
- Server folders and file names stay hidden from anyone who doesn't manage the library. Only the owner can download a backup.
- Passkeys inside your source addresses are encrypted.

### Speed and size

- Pages open in under a second, and long scrolls through Explore stay smooth.
- HolyArrs idles under 250 MB with 5,000 movies and 50,000 episodes. On a box with about 2.5 GB of memory or less, it trims its own caches and background jobs.

### Not in 1.0

These are built or planned but are not part of this release.

- Connecting AI apps through MCP.
- Plex watchlists that turn into requests.
- Trakt lists and reviews.
- Alerts on Telegram, ntfy, Gotify, Pushover or a webhook.
- Subtitle sites and subtitle search.
- Sign in with Emby.
- Going back to the previous version in one click.
- Fixing a copy's edition by hand and protecting a copy from upgrades.
- Requesting a whole movie series at once.
- Sites with no feed of their own. Use Jackett or Prowlarr for those for now.
- Translations, starting with German.
- Built-in downloads, books and audiobooks, native phone apps and TV apps.

Features that are built but off can be turned on with the `HOLYARRS_FLAGS` setting, at your own risk. See [Held-back features](https://docs.HolyArrs.com/run/updates/#held-back-features) in the docs.
