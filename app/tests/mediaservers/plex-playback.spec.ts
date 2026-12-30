import { expect, test } from '@playwright/test';
import { jellyfinPort, jellyKey, plexPort, plexServerToken } from '../fakes/index.mjs';
import { noSidewaysScroll, owner, signIn } from '../helpers/helpers.ts';

test('Plex playback is opt-in and a resumed play appears once in history', async ({ page }) => {
	test.setTimeout(75_000);
	await signIn(page, owner());
	const me = await page.request.get('/api/v1/auth/me');
	const { csrf } = await me.json();
	const movie = await page.request.post('/api/v1/titles', {
		headers: { 'X-CSRF-Token': csrf },
		data: { id: 'tmdb:900415', search_on_add: false, keep_up_to_date: false, follow: false }
	});
	expect(movie.status()).toBe(201);
	const { title: { id: titleId } } = await movie.json();
	const plex = `http://127.0.0.1:${plexPort}`;
	const added = await page.request.post('/api/v1/media-servers', {
		headers: { 'X-CSRF-Token': csrf },
		data: { name: 'Playback Lab Plex', kind: 'plex', url: plex, token: plexServerToken, allow_local_network: true }
	});
	expect(added.status()).toBe(201);
	const { id } = await added.json();
	// repackaged: Plex marks the part "transcode" while both tracks are copied.
	const setState = async (state: 'playing' | 'paused' | 'buffering' | 'stopped' | 'repackaged' | 'sound') => {
		const media = state === 'repackaged' || state === 'sound'
			? `<TranscodeSession videoDecision="copy" audioDecision="${state === 'sound' ? 'transcode' : 'copy'}" height="1080"/><Media videoCodec="hevc" videoResolution="1080"><Part decision="transcode"/></Media>`
			: '<Media videoCodec="hevc"><Part decision="directplay"/></Media>';
		const data = state === 'stopped' ? '<MediaContainer size="0"/>' : `<MediaContainer size="1">
			<Video type="movie" ratingKey="100" title="Moonlit Station" viewOffset="5000" duration="60000" thumb="/library/metadata/100/thumb/1">
				<User id="12" title="Demo Viewer"/><Player title="Demo TV" state="${state === 'repackaged' || state === 'sound' ? 'playing' : state}"/><Session id="test-session" bandwidth="6200" location="lan"/>
				<Guid id="tmdb://900415"/>${media}
			</Video></MediaContainer>`;
		expect((await page.request.put(`${plex}/lab/sessions`, { data })).status()).toBe(204);
	};

	try {
		await setState('playing');
		await page.goto('/settings/media-servers');
		const nav = page.locator('#sidebar').getByRole('link', { name: 'Playback', exact: true });
		const toggle = page.getByTestId('playback-monitoring').getByRole('checkbox', { name: 'Playback Lab Plex' });
		await expect(toggle).not.toBeChecked();
		await expect(nav).toHaveCount(0);
		await toggle.check();
		// Inside Settings the side menu lists the Settings sections; Playback is under Activity in the app's own menu.
		const monitored = async (on: boolean) => expect.poll(async () => ((await (await page.request.get('/api/v1/media-servers')).json()) as { media_servers?: { id: number; monitor_playback?: boolean }[] }).media_servers?.find((m) => m.id === id)?.monitor_playback ?? false).toBe(on);
		await monitored(true);
		await page.goto('/calendar');
		await nav.click();
		await expect(page.getByRole('heading', { name: 'Playback', exact: true })).toBeVisible();

		const panel = page.getByRole('region', { name: 'Playback', exact: true });
		await expect(panel.getByText('Moonlit Station')).toBeVisible({ timeout: 15_000 });
		await expect(panel.getByText('Demo Viewer · Demo TV')).toBeVisible();
		await expect(panel.getByText('Direct play')).toBeVisible();
		await expect.poll(() => panel.locator('.streams img').evaluate((img) => img instanceof HTMLImageElement && img.complete && img.naturalWidth > 0)).toBe(true);
		const poster = panel.getByRole('link', { name: 'Open in Library · Moonlit Station', exact: true });
		await poster.click();
		await expect(page).toHaveURL(new RegExp(`/library/${titleId}$`));
		await page.goBack();
		const position = panel.getByTestId('playback-position');
		await expect(position).toHaveText(/^0:0[6-9]$/, { timeout: 5000 });
		await setState('buffering');
		await expect(panel.locator('.stream-heading').getByText('Buffering', { exact: true })).toBeVisible({ timeout: 15_000 });
		await expect(position).toHaveText('0:05');
		await panel.getByText('Details', { exact: true }).click();
		await expect(panel.getByText('LAN · ≈ 6.2 Mb/s')).toBeVisible();
		await expect(panel.getByTestId('buffering-observed')).toContainText('1×');
		await panel.getByText('Details', { exact: true }).click();
		await setState('paused');
		await expect(panel.getByText('Paused', { exact: true })).toBeVisible({ timeout: 15_000 });
		// Wait long enough to catch the normal playing clock's next tick.
		await page.waitForTimeout(1250);
		await expect(position).toHaveText('0:05');
		await setState('playing');
		await expect(panel.getByText('Playing', { exact: true })).toBeVisible({ timeout: 15_000 });
		await setState('repackaged');
		await expect(panel.getByText('Direct stream · 1080p', { exact: true })).toBeVisible({ timeout: 15_000 });
		await setState('sound');
		await expect(panel.getByText('Transcode (Audio) · 1080p', { exact: true })).toBeVisible({ timeout: 15_000 });
		await setState('stopped');
		await expect(panel.getByTestId('playback-metrics').getByText('1 play', { exact: true })).toBeVisible({ timeout: 15_000 });
		await expect(panel.locator('.history').getByText('Moonlit Station')).toHaveCount(1);
		await expect(panel.locator('.history').getByText(/ · Transcode \(Audio\)$/)).toBeVisible();
		await page.setViewportSize({ width: 390, height: 844 });
		await noSidewaysScroll(page);
		await panel.getByRole('searchbox', { name: 'Title' }).fill('Unplayed title');
		await panel.getByRole('button', { name: 'Filter', exact: true }).click();
		await expect(panel.getByText('Nothing matches.')).toBeVisible();
		await page.setViewportSize({ width: 1280, height: 800 });
		await page.getByRole('link', { name: 'Media servers', exact: true }).click();
		await toggle.uncheck();
		await monitored(false);
		await page.goto('/calendar');
		await expect(page.locator('#sidebar').getByRole('link', { name: 'Calendar', exact: true })).toBeVisible();
		await expect(nav).toHaveCount(0);
		expect((await (await page.request.get(`/api/v1/media-servers/${id}/playback`)).json()).plays).toBe(1);
	} finally {
		await setState('stopped');
		await page.request.delete(`/api/v1/media-servers/${id}`, { headers: { 'X-CSRF-Token': csrf } });
		await page.request.post(`/api/v1/titles/${titleId}/delete`, {
			headers: { 'X-CSRF-Token': csrf },
			data: { delete_files: false, never_add: false, apply: true }
		});
	}
});

