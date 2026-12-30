<script lang="ts">
	import { miniShell } from '#lib/ui/mini-shell.svelte.ts';
	import MiniShell from './(frame)/MiniShell.svelte';
	// The theme previews draw the app's frame from here (lib parts cannot import pages).
	miniShell.part = MiniShell;
	import BrandMark from '#lib/ui/BrandMark.svelte';
	import { t, startLang, langPack } from '#lib/core/i18n/i18n.svelte.ts';
	import { resolve } from '$app/paths';
	import { personName } from '#lib/core/plain.ts';
	import { setBase } from '#lib/core/paths.ts';
	setBase(resolve('/(home)'));
	import { to, appPath } from '#lib/core/paths.ts';
	import '../app.css';
	// Retro and own themes may ask for Anton titles; the browser fetches the file only when a page uses it.
	import '#lib/ui/anton.css';
	import { onMount, setContext, tick, untrack, type Snippet } from 'svelte';
	import { navigating, page, updated } from '$app/state';
	import { afterNavigate, beforeNavigate, goto, onNavigate, preloadCode } from '$app/navigation';
	import { hideReconnecting, HOLD_MS, loaderReady, navEnded, navWatch, pollVisible, reconnectWatch, showReconnecting } from '#lib/core/loader.ts';
	import ReconnectPill from './(frame)/ReconnectPill.svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import Words from '#lib/ui/Words.svelte';
	import ToastList from './(frame)/ToastList.svelte';
	import Theater from './(frame)/Theater.svelte';
	import { theater } from '#lib/core/trailer/theater.svelte.ts';
	import { session } from '#lib/core/session.svelte.ts';
	import { keepPersonPic, theme, setTheme, type ThemeChoice, backdrop, loadProfile, forgetProfile, profile, LanguagePackNotice, loadAccountTheme, useSigninTheme, recentThemes, knownTheme, switchTheme, loadOwnThemes, ThemeParticles } from '#lib/accounts/index.ts';
	import { fetchMissing } from '#lib/core/i18n/language-packs.svelte.ts';
	import { live } from '#lib/core/live.svelte.ts';
	import { dlPush, decisions, refreshDecisions, activeDownloads, refreshActiveDownloads, resetActiveDownloads, dlTop } from '#lib/downloads/index.ts';
	import { alertsPanel, toasts } from '#lib/core/toasts.svelte.ts';
	import { sections as settingsPages, grouped as settingsGrouped, visible as settingsVisible, groupPath as settingsGroupPath, sectionFor as settingsSectionFor } from '#lib/core/settings.ts';
	import { decisionPins, feedPins, startBellFeeds } from './(frame)/bell-feeds.svelte.ts';
	import { inbox, refreshInbox } from '#lib/core/inbox.svelte.ts';
	import { partsNow, refreshParts, offPartName } from '#lib/mediafiles/index.ts';
	import { settingsNow, isBroken, pageState, refreshSettingsStatus, needsAttention, dotReasons, DotList, alertFixes, alertItems, bellBadge, bellUrgent } from '#lib/alerts/index.ts';
	import { playbackSources, forgetPlaybackSources, refreshPlaybackSources } from '#lib/mediaservers/index.ts';
	import { navigateWithTransition } from '#lib/core/motion.ts';
	import { loadUISettings } from '#lib/core/trailer/autoplay.svelte.ts';
	import { installPersonPrefetch, installHeroAhead, checkHero, installScrollBar, showBar, topBar, arrived, leaving } from '#lib/discover/index.ts';
	import { forgetMusicPrefetch, installMusicPrefetch, prefetchMusicOnScreen, installArtistVideoPrefetch } from '#lib/music/index.ts';
	import { installHeroPrefetch } from '#lib/metadata/index.ts';
	import { idlePages, installRowAhead } from '#lib/core/smart-preload.ts';
	import { preloadHero } from '#lib/core/tmdb-image.ts';
	import { minimalLook } from '#lib/core/look.svelte.ts';
	import AppShell from './(frame)/AppShell.svelte';
	import { pageTopbar } from '#lib/core/top-crumbs.svelte.ts';
	import { resolveTopbarState } from './(frame)/topbar-state.ts';
	import PosterWall from './(frame)/PosterWall.svelte';
	import Sidebar from './(frame)/Sidebar.svelte';
	import Avatar from '#lib/ui/Avatar.svelte';
	import SidebarItem from './(frame)/SidebarItem.svelte';
	import TopBar from './(frame)/TopBar.svelte';
	import TabBar, { type Tab } from './(frame)/TabBar.svelte';
	import Menu, { type MenuItem } from '#lib/ui/Menu.svelte';
	import Sheet from '#lib/ui/Sheet.svelte';
	import SegmentedControl from '#lib/ui/SegmentedControl.svelte';
	import Button from '#lib/ui/Button.svelte';
	import { trackInputModality } from './(frame)/focus.ts';
	import type { PluginPageEntry } from '#lib/ui/plugin-cards.ts';
	import { forgetPluginPages, pagesNow, refreshPluginPages, SIDEBAR_ROWS, type SidebarRows } from '#lib/ui/plugin-pages.svelte.ts';
	import { focusField, pluginScope, rememberReturn, searchField } from '#lib/core/search-field.svelte.ts';
	import AskHost from './(frame)/AskHost.svelte';
	import { flow, noteTyping, reloadWhenFree, takeWord, UpdateScreen, updateTold } from '#lib/updates/index.ts';
	import { openedAtRoot, openingHere } from './(frame)/opening.ts';
	import {
		buildNav,
		currentHref,
		homeHref,
		readSidebarPref,
		shellMode,
		writeSidebarPref,
		type Need,
		type ShellMode,
		type SidebarPref,
		type NavSection
	} from './(frame)/nav.ts';

	let { children }: { children: Snippet } = $props();

	// The saved or browser language, before the first page draws (English is already in the bundle).
	void startLang();
	// Signed in with a language whose pack isn't installed yet: install it (or ask once, on a new install).
	$effect(() => {
		if (session.s.state === 'signed_in' && langPack.missing) void fetchMissing();
	});

	function allowed(need: Need): boolean {
		if (need === null) return true;
		if (need === 'wishlist') return session.can('ask') || session.can('approve');
		if (need === 'staff') return session.can('settings') || session.can('users');
		if (need === 'manage') return session.can('manage_library') || session.can('approve') || session.can('settings');
		if (need === 'settings') return session.can('settings');
		if (need === 'owner') return session.s.role === 'owner';
		if (need === 'owner_or_admin') return session.s.role === 'owner' || session.s.role === 'admin';
		return session.can(need);
	}

	// Settings attention (people who change settings only): a flag on the Settings row and the phone Manage tab.
	const settingsOn = $derived(session.s.state === 'signed_in' && allowed('staff') && allowed('settings'));
	const settingsAttention = $derived(settingsOn && needsAttention(settingsNow.answer) && (isBroken(settingsNow.answer) ? 'bad' : true));
	$effect(() => {
		if (!settingsOn) return;
		void refreshSettingsStatus();
		const off = live.on('source', () => void refreshSettingsStatus());
		const stop = pollVisible(refreshSettingsStatus, 120_000);
		return () => {
			off();
			stop();
		};
	});

	const kinds = $derived(
		(
			[
				['movie', 'movies'],
				['show', 'shows'],
				['artist', 'music']
			] as const
		)
			.filter(([, part]) => partsNow.answer?.parts.find((p) => p.part === part)?.on !== false)
			.map(([k]) => k)
	);
	$effect(() => {
		if (session.s.state !== 'signed_in' || !allowed('owner_or_admin')) {
			forgetPlaybackSources();
			return;
		}
		void refreshPlaybackSources();
		window.addEventListener('focus', refreshPlaybackSources);
		return () => window.removeEventListener('focus', refreshPlaybackSources);
	});
	const sections = $derived(
		buildNav({
			allowed: (n) => allowed(n),
			off: (href) => !!offPartName(partsNow.answer, href),
			kinds,
			waitingAsks: inbox.waiting,
			decisions: decisions.count,
			active: activeDownloads,
			unread: inbox.unread,
			kid: session.kid,
			settingsAttention,
			playbackEnabled: playbackSources.servers.length > 0,
			pages: pagesNow.list
		})
	);
	const path = $derived(appPath(page.url.pathname));
	// Inside Settings the menu shows the Settings sections and their pages instead of the app's; the landing's "‹ Home" link is the way out. Profile shows only while you are in it.
	const inSettings = $derived(path === '/settings' || path.startsWith('/settings/'));
	const settingsMenu = $derived.by((): NavSection[] => {
		if (!inSettings) return [];
		const open = settingsVisible(settingsPages, (p) => session.can(p)).filter((s) => !offPartName(partsNow.answer, s.href));
		const inProfile = settingsSectionFor(open, path)?.group === 'profile' || path === settingsGroupPath('profile');
		return settingsGrouped(open)
			.filter((g) => (g.group.id === 'profile') === inProfile)
			.map((g) => ({ id: `settings-${g.group.id}` as const, label: g.group.label, icon: g.group.icon, href: settingsGroupPath(g.group.id), items: g.items.map((s) => ({ href: s.href, label: s.label, icon: s.icon, need: null, ...(settingsNow.answer && pageState(settingsNow.answer, s.href).state === 'attention' ? { dot: isBroken(settingsNow.answer, [s.href]) ? 'bad' as const : true } : {}) })) }));
	});
	const menu = $derived(inSettings ? settingsMenu : sections);
	const allItems = $derived(sections.flatMap((s) => s.items));
	// A section's own page lights up its heading in the Settings menu.
	const here = $derived(inSettings ? (settingsMenu.flatMap((s) => s.items).find((i) => path === i.href || path.startsWith(i.href + '/'))?.href ?? settingsMenu.find((s) => s.href === path)?.href ?? null) : currentHref(allItems, path, (page.shallow?.url ?? page.url).searchParams));
	const brandHref = $derived(to(homeHref()));

	// The Library remembers the last view per kind for this tab.
	let libraryResumeLinks = $state<Record<string, string>>({});
	function readLibraryResumeLinks() {
		try {
			const views = JSON.parse(sessionStorage.getItem('holyarrs.preview.library-views') ?? '{}');
			const links: Record<string, string> = {};
			for (const kind of ['movie', 'show', 'artist']) {
				const href = views[kind]?.href;
				if (typeof href !== 'string') continue;
				const url = new URL(href, window.location.origin);
				if (url.origin === window.location.origin && url.pathname === to('/library') && url.searchParams.get('kind') === kind) links[kind] = url.pathname + url.search;
			}
			libraryResumeLinks = links;
		} catch {
			libraryResumeLinks = {};
		}
	}
	function link(href: string): string {
		const kind = href.startsWith('/library?kind=') ? href.slice('/library?kind='.length) : null;
		return (kind && libraryResumeLinks[kind]) || to(href);
	}

	function storage(): Storage | undefined {
		try {
			return localStorage;
		} catch {
			return undefined;
		}
	}
	let pref = $state<SidebarPref>(readSidebarPref(storage()));
	let mode = $state<ShellMode>(typeof window === 'undefined' ? 'desktop' : shellMode(window.innerWidth));
	let overlayOpen = $state(false);
	let sidebarToggle = $state<HTMLElement>();
	let topToggle = $state<HTMLElement>();
	const collapsed = $derived(mode === 'desktop' ? pref === 'collapsed' : mode === 'tablet' ? !overlayOpen : false);
	const overlay = $derived(mode === 'tablet' && overlayOpen);

	async function closeOverlay(returnFocus = true) {
		if (!overlayOpen) return;
		overlayOpen = false;
		if (returnFocus) {
			await tick();
			(topToggle ?? sidebarToggle)?.focus();
		}
	}
	async function toggleSidebar() {
		if (mode === 'tablet') {
			if (overlayOpen) return closeOverlay();
			overlayOpen = true;
			await tick();
			sidebarToggle?.focus();
			return;
		}
		if (mode !== 'desktop') return;
		const wasCollapsed = pref === 'collapsed';
		pref = wasCollapsed ? 'expanded' : 'collapsed';
		writeSidebarPref(storage(), pref);
		await tick();
		(wasCollapsed ? sidebarToggle : (topToggle ?? sidebarToggle))?.focus();
	}

	onMount(trackInputModality);
	onMount(installScrollBar);
	onMount(installPersonPrefetch);
	// Artist and album data on hover, touch and the first cards on screen.
	onMount(installMusicPrefetch);
	$effect(() => {
		if (session.s.state !== 'signed_in') forgetMusicPrefetch();
	});
	// Keep the sign-in page's copy of my picture current (only if this device remembers me).
	$effect(() => {
		if (session.s.state === 'signed_in') void keepPersonPic(session.s.name, session.s.avatar);
	});
	// After sign-in the account's own language (if one is saved) wins over this browser's.
	$effect(() => {
		if (session.s.state === 'signed_in' && session.s.id != null) void loadProfile();
		else if (session.s.state === 'signed_out') forgetProfile();
	});
	// The account's theme follows the person to every device; before sign-in the server default shows, unless this device has its own pick.
	$effect(() => {
		if (session.s.state === 'signed_in' && session.s.id != null) {
			void loadAccountTheme();
			void loadOwnThemes().catch(() => {});
		} else if (session.s.state === 'signed_out') useSigninTheme(session.s.signinTheme);
	});
	onMount(installArtistVideoPrefetch);
	onMount(() => installHeroPrefetch(preloadHero));
	// Music heroes on hover and focus, title heroes on focus, and the next card in a row.
	onMount(() => installHeroAhead(preloadHero));
	// The next row's pictures when a row comes into view.
	onMount(() => installRowAhead());
	// Once a page settles: the code of the side menu's places, on idle (fast connections only).
	let stopIdle: (() => void) | undefined;
	const menuPaths = () => [...new Set([...document.querySelectorAll<HTMLAnchorElement>('nav a[href^="/"]')].map((a) => a.getAttribute('href') ?? '').filter((h) => h && !h.includes('?')))];
	onMount(() => {
		void session.load();
		readLibraryResumeLinks();
		const mq = [matchMedia('(min-width: 768px)'), matchMedia('(min-width: 1120px)')];
		const sync = () => {
			mode = shellMode(window.innerWidth);
			if (mode !== 'tablet') overlayOpen = false;
		};
		mq.forEach((m) => m.addEventListener('change', sync));
		return () => mq.forEach((m) => m.removeEventListener('change', sync));
	});

	// ⌘\ or Ctrl+\ toggles the sidebar; ⌘K, Ctrl+K and / open the Search page; Escape closes the overlay.
	const mac = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.platform || navigator.userAgent);
	const searchKey = mac ? '⌘K' : 'Ctrl K';
	// Downloads has no top bar: its own toolbar carries the sidebar button and a plain search.
	$effect(() => {
		dlTop.collapsed = collapsed;
		dlTop.searchKey = searchKey;
		dlTop.toggle = () => void toggleSidebar();
	});
	// History has its own top row too (search, Live, Filter), so the shared bar steps aside there as well.
	const topHidden = $derived(path === '/downloads' || path === '/library' || path === '/downloads/history');
	const typingIn = (t: EventTarget | null) => t instanceof HTMLElement && (t.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName));
	function keys(e: KeyboardEvent) {
		if (!ready || bare) return;
		const mod = mac ? e.metaKey : e.ctrlKey;
		if (mod && e.key === '\\') {
			e.preventDefault();
			void toggleSidebar();
		} else if ((mod && (e.key === 'k' || e.key === 'K')) || (e.key === '/' && !e.ctrlKey && !e.metaKey && !e.altKey && !typingIn(e.target))) {
			// Ctrl+K and / focus the one search field (the top bar; on phones the Search page's) and open Search.
			e.preventDefault();
			showBar();
			if (!path.startsWith('/search')) rememberReturn();
			const shown = focusField(true);
			// On Plugins the field filters the plugin grid, so it stays on the page.
			if (pluginScope.on && path.startsWith('/add-ons') && shown) return;
			// A key press means a keyboard is there: when no field showed yet (phones), focus the Search page's field once it opens, so typed words are not lost.
			if (!path.startsWith('/search')) void goto(to(shown && searchField.term.trim() ? `/search?q=${encodeURIComponent(searchField.term.trim())}` : '/search'), { reset: !shown }).then(() => { if (!shown) void tick().then(() => focusField()); });
		} else if (e.key === 'Escape' && overlayOpen) {
			void closeOverlay();
		}
	}

	// Page changes cross-fade and rise (View Transitions, where supported). The full-screen trailer covers its own hand-over to the title page (it shrinks into the hero). Entering Search plays its own reveal (a mosaic from the top bar down), so no cross-fade there.
	const intoSearch = (n: { from: { url: URL } | null; to: { url: URL } | null }) => !!n.to && n.to.url.pathname.endsWith('/search') && !n.from?.url.pathname.endsWith('/search');
	// Leaving the sign-in page is covered by the Orbit hand-off, so no cross-fade under it.
	const fromLogin = (n: { from: { url: URL } | null }) => !!n.from?.url.pathname.endsWith('/login');
	// Only a signed-in person may read the UI settings; signing in does not reload the page.
	$effect(() => {
		if (session.s.state === 'signed_in') void loadUISettings();
	});
	onNavigate((navigation) => (theater.landing || intoSearch(navigation) || fromLogin(navigation) ? undefined : navigateWithTransition(navigation)));
	// The loading screen from app.html leaves once the session is known; slow page changes get a small one.
	$effect(() => {
		if (session.s.state !== 'unknown') void tick().then(loaderReady);
	});
	// The server went away (restart, update): a small Reconnecting… pill keeps the page usable; Orbit covers it only after a minute straight.
	let reconnectPill = $state(false);
	const reconnect = reconnectWatch({ pill: (on) => (reconnectPill = on), cover: (on) => (on ? showReconnecting() : hideReconnecting()) });
	$effect(() => reconnect(live.status.state));
	// Back after a restart: ask at once whether it was an update, so the next page change loads the new app
	// in full (SvelteKit does that once it knows) instead of waiting for the minute check.
	onMount(() => live.on('resync', () => void updated.check().catch(() => {})));
	// The server says when it restarts on another version: every open page shows that and comes back by itself.
	onMount(() => live.on('update', updateTold));
	onMount(noteTyping);
	// A page that slept through the update, or whose person gets no live events, loads the new version in a free moment.
	$effect(() => {
		if (updated.current && shellVisible) return reloadWhenFree(() => !!flow.run && !flow.run.end);
	});
	// This page reloaded for an update: say so once the loading screen has left.
	$effect(() => {
		if (!shellVisible) return;
		const w = untrack(takeWord);
		if (w) setTimeout(() => toasts.push(t(w.back ? 'updates.flow.back' : 'updates.flow.done', { version: w.version }), 'ok', w.back ? {} : { action: { label: t('updates.releases.title'), run: () => void goto(to('/health?tab=updates')) } }), HOLD_MS);
	});
	beforeNavigate((nav) => {
		if (!nav.willUnload) navWatch(nav.complete, () => navigating.to !== null);
		leaving();
	});
	afterNavigate((nav) => {
		arrived(nav.type);
		prefetchMusicOnScreen();
		stopIdle?.();
		stopIdle = idlePages(menuPaths(), (p) => preloadCode(p as Parameters<typeof preloadCode>[0]));
		// The new page's hero (if any) decides the bar's glass; it may load a moment later.
		for (const t of [0, 250, 800, 2000]) setTimeout(checkHero, t);

		navEnded();
		readLibraryResumeLinks();
		moreOpen = false;
		void closeOverlay(false);
	});

	let moreOpen = $state(false);
	const manager = $derived(allowed('manage'));
	// What lights the red dot, from one list: the phone Manage tab counts everything, the Settings row only its own items. Tapping the dot shows the same lines.
	const settingsItems = $derived(settingsOn ? (settingsNow.answer?.items ?? []) : []);
	const tabReasons = $derived(dotReasons({ settings: settingsItems, decisions: decisions.count, waiting: inbox.waiting, unseen: toasts.unseen(), manager }));
	const settingsReasons = $derived(dotReasons({ settings: settingsItems, decisions: 0, waiting: 0, unseen: 0, manager: true }));
	const tabs = $derived.by<Tab[]>(() => {
		const list: Tab[] = [];
		const add = (href: string, label: string, icon: Tab['icon']) => list.push({ href: to(href), label, icon, current: href === '/' ? path === '/' : path === href || path.startsWith(href + '/') });
		add('/', t('frame.nav.home'), 'home');
		add('/explore', t('frame.nav.explore'), 'compass');
		add('/library', t('frame.nav.library'), 'library');
		add('/search', t('frame.layout.search'), 'search');
		if (!manager && allowed('wishlist') && !offPartName(partsNow.answer, '/requests')) {
			list.push({ href: to('/requests'), label: t('frame.nav.requests'), icon: 'requests', current: path.startsWith('/requests'), badge: inbox.unread || undefined });
		}
		const tabbed = ['/', '/explore', '/library', '/search', '/requests'];
		const elsewhere = !tabbed.some((h) => (h === '/' ? path === '/' : path === h || path.startsWith(h + '/')));
		list.push({ label: manager ? t('frame.nav.manage') : t('frame.layout.more'), icon: manager ? 'inbox' : 'more', current: elsewhere, dot: tabReasons.some((r) => r.tone === 'fail') ? 'bad' : tabReasons.length > 0, onclick: () => (moreOpen = true) });
		return list;
	});

	const roleWord = $derived(({ owner: t('frame.layout.owner'), admin: t('frame.layout.admin'), member: t('frame.layout.member') } as Record<string, string>)[session.s.role] ?? t('frame.layout.member'));
	// The display name from My account when set; else an id-like account name (preview-..., e2e-...) reads as "You".
	const shownName = $derived(profile.displayName.trim() || personName(session.s.name, t('frame.layout.you')));
	// The bell counts new alerts plus the pinned rows the panel lists: Settings warnings still open, decisions, Clear now and an update.
	const openFixes = $derived(alertFixes(alertItems(settingsNow.answer, settingsOn), settingsPages, feedPins.update ? [feedPins.update] : [], [...decisionPins(), ...(feedPins.clear ? [feedPins.clear] : [])]));
	// Request updates, failed downloads and a new version reach the bell from any page.
	$effect(() => {
		if (session.s.state !== 'signed_in') return;
		return startBellFeeds(allowed('manage'));
	});
	const unseenAlerts = $derived(bellBadge(openFixes, toasts.unseen()));
	const hasFailAlert = $derived(bellUrgent(openFixes, toasts.past.some((p) => p.fresh && p.tone === 'fail')));
	// Plugin pages: the pinned ones sit in the sidebar. Read at sign-in, when this window comes back and every
	// minute, so a pin goes with a stopped plugin and comes back with it. The Add-ons page reads them after each change.
	// Keyed on the person: signing in over a no-login network visit swaps people without a sign-out.
	const pagesFor = $derived(session.s.state === 'signed_in' ? `${session.s.via}:${session.s.id}:${session.s.role}` : '');
	$effect(() => {
		forgetPluginPages();
		if (!pagesFor) return;
		const read = () => void refreshPluginPages();
		read();
		const t = setInterval(() => {
			if (document.visibilityState === 'visible') read();
		}, 60_000);
		window.addEventListener('focus', read);
		return () => {
			clearInterval(t);
			window.removeEventListener('focus', read);
		};
	});
	// Plugin pages the owner opened to this person. The owner reaches every page from its plugin's card.
	// Pinned pages are left out: a spot is named by a row of the app's own.
	setContext<SidebarRows>(SIDEBAR_ROWS, () => sections.filter((s) => !s.id.startsWith('plugin-')).map((s) => ({ id: s.id, label: s.label, items: s.items.filter((i) => !i.href.startsWith('/add-ons/')) })));
	const sharedPages = $derived(session.s.state === 'signed_in' && session.s.role !== 'owner' ? pagesNow.list : []);
	const pageHref = (p: PluginPageEntry) => to(`/add-ons/${encodeURIComponent(p.plugin)}/${encodeURIComponent(p.id)}`);
	// The last three themes used here, the one in use first when it is not among them.
	const recentMenu = $derived.by<MenuItem[]>(() => {
		void theme.id;
		const ids = [...new Set([theme.id, ...recentThemes()])].slice(0, 3);
		return ids.flatMap((id) => {
			const f = knownTheme(id);
			return f ? [{ label: f.name, checked: theme.id === id, onselect: () => switchTheme({ id, file: f }) } as MenuItem] : [];
		});
	});
	const accountItems = $derived<MenuItem[]>([
		{ label: t('frame.layout.account'), icon: 'user', href: to('/account') },
		...(sharedPages.some((p) => !p.pinned) ? [{ kind: 'separator' } as MenuItem, { kind: 'heading', label: t('frame.layout.pluginPages') } as MenuItem, ...sharedPages.filter((p) => !p.pinned).map((p): MenuItem => ({ label: p.title, icon: 'grid', href: pageHref(p) }))] : []),
		// Support sits on the Status page, so only accounts that can open Status see it.
		...(pageAllowed('/health') ? [{ label: t('frame.layout.support'), icon: 'heart' as const, href: to('/health?tab=support') }] : []),
		{ kind: 'separator' },
		{ kind: 'heading', label: t('frame.layout.appearance') },
		{ label: t('frame.layout.light'), checked: theme.choice === 'light', onselect: () => setTheme('light') },
		{ label: t('frame.layout.dark'), checked: theme.choice === 'dark', onselect: () => setTheme('dark') },
		{ label: t('frame.layout.system'), checked: theme.choice === 'system', onselect: () => setTheme('system') },
		{ kind: 'separator' },
		{ kind: 'heading', label: t('frame.layout.theme') },
		...recentMenu,
		{ label: t('frame.layout.allThemes'), icon: 'appearance', href: to('/settings/appearance#theme') },
		{ kind: 'separator' },
		{ label: t('frame.layout.switch'), icon: 'user', onselect: () => void switchAccount() },
		{ label: t('frame.layout.signOut'), icon: 'signout', onselect: () => void signOut() }
	]);
	const themeOptions = $derived<{ value: ThemeChoice; label: string }[]>([
		{ value: 'light', label: t('frame.layout.light') },
		{ value: 'dark', label: t('frame.layout.dark') },
		{ value: 'system', label: t('frame.layout.system') }
	]);
	let themeChoice = $state<ThemeChoice>(theme.choice);
	$effect(() => {
		themeChoice = theme.choice;
	});

	const offHere = $derived(offPartName(partsNow.answer, path));
	const staff = $derived(allowed('staff'));
	const mark = $derived(theme.value === 'light' ? '/brand/mark-color.svg' : '/brand/mark-color-on-dark.svg');
	const bare = $derived(path === '/login' || path === '/plex-done' || path.startsWith('/invite/'));
	const firstRunWelcome = $derived(path === '/welcome' && page.url.searchParams.get('first') === '1');
	const ready = $derived(session.s.state === 'signed_in');

	// Pages a person may not use send them somewhere they may.
	function pageAllowed(p: string): boolean {
		if (p === '/account') return true;
		if (session.s.mustTwoFactor) return false;
		// Everyone signed in watches their own downloads; the rest of Downloads is for managers.
		if (p === '/downloads') return true;
		if (p === '/downloads/groups') return allowed('settings');
		if (p.startsWith('/downloads')) return allowed('manage_library');
		if (p === '/library/held' || p === '/library/turned-down' || p === '/library/rename' || p === '/library/import' || p === '/library/import-files' || p === '/library/missing-subtitles' || p === '/library/copies' || p === '/library/stats') return allowed('manage_library');
		if (p.startsWith('/requests')) return allowed('wishlist');
		// Status sits under Manage, as in the side menu.
		if (p.startsWith('/health')) return allowed('manage_library');
		// A Settings page the person may not open shows a short note there instead of a bounce.
		if (p === '/settings') return staff;
		return true;
	}

	// Send anyone who is not signed in to the sign-in page, and start or stop the live stream with the session.
	$effect(() => {
		const st = session.s.state;
		if ((st === 'signed_out' || st === 'needs_setup') && !bare) {
			const back = path + page.url.search;
			void goto(to(back && back !== '/' ? `/login?next=${encodeURIComponent(back)}` : '/login'), { replace: true });
		}
		// The owner finishes the first-run wizard before the rest of the app opens.
		if (st === 'signed_in' && session.s.setupOpen && !firstRunWelcome && path !== '/login' && !bare) {
			void goto(to('/welcome?first=1'), { replace: true });
			return;
		}
		if (st === 'signed_in' && !bare && !pageAllowed(path)) {
			void goto(to(session.s.mustTwoFactor ? '/account' : homeHref()), { replace: true });
		}
		// The live stream carries Library and download news for staff. On Downloads with push updates, everyone else gets their own rows' patches, and on Requests their own asks and downloads as they move.
		if (st === 'signed_in' && (allowed('manage_library') || (path === '/downloads' && dlPush.on) || path === '/requests')) live.start();
		else live.stop();
	});

	// The app opened at its bare root: once it is known who this is, go on to the page they open on (see opening.ts), drawing nothing in between. Only the first page counts: Home from the menu or the logo stays Home.
	let openingAtRoot = $state(openedAtRoot(page.url));
	const toOpening = $derived(openingAtRoot && ready && path === '/' && openingHere() !== '/');
	$effect(() => {
		if (!openingAtRoot || !ready) return;
		if (!toOpening) openingAtRoot = false;
		else void goto(to(openingHere()), { replace: true }).finally(() => (openingAtRoot = false));
	});

	const shellVisible = $derived(!bare && ready && !firstRunWelcome && !(session.s.setupOpen && path !== '/login') && !toOpening);
	const topbarState = $derived(resolveTopbarState({ shellVisible, topHidden, pageTopbarActive: pageTopbar.active, barHidden: topBar.hidden }));
	$effect(() => {
		document.documentElement.dataset.topbar = topbarState;
		return () => {
			delete document.documentElement.dataset.topbar;
		};
	});

	// Which parts are on: asked at sign-in and every minute; Settings > Parts asks again after a switch.
	$effect(() => {
		if (session.s.state !== 'signed_in') return;
		void refreshParts();
		return pollVisible(refreshParts, 60_000);
	});

	// Requests counts: asks waiting for people who approve, else unread messages. A derived flag, so the Parts answer arriving does not ask a second time.
	const inboxOn = $derived(session.s.state === 'signed_in' && allowed('wishlist') && !offPartName(partsNow.answer, '/requests'));
	$effect(() => {
		if (!inboxOn) return;
		void refreshInbox();
		// Removing many sends one message each: read once when they stop.
		let timer: ReturnType<typeof setTimeout> | undefined;
		const soon = () => (clearTimeout(timer), (timer = setTimeout(() => void refreshInbox(), 400)));
		const offs = [live.on('ask', soon), live.on('ask_removed', soon)];
		const stop = pollVisible(refreshInbox, 60_000);
		return () => (offs.forEach((off) => off()), clearTimeout(timer), stop());
	});

	// Movies that need a decision (staff only), shown on Downloads.
	const decisionsOn = $derived(session.s.state === 'signed_in' && allowed('manage_library'));
	$effect(() => {
		if (!decisionsOn) return;
		void refreshDecisions();
		const offs = ['slot', 'title'].map((t) => live.on(t, () => void refreshDecisions()));
		const stop = pollVisible(refreshDecisions, 60_000);
		return () => {
			offs.forEach((off) => off());
			stop();
		};
	});

	// Active downloads for the Downloads row: the live stream says when something moved; a 15 s poll runs only while the tab is visible.
	$effect(() => {
		if (!decisionsOn || offPartName(partsNow.answer, '/downloads')) {
			resetActiveDownloads();
			return;
		}
		// Reading the list can itself send "download" events, so live refreshes keep at least 10 s apart instead of looping.
		let timer: ReturnType<typeof setTimeout> | undefined;
		let last = 0;
		const soon = () => {
			if (timer) return;
			timer = setTimeout(() => {
				timer = undefined;
				last = Date.now();
				void refreshActiveDownloads();
			}, Math.max(800, last + 10_000 - Date.now()));
		};
		void refreshActiveDownloads();
		const offs = ['download', 'slot', 'import', 'resync'].map((t) => live.on(t, soon));
		const poll = setInterval(() => {
			if (document.visibilityState === 'visible') void refreshActiveDownloads();
		}, 15_000);
		const visible = () => {
			if (document.visibilityState === 'visible') void refreshActiveDownloads();
		};
		document.addEventListener('visibilitychange', visible);
		return () => {
			offs.forEach((off) => off());
			clearInterval(poll);
			clearTimeout(timer);
			document.removeEventListener('visibilitychange', visible);
		};
	});

	// A shared screen: sign out and open sign-in, where people who signed in here before are one tap away. Each switch is a full sign-in.
	async function switchAccount() {
		try {
			await session.logout();
		} catch {
			toasts.push(t('frame.layout.signOutFail'), 'fail');
		}
		void goto(to('/login'));
	}

	async function signOut() {
		try {
			await session.logout();
			toasts.push(t('frame.layout.signedOut'), 'ok');
		} catch {
			toasts.push(t('frame.layout.signOutFail'), 'fail');
		}
	}

	const detail = $derived(path.split('/').filter(Boolean).length >= 2 && !/^\/add-ons\/[^/]+$/.test(path)); // Themes, Languages and Indexers are tabs of Add-ons, so their top bar matches Plugins.
