<script lang="ts">
	// One Settings home card's picture: this Library's posters, releases coming down, the people on this install, the apps it links to, a rack with a heartbeat. Where the install has no posters yet, the card draws the same idea in line art: one line weight, one red detail. Everything is sized from the art box itself (container units), and hover moves only the whole box (the card does that), never a piece inside it.
	import jellyfin from 'simple-icons/icons/jellyfin.svg?raw';
	import emby from 'simple-icons/icons/emby.svg?raw';
	import discord from 'simple-icons/icons/discord.svg?raw';
	import telegram from 'simple-icons/icons/telegram.svg?raw';
	import ntfy from 'simple-icons/icons/ntfy.svg?raw';
	import kodi from 'simple-icons/icons/kodi.svg?raw';
	import imdb from 'simple-icons/icons/imdb.svg?raw';
	import tmdb from 'simple-icons/icons/themoviedatabase.svg?raw';
	import simkl from 'simple-icons/icons/simkl.svg?raw';
	import musicbrainz from 'simple-icons/icons/musicbrainz.svg?raw';
	import wikidata from 'simple-icons/icons/wikidata.svg?raw';
	import anilist from 'simple-icons/icons/anilist.svg?raw';
	import youtube from 'simple-icons/icons/youtube.svg?raw';
	import applemusic from 'simple-icons/icons/applemusic.svg?raw';
	import authelia from 'simple-icons/icons/authelia.svg?raw';
	import authentik from 'simple-icons/icons/authentik.svg?raw';
	import keycloak from 'simple-icons/icons/keycloak.svg?raw';
	import tailscale from 'simple-icons/icons/tailscale.svg?raw';
	import openai from 'simple-icons/icons/openai.svg?raw';
	import claude from 'simple-icons/icons/claude.svg?raw';
	import ollama from 'simple-icons/icons/ollama.svg?raw';
	import gemini from 'simple-icons/icons/googlegemini.svg?raw';
	import { to } from '#lib/core/paths.ts';
	import { theme } from '#lib/accounts/index.ts';
	import { SvelteSet } from 'svelte/reactivity';

	let { group, posters = [] }: { group: string; posters?: string[] } = $props();
	// Drop any poster URL that 404s so Settings cards never show broken-image icons.
	const bad = new SvelteSet<string>();
	const goodPosters = $derived(posters.filter((s) => !bad.has(s)));

	// The loops run only while the card is on screen and the tab is in front (and never under reduced motion: the CSS holds the last frame).
	function playWhenSeen(node: HTMLElement) {
		let seen = false;
		const set = () => node.toggleAttribute('data-paused', !seen || document.hidden);
		const io = new IntersectionObserver(([e]) => {
			seen = e.isIntersecting;
			set();
		});
		io.observe(node);
		document.addEventListener('visibilitychange', set);
		set();
		return () => {
			io.disconnect();
			document.removeEventListener('visibilitychange', set);
		};
	}

	const d = (svg: string) => / d="([^"]+)"/.exec(svg)?.[1] ?? '';
	// Connected apps: every app HolyArrs really links to (downloaders, Source bridges, media servers, Alert apps, lists, data and subtitle sites, sign-in, AI apps, apps it imports from), as its own full-colour icon, on a tilted wall sliding slowly upward (the Library card's angle). A strict grid, one rotation for the whole wall and none per tile, so every logo stays straight and crisp. Apps with no official icon (rTorrent, aria2, Lingarr, most subtitle sites) are left off so no tile is blank; Overseerr, Jellyseerr and Seerr share one logo, so one tile. `bleed` logos bring their own square and fill the tile. The order mixes kinds so neighbours differ.
	type AppLogo = { k: string; img?: string; path?: string; fill?: string; grad?: [string, string]; bg?: string; line?: string; bleed?: boolean };
	const APP_LOGOS: AppLogo[] = [
		{ k: 'plex', img: '/apps/plex.svg', bg: '#1f1f1f' },
		{ k: 'qbittorrent', img: '/clients/qbittorrent.svg' },
		{ k: 'discord', path: d(discord), fill: '#fff', bg: '#5865F2' },
		{ k: 'trakt', img: '/apps/trakt.svg', bleed: true },
		{ k: 'sonarr', img: '/apps/sonarr.svg' },
		{ k: 'opensubtitles', img: '/apps/opensubtitles.png' },
		{ k: 'tailscale', path: d(tailscale), fill: '#fff', bg: '#242424' },
		{ k: 'jellyfin', path: d(jellyfin), grad: ['#AA5CC3', '#00A4DC'] },
		{ k: 'sabnzbd', img: '/clients/sabnzbd.svg' },
		{ k: 'telegram', path: d(telegram), fill: '#26A5E4' },
		{ k: 'imdb', path: d(imdb), fill: '#000', bg: '#F5C518' },
		{ k: 'claude', path: d(claude), fill: '#D97757' },
		{ k: 'radarr', img: '/apps/radarr.svg' },
		{ k: 'musicbrainz', path: d(musicbrainz), fill: '#BA478F' },
		{ k: 'authelia', path: d(authelia), fill: '#fff', bg: '#113155' },
		{ k: 'emby', path: d(emby), fill: '#fff', bg: '#52B54B' },
		{ k: 'transmission', img: '/clients/transmission.svg' },
		{ k: 'ntfy', path: d(ntfy), fill: '#317F6F' },
		{ k: 'tmdb', path: d(tmdb), grad: ['#90CEA1', '#01B4E4'], bg: '#0D253F' },
		{ k: 'prowlarr', img: '/apps/prowlarr.svg' },
		{ k: 'subdl', img: '/apps/subdl.png', bleed: true },
		{ k: 'openai', path: d(openai), fill: '#fff', bg: '#0d0d0d' },
		{ k: 'lidarr', img: '/apps/lidarr.svg' },
		{ k: 'kodi', path: d(kodi), fill: '#17B2E7' },
		{ k: 'deluge', img: '/clients/deluge.svg' },
		{ k: 'gotify', img: '/apps/gotify.svg' },
		{ k: 'simkl', path: d(simkl), fill: '#fff', bg: '#000' },
		{ k: 'tvdb', img: '/apps/tvdb.svg', bg: '#1f1f1f' },
		{ k: 'authentik', path: d(authentik), fill: '#FD4B2D' },
		{ k: 'seerr', img: '/apps/seerr.svg' },
		{ k: 'gemini', path: d(gemini), fill: '#8E75B2' },
		{ k: 'navidrome', img: '/apps/navidrome.png' },
		{ k: 'nzbget', img: '/clients/nzbget.svg' },
		{ k: 'pushover', img: '/apps/pushover.svg' },
		{ k: 'mdblist', img: '/apps/mdblist.png', bleed: true },
		{ k: 'youtube', path: d(youtube), fill: '#FF0000' },
		{ k: 'bazarr', img: '/apps/bazarr.png' },
		{ k: 'ollama', path: d(ollama), fill: '#000', bg: '#fff' },
		{ k: 'jackett', img: '/apps/jackett.png', bg: '#fff' },
		{ k: 'tvmaze', img: '/apps/tvmaze.png' },
		{ k: 'email', line: 'M4 6h16v12H4zM4.5 6.5 12 13l7.5-6.5' },
		{ k: 'applemusic', path: d(applemusic), fill: '#fff', bg: '#FA243C' },
		{ k: 'keycloak', path: d(keycloak), fill: '#fff', bg: '#4D4D4D' },
		{ k: 'fanart', img: '/apps/fanart.png' },
		{ k: 'lmstudio', img: '/apps/lmstudio.png', bleed: true },
		{ k: 'wikidata', path: d(wikidata), fill: '#006699', bg: '#fff' },
		{ k: 'webhook', line: 'M9 15.5a3.5 3.5 0 1 1-3-5.9M12 8.5a3.5 3.5 0 1 1 5.6 2.8M15 15.5h-6l3-6.5M18 15.5a3.5 3.5 0 1 1-3 3.4' },
		{ k: 'deezer', img: '/apps/deezer.png' },
		{ k: 'anilist', path: d(anilist), fill: '#02A9FF', bg: '#152232' },
		{ k: 'cursor', img: '/apps/cursor.svg', bleed: true }
	];
	// Rows of six, read left to right. LOOP rows hold the apps a whole number of times (50 apps: 25 rows hold them three times), so sliding LOOP rows has no seam; the wall runs 14 rows past it to fill the box. A logo comes round again only after every other app, 8 rows (about 450px) on, so no two copies are on screen together.
	const gcd = (a: number, b: number): number => (b ? gcd(b, a % b) : a);
	const LOOP = APP_LOGOS.length / gcd(APP_LOGOS.length, 6);
	const WALL = Array.from({ length: (LOOP + 14) * 6 }, (_, i) => APP_LOGOS[i % APP_LOGOS.length]);
	const src = (l: AppLogo) => to(l.k === 'radarr' && theme.value === 'light' ? '/apps/radarr-light.svg' : (l.img ?? ''));
	// Users: anonymous people in soft colours. You in the middle, six close round you, six smaller in an outer tier between them. Each has a status (0 online, 1 away, 2 busy, 3 offline) for each of four 6s turns; a few change at each turn.
	const TONE = ['#8fa3b0,#5b6f7c', '#a99bbd,#6f6287', '#c2a585,#8a6d4f', '#8aa6c2,#557089', '#9db394,#62795a', '#c49aa3,#8a5f69', '#a3b8b5,#64807c', '#b8ad8c,#7d7356'];
	const DOTS = ['on', 'aw', 'bz', 'of'];
	const TIERS: [number, number, number, number[][]][] = [
		[72, 42, 0, [[0, 0, 1, 1], [0, 2, 2, 0], [3, 3, 0, 0], [0, 0, 0, 3], [1, 0, 0, 0], [0, 0, 3, 3]]],
		[124, 28, 30, [[3, 3, 3, 0], [0, 1, 1, 1], [0, 0, 2, 2], [3, 0, 0, 0], [0, 0, 0, 1], [2, 2, 0, 0]]]
	];
	// One layer per status a person shows; the layer is on in the turns of its bit mask (keyframes ua-<mask> below).
	const layers = (seq: number[]) => [...new Set(seq)].map((l) => ({ c: DOTS[l], m: seq.reduce((m, x, p) => (x === l ? m | (1 << p) : m), 0), on: seq[0] === l }));
	const CROWD = [
		...TIERS.flatMap(([r, s, off, seqs], t) =>
			seqs.map((seq, k) => {
				const a = ((-90 + off + 60 * k) * Math.PI) / 180;
				return { x: +(r * Math.cos(a)).toFixed(1), y: +(r * Math.sin(a)).toFixed(1), s, tone: TONE[(t * 6 + k + 1) % 8], seq, me: false };
			})
		),
		{ x: 0, y: 0, s: 74, tone: TONE[0], seq: [0, 0, 0, 0], me: true }
	].map((p) => ({ ...p, l: layers(p.seq), d: layers(p.seq).find((v) => v.c === 'of') }));

	// Library: a tilted poster wall (twelve slots, repeated when the Library is small).
	const shelfP = $derived(goodPosters.length >= 3 ? Array.from({ length: 12 }, (_, i) => goodPosters[i % goodPosters.length]) : []);
	const rel = $derived(goodPosters.length >= 3 ? [goodPosters[(goodPosters.length > 7 ? 7 : 2) % goodPosters.length], goodPosters[(goodPosters.length > 3 ? 3 : 1) % goodPosters.length], goodPosters[(goodPosters.length > 4 ? 4 : 0) % goodPosters.length]] : []);
	// Quality: a wall of quality labels gliding in rows; one at a time lights up with a check.
	const QROWS = [
		['4K', 'HDR', '1080p', 'DV', '720p'],
		['Atmos', 'x265', '2160p', 'DTS-HD', 'AV1'],
		['480p', 'HDR10+', 'Remux', '5.1', 'WEB-DL'],
		['TrueHD', '10-bit', 'BluRay', '7.1', 'H.264'],
		['DTS:X', 'WEBRip', 'HDR10', 'x264', 'Dolby'],
		['DD+', 'HEVC', 'IMAX', 'SDR', 'Opus']
	];
	// The order the labels light in (0-29), scattered across the wall.
	const QLIT = [
		[0, 7, 14, 3, 18],
		[11, 1, 16, 9, 5],
		[17, 12, 4, 19, 8],
		[6, 15, 10, 2, 13],
		[22, 20, 24, 21, 23],
		[27, 25, 29, 26, 28]
	];
	// Alerts: five anonymous alert cards with real app logos; the newest drops in at the top and pushes the rest down.
	const ALERTS = [
		{ k: 'discord', color: '#5865F2', path: d(discord) },
		{ k: 'telegram', color: '#26A5E4', path: d(telegram) },
		{ k: 'ntfy', color: '#317F6F', path: d(ntfy) },
		{ k: 'email', color: '', path: '' },
		{ k: 'pushover', color: '#249df1', path: '' }
	];

	// Line art pieces.
	const poster = (x: number, y: number, w: number, h: number, ac = false) =>
		`<g><rect class="o${ac ? ' ac' : ''}" x="${x}" y="${y}" width="${w}" height="${h}" rx="4"/><path class="${ac ? 'ac' : ''}" d="M${x + 8} ${y + h - 14} l${w * 0.28} -${h * 0.26} l${w * 0.2} ${h * 0.16} l${w * 0.14} -${h * 0.1} l${w * 0.24} ${h * 0.2}"/><circle class="${ac ? 'ac' : ''}" cx="${x + w * 0.7}" cy="${y + h * 0.28}" r="${Math.max(5, w * 0.08)}"/></g>`;
	const shelf = (y: number) => `<path d="M-40 ${y}H360"/>`;
	const libLine = shelf(196) + poster(6, 74, 78, 122) + poster(96, 52, 86, 144) + poster(194, 20, 94, 176, true) + `<g transform="rotate(10 300 196)">${poster(292, 66, 80, 130)}</g>`;
	const libTall = libLine + `<g transform="translate(0 -200)">${shelf(196) + poster(20, 56, 90, 140) + poster(122, 86, 74, 110) + `<g transform="rotate(-8 230 196)">${poster(208, 40, 96, 156)}</g>`}</g>`;
	const rc = (x: number, y: number, w: number, h: number, p: number, ac = false) => {
		const pw = ((h - 14) * 2) / 3;
		return `<rect class="o" x="${x}" y="${y}" width="${w}" height="${h}" rx="8"/><rect class="o" x="${x + 8}" y="${y + 7}" width="${pw}" height="${h - 14}" rx="3"/><path d="M${x + pw + 22} ${y + 16}h${w * 0.42}"/><path class="fa" d="M${x + pw + 22} ${y + 28}h${w * 0.26}"/><path class="fa" d="M${x + pw + 22} ${y + h - 14}h${w - pw - 36}"/><path class="${ac ? 'ac run' : ''}" d="M${x + pw + 22} ${y + h - 14}h${(w - pw - 36) * p}"/>`;
	};
	const dlLine = rc(64, 8, 280, 54, 1) + rc(40, 70, 290, 58, 0.7) + rc(16, 136, 304, 64, 0.42, true) + `<path class="ac" d="M28 18v34m-10-10 10 10 10-10"/>`;