test('Jellyfin playback shows while it streams and is kept in history', async ({ page }) => {
	test.setTimeout(60_000);
	await signIn(page, owner());
	const { csrf } = await (await page.request.get('/api/v1/auth/me')).json();
	const jellyfin = `http://127.0.0.1:${jellyfinPort}`;
	const added = await page.request.post('/api/v1/media-servers', {
		headers: { 'X-CSRF-Token': csrf },
		data: { name: 'Playback Lab Jellyfin', kind: 'jellyfin', url: jellyfin, token: jellyKey, allow_local_network: true }
	});
	expect(added.status()).toBe(201);
	const { id } = await added.json();
	let second = 0;
	const stream = async (playing: boolean) => {
		const data = !playing ? [] : [{
			Id: 'jf-session', UserId: 'jf-1', UserName: 'Demo Viewer', DeviceName: 'Demo TV', RemoteEndPoint: '192.168.1.20',
			NowPlayingItem: { Id: 'f00d', Type: 'Movie', Name: 'Moonlit Station', RunTimeTicks: 600_000_000, ProviderIds: { Tmdb: '900415' }, ImageTags: { Primary: 'a' } },
			PlayState: { PositionTicks: 50_000_000, IsPaused: false, PlayMethod: 'DirectPlay' }
		}];
		expect((await page.request.put(`${jellyfin}/lab/sessions`, { data })).status()).toBe(204);
	};

	try {
		await stream(true);
		await page.goto('/settings/media-servers');
		await page.getByTestId('playback-monitoring').getByRole('checkbox', { name: 'Playback Lab Jellyfin' }).check();
		await page.getByRole('link', { name: 'Playback', exact: true }).first().click();

		const panel = page.getByRole('region', { name: 'Playback', exact: true });
		await expect(panel.getByText('Moonlit Station')).toBeVisible({ timeout: 15_000 });
		await expect(panel.getByText('Demo Viewer · Demo TV')).toBeVisible();
		await expect(panel.getByText('Direct play')).toBeVisible();
		await expect.poll(() => panel.locator('.streams img').evaluate((img) => img instanceof HTMLImageElement && img.complete && img.naturalWidth > 0)).toBe(true);
		await stream(false);
		await expect(panel.getByTestId('playback-metrics').getByText('1 play', { exact: true })).toBeVisible({ timeout: 15_000 });
		await panel.getByText('Details', { exact: true }).click();
		await expect(panel.getByText('LAN', { exact: true })).toBeVisible();
		await expect(panel.getByTestId('buffering-observed')).toHaveCount(0);
		await expect(panel.locator('.ranking').filter({ has: page.getByRole('heading', { name: 'Libraries', exact: true }) }).getByRole('button', { name: 'Films', exact: true })).toBeVisible();

		// A second server: the page opens on both together, and each can still be seen alone.
		const plex = await page.request.post('/api/v1/media-servers', {
			headers: { 'X-CSRF-Token': csrf },
			data: { name: 'Playback Lab Plex 2', kind: 'plex', url: `http://127.0.0.1:${plexPort}`, token: plexServerToken, allow_local_network: true, monitor_playback: true }
		});
		expect(plex.status()).toBe(201);
		second = (await plex.json()).id;
		await page.goto('/activity/playback');
		const picker = page.getByLabel('Server', { exact: true });
		await expect(picker.locator('option')).toHaveText(['All servers', 'Playback Lab Jellyfin', 'Playback Lab Plex 2']);
		await expect(picker).toHaveValue('all');
		await expect(panel.locator('.history').getByText('Demo Viewer · Demo TV · Playback Lab Jellyfin · Direct play')).toBeVisible();
		await expect(panel.getByTestId('playback-days')).toHaveCount(0);
		await panel.getByRole('radio', { name: '7 days' }).click();
		await expect(panel.getByTestId('playback-days').getByRole('heading', { name: 'Plays per day' })).toBeVisible();
		await expect(panel.getByTestId('playback-days').locator('.slot')).toHaveCount(7);
		const chart = panel.getByRole('slider', { name: 'Plays per day' });
		await expect(chart).toHaveAttribute('aria-valuetext', /1 play/);
		await chart.press('Home');
		await expect(chart).toHaveAttribute('aria-valuetext', /0 plays/);
		await panel.getByRole('radio', { name: '90 days' }).click();
		await expect(panel.getByRole('heading', { name: 'Plays per week' })).toBeVisible();
		await expect(panel.getByTestId('playback-metrics').getByText('1 play', { exact: true })).toBeVisible();

		await page.setViewportSize({ width: 390, height: 844 });
		await noSidewaysScroll(page);
		await picker.selectOption({ label: 'Playback Lab Plex 2' });
		await expect(panel.getByTestId('playback-metrics').getByText('0 plays', { exact: true })).toBeVisible();
	} finally {
		await stream(false);
		if (second) await page.request.delete(`/api/v1/media-servers/${second}`, { headers: { 'X-CSRF-Token': csrf } });
		await page.request.delete(`/api/v1/media-servers/${id}`, { headers: { 'X-CSRF-Token': csrf } });
	}
});

