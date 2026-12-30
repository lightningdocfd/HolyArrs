import { expect, test } from '@playwright/test';
import { noSidewaysScroll, owner, signIn } from '../helpers/helpers.ts';

// Plugins that bring their own networks, answered here instead of by real ones.
test('a plugin network is named everywhere, idle or not, and has no Servers tab', async ({ page }) => {
	test.setTimeout(180_000);
	page.setDefaultTimeout(30_000);
	await signIn(page, owner());
	const row = { phase: 'downloading', state: 'downloading', label: 'Downloading', text: '', progress: 0.4, speed: 10, active: true, name: 'x', year: 2024, version: 'Main', kind: 'movie', size: 48_000_000, updated_at: '2026-12-17T10:05:00Z', can_act: true, client_item: true };
	const rows = [
		{ ...row, id: 990201, hash: 'a', downloader_id: 5, title: 'Soulseek Row', downloader: 'Soulseek', downloader_kind: 'plugin', protocol: 'soulseek' },
		{ ...row, id: 990202, hash: 'b', downloader_id: 8, title: 'Usenet Row', downloader: 'SABnzbd', downloader_kind: 'sabnzbd', protocol: 'usenet' }
	];
	let shown = rows;
	const nets = [['Soulseek', 'soulseek'], ['Files', 'direct'], ['Debrid', 'real-debrid'], ['SABnzbd', 'usenet'], ['qBittorrent', 'torrent']];
	await page.route('**/api/v1/downloads/view**', async (route) => {
		const response = await route.fetch();
		await route.fulfill({ response, json: { ...(await response.json()), downloads: shown, outside_rest: {}, own_rest: {} } });
	});
	await page.route('**/api/v1/downloads/clients', (route) => route.fulfill({ json: { clients: nets.map(([name, protocol], i) => ({ id: i + 5, name, protocol, kind: 'plugin' })) } }));
	await page.route('**/api/v1/downloads/9902*/detail', (route) => route.fulfill({ json: { downloader: 'x', requested_by: '', log: [] } }));
	await page.route('**/api/v1/downloaders', async (route) => {
		const response = await route.fetch();
		await route.fulfill({ response, json: { ...(await response.json()), downloaders: nets.map(([name, protocol], i) => ({ id: i + 5, name, protocol, kind: 'plugin', url: 'plugin://x', priority: 1, category: 'holyarrs', writable: true, tags: [], health: { state: 'ok' } })) } });
	});
	const options = page.getByTestId('dl-f-src');
	const openNetworks = async () => {
		await page.getByRole('button', { name: /filter/i }).first().click();
		await page.getByRole('tab', { name: /^Source/ }).or(page.getByRole('button', { name: /^Source/ })).first().click();
		await expect(options.first()).toBeVisible();
	};
	const listed = ['Any network', /^Usenet/, /^Torrent/, /^HTTP \/ HTTPS/, /^Real-debrid/, /^Soulseek/];
	const shot = (name: string) => page.screenshot({ path: test.info().outputPath(`${name}.png`) });

	for (const width of [1280, 390]) {
		await page.setViewportSize({ width, height: 844 });
		shown = rows;
		await page.goto('/downloads');
		for (const [title, tabs] of [['Soulseek Row', ['Info', 'Log']], ['Usenet Row', ['Info', 'Servers', 'Log']]] as const) {
			await page.getByTestId('dl-table-row').filter({ hasText: title }).getByTestId('dl-line').click();
			await expect.soft(page.getByTestId('dl-pane').getByRole('tab')).toHaveText([...tabs]);
			await shot(`pane-${title.split(' ')[0]}-${width}`);
			await page.getByTestId('dl-pane-close').click();
		}
		await openNetworks();
		await expect.soft(options).toHaveText(listed);
		await shot(`filter-${width}`);
		await options.filter({ hasText: 'Soulseek' }).click();
		await expect.soft(page.getByTestId('dl-table-row')).toHaveCount(1);
		await noSidewaysScroll(page);
		// Only Usenet is busy: the networks of the idle Downloaders stay listed.
		shown = rows.slice(1);
		await page.goto('/downloads');
		await openNetworks();
		await expect.soft(options).toHaveText(listed);
		await shot(`idle-${width}`);
	}

	await page.setViewportSize({ width: 1280, height: 844 });
	await page.goto('/downloads');
	await page.getByRole('button', { name: 'More status' }).click();
	const words = ['Soulseek', 'HTTP / HTTPS', 'Real-debrid', 'Usenet', 'Torrent'];
	await expect.soft(page.getByTestId('sb-client').locator('.kind')).toHaveText(words);
	await shot('more');
	await page.goto('/settings/downloaders');
	await expect.soft(page.getByTestId('downloader').locator('.sub')).toHaveText([/Soulseek$/, /HTTP \/ HTTPS$/, /Real-debrid$/, /Usenet$/, /Torrents$/]);
	await shot('settings');
});