</script>

<svelte:window onkeydown={keys} />

<!-- An admin's custom CSS: its own stylesheet, only when one is set. It sits in the body because the styles of pages opened later are added at the end of the head, and would win over it there. -->
{#if session.s.customCss}<link rel="stylesheet" data-custom-css href={to('/api/v1/public/custom.css')} />{/if}

{#snippet dotPanel(close: () => void)}<DotList reasons={settingsReasons} {link} lead onpick={() => { close(); void closeOverlay(false); }} />{/snippet}

{#snippet account()}
	<Menu label={t('frame.layout.accountMenu', { name: shownName, role: roleWord })} items={accountItems} variant="row" align="start" placement="above" width={240}>
		{#snippet trigger()}
			<!-- Folded, the name stays in place and fades as the menu narrows over it; the picture never moves. -->
			<span class="who" class:only={collapsed} data-glide>
				<Avatar name={shownName} src={session.s.avatar} size={36} />
				<span class="who-text" aria-hidden={collapsed}><span class="who-name">{shownName}</span><span class="who-role">{roleWord}</span></span>
				<span class="who-chev" aria-hidden="true"><Icon name="chevronUpDown" size={15} /></span>
			</span>
		{/snippet}
	</Menu>
	<!-- Recent alerts: a bell beside your name, with how many arrived since you last looked. -->
	<button type="button" class="alerts-bell" class:only={collapsed} data-glide data-alerts-open aria-label={unseenAlerts ? t('frame.layout.alertsNew', { n: unseenAlerts }) : t('frame.layout.alerts')} aria-expanded={alertsPanel.open} onclick={() => (alertsPanel.open = !alertsPanel.open)}>
		<Icon name="bell" size={18} />
		{#if unseenAlerts}<span class="alerts-count" class:bad={hasFailAlert}>{unseenAlerts > 9 ? '9+' : unseenAlerts}</span>{/if}
	</button>
{/snippet}

{#if session.s.safeMode}
	<div class="safe-banner" role="status" data-testid="safe-mode">
		<b>{t('frame.layout.safeTitle')}</b> {t('frame.layout.safeBody')}
	</div>
{/if}
{#if session.s.hostRefused}
	<div class="safe-banner" role="status" data-testid="host-refused">
		<Words key="frame.layout.hostRefused" vars={{ host: session.s.hostRefused }} />
	</div>
{/if}
{#if bare}
	{@render children()}
{:else if !ready}
	<div class="boot" aria-busy="true" aria-label={t('frame.layout.loading')}><BrandMark size={40} at="loading" /></div>
{:else if firstRunWelcome}
	<main id="main">{@render children()}</main>
{:else if session.s.setupOpen && path !== '/login'}
	<!-- On the way to the first-run setup: draw nothing, so no app page shows before it. -->
{:else if toOpening}
	<!-- On the way to the page this person opens on: Home never shows first. -->
{:else}
	<a class="skip" href="#main">{t('frame.layout.skip')}</a>
	<!-- Background behind every page: plain by default, or this Library's posters (Settings > Appearance). Settings home draws its own. -->
	{#if backdrop.value === 'posters' && path !== '/settings' && !minimalLook()}<PosterWall />{/if}
	<AppShell {collapsed} {overlay} {topbarState} onscrim={() => closeOverlay()}>
		{#snippet sidebar()}
			<Sidebar
				id="sidebar"
				sections={menu}
				accordion={inSettings}
				{collapsed}
				{overlay}
				currentHref={here}
				{link}
				{brandHref}
				markSrc={to(mark)}
				bind:toggle={sidebarToggle}
				ontoggle={toggleSidebar}
				onpick={() => void closeOverlay(false)}
				footer={account}
				{dotPanel}
			/>
		{/snippet}
		{#snippet topbar()}
			{#if !topHidden}<TopBar
				showToggle={collapsed}
				controls="sidebar"
				bind:toggle={topToggle}
				ontoggle={toggleSidebar}
				history={detail}
				{searchKey}
			/>{/if}
		{/snippet}
		{#snippet tabbar()}<TabBar items={tabs} />{/snippet}
		<main id="main" tabindex="-1" class:bleed={path === '/downloads' || (path.startsWith('/downloads/') && path !== '/downloads/history' && path !== '/downloads/groups') || /^\/add-ons\/[^/]+\/[^/]+$/.test(path)}>
			{#if offHere}
				<section class="part-off" role="status" data-testid="part-off"><h1>{t('frame.layout.partOff')}</h1><p>{t(offHere.includes(' and ') ? 'frame.layout.partsAreOff' : 'frame.layout.partIsOff', { parts: offHere })}</p><p class="muted">{t('frame.layout.partOffHint')}</p></section>
			{:else}{@render children()}{/if}
		</main>
	</AppShell>

	<Sheet bind:open={moreOpen} title={manager ? t('frame.nav.manage') : t('frame.layout.more')} size="sm">
		<!-- Only while open, so a closed sheet adds no second copy of every place to the page. -->
		{#if moreOpen}
		<nav class="more" aria-label={t('frame.layout.allPlaces')}>
			{#if tabReasons.length}<div class="more-sec"><DotList reasons={tabReasons} {link} card onpick={() => (moreOpen = false)} onalerts={() => (alertsPanel.open = true)} /></div>{/if}
			{#each sections as s (s.id)}
				<div class="more-sec">
					{#if s.label}<h3>{s.label}</h3>{/if}
					<ul>
						{#each s.items as item (item.href + item.label)}
							<li><SidebarItem href={link(item.href)} label={item.label} icon={item.icon} current={here === item.href} badge={item.badge} badgeLabel={item.badgeLabel} onclick={() => (moreOpen = false)} /></li>
						{/each}
					</ul>
				</div>
			{/each}
			<div class="more-sec">
				<ul><li><SidebarItem href="#alerts" label={t('frame.layout.alerts')} icon="bell" current={false} badge={unseenAlerts} badgeLabel={t('frame.layout.newWord')} onclick={(e) => { e.preventDefault(); moreOpen = false; alertsPanel.open = true; }} /></li></ul>
			</div>
			<div class="more-sec">
				<h3>{t('frame.layout.you')}</h3>
				<ul><li><SidebarItem href={to('/account')} label={t('frame.layout.accountName', { name: session.s.name })} icon="user" current={path === '/account'} onclick={() => (moreOpen = false)} /></li>{#if pageAllowed('/health')}<li><SidebarItem href={to('/health?tab=support')} label={t('frame.layout.support')} icon="heart" current={false} onclick={() => (moreOpen = false)} /></li>{/if}</ul>
				{#if sharedPages.some((p) => !p.pinned)}<h3>{t('frame.layout.pluginPages')}</h3><ul data-testid="shared-plugin-pages">{#each sharedPages.filter((p) => !p.pinned) as p (p.plugin + p.id)}<li><SidebarItem href={pageHref(p)} label={p.title} icon="grid" current={path === `/add-ons/${p.plugin}/${p.id}`} onclick={() => (moreOpen = false)} /></li>{/each}</ul>{/if}
				<div class="more-theme"><SegmentedControl label={t('frame.layout.appearance')} options={themeOptions} bind:value={themeChoice} onchange={(v) => setTheme(v)} /></div>
				<Button icon="user" full onclick={() => { moreOpen = false; void switchAccount(); }}>{t('frame.layout.switch')}</Button>
				<Button variant="destructive" icon="signout" full onclick={() => { moreOpen = false; void signOut(); }}>{t('frame.layout.signOut')}</Button>
			</div>
		</nav>
		{/if}
	</Sheet>
{/if}
<ReconnectPill show={reconnectPill} />
<ThemeParticles />
<ToastList />
{#if session.s.state === 'signed_in'}<LanguagePackNotice />{/if}
{#if session.s.state === 'signed_in'}<UpdateScreen />{/if}
<AskHost />
<Theater />

<style>
	.boot { min-height: 100dvh; display: grid; place-items: center; }
	.safe-banner { position: relative; z-index: 50; padding: var(--s-3) var(--s-4); background: var(--surface-2); color: var(--wait-text); border-bottom: 1px solid var(--line); font-size: var(--text-sm); overflow-wrap: anywhere; }
	.skip { position: fixed; left: 12px; top: -80px; z-index: 100; background: var(--accent-fill); color: var(--text-on-red); padding: 12px 16px; border-radius: var(--r-btn); }
	.skip:focus-visible { top: 12px; }
	main { min-width: 0; padding: var(--s-6) var(--gutter) var(--s-16); outline: none; view-transition-name: page; }
	/* Focus lands on main after a page change (for screen readers); it never draws a ring around the page. */
	main:focus, main:focus-visible { outline: none; box-shadow: none; }
	/* The Downloads app fills everything under the top bar, edge to edge. */
	main.bleed { padding: 0; }
	.part-off { max-width: 40rem; margin: var(--s-8) auto; padding: var(--s-6); border: 1px solid var(--line); border-radius: var(--r-card); }
	.part-off p { margin-top: var(--s-3); }
	/* The picture never shrinks or clips (mid-fold the row can be narrower than it); the name and the chevron shrink to nothing instead. */
	.who { display: flex; align-items: center; gap: 10px; width: 100%; min-width: 0; color: var(--text-muted); }
	.who > :global(*) { flex: none; }
	.who-chev { flex: 0 1 auto; min-width: 0; overflow: hidden; }
	.who-text { flex: 1 1 0; min-width: 0; display: flex; flex-direction: column; text-align: start; }
	.who-text, .who-chev { display: flex; transition: opacity var(--label-dur, var(--dur-fast)) var(--ease-out) var(--label-delay, 0ms); }
	.who.only .who-text, .who.only .who-chev { opacity: 0; }
	.who-name { color: var(--text); font: var(--t-subhead); font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.who-role { font: var(--t-footnote); color: var(--text-muted); }
	:global(.ui-sidebar .foot) { display: flex; align-items: center; gap: 4px; }
	:global(.ui-sidebar .foot .ui-pop) { display: flex; flex: 1; min-width: 0; }
	/* Collapsed menu: the bell sits under the picture. */
	/* The picture stays at the left edge (centred in the folded rail) and the bell glides under it (data-glide, Sidebar). */
	/* Folded: the bell sits under the picture. Keyed on the folded sidebar, not :has(.alerts-bell.only): that :has() made each fold
	   restyle the whole page twice (about 28ms each on Settings) as the bell and the picture changed class. */
	:global(.ui-sidebar.collapsed .foot) { flex-direction: column; align-items: stretch; }
	.alerts-bell.only { align-self: flex-start; margin-inline-start: calc((var(--sidebar-collapsed) - 20px - 34px) / 2); }
	.alerts-bell { position: relative; flex: none; width: 34px; height: 34px; display: grid; place-items: center; border-radius: var(--r-btn); color: var(--text-muted); }
	.alerts-bell:hover, .alerts-bell[aria-expanded='true'] { color: var(--text); background: var(--surface-2); }
	.alerts-bell:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	.alerts-count { position: absolute; top: -2px; inset-inline-end: -3px; display: grid; place-items: center; color: var(--bg); background: var(--text-muted); box-shadow: 0 0 0 2px var(--sidebar-solid, var(--bg)); min-width: var(--count-h); height: var(--count-h); padding: var(--count-pad); border-radius: var(--count-r); font: var(--count-font); font-variant-numeric: tabular-nums; pointer-events: none; }
	.alerts-count.bad { background: var(--fail, #d70015); }
	.more { display: flex; flex-direction: column; gap: 16px; }
	.more h3 { padding: 0 12px 4px; color: var(--text-muted); font: 600 12px/1.3 var(--font-ui); }
	.more ul { display: flex; flex-direction: column; gap: 2px; }
	.more :global(.ui-sbi.current) { background: var(--surface-3); }
	.more-theme { padding: 10px 4px 14px; }
	.more-theme :global(.ui-seg) { width: 100%; }
	@media (max-width: 767px) {
		main { padding: var(--s-4) var(--gutter) calc(var(--tabbar) + var(--s-8) + env(safe-area-inset-bottom)); }
		main.bleed { padding: 0; }
	}
</style>