test('Plex plays are counted per library, and the Library filter narrows the history', async ({ page }) => {
	test.setTimeout(60_000);
	await signIn(page, owner());
	const { csrf } = await (await page.request.get('/api/v1/auth/me')).json();
	const plex = `http://127.0.0.1:${plexPort}`;
	const added = await page.request.post('/api/v1/media-servers', {
		headers: { 'X-CSRF-Token': csrf },
		data: { name: 'Library Lab Plex', kind: 'plex', url: plex, token: plexServerToken, allow_local_network: true, monitor_playback: true }
	});
	expect(added.status()).toBe(201);
	const { id } = await added.json();
	const play = (key: string, title: string, library: string) => `<Video type="movie" ratingKey="${key}" title="${title}" librarySectionTitle="${library}" viewOffset="5000" duration="60000">
		<User id="12" title="Demo Viewer"/><Player title="Demo TV" state="playing"/><Session id="s-${key}"/><Media><Part decision="directplay"/></Media></Video>`;
	const set = async (videos: string[]) => expect((await page.request.put(`${plex}/lab/sessions`, { data: `<MediaContainer size="${videos.length}">${videos.join('')}</MediaContainer>` })).status()).toBe(204);

	try {
		await set([play('201', 'Harbor Lights', 'Movies'), play('202', 'Paper Comets', '4K Movies')]);
		await page.goto(`/activity/playback?server=${id}`);
		const panel = page.getByRole('region', { name: 'Playback', exact: true });
		await expect(panel.getByText('Harbor Lights')).toBeVisible({ timeout: 15_000 });
		await set([]);
		await expect(panel.getByTestId('playback-metrics').getByText('2 plays', { exact: true })).toBeVisible({ timeout: 15_000 });

		const libraries = panel.locator('.ranking').filter({ has: page.getByRole('heading', { name: 'Libraries', exact: true }) });
		await expect(libraries.getByRole('button')).toHaveText(['4K Movies', 'Movies']);
		const library = panel.getByRole('combobox', { name: 'Library', exact: true });
		await expect(library.locator('option')).toHaveText(['All libraries', '4K Movies', 'Movies']);
		await page.screenshot({ path: process.env.SHOT_DIR ? `${process.env.SHOT_DIR}/libraries-desktop.png` : undefined, fullPage: true });

		await libraries.getByRole('button', { name: 'Movies', exact: true }).click();
		await expect(library).toHaveValue('Movies');
		await expect(panel.getByTestId('playback-metrics').getByText('1 play', { exact: true })).toBeVisible();
		await expect(panel.locator('.history').getByText('Harbor Lights')).toHaveCount(1);
		await expect(panel.locator('.history').getByText('Paper Comets')).toHaveCount(0);

		await page.setViewportSize({ width: 390, height: 844 });
		await noSidewaysScroll(page);
		await page.screenshot({ path: process.env.SHOT_DIR ? `${process.env.SHOT_DIR}/libraries-390.png` : undefined, fullPage: true });
		await library.selectOption('');
		await panel.getByRole('button', { name: 'Filter', exact: true }).click();
		await expect(panel.getByTestId('playback-metrics').getByText('2 plays', { exact: true })).toBeVisible();
	} finally {
		await set([]);
		await page.request.delete(`/api/v1/media-servers/${id}`, { headers: { 'X-CSRF-Token': csrf } });
	}
});