</script>

<span class="sx-art" data-g={group} aria-hidden="true" {@attach playWhenSeen}>
	{#if group === 'library'}
		{#if shelfP.length}
			<span class="shelf">{#each shelfP as src, i (`${i}:${src}`)}<img {src} alt="" decoding="async" onerror={() => bad.add(src)} />{/each}</span>
		{:else}
			<svg class="la w" viewBox="0 0 320 200" preserveAspectRatio="xMidYMax slice">{@html libLine}</svg>
			<svg class="la t" viewBox="40 -150 240 350" preserveAspectRatio="xMidYMax slice">{@html libTall}</svg>
		{/if}
	{:else if group === 'downloads'}
		{#if rel.length}
			<span class="rel">
				{#each rel as src, i (`${i}:${src}`)}
					<span class="r" style="--p: {['100%', '72%', '38%'][i]}"><img {src} alt="" decoding="async" onerror={() => bad.add(src)} /><span class="ln"><i></i><i></i></span><span class="pg"><b></b></span></span>
				{/each}
			</span>
		{:else}
			<svg class="la" viewBox="0 0 320 200" preserveAspectRatio="xMidYMax slice">{@html dlLine}</svg>
		{/if}
	{:else if group === 'users'}
		<span class="ppl">
			<span class="grp">
				{#each CROWD as p, i (i)}
					<span class="pa" class:me={p.me} class:ri={!p.me} style="--s: {p.s}; --x: {p.x}; --y: {p.y}; background: linear-gradient(160deg, {p.tone})">
						<svg class="sil" viewBox="0 0 40 40"><circle cx="20" cy="15.5" r="7" /><path d="M5 40c0-9 6.7-14.5 15-14.5S35 31 35 40z" /></svg>
						{#if p.d}<i class="dim" style="opacity: {p.d.on ? 1 : 0}; animation-name: ua-{p.d.m}"></i>{/if}
						{#each p.l as v (v.c)}<i class="sd {v.c}" style="opacity: {v.on ? 1 : 0}{p.l.length > 1 ? `; animation-name: ua-${v.m}` : ''}"></i>{/each}
					</span>
				{/each}
			</span>
		</span>
	{:else if group === 'quality'}
		<span class="qual">
			{#each QROWS as row, r (r)}
				<span class="qr" style="--r: {r}">
					{#each [0, 1] as copy (copy)}
						{#each row as b, i (b)}
							<span class="bd" style="--n: {QLIT[r][i]}"><span class="tx" data-t={b}></span>{#if copy === 0}<span class="on"><span class="tx" data-t={b}></span><svg viewBox="0 0 24 24"><path d="M5 12.5l4.5 4.5L19 7.5" /></svg></span>{/if}</span>
						{/each}
					{/each}
				</span>
			{/each}
		</span>
	{:else if group === 'notifications'}
		<span class="ntf">
			{#each ALERTS as a, i (a.k)}
				<span class="sk" style="--k: {i}">
					<span class="lg">{#if a.path}<svg viewBox="0 0 24 24"><path fill={a.color} d={a.path} /></svg>{:else if a.color}<b style="background: {a.color}">P</b>{:else}<svg class="st" viewBox="0 0 24 24"><path d="M4 6h16v12H4zM4.5 6.5 12 13l7.5-6.5" /></svg>{/if}</span>
					<span class="ln"><i></i><i></i></span>
					<span class="nd"></span>
				</span>
			{/each}
		</span>
	{:else if group === 'connections'}
		<span class="apps">
			<svg class="defs"><defs>{#each APP_LOGOS.filter((l) => l.grad) as l (l.k)}<linearGradient id="ga-{l.k}" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color={l.grad?.[0]} /><stop offset="1" stop-color={l.grad?.[1]} /></linearGradient>{/each}</defs></svg>
			<span class="wal"><span class="wl" style="--loop: {LOOP * -56}px; animation-duration: {(LOOP * 60) / 13}s">
				{#each WALL as l, i (i)}
					<span class="t" class:full={l.bg} class:bleed={l.bleed} style="left: {30 + (i % 6) * 56}px; top: {30 + Math.floor(i / 6) * 56}px;{l.bg ? ` background: ${l.bg}` : ''}">
						{#if l.img}<img src={src(l)} alt="" decoding="async" />{:else if l.path}<svg viewBox="0 0 24 24"><path fill={l.grad ? `url(#ga-${l.k})` : l.fill} d={l.path} /></svg>{:else if l.line}<svg class="st" viewBox="0 0 24 24"><path d={l.line} /></svg>{/if}
					</span>
				{/each}
			</span></span>
		</span>
	{:else if group === 'system'}
		<span class="srv">
			<svg class="pulse" viewBox="0 0 400 60" preserveAspectRatio="none"><path class="base" d="M0 34H40l6-14 7 26 6-20 5 8H160l6-14 7 26 6-20 5 8H290l6-14 7 26 6-20 5 8H400" /><path d="M0 34H40l6-14 7 26 6-20 5 8H160l6-14 7 26 6-20 5 8H290l6-14 7 26 6-20 5 8H400" /></svg>
			{#each [0, 1, 2] as k (k)}<span class="u" style="--k: {k}"><span class="led"></span><span class="bay"></span><span class="vent"></span><span class="bay"></span></span>{/each}
		</span>
	{/if}
</span>

<style>
	/* The art box: everything under the words, edge to edge, sized per card. */
	.sx-art {
		--art-top: 88px;
		--tile: color-mix(in srgb, var(--surface-1) 92%, transparent);
		--tile-line: var(--line);
		--art-shadow: rgb(0 0 0 / 0.22);
		--ln: var(--text-muted);
		--occl: var(--surface-1);
		position: absolute; left: 0; right: 0; bottom: 0; top: var(--art-top);
		display: block; overflow: hidden; pointer-events: none; container-type: size;
		/* Hover lifts the whole box (the card sets the scale), never its pieces. */
		transform-origin: 50% 100%;
	}
	.sx-art[data-g='library'] { --art-top: 104px; }
	@media (max-width: 767px) {
		.sx-art { --art-top: 66px; }
		.sx-art[data-g='library'] { --art-top: 70px; }
	}
	.sx-art > :global(*) { position: absolute; inset: 0; }
	.sx-art img { display: block; }
	svg { display: block; width: 100%; height: 100%; }

	/* Library: a poster wall turned a little, running past every edge. */
	.shelf img { position: absolute; display: block; aspect-ratio: 2 / 3; object-fit: cover; border-radius: var(--r-btn); box-shadow: 0 10px 28px var(--art-shadow); outline: 1px solid var(--tile-line); outline-offset: -1px; background: var(--surface-2); }

	.shelf { inset: -30cqh -30cqw; display: grid; grid-template-columns: repeat(4, 1fr); gap: 2.4cqw; align-content: center; transform: rotate(-12deg); }
	.shelf img { position: static; width: 100%; }
	.shelf img:nth-child(odd) { transform: translateY(18%); }
	@container (orientation: landscape) { .shelf { grid-template-columns: repeat(6, 1fr); } }

	/* Downloads: three releases coming down, filling the box. */
	.rel .r { position: absolute; overflow: hidden; background: var(--tile); border: 1px solid var(--tile-line); box-shadow: 0 1cqh 4cqh var(--art-shadow); border-radius: var(--r-card); }
	.rel img { display: block; aspect-ratio: 2 / 3; object-fit: cover; background: var(--surface-2); }
	.rel .ln { display: flex; flex-direction: column; gap: 2.6cqh; min-width: 0; }
	.rel .ln i { display: block; height: max(5px, 2.6cqh); border-radius: 2cqh; background: var(--line-strong, var(--line)); }
	.rel .ln i:nth-child(2) { width: 60%; background: var(--line); }
	.rel .pg { position: relative; display: block; height: max(5px, 2.2cqh); border-radius: 2cqh; background: var(--line); overflow: hidden; }
	.rel .pg b { position: absolute; inset: 0 auto 0 0; width: var(--p); background: var(--text-muted); border-radius: inherit; overflow: hidden; }
	.rel .r:nth-child(3) .pg b { background: var(--accent); }
	.rel .r:nth-child(3) .pg b::after { content: ''; position: absolute; inset: 0; background: linear-gradient(90deg, transparent, rgb(255 255 255 / 0.55), transparent); transform: translateX(-100%); animation: sweep 2.4s var(--ease-glide) infinite; }

	.rel .r { left: calc((2 - var(--k)) * 4cqw + 5cqw); right: 5cqw; height: calc((100cqh - 5cqh - 16px) / 3); top: calc(var(--k) * ((100cqh - 5cqh - 16px) / 3 + 8px)); display: grid; grid-template-columns: auto 1fr; grid-template-rows: 1fr auto; column-gap: 4cqw; padding-right: 4cqw; }
	.rel img { height: 100%; grid-row: span 2; }
	.rel .ln { align-self: end; padding-bottom: 1.6cqh; }
	.rel .pg { margin-bottom: 18%; }
	.rel .r:nth-child(1) { --k: 0; }
	.rel .r:nth-child(2) { --k: 1; }
	.rel .r:nth-child(3) { --k: 2; }
	.rel .r:nth-child(1) { opacity: 0.7; }
	.rel .r:nth-child(2) { opacity: 0.88; }

	.rel .r:nth-child(3)::after { content: none; }

	@keyframes sweep { to { transform: translateX(100%); } }

	/* Connected apps: a strict grid of app tiles (44px, 12px gaps) on a wall turned like the Library's, sliding up 13 rows a minute and looping every LOOP rows (set on the layer). Only the wall layer moves (one composited layer); tiles are never turned on their own. The clip keeps 18px clear under two lines of words (they run 28px into the box). */
	.apps { clip-path: inset(0); }
	.apps .defs { position: absolute; width: 0; height: 0; }
	.apps .wal { position: absolute; inset: -60px -40px; transform: rotate(-12deg); }
	.apps .wl { position: absolute; inset: 0; animation: a-wall 60s linear infinite; will-change: transform; backface-visibility: hidden; }
	.apps .t { position: absolute; box-sizing: border-box; display: grid; place-items: center; width: 44px; height: 44px; border-radius: 27%; background: var(--tile); border: 1px solid var(--tile-line); box-shadow: 0 1px 2px rgb(0 0 0 / 0.08), 0 10px 22px -12px rgb(0 0 0 / 0.45); color: var(--text); backface-visibility: hidden; }
	.apps .t.full { border-color: rgb(255 255 255 / 0.1); }
	.apps .t img { width: 64%; height: 64%; object-fit: contain; }
	.apps .t.bleed { overflow: hidden; border-color: rgb(255 255 255 / 0.1); }
	.apps .t.bleed img { width: 100%; height: 100%; }
	.apps .t svg { width: 60%; height: 60%; }
	.apps .t svg.st { fill: none; stroke: currentColor; stroke-width: 1.8; stroke-linecap: round; stroke-linejoin: round; }
	@keyframes a-wall { from { transform: translate3d(0, 0, 0); } to { transform: translate3d(0, var(--loop), 0); } }

	/* Server: a rack with a heartbeat at 72 a minute (three beats per 2.5 s sweep). */
	.srv .u { position: absolute; left: 8cqw; right: 8cqw; height: 18cqh; top: calc(var(--k) * 23cqh + 30cqh); background: linear-gradient(180deg, var(--tile), color-mix(in srgb, var(--tile) 80%, var(--text) 8%)); border: 1px solid var(--tile-line); border-radius: 3cqh; box-shadow: 0 1cqh 4cqh var(--art-shadow); display: flex; align-items: center; gap: 3cqw; padding: 0 4cqw; }
	.srv .vent { flex: 1; height: 44%; background: repeating-linear-gradient(90deg, var(--line-strong, var(--line)) 0 2px, transparent 2px 7px); border-radius: calc(2px * var(--radius-scale, 1)); opacity: 0.8; }
	.srv .bay { width: 14cqw; height: 44%; border-radius: 1.5cqh; background: var(--line); border: 1px solid var(--tile-line); }
	.srv .led { width: max(5px, 2.4cqh); aspect-ratio: 1; border-radius: 50%; background: var(--text-muted); }
	.srv .u:first-of-type .led { background: var(--accent); box-shadow: 0 0 2.5cqh var(--accent); }
	.srv .pulse { inset: 0 0 auto 0; height: 24cqh; }
	.srv .pulse path { fill: none; stroke: var(--accent); stroke-width: 2; vector-effect: non-scaling-stroke; stroke-linecap: round; stroke-linejoin: round; stroke-dasharray: 60 340; animation: pulse 2.5s linear infinite; }
	.srv .pulse .base { stroke: var(--line-strong, var(--line)); stroke-dasharray: none; animation: none; stroke-width: 1.2; }
	@keyframes pulse { from { stroke-dashoffset: 400; } to { stroke-dashoffset: 0; } }

	/* People: you in the middle, six close round you, six smaller between them further out. One unit (--u) is a pixel of the 332x304 design, scaled to fill the box with 18px clear under the words. The group breathes and tilts as one while each person turns back so they stay upright; statuses crossfade every 6s. */
	.ppl { --u: min(calc((100cqh - 30px) / 262), calc((100cqw - 12px) / 292)); --cy: calc(50% + 9px); clip-path: inset(10px -40px -60px -40px); }
	.ppl .grp { position: absolute; inset: 0; transform-origin: 50% var(--cy); animation: u-breathe 7s var(--ease-in-out) infinite; }
	.ppl .pa { position: absolute; box-sizing: border-box; width: calc(var(--s) * var(--u)); height: calc(var(--s) * var(--u)); left: calc(50% + (var(--x) - var(--s) / 2) * var(--u)); top: calc(var(--cy) + (var(--y) - var(--s) / 2) * var(--u)); border-radius: 50%; border: 2.5px solid var(--surface-1); box-shadow: 0 1px 2px rgb(0 0 0 / 0.12), 0 10px 22px -12px rgb(0 0 0 / 0.5); }
	.ppl .ri { animation: u-upright 7s var(--ease-in-out) infinite; }
	.ppl .me { z-index: 3; box-shadow: 0 0 0 2px color-mix(in srgb, var(--text) 35%, transparent), 0 14px 30px -14px rgb(0 0 0 / 0.55); }
	.ppl .sil { position: absolute; inset: 0; border-radius: 50%; fill: rgb(255 255 255 / 0.5); }
	.ppl .dim { position: absolute; inset: -1px; border-radius: 50%; background: color-mix(in srgb, var(--surface-1) 55%, transparent); animation: 24s linear infinite; }
	.ppl .sd { position: absolute; right: 0; bottom: 0; width: 26%; height: 26%; min-width: max(6px, calc(9 * var(--u))); min-height: max(6px, calc(9 * var(--u))); border-radius: 50%; border: max(1.5px, calc(2 * var(--u))) solid var(--surface-1); box-sizing: content-box; animation: 24s linear infinite; }
	.ppl .sd.on { background: #22a55a; }
	.ppl .sd.aw { background: radial-gradient(circle at 28% 28%, var(--surface-1) 0 42%, transparent 44%), #e0a526; }
	.ppl .sd.bz { background: #e0453a; }
	.ppl .sd.bz::after { content: ''; position: absolute; left: 22%; right: 22%; top: 50%; height: 2px; margin-top: -1px; border-radius: 1px; background: #fff; }
	.ppl .sd.of { background: var(--surface-1); box-shadow: inset 0 0 0 2.2px #8b9097; }
	@keyframes u-breathe { 0%, 100% { transform: scale(1) rotate(-2deg); } 50% { transform: scale(1.045) rotate(2deg); } }
	@keyframes u-upright { 0%, 100% { transform: rotate(2deg); } 50% { transform: rotate(-2deg); } }
	/* Status turns: a layer with mask m is on in turn p when bit p is set (4 turns of 6s, 0.72s crossfades). */
	@keyframes -global-ua-1 { 0%, 23.5% { opacity: 1; } 26.5%, 48.5% { opacity: 0; } 51.5%, 73.5% { opacity: 0; } 76.5%, 97% { opacity: 0; } 100% { opacity: 1; } }
	@keyframes -global-ua-3 { 0%, 23.5% { opacity: 1; } 26.5%, 48.5% { opacity: 1; } 51.5%, 73.5% { opacity: 0; } 76.5%, 97% { opacity: 0; } 100% { opacity: 1; } }
	@keyframes -global-ua-6 { 0%, 23.5% { opacity: 0; } 26.5%, 48.5% { opacity: 1; } 51.5%, 73.5% { opacity: 1; } 76.5%, 97% { opacity: 0; } 100% { opacity: 0; } }
	@keyframes -global-ua-7 { 0%, 23.5% { opacity: 1; } 26.5%, 48.5% { opacity: 1; } 51.5%, 73.5% { opacity: 1; } 76.5%, 97% { opacity: 0; } 100% { opacity: 1; } }
	@keyframes -global-ua-8 { 0%, 23.5% { opacity: 0; } 26.5%, 48.5% { opacity: 0; } 51.5%, 73.5% { opacity: 0; } 76.5%, 97% { opacity: 1; } 100% { opacity: 0; } }
	@keyframes -global-ua-9 { 0%, 23.5% { opacity: 1; } 26.5%, 48.5% { opacity: 0; } 51.5%, 73.5% { opacity: 0; } 76.5%, 97% { opacity: 1; } 100% { opacity: 1; } }
	@keyframes -global-ua-12 { 0%, 23.5% { opacity: 0; } 26.5%, 48.5% { opacity: 0; } 51.5%, 73.5% { opacity: 1; } 76.5%, 97% { opacity: 1; } 100% { opacity: 0; } }
	@keyframes -global-ua-14 { 0%, 23.5% { opacity: 0; } 26.5%, 48.5% { opacity: 1; } 51.5%, 73.5% { opacity: 1; } 76.5%, 97% { opacity: 1; } 100% { opacity: 0; } }
	/* Quality: a wall of labels in four rows that glide past each other (alternate directions, two copies per row so the loop has no seam); one label at a time lights red with a check. */
	.qual { --h: calc((100cqh - 4cqh - 18px - 35px) / 6); display: flex; flex-direction: column; justify-content: center; gap: 7px; padding: 18px 0 4cqh; }
	.qr { position: relative; display: flex; gap: 7px; width: max-content; height: var(--h); animation: q-glide calc(38s + var(--r) * 6s) linear infinite; will-change: transform; }
	.qr:nth-child(even) { animation-direction: reverse; }
	.bd { position: relative; flex: none; display: block; height: 100%; padding: 0 calc(var(--h) * 0.42); border-radius: calc(var(--h) * 0.18); background: var(--tile); border: 1px solid color-mix(in srgb, var(--text) 18%, transparent); box-shadow: 0 1px 2px var(--art-shadow); backface-visibility: hidden; }
	.qual .tx { display: grid; place-items: center; height: 100%; color: var(--text); font: 700 calc(var(--h) * 0.36) / 1 var(--font-display, var(--font-ui)); letter-spacing: 0; white-space: nowrap; -webkit-font-smoothing: antialiased; }
	/* The labels are drawn, not text: the card is a picture, so checkers and readers skip them. */
	.qual .tx::before { content: attr(data-t); }
	.qual .on { position: absolute; inset: -1px; display: flex; align-items: center; justify-content: center; gap: calc(var(--h) * 0.14); padding-left: calc(var(--h) * 0.1); border-radius: inherit; border: 1.5px solid color-mix(in srgb, var(--text) 35%, transparent); background: color-mix(in srgb, var(--text) 10%, transparent); opacity: 0; animation: q-on 30s linear calc(var(--n) * 1s - 30s) infinite; }
	.qual .on .tx { color: var(--text); height: auto; }
	.qual .on svg { flex: none; width: calc(var(--h) * 0.38); height: calc(var(--h) * 0.38); fill: none; stroke: var(--text); stroke-width: 3; stroke-linecap: round; stroke-linejoin: round; }
	@keyframes q-glide { from { transform: translateX(0); } to { transform: translateX(calc(-50% - 3.5px)); } }
	@keyframes q-on { 0% { opacity: 0; } 1%, 3.3% { opacity: 1; } 4.7%, 100% { opacity: 0; } }

	/* Notifications: anonymous alert cards with real app logos. A new one drops in at the top every 2.5s and pushes the older ones down; the newest carries the red dot. Slots sit 18px under the words; the clip keeps the drop-in from showing over them. */
	.ntf { clip-path: inset(10px -40px -60px -40px); }
	.ntf .sk { position: absolute; left: 16px; right: 16px; top: 18px; height: 62px; display: flex; align-items: center; gap: 12px; padding: 0 14px 0 12px; border-radius: 14px; background: var(--tile); border: 1px solid var(--tile-line); box-shadow: 0 1px 2px rgb(0 0 0 / 0.06), 0 12px 26px -16px rgb(0 0 0 / 0.42); transform-origin: 50% 0; animation: n-deck 12.5s calc(var(--k) * -2.5s - 1.5s) infinite; }
	:global([data-theme='dark']) .ntf .sk { box-shadow: 0 1px 2px rgb(0 0 0 / 0.5), 0 12px 26px -14px rgb(0 0 0 / 0.95); }
	.ntf .lg { flex: none; display: grid; place-items: center; width: 38px; height: 38px; border-radius: 27%; background: var(--tile); border: 1px solid var(--tile-line); box-shadow: 0 1px 1px rgb(0 0 0 / 0.05), 0 4px 10px -6px rgb(0 0 0 / 0.22); color: var(--text); }
	.ntf .lg svg { width: 60%; height: 60%; }
	.ntf .lg svg.st { fill: none; stroke: currentColor; stroke-width: 1.8; stroke-linecap: round; stroke-linejoin: round; }
	.ntf .lg b { display: grid; place-items: center; width: 64%; height: 64%; border-radius: 28%; color: #fff; font: 700 11.4px / 1 var(--font-ui); letter-spacing: -0.02em; }
	.ntf .ln { flex: 1; display: grid; gap: 8px; min-width: 0; }
	.ntf .ln i { display: block; height: 7px; border-radius: 4px; background: var(--line-strong, var(--line)); }
	.ntf .ln i + i { width: 58%; background: var(--line); }
	.ntf .nd { flex: none; width: 8px; height: 8px; border-radius: 50%; background: var(--accent); box-shadow: 0 0 0 3px var(--accent-soft, color-mix(in srgb, var(--accent) 20%, transparent)); opacity: 0; animation: n-dot 12.5s var(--ease-out) calc(var(--k) * -2.5s - 1.5s) infinite; }
	/* Five slots of 20% each: drop in (spring), sit, glide one row down; the fifth fades out under the fourth row. */
	@keyframes n-deck {
		0% { transform: translateY(-34px) scale(0.96); opacity: 0; z-index: 6; animation-timing-function: var(--ease-spring); }
		4.4%, 20% { transform: translateY(0); opacity: 1; z-index: 5; animation-timing-function: var(--ease-in-out); }
		24.4%, 40% { transform: translateY(70px); opacity: 0.92; z-index: 4; animation-timing-function: var(--ease-in-out); }
		44.4%, 60% { transform: translateY(140px); opacity: 0.78; z-index: 3; animation-timing-function: var(--ease-in-out); }
		64.4%, 80% { transform: translateY(210px); opacity: 0.5; z-index: 2; animation-timing-function: var(--ease-out); }
		84.4%, 100% { transform: translateY(250px) scale(0.97); opacity: 0; z-index: 0; }
	}
	@keyframes n-dot { 0%, 3% { opacity: 0; transform: scale(0.4); } 6% { opacity: 1; transform: scale(1.25); } 8%, 19% { opacity: 1; transform: none; } 23%, 100% { opacity: 0; transform: scale(0.6); } }

	/* Off screen or in a background tab: every loop in the card holds still. */
	:global(.sx-art[data-paused] *), :global(.sx-art[data-paused] *::before), :global(.sx-art[data-paused] *::after) { animation-play-state: paused !important; }

	/* Line art fallback: one weight, one red. */
	.la { fill: none; stroke: var(--ln); stroke-width: 1.6; stroke-linecap: round; stroke-linejoin: round; }
	.la :global(*) { vector-effect: non-scaling-stroke; }
	.la :global(.o) { fill: var(--occl); }
	.la :global(.ac) { stroke: var(--accent); }
	.la :global(.fa) { stroke: var(--line-strong, var(--line)); }
	.la :global(.dash) { stroke-dasharray: 3 5; }
	.la :global(.run) { stroke-dasharray: 46 300; animation: pulse 4s linear infinite; }
	.la.t { display: none; }
	@container (orientation: portrait) { .la.w { display: none; } .la.t { display: block; } }

	@media (prefers-reduced-motion: reduce) {
		.rel .r:nth-child(3) .pg b::after, .srv .pulse path, .la :global(.run), .ppl .grp, .ppl .ri, .ppl .dim, .ppl .sd, .qr, .qual .on, .ntf .sk, .ntf .nd, .apps .wl { animation: none; }
		/* The still frame: the wall at rest with 4K checked; four alerts in their rows (the newest marked), the fifth hidden. */
		.qr:first-child .bd:first-child .on { opacity: 1; }
		.ntf .sk { transform: translateY(calc(var(--k) * 70px)); z-index: calc(5 - var(--k)); }
		.ntf .sk:nth-child(2) { opacity: 0.92; }
		.ntf .sk:nth-child(3) { opacity: 0.78; }
		.ntf .sk:nth-child(4) { opacity: 0.5; }
		.ntf .sk:nth-child(5) { opacity: 0; }
		.ntf .sk:first-child .nd { opacity: 1; }
	}
</style>