test('Playback asks nothing while its tab is hidden, and once with today\'s dates on coming back', async ({ page }) => {
	await signIn(page, owner());
	await page.clock.install({ time: new Date('2027-01-10T23:58:00Z') });
	const asked: URL[] = [];
	let slow = false;
	await page.route('**/api/v1/media-servers/playback-sources', (r) => r.fulfill({ json: { media_servers: [{ id: 1, name: 'Plex', kind: 'plex' }] } }));
	await page.route('**/api/v1/media-servers/1/playback?**', (r) => {
		asked.push(new URL(r.request().url()));
		if (slow) return;
		return r.fulfill({ json: { enabled: true, stale: false, last_seen_at: null, active: [], history: [], people: [], libraries: [], plays: 0, watch_ms: 0, viewers: 0, methods: [], top_titles: [], top_viewers: [], top_libraries: [], days: [] } });
	});
	const show = (hidden: boolean) => page.evaluate((h) => {
		Object.defineProperty(document, 'hidden', { configurable: true, get: () => h });
		document.dispatchEvent(new Event('visibilitychange'));
	}, hidden);
	await page.goto('/activity/playback');
	await page.getByRole('radio', { name: '7 days' }).click();
	await expect.poll(() => asked.at(-1)?.searchParams.get('through')).toBe('2027-01-10');

	await show(true);
	const before = asked.length;
	await page.clock.runFor(5 * 60_000);
	expect(asked.length).toBe(before);
	slow = true;
	await show(false);
	await expect.poll(() => asked.length).toBe(before + 1);
	expect(asked.at(-1)?.searchParams.get('through')).toBe('2027-01-11');

	// That answer is still on its way: leaving and coming back waits for it.
	await show(true);
	await show(false);
	await page.clock.runFor(6_000);
	expect(asked.length).toBe(before + 1);
});
