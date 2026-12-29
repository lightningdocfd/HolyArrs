import { expect, test, type Page } from '@playwright/test';
import { existsSync, readdirSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { noSidewaysScroll, signIn, setUpFresh } from '../helpers/helpers.ts';
import { dataDir } from '../helpers/data-folder.ts';

// Plugins page: the real server's answer (no signing key here), then a fake
// list for the tiles, tabs, the detail panel with Install, Remove and Install again.
// Own fresh app: npx playwright test -c ../tests/setups/plugins.config.ts
const tmp = dataDir('phone');
// A failed test restarts the worker, which loads this file and runs beforeAll again while the server keeps
// its owner. The password is kept beside the server's data (emptied when the server starts), so later tests still sign in.
const ownerFile = join(tmp, 'owner.json');
const owner = (): { name: string; password: string } => JSON.parse(readFileSync(ownerFile, 'utf8'));

const fake = {
	key_set: true,
	blocklist_checked_at: null,
	blocklist_stale: true,
	can_run: true,
	plugins: [
		{ id: 'tailscale', version: '1.2.0', installed: false, running: false, enabled: false, name: 'Tailscale', author: 'HolyArrs', reaches_app: true, repo: 'https://github.com/HolyArrs/HolyArrs-Plugins', support_email: 'support@holyarrs.com', access: { hosts: ['controlplane.tailscale.com'], folders: ['tailscale'], actions: [] } },
		{ id: 'mcp-server', version: '0.3.0', installed: true, installed_version: '0.2.0', running: true, enabled: true, access: { hosts: ['api.example.net'], folders: [], actions: [] }, installed_access: { hosts: [], folders: [], actions: [] }, settings: [{ key: 'port', label: 'Listen port', type: 'number', default: '8765' }, { key: 'allow_requests', label: 'Allow making requests', type: 'toggle', default: 'false' }, { key: 'token', label: 'Access token', type: 'secret' }] },
		{ id: 'a-plugin-with-a-really-quite-long-name-to-wrap', version: '10.20.30-beta.1', installed: false, running: false, enabled: false, author: 'Someone With A Long Name', description: 'Does one small thing and explains it in a sentence that runs long enough to need two lines or be cut.', access: { hosts: ['example.org'], folders: [], actions: [] } },
		{ id: 'old-thing', version: '0.1.0', installed: true, running: false, enabled: false, disabled_reason: 'on the blocklist', access: null }
	]
};

test.beforeAll(async ({ browser }) => {
	if (existsSync(ownerFile)) return;
	test.setTimeout(240_000);
	const page = await browser.newPage();
	const o = { name: 'luis', password: `e2e-${Math.random().toString(36).slice(2)}-pw` };
	await setUpFresh(page, o, join(tmp, 'movies'));
	writeFileSync(ownerFile, JSON.stringify(o));
	await page.context().close();
});

test('plugins: the real server answer shows its notices', async ({ page }) => {
	await signIn(page, owner());
	// The old address and its bookmarks (with a #<id>) still land here.
	await page.goto('/plugins#nothing');
	await expect(page).toHaveURL(/\/add-ons#nothing$/);
	await expect(page.getByRole('heading', { name: 'Add-ons', level: 1 })).toBeAttached();
	await expect(page.getByTestId('addons-tabs').getByRole('link', { name: 'Plugins' })).toHaveAttribute('aria-current', 'page');
	// The signing keys are pinned now; off Linux the page says plugins can't run here.
	if (process.platform !== 'linux') await expect(await openAlerts(page)).toContainText('Plugins run only on Linux');
	await expect(page.getByRole('navigation').getByRole('link', { name: 'Add-ons' }).first()).toBeVisible();
});

// The page's own notes go to the alerts panel behind the bell (desktop sidebar), not onto the page.
async function openAlerts(page: Page) {
	await page.locator('.alerts-bell').click();
	return page.getByRole('dialog', { name: 'Alerts' });
}

// Logs, Remove and (beside Update) Stop or Start sit in the plugin window's More menu.
async function moreMenu(page: Page, item: string) {
	await page.getByTestId('plugin-detail').getByRole('button', { name: 'More', exact: true }).click();
	return page.getByRole('menuitem', { name: item, exact: true });
}

async function pick(page: Page, item: string) {
	await page.getByTestId('plugins-filter').getByRole('button', { name: 'Filter' }).click();
	await page.getByRole('menuitemradio', { name: item, exact: true }).click();
}

async function withFake(page: Page, calls: string[]) {
	// Remove and Install change the answer, as the real server does.
	const ov = structuredClone(fake);
	await page.route('**/api/v1/plugins**', async (route) => {
		const r = route.request();
		const url = new URL(r.url());
		if (url.pathname.endsWith('/settings')) {
			if (r.method() === 'PUT') calls.push(`PUT ${url.pathname} ${r.postData()}`);
			return route.fulfill({ json: { fields: ov.plugins[1].settings, values: { port: '8765', allow_requests: 'false' }, secrets_set: { token: r.method() === 'PUT' } } });
		}
		if (url.pathname.endsWith('/activity')) return route.fulfill({ json: { calls: [], refused: 0, limited: 0 } });
		if (r.method() === 'GET') return route.fulfill({ json: ov });
		calls.push(`${r.method()} ${url.pathname}${url.search}`);
		const id = url.pathname.split('/')[4];
		const p = ov.plugins.find((x) => x.id === id);
		if (p && r.method() === 'DELETE') Object.assign(p, { installed: false, installed_version: undefined, running: false, enabled: false });
		if (p && url.pathname.endsWith('/install')) Object.assign(p, { installed: true, installed_version: p.version, running: true, enabled: true });
		if (p && url.pathname.endsWith('/stop')) Object.assign(p, { running: false, enabled: false, disabled_reason: 'stopped by the owner' });
		if (p && url.pathname.endsWith('/start')) Object.assign(p, { running: true, enabled: true, disabled_reason: undefined });
		return route.fulfill({ json: { ok: true } });
	});
}

for (const width of [1366, 375]) {
	test(`plugins: tiles, tabs, detail panel and remove at ${width}`, async ({ browser }) => {
		test.setTimeout(120_000);
		const page = await (await browser.newContext({ viewport: { width, height: width > 400 ? 768 : 844 } })).newPage();
		await signIn(page, owner());
		const calls: string[] = [];
		await withFake(page, calls);
		await page.goto('/add-ons');
		const rows = page.getByTestId('plugin-row');
		const row = (id: string) => page.locator(`[data-testid="plugin-row"][data-id="${id}"]`);
		await expect(rows).toHaveCount(4);
		// Your plugins first, then the rest, each sorted by name; the badge shows only on installed plugins.
		await expect(page.getByTestId('plugins-section')).toHaveText(['Your plugins', 'More plugins']);
		await expect(rows.nth(0)).toHaveAttribute('data-id', 'mcp-server');
		await expect(rows.nth(2)).toHaveAttribute('data-id', 'a-plugin-with-a-really-quite-long-name-to-wrap');
		await expect(row('mcp-server').getByTestId('plugin-update-dot')).toBeVisible();
		await expect(page.getByTestId('plugins-intro')).toHaveCount(0);
		await expect(row('tailscale')).toContainText('Tailscale');
		await expect(row('tailscale')).toContainText('without opening ports');
		await expect(row('tailscale')).not.toContainText('Not installed');
		await expect(row('mcp-server').getByTestId('plugin-card-update')).toBeVisible();
		await expect(row('old-thing').getByTestId('plugin-card-start')).toBeDisabled();
		await expect(page.getByRole('heading', { name: 'Plugins', level: 2, exact: true })).toHaveCount(0);
		// The stale blocklist note is in the alerts, nothing on the page.
		await expect(page.getByTestId('plugins-notice')).toHaveCount(0);
		if (width >= 768) {
			await expect(await openAlerts(page)).toContainText("Couldn't check for blocked plugins for over a week.");
			await page.keyboard.press('Escape');
		}
		await expect(page.locator('#plugin-limits')).toHaveCount(0);
		await noSidewaysScroll(page);
		await page.screenshot({ path: test.info().outputPath(`plugins-${width}.png`), fullPage: true });

		// Tabs: All, then the categories present; Installed lives in Filter > Show.
		const tabs = page.getByTestId('plugins-tabs');
		await expect(tabs.getByRole('button', { name: 'Installed', exact: true })).toHaveCount(0);
		await tabs.getByRole('button', { name: 'All', exact: true }).click();
		await expect(rows).toHaveCount(4);
		await pick(page, 'Installed');
		await expect(rows).toHaveCount(2);
		await pick(page, 'All');
		await expect(rows).toHaveCount(4);

		// Search by name or description, an empty state, then sort.
		// From 768px the app's top search box searches plugins (Ctrl K focuses it); phones keep the page's own box.
		const find = width >= 768 ? page.getByTestId('search-box') : page.getByTestId('plugins-find-input');
		if (width >= 768) {
			await expect(page.getByTestId('plugins-find-input')).toBeHidden();
			await expect(find).toHaveAttribute('placeholder', 'Search plugins');
			await page.keyboard.press('Control+k');
			await expect(find).toBeFocused();
		}
		await find.fill('two lines');
		// The words stay readable once typed: the clear button never squeezes the field shut.
		expect((await find.boundingBox())!.width).toBeGreaterThan(120);
		await expect(rows).toHaveCount(1);
		await find.fill('nothing like this');
		await expect(rows).toHaveCount(0);
		const ghost = page.getByTestId('addons-nomatch');
		await expect(ghost).toContainText('Nothing matches “nothing like this”.');
		await ghost.getByRole('button', { name: 'Clear search' }).click();
		await expect(rows).toHaveCount(4);
		await page.getByTestId('plugins-filter').getByRole('button', { name: 'Filter' }).click();
		await page.getByRole('menuitemradio', { name: 'Newest' }).click();
		await expect(rows.nth(0)).toHaveAttribute('data-id', 'old-thing');
		// The pick is kept on the account: set Name back for the next width.
		await page.getByTestId('plugins-filter').getByRole('button', { name: 'Filter' }).click();
		await page.getByRole('menuitemradio', { name: 'Name' }).click();
		await expect(rows.nth(0)).toHaveAttribute('data-id', 'mcp-server');
		// Show narrows the list; Add explains where plugins come from.
		await page.getByTestId('plugins-filter').getByRole('button', { name: 'Filter' }).click();
		await page.getByRole('menuitemradio', { name: 'Updates available (1)' }).click();
		await expect(rows).toHaveCount(1);
		await expect(rows.nth(0)).toHaveAttribute('data-id', 'mcp-server');
		await page.getByTestId('plugins-filter').getByRole('button', { name: 'Filter' }).click();
		await page.getByRole('menuitemradio', { name: 'All', exact: true }).click();
		await expect(rows).toHaveCount(4);
		await page.getByTestId('plugins-add').getByRole('button', { name: 'Add a plugin' }).click();
		const addSheet = page.getByTestId('plugins-add-sheet');
		await expect(addSheet).toContainText('Plugins come from the signed HolyArrs list.');
		// Two choices. "Build with AI" shows the one-line prompt and copies it at once.
		await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);
		await addSheet.getByTestId('plugins-add-ai').click();
		await expect(addSheet.getByTestId('plugins-add-ai-panel').getByRole('status')).toHaveText('Prompt copied');
		const prompt = 'Read https://holyarrs.com/ai/plugin.md and help me make a HolyArrs plugin. My idea: <describe it here>';
		await expect(addSheet.getByTestId('plugins-add-prompt')).toHaveText(prompt);
		expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(prompt);
		await expect(addSheet.getByTestId('plugins-add-copy-prompt')).toBeVisible();
		await expect(addSheet.getByRole('link')).toHaveCount(0);
		await noSidewaysScroll(page);
		// "Build with code": two links, the guide and the template.
		await addSheet.getByTestId('plugins-add-dev').click();
		await expect(addSheet.getByRole('link')).toHaveCount(2);
		await expect(addSheet.getByTestId('plugins-add-guide')).toHaveAttribute('href', 'https://github.com/HolyArrs/HolyArrs-Plugins/blob/main/docs/making-plugins.md');
		await expect(addSheet.getByTestId('plugins-add-template')).toHaveAttribute('href', 'https://github.com/HolyArrs/HolyArrs-Plugins/tree/main/docs/template');
		await noSidewaysScroll(page);
		await page.screenshot({ path: test.info().outputPath(`add-sheet-${width}.png`) });
		await page.keyboard.press('Escape');
		await expect(addSheet).toBeHidden();
		// Cards is the default; List is picked in the Filter menu.
		await expect(page.getByTestId('plugins-grid').first()).toBeVisible();
		await pick(page, 'List');
		await expect(page.getByTestId('plugins-list')).toBeVisible();
		await expect(rows).toHaveCount(4);
		await pick(page, 'Cards');

		// Arrow keys move between the tiles.
		await row('mcp-server').getByRole('button', { name: 'Open MCP Server' }).focus();
		await page.keyboard.press('ArrowRight');
		await expect(row('old-thing').getByRole('button', { name: 'Open Old thing' })).toBeFocused();

		// Install from the card opens the details first (#1425): nothing installs until Install there.
		await row('a-plugin-with-a-really-quite-long-name-to-wrap').getByTestId('plugin-card-install').click();
		await expect(page.getByTestId('plugin-detail').getByTestId('plugin-reach')).toBeAttached();
		expect(calls.filter((c) => c.endsWith('/install'))).toEqual([]);
		await page.getByTestId('plugin-detail').getByTestId('plugin-main-install').click();
		await page.keyboard.press('Escape');
		await expect.poll(() => calls).toContain('POST /api/v1/plugins/a-plugin-with-a-really-quite-long-name-to-wrap/install');
		await expect(row('a-plugin-with-a-really-quite-long-name-to-wrap').getByTestId('plugin-step')).toHaveText('Running');

		// Opening a tile shows what the plugin can reach and that it is signed, with Install; the address names it.
		await row('tailscale').getByRole('button', { name: 'Open Tailscale' }).click();
		const panel = page.getByTestId('plugin-detail');
		await expect(panel).toBeVisible();
		await expect(page).toHaveURL(/#tailscale$/);
		await expect(panel.getByTestId('plugin-signed')).toHaveText('Signed');
		await expect(panel).toContainText('without opening ports');
		await expect(panel.getByRole('tab', { name: /Can access/ })).toBeVisible();
		await expect(panel.getByRole('link', { name: 'Source code: HolyArrs/HolyArrs-Plugins' })).toHaveAttribute('href', 'https://github.com/HolyArrs/HolyArrs-Plugins');
		await expect(panel.getByTestId('plugin-contact').getByRole('button', { name: 'Contact: support@holyarrs.com' })).toHaveAttribute('title', 'support@holyarrs.com');
		await expect(panel.getByRole('link', { name: '1.2.0' })).toHaveAttribute('href', 'https://github.com/HolyArrs/HolyArrs-Plugins/releases/tag/tailscale-v1.2.0');
		await expect(panel.getByTestId('plugin-reach')).toContainText("Connect to Tailscale's servers");
		await expect(panel.getByTestId('plugin-reach')).toContainText('Let devices on your tailnet open HolyArrs');
		await expect(panel.getByTestId('plugin-reach')).toContainText('Use the folders you choose: tailscale (read only)');
		await page.screenshot({ path: test.info().outputPath(`plugins-panel-${width}.png`) });
		expect(calls.filter((c) => c.includes('tailscale'))).toEqual([]);
		await panel.getByRole('button', { name: 'Install Tailscale' }).click();
		await expect.poll(() => calls).toContain('POST /api/v1/plugins/tailscale/install');
		await panel.getByTestId('plugin-detail-close').click();
		await expect(panel).toBeHidden();
		await expect(page).not.toHaveURL(/#/);

		// An off plugin says why; its Start stays in place but can't be pressed.
		await row('old-thing').getByRole('button', { name: 'Open Old thing' }).click();
		await expect(panel.getByTestId('plugin-hint')).toHaveText('on the blocklist');
		await expect(panel.getByRole('button', { name: 'Start Old thing' })).toBeDisabled();
		await panel.getByTestId('plugin-detail-close').click();

		await row('mcp-server').getByRole('button', { name: 'Open MCP Server' }).click();
		await expect(panel.getByRole('button', { name: 'Update MCP Server' })).toBeVisible();
		// The update asks for more than the installed version: a confirm lists what it adds.
		await panel.getByRole('button', { name: 'Update MCP Server' }).click();
		const more = page.getByRole('dialog', { name: 'This update can also:' });
		await expect(more.getByTestId('plugin-more-access')).toContainText('api.example.net');
		await more.getByRole('button', { name: 'Cancel' }).click();
		await expect(more).toBeHidden();
		expect(calls).not.toContain('POST /api/v1/plugins/mcp-server/install');
		// Settings open inside the dialog: the declared fields, a secret never shown back, Save and Back.
		await panel.getByRole('button', { name: 'MCP Server settings' }).click();
		const form = page.getByTestId('plugin-settings-form');
		await expect(form.getByLabel('Listen port')).toHaveValue('8765');
		await expect(form.getByLabel('Access token')).toHaveValue('');
		await form.getByLabel('Listen port').fill('9000');
		await form.getByLabel('Allow making requests').check();
		await form.getByLabel('Access token').fill('abc');
		await noSidewaysScroll(page);
		await page.screenshot({ path: test.info().outputPath(`plugins-settings-${width}.png`) });
		await form.getByRole('button', { name: 'Save' }).click();
		await expect.poll(() => calls).toContain('PUT /api/v1/plugins/mcp-server/settings {"values":{"port":"9000","allow_requests":"true","token":"abc"},"clear":[]}');
		await expect(form.getByLabel('Access token')).toHaveAttribute('placeholder', 'Saved');
		await form.getByRole('button', { name: 'Back' }).click();
		await expect(panel.getByRole('button', { name: 'Update MCP Server' })).toBeVisible();
		await expect(panel.getByTestId('plugin-reach')).toContainText('Keep files in its own folder');
		await (await moreMenu(page, 'Remove')).click();
		const rm = page.getByRole('dialog', { name: 'Remove MCP Server?' });
		// One plain question: no settings box, Cancel and Remove on one row.
		await expect(rm).toContainText('This deletes the plugin and its settings.');
		await expect(rm.getByRole('checkbox')).toHaveCount(0);
		// Measured once the sheet has settled (on phones it slides up).
		await expect.poll(async () => {
			const cancel = await rm.getByRole('button', { name: 'Cancel' }).boundingBox();
			const confirm = await rm.getByRole('button', { name: 'Remove', exact: true }).boundingBox();
			return Math.abs((cancel?.y ?? 0) - (confirm?.y ?? 99));
		}).toBeLessThan(4);
		await noSidewaysScroll(page);
		await page.screenshot({ path: test.info().outputPath(`plugins-remove-${width}.png`) });
		await rm.getByRole('button', { name: 'Cancel' }).click();
		await expect(rm).toBeHidden();
		await (await moreMenu(page, 'Stop')).click();
		await expect.poll(() => calls).toContain('POST /api/v1/plugins/mcp-server/stop');
		// Remove deletes it with its settings; the panel then offers Install again.
		await (await moreMenu(page, 'Remove')).click();
		await rm.getByRole('button', { name: 'Remove', exact: true }).click();
		await expect.poll(() => calls).toContain('DELETE /api/v1/plugins/mcp-server');
		expect(calls.filter((c) => c.includes('keep'))).toEqual([]);
		await expect(panel.getByRole('button', { name: 'Install MCP Server' })).toBeVisible();
		await expect(panel.getByRole('button', { name: 'More', exact: true })).toHaveCount(0);
		await panel.getByRole('button', { name: 'Install MCP Server' }).click();
		await expect.poll(() => calls).toContain('POST /api/v1/plugins/mcp-server/install');
		await expect(panel.getByRole('button', { name: 'More', exact: true })).toBeVisible();
		await page.context().close();
	});
}

// One action pill per card, always in the same place: Install -> steps -> Stop -> Start -> Update, in every view and the dialog.
for (const [width, height] of [[1366, 768], [1280, 800], [375, 844]]) {
	test(`plugins: one action button walks install, stop, start, update at ${width}`, async ({ browser }) => {
		test.setTimeout(120_000);
		const page = await (await browser.newContext({ viewport: { width, height } })).newPage();
		await signIn(page, owner());
		const calls: string[] = [];
		await withFake(page, calls);
		await page.goto('/add-ons');
		for (const v of ['Cards', 'Large', 'List']) {
			await pick(page, v);
			const row = (id: string) => page.locator(`[data-testid="plugin-row"][data-id="${id}"]`);
			const st = (id: string) => row(id).locator('.st');
			await expect(st('mcp-server').getByTestId('plugin-card-update')).toBeVisible();
			await expect(st('tailscale').getByTestId('plugin-card-install')).toBeVisible();
			// The action sits at the card's bottom right, every state the same pill size.
			for (const id of ['mcp-server', 'tailscale']) {
				const b = (await st(id).locator('button').boundingBox())!;
				const c = (await row(id).boundingBox())!;
				expect(b.height).toBe(32);
				expect(c.x + c.width - (b.x + b.width)).toBeLessThan(40);
			}
			await noSidewaysScroll(page);
			await page.screenshot({ path: test.info().outputPath(`actions-${v}-${width}.png`), fullPage: true });
		}
		const row = (id: string) => page.locator(`[data-testid="plugin-row"][data-id="${id}"]`);
		const id = 'tailscale';
		await row(id).getByTestId('plugin-card-install').click();
		await page.getByTestId('plugin-detail').getByTestId('plugin-main-install').click();
		await expect.poll(() => calls).toContain(`POST /api/v1/plugins/${id}/install`);
		await expect(page.getByTestId('plugin-detail').getByTestId('plugin-main-install')).toHaveCount(0);
		await page.keyboard.press('Escape');
		await expect(page.getByTestId('plugin-detail')).toBeHidden();
		await row(id).getByTestId('plugin-card-stop').click();
		await expect.poll(() => calls).toContain(`POST /api/v1/plugins/${id}/stop`);
		await expect(page.getByTestId('plugin-detail')).toBeHidden();
		await row(id).getByTestId('plugin-card-start').click();
		await expect.poll(() => calls).toContain(`POST /api/v1/plugins/${id}/start`);
		await expect(row(id).getByTestId('plugin-card-stop')).toBeVisible();
		// Update keeps the plugin running; the dialog's main button follows the same rule.
		await row('mcp-server').getByTestId('plugin-card-update').click();
		await page.getByRole('dialog', { name: 'This update can also:' }).getByRole('button', { name: 'Update' }).click();
		await expect.poll(() => calls).toContain('POST /api/v1/plugins/mcp-server/install');
		await expect(row('mcp-server').getByTestId('plugin-card-stop')).toBeVisible();
		await row('mcp-server').getByRole('button', { name: 'Open MCP Server' }).click();
		const panel = page.getByTestId('plugin-detail');
		await panel.getByTestId('plugin-main-stop').click();
		await expect.poll(() => calls).toContain('POST /api/v1/plugins/mcp-server/stop');
		await expect(panel.getByTestId('plugin-main-start')).toBeVisible();
		await page.context().close();
	});
}

// Public numbers: downloads on cards and in the dialog, New and Trending tags, a Trending sort,
// stars by the source chip; missing numbers just hide. The toolbar is one row: Add, search, Filter, Update N.
for (const [width, height] of [[1366, 768], [1280, 800], [375, 844]]) {
	test(`plugins: download numbers, tags and one-row toolbar at ${width}`, async ({ browser }) => {
		const page = await (await browser.newContext({ viewport: { width, height } })).newPage();
		await signIn(page, owner());
		const day = (n: number) => new Date(Date.now() - n * 86_400_000).toISOString().slice(0, 10);
		const ov = structuredClone(fake) as typeof fake & { plugins: Record<string, unknown>[] };
		Object.assign(ov.plugins[0], { stats: { downloads: 1234, week: 50, stars: 12, listed: day(3) + 'T05:00:00Z' }, updated: day(2) });
		Object.assign(ov.plugins[1], { stats: { downloads: 61000, week: 5, listed: '2026-01-01T00:00:00Z' }, updated: '2026-01-01' });
		await page.route('**/api/v1/plugins**', (route) => route.fulfill({ json: ov }));
		await page.goto('/add-ons');
		const row = (id: string) => page.locator(`[data-testid="plugin-row"][data-id="${id}"]`);
		await expect(row('tailscale').getByTestId('plugin-downloads')).toContainText('1.2K downloads');
		// One highlight at most: Trending wins over New.
		await expect(row('tailscale').getByTestId('plugin-new')).toHaveCount(0);
		await expect(row('tailscale').getByTestId('plugin-trending')).toHaveText('Trending');
		await expect(row('mcp-server').getByTestId('plugin-new')).toHaveCount(0);
		await expect(row('old-thing').getByTestId('plugin-downloads')).toHaveCount(0);
		await expect(row('old-thing').getByTestId('plugin-trending')).toHaveCount(0);
		// One tools row: Add first, then Filter and Update 1. From 768px the search box sits in that row;
		// on a phone the page's own box starts the row, and takes the whole line while Update is there or it holds words.
		const search = width >= 768 ? page.getByTestId('search-box') : page.locator('.ptools .dlfind');
		const lead = width >= 768 ? [page.getByTestId('plugins-add'), search] : [page.getByTestId('plugins-add')];
		const parts = [...lead, page.getByTestId('plugins-filter'), page.getByTestId('plugins-update-all')];
		const boxes = [];
		for (const x of parts) boxes.push((await x.boundingBox())!);
		const sb = (await search.boundingBox())!;
		for (let i = 1; i < boxes.length; i++) {
			expect(boxes[i].x).toBeGreaterThan(boxes[i - 1].x);
			expect(Math.abs(boxes[i].y + boxes[i].height / 2 - (boxes[0].y + boxes[0].height / 2))).toBeLessThan(8);
			// Every tool is as tall as the search box.
			expect(Math.abs(boxes[i].height - sb.height)).toBeLessThanOrEqual(1);
		}
		// On a phone the field widens while it is typed in, so the words have room.
		if (width < 768) {
			expect(sb.width).toBeGreaterThan(width - 80);
			expect(sb.y + sb.height).toBeLessThanOrEqual((await page.getByTestId('plugins-add').boundingBox())!.y);
			await page.screenshot({ path: test.info().outputPath('search-update.png') });
			// Nothing to update: four buttons share the search's row until it holds words.
			const old = ov.plugins.map((p) => p.version);
			for (const p of ov.plugins) if (p.installed) p.version = p.installed_version ?? p.version;
			await page.reload();
			await expect(page.getByTestId('plugin-row').first()).toBeVisible();
			await expect(page.getByTestId('plugins-update-all')).toHaveCount(0);
			const alone = (await search.boundingBox())!, add = (await page.getByTestId('plugins-add').boundingBox())!;
			expect(Math.abs(alone.y - add.y)).toBeLessThanOrEqual(1);
			expect(alone.x + alone.width).toBeLessThanOrEqual(add.x);
			await page.screenshot({ path: test.info().outputPath('search-rest.png') });
			const field = page.getByTestId('plugins-find-input');
			// While typing, the tools step aside even before there are words.
			await field.focus();
			expect((await search.boundingBox())!.width).toBeGreaterThan(width - 80);
			await field.blur();
			await field.fill('tail');
			await field.blur();
			const wide = (await search.boundingBox())!;
			expect(wide.width).toBeGreaterThan(width - 80);
			expect(wide.y + wide.height).toBeLessThanOrEqual((await page.getByTestId('plugins-add').boundingBox())!.y);
			await page.screenshot({ path: test.info().outputPath('search-words.png') });
			await field.fill('');
			ov.plugins.forEach((p, i) => (p.version = old[i]));
			await page.reload();
			await expect(page.getByTestId('plugins-update-all')).toBeVisible();
		}
		await expect(page.getByTestId('plugins-view')).toHaveCount(0);
		await pick(page, 'Trending');
		// Inside More plugins (Your plugins stay first), the most downloaded this week leads.
		await expect(page.getByTestId('plugin-row').nth(2)).toHaveAttribute('data-id', 'tailscale');
		await pick(page, 'Name');
		await noSidewaysScroll(page);
		await page.screenshot({ path: test.info().outputPath(`stats-${width}.png`) });
		await row('tailscale').getByRole('button', { name: 'Open Tailscale' }).click();
		const panel = page.getByTestId('plugin-detail');
		await expect(panel.getByTestId('plugin-downloads')).toContainText('1.2K downloads');
		await expect(panel.getByTestId('plugin-updated')).toHaveClass(/fresh/);
		await expect(panel.getByTestId('plugin-stars')).toHaveText('12');
		await page.context().close();
	});
}

// Every state a plugin can be in, in Cards, Large and List and in its dialog: the one right action,
// with nothing hidden and no "Downloading…" on Stop or Start. The list answer is dressed per state.
for (const [width, height] of [[1366, 768], [1280, 800], [375, 844]]) {
	test(`plugins: every state shows the right action and why at ${width}`, async ({ browser }) => {
		test.setTimeout(180_000);
		const page = await (await browser.newContext({ viewport: { width, height } })).newPage();
		await signIn(page, owner());
		const ov = structuredClone(fake) as typeof fake & { plugins: Record<string, unknown>[] };
		const base = { access: { hosts: [], folders: [], actions: [] } };
		ov.plugins.push(
			{ ...base, id: 'checking', version: '1.0.0', installed: false, running: false, enabled: false, install_step: 'checking' },
			{ ...base, id: 'failed-install', version: '1.0.0', installed: false, running: false, enabled: false, install_error: 'could not reach the plugin list' },
			{ ...base, id: 'failed-update', version: '2.0.0', installed: true, installed_version: '1.0.0', running: true, enabled: true, install_error: 'checked file changed' },
			{ ...base, id: 'needs-newer', version: '2.0.0', installed: true, installed_version: '1.0.0', running: true, enabled: true, needs_app: '9.9.0' },
			{ ...base, id: 'not-yet', version: '1.0.0', installed: false, running: false, enabled: false, needs_app: '9.9.0' },
			{ ...base, id: 'failed-start', version: '1.0.0', installed: true, installed_version: '1.0.0', running: false, enabled: false, disabled_reason: 'stopped on its own (exit status 1)' },
			{ ...base, id: 'stopped', version: '1.0.0', installed: true, installed_version: '1.0.0', running: false, enabled: false, disabled_reason: 'stopped by the owner' },
			{ id: 'needs-folder', version: '1.0.0', installed: true, installed_version: '1.0.0', running: false, enabled: false, access: { hosts: [], actions: [], folders: [{ name: 'media', mode: 'read', required: true, why: 'reads your films' }, { name: 'cache', mode: 'read_write' }] } }
		);
		let hold: (() => void) | null = null;
		// The folder picker offers the Library's own folders, so the answers are fixed here.
		await page.route('**/api/v1/library-folders', (route) =>
			route.fulfill({ json: { library_folders: [{ label: 'Movies', path: '/data/movies' }, { label: 'Series', path: '/data/shows' }] } })
		);
		await page.route('**/api/v1/plugins**', async (route) => {
			const r = route.request();
			if (r.method() === 'GET') return route.fulfill({ json: ov });
			const id = new URL(r.url()).pathname.split('/')[4];
			const p = ov.plugins.find((x) => x.id === id)!;
			// The action waits until the test lets it go, so the card can be read while it runs.
			await new Promise<void>((done) => (hold = done));
			if (r.url().endsWith('/stop')) Object.assign(p, { running: false, enabled: false, disabled_reason: 'stopped by the owner' });
			if (r.url().endsWith('/start')) Object.assign(p, { running: true, enabled: true, disabled_reason: undefined });
			return route.fulfill({ json: { ok: true } });
		});
		await page.goto('/add-ons');
		const row = (id: string) => page.locator(`[data-testid="plugin-row"][data-id="${id}"]`);
		for (const v of ['Cards', 'Large', 'List']) {
			await pick(page, v);
			await expect(row('checking').getByTestId('plugin-step')).toHaveText('Checking…');
			await expect(row('failed-install').getByTestId('plugin-card-retry')).toBeEnabled();
			await expect(row('needs-newer').getByTestId('plugin-card-update')).toHaveCount(0);
			await expect(row('needs-newer').getByTestId('plugin-card-stop')).toBeVisible();
			await expect(row('not-yet')).toContainText('Needs HolyArrs 9.9.0 or newer');
			await expect(row('failed-start').getByTestId('plugin-card-start')).toBeEnabled();
			await expect(row('stopped').getByTestId('plugin-card-start')).toBeEnabled();
			// Just installed, its required folder not chosen: the server refuses to start it, so Start says why.
			await expect(row('needs-folder').getByTestId('plugin-card-start')).toBeDisabled();
			await expect(row('needs-folder').getByTestId('plugin-card-start')).toHaveAttribute('title', 'Choose all folders first');
			await expect(row('old-thing').getByTestId('plugin-card-start')).toBeDisabled();
			// A phone's List hides the version column with its dot; the Update button says it there.
			if (v !== 'List' || width >= 768) await expect(row('mcp-server').getByRole('img', { name: 'Update available' })).toBeAttached();
			await noSidewaysScroll(page);
		}
		// List: the version and download numbers are never cut.
		Object.assign(ov.plugins[1], { stats: { downloads: 12900 } });
		await page.reload();
		if (width >= 768) {
			const ver = row('mcp-server').locator('.ver');
			await expect(ver).toBeVisible();
			expect(await ver.evaluate((el) => el.scrollWidth <= el.clientWidth + 1)).toBe(true);
		}
		await page.screenshot({ path: test.info().outputPath(`states-list-${width}.png`), fullPage: true });

		// A failed update and an update that needs a newer HolyArrs say so on the card.
		await pick(page, 'Cards');
		await expect(row('failed-update').getByTestId('plugin-install-error')).toContainText('checked file changed');
		await expect(row('needs-newer').getByTestId('plugin-update-needs-app')).toHaveText('Needs HolyArrs 9.9.0 or newer');

		// Start on a card shows a spinner on Start, never "Downloading…".
		await row('stopped').getByTestId('plugin-card-start').click();
		await expect.poll(() => !!hold).toBe(true);
		await expect(row('stopped').getByTestId('plugin-card-start')).toBeDisabled();
		await expect(row('stopped').getByTestId('plugin-step')).toHaveCount(0);
		await expect(page.getByText('Downloading…')).toHaveCount(0);
		hold!();
		await expect(row('stopped').getByTestId('plugin-card-stop')).toBeVisible();

		// The dialog: first focus on its heading, not the developer's link; a server-side step locks Install.
		const panel = page.getByTestId('plugin-detail');
		await row('checking').getByRole('button', { name: 'Open Checking' }).click();
		await expect(panel.getByRole('heading', { level: 2 })).toBeFocused();
		await expect(panel.getByTestId('plugin-main-install')).toBeDisabled();
		await page.keyboard.press('Escape');
		await expect(panel).toBeHidden();
		// Changing the #id while on the page opens that plugin.
		await page.evaluate(() => (location.hash = 'needs-newer'));
		await expect(panel).toHaveAttribute('data-id', 'needs-newer');
		await expect(panel.getByTestId('plugin-needs-app')).toHaveText('Needs HolyArrs 9.9.0 or newer');
		await expect(panel.getByTestId('plugin-main-update')).toHaveCount(0);
		await expect(panel.getByTestId('plugin-main-stop')).toBeVisible();
		await page.evaluate(() => (location.hash = 'failed-update'));
		await expect(panel).toHaveAttribute('data-id', 'failed-update');
		await expect(panel.getByTestId('plugin-install-error')).toContainText('checked file changed');
		await expect(panel.getByTestId('plugin-main-update')).toBeEnabled();
		await page.evaluate(() => (location.hash = 'failed-start'));
		await expect(panel).toHaveAttribute('data-id', 'failed-start');
		await expect(panel.getByTestId('plugin-main-start')).toBeEnabled();
		await expect(panel.getByTestId('plugin-hint')).toContainText('stopped on its own');
		await expect(await moreMenu(page, 'Logs')).toHaveAttribute('href', '/settings/logs?q=failed-start');
		await page.keyboard.press('Escape');
		await expect(panel).toBeVisible();
		await noSidewaysScroll(page);
		await page.screenshot({ path: test.info().outputPath(`states-dialog-${width}.png`) });
		// Folders: Start waits for the required one, which offers the Library's folders, and the why sits on its own line.
		await page.evaluate(() => (location.hash = 'needs-folder'));
		await expect(panel).toHaveAttribute('data-id', 'needs-folder');
		await expect(panel.getByTestId('plugin-main-start')).toBeDisabled();
		await panel.getByRole('tab', { name: 'Choices' }).click();
		const media = panel.getByTestId('plugin-folder-media');
		await expect(media).toHaveValue('');
		await expect(media.locator('option')).toHaveText(['Choose a folder', 'Movies (/data/movies)', 'Series (/data/shows)', 'Other path']);
		// A folder the plugin does not need waits behind Add folder.
		await expect(panel.getByTestId('plugin-folder-cache')).toHaveCount(0);
		await panel.getByTestId('plugin-folder-add').click();
		const cache = panel.getByTestId('plugin-folder-cache');
		await expect(cache).toBeVisible();
		const lab = panel.locator('.approve .lab').first(), why = panel.locator('.approve .why').first();
		expect((await why.boundingBox())!.y).toBeGreaterThanOrEqual((await lab.boundingBox())!.y + (await lab.boundingBox())!.height - 1);
		// A picked folder fills the value; a shared parent outside the Library is typed instead.
		await media.selectOption('/data/movies');
		await expect(media).toHaveValue('/data/movies');
		await cache.selectOption({ label: 'Other path' });
		await expect(panel.getByTestId('plugin-folder-cache-path')).toHaveAttribute('placeholder', '/data/cache');
		await panel.getByTestId('plugin-folder-cache-path').fill('/data/shared');
		await noSidewaysScroll(page);
		await panel.getByTestId('plugin-approve').scrollIntoViewIfNeeded();
		await page.screenshot({ path: test.info().outputPath(`folders-dialog-${width}.png`) });
		await page.context().close();
	});
}

// Approving sends every folder the plugin asked for, so a folder left empty takes its grant away instead of keeping it.
test('plugins: approving sends every folder it asked for', async ({ browser }) => {
	test.setTimeout(120_000);
	const page = await (await browser.newContext({ viewport: { width: 1280, height: 800 } })).newPage();
	await signIn(page, owner());
	const one = {
		id: 'folders', version: '1.0.0', installed: true, installed_version: '1.0.0', running: false, enabled: false,
		access: { hosts: [], actions: [], folders: [{ name: 'media', mode: 'read', required: true }, { name: 'cache', mode: 'read_write' }, { name: 'extra', mode: 'read' }] },
		grants: { cache: { path: '/data/shared', mode: 'read_write' } }
	};
	let sent = '';
	await page.route('**/api/v1/plugins**', (route) => {
		const r = route.request();
		if (r.method() === 'POST' && new URL(r.url()).pathname.endsWith('/approve')) {
			sent = r.postData() ?? '';
			return route.fulfill({ json: { ok: true } });
		}
		return route.fulfill({ json: { ...fake, plugins: [one] } });
	});
	await page.route('**/api/v1/library-folders', (route) => route.fulfill({ json: { library_folders: [{ label: 'Movies', path: '/data/movies' }] } }));
	await page.goto('/add-ons#folders');
	const panel = page.getByTestId('plugin-detail');
	await panel.getByRole('tab', { name: 'Choices' }).click();
	await panel.getByTestId('plugin-folder-media').selectOption('/data/movies');
	// A grant from outside the Library already shows as itself.
	await expect(panel.getByTestId('plugin-folder-cache')).toHaveValue('/data/shared');
	await panel.getByTestId('plugin-approve-save').click();
	await expect.poll(() => sent).not.toBe('');
	expect(JSON.parse(sent).folders).toEqual({ media: '/data/movies', cache: '/data/shared', extra: '' });
	await page.context().close();
});

// An import-check plugin: the red "Can stop imports" warning shows where access is approved, with the
// switch to hold downloads when it can't check them; it reads the saved choice and sends the new one.
// Other plugins show neither. Checked at 1280 and on a phone.
test('plugins: import check warning and hold switch', async ({ browser }) => {
	test.setTimeout(120_000);
	for (const width of [1280, 390]) {
		const page = await (await browser.newContext({ viewport: { width, height: 844 } })).newPage();
		await signIn(page, owner());
		const checker = {
			id: 'fingerprint', name: 'Album fingerprint check', version: '1.0.0', installed: true, installed_version: '1.0.0', running: true, enabled: true,
			access: { hosts: ['api.acoustid.org'], folders: [{ name: 'music', mode: 'read', required: true }], actions: ['sources.import-check'] },
			scope_groups: [{ id: 'sources', change: true, scopes: ['sources.import-check'], warnings: ['import-check'] }],
			grants: { music: { path: '/data/music', mode: 'read' } }
		};
		const other = { id: 'reader', version: '1.0.0', installed: true, installed_version: '1.0.0', running: true, enabled: true, access: { hosts: [], folders: [], actions: ['library.read'] } };
		let sent = '';
		await page.route('**/api/v1/plugins**', (route) => {
			const r = route.request();
			if (r.method() === 'POST' && new URL(r.url()).pathname.endsWith('/approve')) {
				sent = r.postData() ?? '';
				return route.fulfill({ json: { ok: true } });
			}
			return route.fulfill({ json: { ...fake, plugins: [checker, other] } });
		});
		await page.route('**/api/v1/library-folders', (route) => route.fulfill({ json: { library_folders: [{ label: 'Music', path: '/data/music' }] } }));
		await page.goto('/add-ons#fingerprint');
		const panel = page.getByTestId('plugin-detail');
		await panel.getByRole('tab', { name: 'Choices' }).click();
		await expect(panel.getByTestId('approve-warning').filter({ hasText: 'Can stop imports' })).toBeVisible();
		const hold = panel.getByTestId('plugin-import-check-hold');
		await expect(hold).toBeVisible();
		await expect(hold.locator('input')).not.toBeChecked();
		await hold.click();
		await panel.getByTestId('plugin-approve-save').click();
		await expect.poll(() => sent).not.toBe('');
		expect(JSON.parse(sent).import_check_hold).toBe(true);
		// Nothing runs off the side of a phone.
		expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
		await hold.scrollIntoViewIfNeeded();
		await page.screenshot({ path: test.info().outputPath(`import-check-${width}.png`), fullPage: true });
		await page.goto('/add-ons#reader');
		await expect(page.getByTestId('plugin-detail').getByTestId('plugin-import-check-hold')).toHaveCount(0);
		await page.context().close();
	}
});

// Settings: a toggle with no default reads off and saves; a save whose restart fails says the plugin
// did not start, not that the save failed. A plugin with its own settings opens them in its dialog.
test('plugins: settings save, restart failure and own fields', async ({ browser }) => {
	const page = await (await browser.newContext({ viewport: { width: 1366, height: 768 } })).newPage();
	await signIn(page, owner());
	const ov = structuredClone(fake) as typeof fake & { plugins: Record<string, unknown>[] };
	Object.assign(ov.plugins[0], { installed: true, installed_version: '1.2.0', running: true, enabled: true, settings: [{ key: 'exit', label: 'Exit node', type: 'toggle' }] });
	const puts: string[] = [];
	await page.route('**/api/v1/plugins**', async (route) => {
		const r = route.request();
		if (r.url().endsWith('/settings')) {
			if (r.method() === 'PUT') puts.push(r.postData() ?? '');
			return route.fulfill({ json: { fields: [{ key: 'exit', label: 'Exit node', type: 'toggle' }], values: { exit: 'false' }, secrets_set: {}, ...(r.method() === 'PUT' ? { start_error: 'sandbox refused' } : {}) } });
		}
		return route.fulfill({ json: ov });
	});
	await page.goto('/add-ons#tailscale');
	const panel = page.getByTestId('plugin-detail');
	await panel.getByTestId('plugin-settings').click();
	const form = page.getByTestId('plugin-settings-form');
	await expect(form.getByLabel('Exit node')).not.toBeChecked();
	await form.getByTestId('plugin-settings-save').click();
	await expect.poll(() => puts.length).toBe(1);
	expect(JSON.parse(puts[0]).values).toEqual({ exit: 'false' });
	await expect(page.getByText('Tailscale settings saved')).toBeVisible();
	await expect(page.getByText('Couldn’t start Tailscale').or(page.getByText("Couldn't start Tailscale"))).toBeVisible();
	await expect(page.getByText("Couldn't save the settings")).toHaveCount(0);
	await page.context().close();
});

// A developer plugin that declares settings gets the same Settings button once it is installed;
// before Install from folder there is nothing to set yet, so the button stays away.
for (const width of [1366, 390]) {
	test(`plugins: developer plugin settings at ${width}`, async ({ browser }) => {
		const page = await (await browser.newContext({ viewport: { width, height: width > 500 ? 768 : 844 } })).newPage();
		await signIn(page, owner());
		const ov = structuredClone(fake) as typeof fake & { dev_mode?: boolean; plugins: Record<string, unknown>[] };
		ov.dev_mode = true;
		const fields = [{ key: 'greeting', label: 'Greeting', type: 'text', default: 'hi' }];
		ov.plugins.push({ id: 'my-dev', version: '0.0.1', dev: true, installed: true, running: true, enabled: true, name: 'My dev plugin', access: { hosts: [], folders: [], actions: [] }, settings: fields });
		ov.plugins.push({ id: 'new-dev', version: '0.0.1', dev: true, installed: false, running: false, enabled: false, name: 'New dev plugin', access: { hosts: [], folders: [], actions: [] }, settings: fields });
		const puts: string[] = [];
		await page.route('**/api/v1/plugins**', async (route) => {
			const r = route.request();
			if (r.url().endsWith('/my-dev/settings')) {
				if (r.method() === 'PUT') puts.push(r.postData() ?? '');
				return route.fulfill({ json: { fields, values: { greeting: 'hi' }, secrets_set: {} } });
			}
			return route.fulfill({ json: ov });
		});
		await page.goto('/add-ons#new-dev');
		await expect(page.getByTestId('plugin-dev-install')).toBeVisible();
		await expect(page.getByTestId('plugin-detail').getByTestId('plugin-settings')).toHaveCount(0);
		await page.goto('/add-ons#my-dev');
		const panel = page.getByTestId('plugin-detail');
		await expect(panel.getByTestId('plugin-dev-install')).toBeVisible();
		await panel.getByTestId('plugin-settings').click();
		const form = page.getByTestId('plugin-settings-form');
		await form.getByLabel('Greeting').fill('hello');
		await form.getByTestId('plugin-settings-save').click();
		await expect.poll(() => puts.length).toBe(1);
		expect(JSON.parse(puts[0]).values).toEqual({ greeting: 'hello' });
		await noSidewaysScroll(page);
		await page.context().close();
	});
}

// an empty number box turns Save off and says why; a whole number turns it back on.
for (const width of [1366, 390]) {
	test(`plugins: empty number setting blocks Save at ${width}`, async ({ browser }) => {
		const page = await (await browser.newContext({ viewport: { width, height: width > 500 ? 768 : 844 } })).newPage();
		await signIn(page, owner());
		const ov = structuredClone(fake) as typeof fake & { plugins: Record<string, unknown>[] };
		const fields = [{ key: 'port', label: 'Listen port', type: 'number', default: '8765' }];
		Object.assign(ov.plugins[0], { installed: true, installed_version: '1.2.0', running: true, enabled: true, settings: fields });
		const puts: string[] = [];
		await page.route('**/api/v1/plugins**', async (route) => {
			const r = route.request();
			if (r.url().endsWith('/settings')) {
				if (r.method() === 'PUT') puts.push(r.postData() ?? '');
				return route.fulfill({ json: { fields, values: { port: '8765' }, secrets_set: {} } });
			}
			return route.fulfill({ json: ov });
		});
		await page.goto('/add-ons#tailscale');
		await page.getByTestId('plugin-detail').getByTestId('plugin-settings').click();
		const form = page.getByTestId('plugin-settings-form');
		const save = form.getByTestId('plugin-settings-save');
		const box = form.getByLabel('Listen port');
		await box.fill('');
		await expect(save).toBeDisabled();
		await expect(box).toHaveAttribute('aria-invalid', 'true');
		await expect(form.getByRole('alert')).toBeVisible();
		await noSidewaysScroll(page);
		await box.fill('0');
		await expect(save).toBeEnabled();
		await save.click();
		await expect.poll(() => puts.length).toBe(1);
		expect(JSON.parse(puts[0]).values).toEqual({ port: '0' });
		await page.context().close();
	});
}

// A link to /plugins#<id> opens that plugin; Esc closes it, clears the address and puts focus back on its tile.
// Update all updates every plugin with an update, after the same access question.
test('plugins: logos and developer pictures never load from github.com', async ({ browser }) => {
	const page = await (await browser.newContext({ viewport: { width: 1366, height: 768 } })).newPage();
	await signIn(page, owner());
	const ov = structuredClone(fake) as typeof fake & { plugins: Record<string, unknown>[] };
	Object.assign(ov.plugins[0], { icon_url: 'images/tailscale/icon-256.webp', developers: ['CoderLuii', 'Gone-Person'] });
	await page.route('**/api/v1/plugins**', (route) => route.fulfill({ json: ov }));
	const webp = Buffer.from('UklGRjYAAABXRUJQVlA4ICoAAACQAQCdASoQABAAAUAmJaACdLoAA5gA/vDEC5FIsZW/+jD/8MP/ww/vCAA=', 'base64');
	const pictures: string[] = [];
	await page.route('**/api/v1/plugin-images/**', (route) => {
		const path = new URL(route.request().url()).pathname;
		pictures.push(path);
		// One developer has no copy yet: the page shows a letter instead.
		return path.endsWith('/Gone-Person-64.webp') ? route.fulfill({ status: 404 }) : route.fulfill({ body: webp, contentType: 'image/webp' });
	});
	const outside: string[] = [];
	page.on('request', (r) => {
		const u = new URL(r.url());
		if (u.hostname !== '127.0.0.1' && u.hostname !== 'localhost' && u.protocol !== 'data:') outside.push(u.href);
	});
	await page.goto('/add-ons#tailscale');
	const panel = page.getByTestId('plugin-detail');
	await expect(panel.locator('img.pic')).toHaveAttribute('src', /\/api\/v1\/plugin-images\/images\/tailscale\/icon-128\.webp$/);
	await expect.poll(() => pictures).toContain('/api/v1/plugin-images/images/avatars/CoderLuii-64.webp');
	await expect.poll(() => pictures).toContain('/api/v1/plugin-images/images/avatars/Gone-Person-64.webp');
	await expect(panel.getByTestId('plugin-devs').locator('img')).toHaveCount(1);
	await expect(panel.getByRole('link', { name: 'Gone-Person' })).toBeVisible();
	expect(outside.filter((u) => /github\.com|githubusercontent/.test(u))).toEqual([]);
	await page.context().close();
});

test('plugins: deep link, Esc and Update all', async ({ browser }) => {
	const page = await (await browser.newContext({ viewport: { width: 1366, height: 768 } })).newPage();
	await signIn(page, owner());
	const calls: string[] = [];
	await withFake(page, calls);
	await page.goto('/add-ons#old-thing');
	const panel = page.getByTestId('plugin-detail');
	await expect(panel).toHaveAttribute('data-id', 'old-thing');
	await page.keyboard.press('Escape');
	await expect(panel).toBeHidden();
	await expect(page).not.toHaveURL(/#/);
	await expect(page.locator('[data-testid="plugin-row"][data-id="old-thing"] .open')).toBeFocused();
	await page.getByTestId('plugins-update-all').getByRole('button', { name: 'Update 1' }).click();
	const more = page.getByRole('dialog', { name: 'This update can also:' });
	await expect(more).toContainText('MCP Server asks for more than the version you have.');
	await more.getByRole('button', { name: 'Update' }).click();
	await expect.poll(() => calls).toContain('POST /api/v1/plugins/mcp-server/install');
	await expect(page.getByTestId('plugins-update-all')).toHaveCount(0);
	await page.context().close();
});

// No file lock on this system: one card asks once for the whole install; after Allow
// every plugin carries the tag, and Change brings the question back.
test('plugins: one file lock choice for the install', async ({ browser }) => {
	const page = await (await browser.newContext({ viewport: { width: 1280, height: 844 } })).newPage();
	await signIn(page, owner());
	let ov = { ...fake, blocklist_stale: false, no_file_lock: true, file_lock_reason: 'blocked', allow_no_file_lock: false, no_file_lock_asked: false };
	const calls: string[] = [];
	await page.route('**/api/v1/plugins**', async (route) => {
		const r = route.request();
		if (r.method() === 'GET') return route.fulfill({ json: ov });
		calls.push(`${r.method()} ${new URL(r.url()).pathname} ${r.postData() ?? ''}`);
		ov = { ...ov, allow_no_file_lock: JSON.parse(r.postData() ?? '{}').allow_without, no_file_lock_asked: true };
		return route.fulfill({ json: { ok: true } });
	});
	await page.goto('/add-ons');
	const card = page.getByTestId('plugins-nolock');
	await expect(card).toContainText("container's security profile (seccomp)");
	await expect(card).toContainText('Let signed plugins run with the other safety limits?');
	await expect(page.getByTestId('plugin-nolock')).toHaveCount(0);
	await card.getByRole('button', { name: 'Allow' }).click();
	await expect.poll(() => calls).toContain('PUT /api/v1/plugins/file-lock {"allow_without":true}');
	await expect(card).toContainText('Signed plugins run here without the file lock.');
	await expect(page.getByTestId('plugin-nolock')).toHaveCount(4);
	// The tag explains itself (tooltip on the tile) and opens in the plugin's window with the reason and a docs link.
	await expect(page.getByTestId('plugin-nolock').first()).toHaveAttribute('title', /seccomp/);
	await page.getByTestId('plugin-row').first().locator('.open').click();
	const tag = page.getByTestId('plugin-detail').getByTestId('plugin-nolock');
	await tag.locator('summary').click();
	await expect(tag).toContainText("container's security profile (seccomp)");
	await expect(tag.getByTestId('plugin-nolock-docs')).toHaveAttribute('href', /docs\.holyarrs\.com/);
	await page.screenshot({ path: test.info().outputPath('nolock-window.png') });
	await page.keyboard.press('Escape');
	await card.getByRole('button', { name: 'Change' }).click();
	await card.getByRole('button', { name: 'Keep off' }).click();
	await expect.poll(() => calls).toContain('PUT /api/v1/plugins/file-lock {"allow_without":false}');
	await expect(card).toContainText('Plugins stay stopped until this system has the file lock.');
	await expect(page.getByTestId('plugin-nolock')).toHaveCount(0);
	await page.context().close();
});

// Allow folds the card even when the re-read that follows still shows the old answer (#2378).
test('plugins: the file lock card folds after Allow even if the re-read is stale', async ({ browser }) => {
	const page = await (await browser.newContext({ viewport: { width: 1280, height: 844 } })).newPage();
	await signIn(page, owner());
	const ov = { ...fake, blocklist_stale: false, no_file_lock: true, file_lock_reason: 'blocked', allow_no_file_lock: false, no_file_lock_asked: false };
	await page.route('**/api/v1/plugins**', async (route) => {
		if (route.request().method() === 'GET') return route.fulfill({ json: ov });
		return route.fulfill({ json: { ok: true } });
	});
	await page.goto('/add-ons');
	const card = page.getByTestId('plugins-nolock');
	await card.getByRole('button', { name: 'Allow' }).click();
	await expect(card).toContainText('Signed plugins run here without the file lock.');
	await expect(card.getByRole('button', { name: 'Allow' })).toHaveCount(0);
	// Change, then Keep off, still with the stale re-read: the card says off.
	await card.getByRole('button', { name: 'Change' }).click();
	await card.getByRole('button', { name: 'Keep off' }).click();
	await expect(card).toContainText('Plugins stay stopped until this system has the file lock.');
	await page.context().close();
});

// A save that fails keeps the question, so Allow can be tried again.
test('plugins: the file lock card keeps its question when the save fails', async ({ browser }) => {
	const page = await (await browser.newContext({ viewport: { width: 390, height: 844 } })).newPage();
	await signIn(page, owner());
	const ov = { ...fake, blocklist_stale: false, no_file_lock: true, file_lock_reason: 'blocked', allow_no_file_lock: false, no_file_lock_asked: false };
	await page.route('**/api/v1/plugins**', async (route) => {
		if (route.request().method() === 'GET') return route.fulfill({ json: ov });
		return route.fulfill({ status: 500, json: { error: 'disk full' } });
	});
	await page.goto('/add-ons');
	const card = page.getByTestId('plugins-nolock');
	await card.getByRole('button', { name: 'Allow' }).click();
	await expect(card.getByRole('button', { name: 'Allow' })).toBeEnabled();
	await expect(card).toContainText('Let signed plugins run with the other safety limits?');
	await page.context().close();
});

// No delegated cgroup (Docker's default read-only /sys/fs/cgroup): the plugin's window says the caps it asks for aren't in force (#1072).
for (const width of [1280, 390]) {
	test(`plugins: caps not in force note at ${width}`, async ({ browser }) => {
		const page = await (await browser.newContext({ viewport: { width, height: 844 } })).newPage();
		await signIn(page, owner());
		let noCaps = false;
		const withCaps = { ...fake, blocklist_stale: false, plugins: fake.plugins.map((p) => (p.id === 'mcp-server' ? { ...p, resources: { memory_mib: 512 } } : p)) };
		await page.route('**/api/v1/plugins', (route) => route.fulfill({ json: { ...withCaps, no_caps: noCaps } }));
		for (const on of [false, true]) {
			noCaps = on;
			await page.goto('/add-ons');
			await page.getByRole('button', { name: 'Open MCP Server' }).click();
			await page.getByTestId('plugin-detail').getByRole('tab', { name: /Can access/ }).click();
			const scopes = page.getByTestId('plugin-detail').getByTestId('plugin-reach');
			await expect(scopes).toContainText('Asks for 512 MiB of memory');
			await expect(scopes.getByTestId('plugin-no-caps')).toHaveCount(on ? 1 : 0);
			if (on) await expect(scopes.getByTestId('plugin-no-caps')).toContainText("These limits aren't in force");
			await scopes.scrollIntoViewIfNeeded();
			await page.screenshot({ path: test.info().outputPath(`caps-${on ? 'off' : 'on'}-${width}.png`) });
			await page.keyboard.press('Escape');
		}
		await page.context().close();
	});
}

// Settings > Remote access without Tailscale: one line and a button to Plugins.
for (const width of [1280, 375]) {
	test(`plugins: remote access page without Tailscale at ${width}`, async ({ browser }) => {
		const page = await (await browser.newContext({ viewport: { width, height: 844 } })).newPage();
		await signIn(page, owner());
		await withFake(page, []);
		await page.goto('/settings/remote-access');
		await expect(page.getByRole('heading', { name: 'Remote access', level: 1 })).toBeVisible();
		const box = page.getByTestId('remote-needs-plugin');
		await expect(box).toContainText('Remote access uses the Tailscale plugin.');
		await expect(page.getByTestId('remote-access')).toHaveCount(0);
		await noSidewaysScroll(page);
		await page.screenshot({ path: test.info().outputPath(`remote-none-${width}.png`), fullPage: true });
		await box.getByRole('link', { name: 'Go to Add-ons' }).click();
		await expect(page).toHaveURL(/\/add-ons$/);
		await expect(page.getByTestId('plugin-row').first()).toBeVisible();
		await expect(page.getByRole('link', { name: 'Remote access settings' })).toHaveCount(0);
		await page.context().close();
	});
}

// Remote access card on Settings > Remote access: a mocked Tailscale status, the sign-in
// link and QR, the 5 s refresh to Connected with its facts, Disconnect and Sign out.
for (const width of [1280, 375]) {
	test(`plugins: remote access card at ${width}`, async ({ browser }) => {
		const page = await (await browser.newContext({ viewport: { width, height: 844 } })).newPage();
		await signIn(page, owner());
		// Remote access is for a plugin granted network.forward.
		const ov = { ...fake, blocklist_stale: false, plugins: [{ ...fake.plugins[0], installed: true, installed_version: '1.2.0', running: true, enabled: true, access: { hosts: ['controlplane.tailscale.com'], folders: ['tailscale'], actions: ['network.forward'] } }] };
		let status: Record<string, unknown> = {
			state: 'waiting_for_sign_in',
			login_url: 'https://login.tailscale.com/a/e2e',
			login_qr: ['1110111', '1010101', '1110111', '0000000', '1110111', '1010101', '1110111'],
			last_updated: new Date().toISOString()
		};
		const calls: string[] = [];
		await page.route('**/api/v1/plugins**', async (route) => {
			const r = route.request();
			const path = new URL(r.url()).pathname;
			if (r.method() === 'GET') return route.fulfill({ json: path.endsWith('/tailscale/remote/status') ? status : ov });
			calls.push(`${r.method()} ${path}`);
			return route.fulfill({ json: path.endsWith('/tailscale/remote/signout') ? { signed_out: true, removed_remotely: false } : { ok: true } });
		});
		await page.goto('/add-ons');
		await expect(page.getByTestId('remote-access')).toHaveCount(0);
		await page.getByTestId('plugin-row').first().getByRole('button', { name: 'Open Tailscale' }).click();
		await page.getByTestId('plugin-detail').getByRole('link', { name: 'Tailscale settings' }).click();
		await expect(page).toHaveURL(/\/settings\/remote-access(\?plugin=tailscale)?$/);
		const card = page.getByTestId('remote-access');
		await expect(page.getByRole('heading', { name: 'Remote access', level: 1 })).toBeVisible();
		await expect(card).toContainText('Waiting for sign-in');
		await expect(card.getByRole('button', { name: 'Connect to Tailscale' })).toBeVisible();
		await expect(card.getByRole('button', { name: 'Disconnect' })).toHaveCount(0);
		await expect(card.getByRole('button', { name: 'Sign out' })).toHaveCount(0);
		await expect(card.getByRole('img', { name: 'QR code for the Tailscale sign-in link' })).toBeVisible();
		await noSidewaysScroll(page);
		await page.screenshot({ path: test.info().outputPath(`remote-signin-${width}.png`), fullPage: true });

		status = {
			state: 'connected',
			tsnet_name: 'holyarrs.tail1234.ts.net',
			tailscale_version: '1.90.0',
			last_updated: new Date().toISOString(),
			login_expiry: new Date(Date.now() + 90 * 864e5).toISOString(),
			connection: 'direct'
		};
		await expect(card).toContainText('Connected', { timeout: 8000 });
		await expect(card).toContainText('holyarrs.tail1234.ts.net');
		await expect(card).toContainText('1.90.0');
		await expect(card).toContainText('Direct');
		await expect(card.getByRole('button', { name: 'Connect to Tailscale' })).toHaveCount(0);
		await noSidewaysScroll(page);
		await page.screenshot({ path: test.info().outputPath(`remote-connected-${width}.png`), fullPage: true });

		await card.getByRole('button', { name: 'Disconnect' }).click();
		await expect.poll(() => calls).toContain('POST /api/v1/plugins/tailscale/stop');
		await card.getByRole('button', { name: 'Sign out' }).click();
		const ask = page.getByRole('dialog', { name: 'Sign out of Tailscale?' });
		await ask.getByRole('button', { name: 'Cancel' }).click();
		await expect(ask).toBeHidden();
		expect(calls).not.toContain('POST /api/v1/plugins/tailscale/remote/signout');
		await card.getByRole('button', { name: 'Sign out' }).click();
		await ask.getByRole('button', { name: 'Sign out' }).click();
		await expect.poll(() => calls).toContain('POST /api/v1/plugins/tailscale/remote/signout');
		await expect(card.getByTestId('remote-notice')).toHaveText("Signed out here. Remove the device in Tailscale's admin page too.");
		await page.context().close();
	});
}

// Tailscale Funnel for cloud AI apps (#1604): off by default; turning on asks first;
// Tailscale's refusal names the missing step; once on, the public AI address with Copy.
for (const width of [1280, 390]) {
	test(`plugins: AI apps from the internet at ${width}`, async ({ browser }) => {
		const page = await (await browser.newContext({ viewport: { width, height: 844 } })).newPage();
		await signIn(page, owner());
		const ov = { ...fake, blocklist_stale: false, plugins: [{ ...fake.plugins[0], installed: true, installed_version: '1.2.0', running: true, enabled: true, access: { hosts: ['controlplane.tailscale.com'], folders: ['tailscale'], actions: ['network.forward'] } }] };
		const base = { state: 'connected', tsnet_name: 'holyarrs.tail1234.ts.net', tailscale_version: '1.104.7', last_updated: new Date().toISOString(), connection: 'relayed', https: true };
		let status: Record<string, unknown> = { ...base, funnel: 'off', funnel_wanted: false };
		const sent: unknown[] = [];
		await page.route('**/api/v1/settings/ai', (route) => route.fulfill({ json: { enabled: false } }));
		await page.route('**/api/v1/plugins**', async (route) => {
			const r = route.request();
			const path = new URL(r.url()).pathname;
			if (r.method() === 'GET') return route.fulfill({ json: path.endsWith('/tailscale/remote/status') ? status : ov });
			if (path.endsWith('/remote/funnel')) {
				const on = r.postDataJSON().on;
				sent.push(on);
				status = on ? { ...base, funnel: 'not_allowed', funnel_error: 'Funnel not available', funnel_wanted: true } : { ...base, funnel: 'off', funnel_wanted: false };
				return route.fulfill({ json: { funnel_wanted: on } });
			}
			return route.fulfill({ json: { ok: true } });
		});
		await page.goto('/settings/remote-access');
		const card = page.getByTestId('remote-access');
		const sw = card.getByTestId('remote-funnel-switch');
		await expect(card.getByTestId('remote-funnel')).toContainText('Let AI apps connect from the internet');
		await expect(sw).not.toBeChecked();
		await expect(card.getByTestId('remote-funnel-address')).toHaveCount(0);
		await page.screenshot({ path: test.info().outputPath(`funnel-off-${width}.png`), fullPage: true });

		// Turning on asks first; Cancel leaves it off.
		await sw.click();
		const ask = page.getByRole('dialog', { name: 'Let AI apps connect from the internet?' });
		await expect(ask).toContainText('Anyone on the internet will be able to reach the AI connection');
		await expect(sw).not.toBeChecked();
		await page.screenshot({ path: test.info().outputPath(`funnel-confirm-${width}.png`) });
		await ask.getByRole('button', { name: 'Cancel' }).click();
		expect(sent).toEqual([]);
		await sw.click();
		await ask.getByRole('button', { name: 'Turn on' }).click();
		await expect.poll(() => sent).toEqual([true]);
		await expect(ask).toBeHidden();
		// Tailscale refused: the missing step, and AI connections are off.
		await expect(card.getByTestId('remote-funnel-why')).toContainText('add the "funnel" attribute');
		await expect(card.getByTestId('remote-funnel-ai-off')).toContainText('AI connections are off');
		await expect(sw).toBeChecked();
		await noSidewaysScroll(page);
		await page.screenshot({ path: test.info().outputPath(`funnel-refused-${width}.png`), fullPage: true });

		// Allowed: the public AI address to paste into the app.
		status = { ...base, funnel: 'on', funnel_wanted: true };
		await expect(card.getByTestId('remote-funnel-address')).toHaveText('https://holyarrs.tail1234.ts.net/mcp', { timeout: 8000 });
		await expect(card.getByRole('button', { name: 'Copy address' })).toBeVisible();
		await noSidewaysScroll(page);
		await page.screenshot({ path: test.info().outputPath(`funnel-on-${width}.png`), fullPage: true });

		// Off needs no question.
		await sw.click();
		await expect.poll(() => sent).toEqual([true, false]);
		await expect(card.getByTestId('remote-funnel-address')).toHaveCount(0);
		await page.context().close();
	});
}

// Settings > AI apps: an AI key's tick boxes (mocked keys API). The first four start ticked,
// mcp_groups goes with the new key, and the list shows each key's boxes in short form.
for (const width of [1280, 375]) {
	test(`ai key: tick boxes and list at ${width}`, async ({ browser }) => {
		const page = await (await browser.newContext({ viewport: { width, height: 844 } })).newPage();
		await signIn(page, owner());
		const now = new Date().toISOString();
		const keys = [{ id: 1, label: 'Old app', hint: 'ab12', created_at: now, scopes: ['mcp'], mcp_groups: ['see', 'add', 'control', 'settings', 'delete', 'admin'] }];
		const sent: Record<string, unknown>[] = [];
		// AI apps are held back in this build; let the page show.
		await page.route('**/api/v1/auth/me', async (route) => {
			const me = await (await route.fetch()).json();
			return route.fulfill({ json: { ...me, held: (me.held ?? []).filter((f: string) => f !== 'ai_apps') } });
		});
		await page.route('**/api/v1/settings/ai', (route) => route.fulfill({ json: { enabled: true } }));
		const edits: unknown[] = [];
		await page.route('**/api/v1/auth/keys/*', async (route) => {
			const body = route.request().postDataJSON();
			edits.push(body);
			return route.fulfill({ json: { id: 1, label: 'Old app', mcp_groups: body.mcp_groups } });
		});
		await page.route('**/api/v1/auth/keys', async (route) => {
			const r = route.request();
			if (r.method() === 'GET') return route.fulfill({ json: { keys } });
			const body = r.postDataJSON();
			sent.push(body);
			keys.push({ id: 2, label: body.label, hint: 'cd34', created_at: now, scopes: body.scopes, mcp_groups: body.mcp_groups });
			return route.fulfill({ json: { id: 2, key: 'hak_e2e_fake_key_value', label: body.label } });
		});
		await page.goto('/settings/ai');
		await expect(page.getByTestId('ai-key-groups')).toHaveText(['Can: See · Add · Downloads · Settings · Delete · Admin']);
		await page.getByText('Make a key by hand').click();
		const form = page.getByTestId('ai-key-groups-form');
		for (const name of ['See library and activity', 'Add and request', 'Control downloads', 'Change settings']) await expect(form.getByRole('checkbox', { name })).toBeChecked();
		await expect(form.getByRole('checkbox', { name: 'Delete' })).not.toBeChecked();
		await expect(form.getByRole('checkbox', { name: /^Admin/ })).not.toBeChecked();
		await expect(form).toContainText('Lets the AI manage users, keys and backups.');
		await expect(form.getByRole('checkbox', { name: /^Approve requests/ })).not.toBeChecked();
		await expect(form).toContainText('You can change these later from the key list.');
		await form.getByRole('checkbox', { name: 'Change settings' }).uncheck();
		await form.getByRole('checkbox', { name: 'Delete' }).check();
		await noSidewaysScroll(page);
		await page.screenshot({ path: test.info().outputPath(`ai-key-groups-${width}.png`), fullPage: true });
		await page.getByLabel('Key name').fill('Claude Desktop');
		await page.getByRole('button', { name: 'Make an AI key' }).click();
		await expect.poll(() => sent).toEqual([{ label: 'Claude Desktop', scopes: ['mcp'], mcp_groups: ['see', 'add', 'control', 'delete'] }]);
		await expect(page.getByTestId('ai-key-groups')).toHaveText(['Can: See · Add · Downloads · Settings · Delete · Admin', 'Can: See · Add · Downloads · Delete']);
		// The boxes go back to the defaults for the next key.
		await expect(form.getByRole('checkbox', { name: 'Change settings' })).toBeChecked();
		await expect(form.getByRole('checkbox', { name: 'Delete' })).not.toBeChecked();
		// Change an existing key's boxes: drop Admin, add Approve requests.
		await page.getByRole('button', { name: 'Change what Old app may do' }).click();
		const edit = page.getByTestId('ai-key-edit-form');
		await expect(edit.getByRole('checkbox', { name: /^Admin/ })).toBeChecked();
		await edit.getByRole('checkbox', { name: /^Admin/ }).uncheck();
		await edit.getByRole('checkbox', { name: /^Approve requests/ }).check();
		await noSidewaysScroll(page);
		await page.screenshot({ path: test.info().outputPath(`ai-key-edit-${width}.png`), fullPage: true });
		await page.getByRole('button', { name: 'Save' }).click();
		await expect.poll(() => edits).toEqual([{ mcp_groups: ['see', 'add', 'control', 'settings', 'delete', 'approve'] }]);
		await expect(page.getByTestId('ai-key-groups').first()).toHaveText('Can: See · Add · Downloads · Settings · Delete · Approve');
		await page.context().close();
	});
}

// The card and dialog templates hold whatever authors type: long and one-word names, 1 to 8+ access lines,
// long hosts and versions, huge and missing numbers, German and Arabic. Every card's footer sits at the same
// height and stays one line; the window's facts line wraps but never runs off the side.
const stress = (() => {
	const base = { installed: false, running: false, enabled: false, updated: '2026-11-18', repo: 'https://github.com/CoderLuii/holyarrs-a-very-long-repository-name-for-tests', support_email: 'support@holyarrs.com', size: 2_500_000 };
	return [
		{ ...base, id: 'ultra', version: '10.20.300-beta.1', name: 'Ultra Extended Metadata Synchronisation', author: 'a-very-long-author-name-for-tests', developers: ['CoderLuii', 'HolyArrs', 'octocat'], description: 'Keeps every piece of metadata in your library aligned with several outside catalogues, including artwork, cast lists, ratings and plots in many languages.', reaches_app: true, access: { hosts: ['api.example-catalogue-one.net', 'images.example-catalogue-two.org'], folders: ['metadata', 'cache'], actions: ['library.read', 'watched.write', 'activity.read', 'requests.create', 'requests.read', 'custom.vendor-action'] }, stats: { downloads: 1_234_567, stars: 45_678, listed: new Date().toISOString().slice(0, 10) } },
		{ ...base, id: 'ok', version: '1.0.0', name: 'Ok', author: 'HolyArrs', description: 'Tiny.', access: null },
		{ ...base, id: 'host', version: '2.3.1', name: 'Long Host Relay', author: 'CoderLuii', description: 'Sends events to one very long web address.', access: { hosts: ['relay-endpoint.a-really-long-subdomain-name.example-hosting-provider-cloud.net'], folders: [], actions: [] }, stats: { downloads: 7 } },
		{ ...base, id: 'de', version: '0.9.0', name: 'Untertitel-Synchronisierungswerkzeug', author: 'CoderLuii', description: 'Synchronisiert Untertitel automatisch mit der Tonspur und korrigiert Zeitverschiebungen.', access: { hosts: ['untertitel-datenbank.beispiel.de'], folders: ['untertitel'], actions: ['library.read'] }, stats: { downloads: 4321, stars: 3 } },
		{ ...base, id: 'ar', version: '1.1.0', name: 'Ù…Ø²Ø§Ù…Ù†Ø© Ø§Ù„Ù…ÙƒØªØ¨Ø©', author: 'CoderLuii', description: 'ÙŠØ­Ø§ÙØ¸ Ø¹Ù„Ù‰ Ù…ÙƒØªØ¨ØªÙƒ Ù…ØªØ²Ø§Ù…Ù†Ø© Ù…Ø¹ Ø®Ø¯Ù…Ø© Ø§Ù„Ù…Ø´Ø§Ù‡Ø¯Ø© Ø¹Ø¨Ø± Ø§Ù„Ø¥Ù†ØªØ±Ù†Øª ÙˆÙŠØ¶ÙŠÙ Ø§Ù„Ø·Ù„Ø¨Ø§Øª Ø§Ù„Ø¬Ø¯ÙŠØ¯Ø© ØªÙ„Ù‚Ø§Ø¦ÙŠÙ‹Ø§.', access: { hosts: [], folders: [], actions: ['library.read', 'requests.create'] }, stats: { downloads: 640, stars: 41 } }
	];
})();
for (const [width, height, scheme] of [[1920, 1080, 'light'], [1530, 860, 'dark'], [1366, 768, 'light'], [1280, 800, 'dark'], [1024, 768, 'light'], [768, 1024, 'dark'], [390, 844, 'light']] as const) {
	for (const view of ['cards', 'large']) {
		test(`plugins: card template holds odd text in ${view} at ${width} ${scheme}`, async ({ browser }) => {
			const page = await (await browser.newContext({ viewport: { width, height }, colorScheme: scheme })).newPage();
			await signIn(page, owner());
			await page.addInitScript((v) => localStorage.setItem('plugins.view', v), view);
			await page.route('**/api/v1/plugins**', (route) => route.fulfill({ json: { ...fake, plugins: stress } }));
			await page.goto('/add-ons');
			await page.evaluate((v) => localStorage.setItem('plugins.view', v), view);
			await page.reload();
			await expect(page.getByTestId('plugin-card-foot')).toHaveCount(stress.length);
			const m = await page.getByTestId('plugin-row').evaluateAll((rows) =>
				rows.map((r) => {
					const f = r.querySelector('[data-testid=plugin-card-foot]')!;
					const st = f.querySelector('.st')!.getBoundingClientRect();
					const chips = [...f.querySelectorAll<HTMLElement>('.chip')].filter((c) => c.offsetWidth > 0).map((c) => Math.round(c.getBoundingClientRect().top));
					return { off: Math.round(f.getBoundingClientRect().top - r.getBoundingClientRect().top), h: Math.round(f.getBoundingClientRect().height), btnTop: Math.round(st.top), chipTops: new Set(chips).size, overflow: f.scrollWidth - f.clientWidth };
				})
			);
			expect(new Set(m.map((x) => x.off)).size, JSON.stringify(m)).toBe(1);
			for (const x of m) {
				// Touch screens keep a 44px footer in Large.
				expect(x.h).toBeLessThanOrEqual(view === 'large' && width < 768 ? 44 : 34);
				expect(x.chipTops).toBeLessThanOrEqual(1);
				expect(x.overflow).toBeLessThanOrEqual(1);
			}
			// Footer chips: no empty pill, none clipped (only a truly long version may shorten), the row never overflows
			// (fitChips lets one rounded pixel go, at most 1.5 px of a pill's own padding),
			// and the grid's columns fit the content width.
			const chipCheck = () => page.locator('[data-testid=plugin-card-foot] .chips').evaluateAll((rows) =>
				rows.flatMap((row) => {
					const bad: string[] = [];
					if (row.scrollWidth > row.clientWidth + 1) bad.push(`row ${row.scrollWidth}>${row.clientWidth}`);
					for (const c of row.querySelectorAll<HTMLElement>('.chip')) {
						if (c.hidden || c.offsetWidth === 0) continue;
						if (!c.textContent?.trim()) bad.push('empty chip');
						if (c.scrollWidth > c.clientWidth + 1 || c.getBoundingClientRect().right > row.getBoundingClientRect().right + 1.5) bad.push(`clipped ${c.textContent}`);
					}
					return bad;
				})
			);
			await expect.poll(chipCheck).toEqual([]);
			await expect(page.locator('[data-testid=plugin-row][data-id=ok] [data-testid=plugin-downloads]')).toHaveCount(0);
			// The version is never shortened, on any card.
			const cut = await page.locator('[data-testid=plugin-row] .vchip').evaluateAll((vs) => vs.filter((v) => v.scrollWidth > v.clientWidth + 1).map((v) => v.textContent));
			expect(cut).toEqual([]);
			await expect(page.getByTestId('plugin-row').filter({ hasText: '10.20.300-beta.1' }).first()).toBeVisible();
			// A name too long to share its line with the New tag keeps two full lines; the tag moves under it.
			const names = await page.locator('[data-testid=plugin-row] .pname').evaluateAll((hs) => hs.filter((h) => h.scrollHeight > h.clientHeight + 1).map((h) => h.textContent));
			expect(names).toEqual([]);
			await expect(page.locator('[data-testid=plugin-row][data-id=ultra] .tag.new').filter({ visible: true })).toHaveCount(1);
			const grid = await page.getByTestId('plugins-grid').first().evaluate((g) => {
				const list = g.parentElement!.getBoundingClientRect();
				return Math.max(...[...g.children].map((c) => c.getBoundingClientRect().right)) - list.right;
			});
			expect(grid).toBeLessThanOrEqual(1);
			// The action pill is 32 px, the same as the dialog buttons.
			for (const b of await page.locator('[data-testid=plugin-card-foot] .st button').all()) expect(Math.round((await b.boundingBox())!.height)).toBe(32);
			// The date keeps its year.
			await expect(page.getByTestId('plugin-card-updated').first()).toContainText('2026');
			await noSidewaysScroll(page);
			await page.screenshot({ path: test.info().outputPath(`stress-${view}-${width}.png`), fullPage: true });
			if (view === 'large') return;
			for (const p of stress) {
				await page.goto(`/add-ons#${p.id}`);
				const chips = page.getByTestId('plugin-detail').getByTestId('plugin-chips');
				await expect(chips).toBeVisible();
				// The facts line may wrap; it never runs off the side.
				expect(await chips.evaluate((c) => c.scrollWidth - c.clientWidth), p.id).toBeLessThanOrEqual(0);
				for (const b of await page.getByTestId('plugin-acts').locator('.ui-btn').all()) expect(Math.abs((await b.boundingBox())!.height - (width < 768 ? 40 : 32))).toBeLessThanOrEqual(1.5);
			}
		});
	}
}

// With no plugins listed, Add and the filter/view menu still show. Languages have their own tab, not a card here.
for (const [width, height] of [[1280, 800], [390, 844]] as const) {
	test(`plugins: Add and view tools with no plugins at ${width}`, async ({ browser }) => {
		const page = await (await browser.newContext({ viewport: { width, height } })).newPage();
		await signIn(page, owner());
		await page.route('**/api/v1/plugins**', (route) => route.fulfill({ json: { ...fake, plugins: [] } }));
		await page.goto('/add-ons');
		await expect(page.getByTestId('plugins-add').first()).toBeVisible();
		await expect(page.getByTestId('plugins-filter').first()).toBeVisible();
		await expect(page.getByText('Language Packs')).toHaveCount(0);
		await noSidewaysScroll(page);
		await page.screenshot({ path: test.info().outputPath(`no-plugins-${width}.png`), fullPage: true });
		await page.context().close();
	});
}

// The Languages tab: every language with its button, and the search narrows them.
const langCodes = ['ar', 'bg', 'bn', 'bs', 'ca', 'cs', 'da', 'de', 'el', 'en', 'es', 'es-419', 'et', 'eu', 'fa', 'fi', 'fil', 'fr', 'he', 'hi', 'hr', 'hu', 'id', 'is', 'it', 'ja', 'ko', 'lt', 'lv', 'ml', 'ms', 'nb', 'nl', 'pl', 'pt-br', 'pt-pt', 'ro', 'ru', 'sk', 'sl', 'sr', 'sv', 'ta', 'te', 'th', 'tr', 'uk', 'vi', 'zh-cn', 'zh-tw', 'ur', 'ps', 'mr', 'gu', 'kn', 'pa', 'ne', 'si', 'my', 'km', 'am', 'sw', 'zu', 'af', 'uz', 'kk', 'az', 'ka', 'hy', 'mn', 'sq', 'mk', 'gl', 'cy', 'fr-ca', 'be', 'ga', 'lb', 'mt', 'nn', 'eo', 'ku', 'ky', 'lo', 'tg', 'as', 'ceb', 'jv', 'or', 'su', 'ht', 'ckb', 'mg', 'gd', 'sd', 'ha', 'ig', 'so', 'xh', 'yo'];
for (const [width, height] of [[1440, 900], [390, 844]] as const) {
	test(`add-ons: the Languages tab at ${width}x${height}`, async ({ browser }) => {
		const page = await (await browser.newContext({ viewport: { width, height } })).newPage();
		await signIn(page, owner());
		await page.route('**/api/v1/plugins**', (route) => route.fulfill({ json: { ...fake, plugins: [] } }));
		await page.route('**/api/v1/languages', (route) =>
			route.fulfill({ json: { languages: langCodes.map((code, i) => ({ code, state: code === 'en' ? 'built_in' : i % 9 === 1 ? 'installed' : 'available', size: 180_000 + i * 1000 })) } })
		);
		await page.goto('/add-ons');
		await page.getByTestId('addons-tabs').getByRole('link', { name: 'Languages' }).click();
		await expect(page).toHaveURL(/\/add-ons\/languages$/);
		await expect(page.getByTestId('addons-tabs').locator('[aria-current=page]')).toHaveText('Languages');
		const rows = page.getByTestId('language-row');
		await expect(rows).toHaveCount(langCodes.length);
		await expect(page.getByTestId('language-install').first()).toBeVisible();
		// Kurdish and Esperanto belong to no country.
		for (const [id, country] of [['ku', ''], ['eo', ''], ['lo', 'Laos'], ['tg', 'Tajikistan']]) await expect(page.locator(`[data-testid=language-row][data-id=${id}] .local`)).toHaveText(country);
		await page.waitForTimeout(400);
		await page.screenshot({ path: test.info().outputPath(`languages-tab-${width}.png`) });
		// No language name or sub-line is ever cut short.
		const cut = await page.locator('[data-testid=language-row] .names, [data-testid=language-row] .local').evaluateAll((els) => els.filter((e) => e.scrollWidth > e.clientWidth + 1 || e.scrollHeight > e.clientHeight + 1).map((e) => e.textContent));
		expect(cut, 'cut-off language names').toEqual([]);
		// Always the list, as on Plugins and Themes; the filter menu has no View part.
		await expect(page.getByTestId('languages-list')).toBeVisible();
		await noSidewaysScroll(page);
		// Add a language: the guide, the language files and the word list, and a prompt that names the hosted guide.
		await page.getByRole('button', { name: 'Add a language' }).click();
		const addSheet = page.getByTestId('plugins-add-sheet');
		const repo = 'https://github.com/HolyArrs/HolyArrs-Languages';
		await addSheet.getByTestId('plugins-add-dev').click();
		await expect(addSheet.getByTestId('plugins-add-guide')).toHaveAttribute('href', `${repo}/blob/main/docs/making-languages.md`);
		await expect(addSheet.getByTestId('plugins-add-template')).toHaveAttribute('href', `${repo}/tree/main/languages`);
		await expect(addSheet.getByTestId('plugins-add-glossary')).toHaveAttribute('href', `${repo}/blob/main/docs/glossary.md`);
		await addSheet.getByTestId('plugins-add-ai').click();
		await expect(addSheet.getByTestId('plugins-add-prompt')).toContainText('Read https://holyarrs.com/ai/language.md, then help me');
		await noSidewaysScroll(page);
		await page.keyboard.press('Escape');
		await expect(addSheet).toBeHidden();
		await page.locator('input[placeholder="Search languages"]:visible').fill('german');
		await expect(rows).toHaveCount(1);
		await expect(rows).toContainText('Deutsch');
		await page.context().close();
	});

	test(`add-ons: the Indexers tab at ${width}x${height}`, async ({ browser }) => {
		test.setTimeout(60_000);
		const page = await (await browser.newContext({ viewport: { width, height } })).newPage();
		await signIn(page, owner());
		const sent: { site?: string }[] = [];
		await page.route('**/api/v1/sources', (route) => {
			if (route.request().method() === 'GET') return route.fulfill({ json: { sources: [{ id: 4, name: 'YTS', protocol: 'torrent', format: 'site', site: 'yts', url: 'https://yts.example', api_key: '', use_for: { feed: true, auto_search: true, hand_search: true }, kinds: null, categories: null, priority: 25, limits: {}, enabled: true, health: { state: 'working', text: 'Working' }, summary: { last_success: null, last_failure: null, calls_24h: 0, failures_24h: 0, avg_ms_24h: 0 } }] } });
			sent.push(route.request().postDataJSON());
			return route.fulfill({ status: 201, json: { id: 9, name: 'Knaben', site: 'knaben' } });
		});
		// No site ships with HolyArrs, so the list comes from the sample cards.
		const dir = join(import.meta.dirname, '../../backend/internal/sources/testdata/cards');
		const cards = readdirSync(dir).map((f) => JSON.parse(readFileSync(join(dir, f), 'utf8')));
		const sites = cards.map((c) => ({ id: c.id, name: c.name, url: c.addresses[0], private: c.private, sign_in: c.sign_in.type, user: c.sign_in.user, kinds: c.kinds, ...c.pacing }));
		await page.route('**/api/v1/sources/sites*', (route) => route.fulfill({ json: { sites, facts: Object.fromEntries(cards.map((c) => [c.id, { about: c.about, languages: c.languages }])), status: {} } }));
		await page.route('**/api/v1/sources/9/test', (route) => route.fulfill({ json: { ok: true, text: 'ok' } }));
		await page.goto('/add-ons');
		await page.getByTestId('addons-tabs').getByRole('link', { name: 'Indexers' }).click();
		await expect(page).toHaveURL(/\/add-ons\/indexers$/);
		const row = (id: string) => page.locator(`[data-testid=site-row][data-id="${id}"]`);
		await expect(row('yts').getByRole('link')).toHaveAttribute('href', /\/settings\/sources\/4$/);
		await row('knaben').getByRole('button', { name: 'Add Knaben' }).click();
		await expect(row('knaben').getByRole('link', { name: 'Knaben: Added' })).toBeFocused();
		expect(sent.map((x) => x.site)).toEqual(['knaben']);
		await page.waitForTimeout(400);
		await page.screenshot({ path: test.info().outputPath(`indexers-tab-${width}.png`) });
		// Always the list, as on Plugins and Themes; the filter menu has no View part.
		await expect(page.getByTestId('indexers-list')).toBeVisible();
		await noSidewaysScroll(page);
		await page.locator('input[placeholder="Search indexers"]:visible').fill('nyaa');
		await expect(page.getByTestId('site-row')).toHaveCount(1);
		await page.locator('input[placeholder="Search indexers"]:visible').fill('');
		// A site that asks for an account opens the add form with it filled in.
		await row('iptorrents').getByRole('link', { name: 'Add IPTorrents' }).click();
		await expect(page.locator('#so-site')).toHaveValue('iptorrents');
		await page.context().close();
	});
}

// The plugin window's Logs button opens Settings > Logs filtered on the plugin id (#1473): the id matches both the
// plugin's own output (plugin <id>: ...) and the app's note on why it stopped (plugins: <id> stopped on its own ...).
test('plugins: Logs opens filtered on the plugin id', async ({ browser }) => {
	const page = await (await browser.newContext({ viewport: { width: 390, height: 844 } })).newPage();
	await signIn(page, owner());
	const asked = page.waitForRequest((r) => r.url().includes('/api/v1/logs?') && new URL(r.url()).searchParams.get('q') === 'failed-start');
	await page.goto('/settings/logs?q=failed-start');
	await asked;
	await expect(page.locator('#lg-q')).toHaveValue('failed-start');
	await page.context().close();
});

// Guard: every plugin window fits one desktop screen. A heavy plugin (long description, many scopes, folders,
// approvals and settings) opens each window at 1440x900 and 1280x800; nothing in the open window may scroll.
// New plugin windows use the shared fit layout (app.css .fit-grid / .fit-clamp), so this test covers them too.
const heavy = {
	id: 'heavy', version: '12.34.56', installed: true, installed_version: '12.34.56', running: true, enabled: true, name: 'Heavy Everything Plugin With A Long Name',
	author: 'CoderLuii', developers: ['CoderLuii', 'HolyArrs', 'octocat'], updated: '2026-11-18', size: 9_800_000,
	repo: 'https://github.com/HolyArrs/HolyArrs-Plugins', support_email: 'support@holyarrs.com', reaches_app: true,
	description: 'Does a great many things for your library, downloads and requests, and explains each of them at length so the text runs long.',
	long_description: Array.from({ length: 6 }, (_, i) => `Paragraph ${i + 1}: this plugin keeps your library, downloads, requests and subtitles in step with several outside services, checks every change twice and writes a full report so you always know what it did and why it did it.`).join('\n'),
	how_it_works: ['Reads your library every hour.', 'Compares it with the outside services.', 'Writes the changes back and keeps a report.'],
	needs_approval: ['host:extra-one.example.net', 'host:extra-two.example.net', 'folder:reports'],
	access: {
		hosts: Array.from({ length: 12 }, (_, i) => `api-${i + 1}.a-long-outside-service-name.example.net`),
		folders: ['reports', 'cache', 'exports', 'imports'],
		actions: ['library.read', 'library.write', 'downloads.read', 'downloads.control', 'requests.read', 'requests.create', 'requests.approve', 'activity.read', 'watched.write', 'settings.read', 'schedules.run', 'subtitles.write']
	},
	installed_access: { hosts: [], folders: [], actions: [] },
	scope_groups: [{ id: 'network', scopes: ['network.forward'], change: true, warnings: ['forward'] }],
	settings: Array.from({ length: 16 }, (_, i) => ({ key: `opt${i}`, label: `Option number ${i + 1} with a longer label`, type: ['text', 'number', 'toggle', 'select', 'secret'][i % 5], options: ['One', 'Two', 'Three'], help: i % 3 ? undefined : 'A short line of help that explains what this option changes.', group: i < 8 ? 'Main' : 'Extra' }))
};
// The window keeps its size when its tabs (Overview, Can access) change, so nothing under them jumps.
async function steadyTabs(page: Page) {
	const win = page.locator('dialog[open]').last();
	const height = async () => (await win.boundingBox())!.height;
	await win.getByRole('tab', { name: 'Overview' }).click();
	const before = await height();
	await win.getByRole('tab', { name: /^Can access/ }).click();
	await expect(win.getByTestId('plugin-reach')).toBeVisible();
	expect(Math.abs((await height()) - before), 'the window jumps between tabs').toBeLessThanOrEqual(1);
	await win.getByRole('tab', { name: 'Overview' }).click();
}
// Every element of the open window that scrolls up and down.
const scrollers = (page: Page) =>
	page.locator('dialog[open]').last().evaluate((root) => [root, ...root.querySelectorAll<HTMLElement>('*')]
		.filter((n) => n.scrollHeight > n.clientHeight + 1 && /auto|scroll/.test(getComputedStyle(n).overflowY))
		.map((n) => `${n.tagName.toLowerCase()}.${[...n.classList].join('.')} ${n.scrollHeight}>${n.clientHeight}`));
async function noScrollIn(page: Page, what: string) {
	expect(await scrollers(page), `${what} scrolls`).toEqual([]);
}
for (const [width, height] of [[1440, 900], [1280, 800], [390, 844]] as const) {
	test(`plugins: every plugin window fits at ${width}x${height}`, async ({ browser }) => {
		const desk = width >= 1024;
		const page = await (await browser.newContext({ viewport: { width, height } })).newPage();
		await signIn(page, owner());
		await page.route('**/api/v1/plugins**', (route) => {
			const url = new URL(route.request().url());
			if (url.pathname.endsWith('/settings')) return route.fulfill({ json: { fields: heavy.settings, values: {}, secrets_set: {} } });
			if (url.pathname.endsWith('/activity')) return route.fulfill({ json: { calls: [], refused: 0, limited: 0 } });
			return route.fulfill({ json: { ...fake, plugins: [heavy] } });
		});
		await page.goto('/add-ons');
		const shot = (n: string) => page.screenshot({ path: test.info().outputPath(`fit-${n}-${width}.png`) });
		// The plugin's own window (About, access, approvals).
		await page.getByTestId('plugin-row').first().locator('.open').click();
		await expect(page.getByTestId('plugin-detail')).toBeVisible();
		await page.waitForTimeout(400);
		await shot('info');
		// The red forwarding warning shows where the access is approved, with its icon.
		await page.getByTestId('plugin-detail').getByRole('tab', { name: 'Choices' }).click();
		await expect(page.getByTestId('approve-warning')).toContainText('Sees everything sent through it');
		// One column: a plugin that asks for everything may scroll, in one place, and Approve can always be reached.
		expect((await scrollers(page)).length, 'scroll areas').toBeLessThanOrEqual(1);
		await steadyTabs(page);
		await page.getByTestId('plugin-approve-save').scrollIntoViewIfNeeded();
		await expect(page.getByTestId('plugin-approve-save')).toBeInViewport({ ratio: 0.95 });
		// Its settings.
		await page.getByTestId('plugin-settings').click();
		await expect(page.getByTestId('plugin-settings-form')).toBeVisible();
		await page.waitForTimeout(400);
		await shot('settings');
		if (desk) await noScrollIn(page, 'settings');
		await page.keyboard.press('Escape');
		// Add a plugin, with the AI prompt open.
		await page.getByTestId('plugins-add').first().getByRole('button').click();
		await page.getByTestId('plugins-add-ai').click();
		await page.waitForTimeout(400);
		await shot('add');
		if (desk) await noScrollIn(page, 'add sheet');
		await page.keyboard.press('Escape');
		await noSidewaysScroll(page);
		await page.context().close();
	});
}

// The card's Install on a developer plugin installs from the developer folder, not the signed list.
for (const [width, height] of [[1280, 800], [390, 844]]) {
	test(`plugins: card Install on a developer plugin uses dev-install at ${width}`, async ({ browser }) => {
		const page = await (await browser.newContext({ viewport: { width, height } })).newPage();
		await signIn(page, owner());
		const ov = { ...fake, blocklist_stale: false, dev_mode: true, dev_dir: '/config/plugins/_dev', plugins: [{ id: 'subtitle-log', version: '0.1.0', installed: false, running: false, enabled: false, dev: true, access: { hosts: [], folders: [], actions: [] } }, { id: 'broken-dev', version: '0.1.0', installed: false, running: false, enabled: false, dev: true, dev_error: 'plugin.json is missing', access: { hosts: [], folders: [], actions: [] } }] };
		const calls: string[] = [];
		await page.route('**/api/v1/plugins**', async (route) => {
			const r = route.request();
			if (r.method() === 'GET') return route.fulfill({ json: ov });
			calls.push(`${r.method()} ${new URL(r.url()).pathname}`);
			return route.fulfill({ json: { ok: true } });
		});
		await page.goto('/add-ons');
		await page.locator('[data-testid="plugin-row"][data-id="subtitle-log"]').getByTestId('plugin-card-install').click();
		await page.getByTestId('plugin-detail').getByTestId('plugin-dev-install').click();
		await expect.poll(() => calls).toContain('POST /api/v1/plugins/subtitle-log/dev-install');
		expect(calls).not.toContain('POST /api/v1/plugins/subtitle-log/install');
		// One whose files can't be read can't be installed from the card either.
		await expect(page.locator('[data-testid="plugin-row"][data-id="broken-dev"]').getByTestId('plugin-card-install')).toBeDisabled();
		await noSidewaysScroll(page);
		await page.context().close();
	});
}

// #1453: a running plugin's page opens from its card (the sidebar lists only pinned ones, #2147), and the
// button follows install, stop and start without a reload.
for (const [width, height] of [[1280, 800], [390, 844]]) {
	test(`plugins: a running plugin's page opens from its card at ${width}`, async ({ browser }) => {
		test.setTimeout(120_000);
		const page = await (await browser.newContext({ viewport: { width, height } })).newPage();
		await signIn(page, owner());
		const calls: string[] = [];
		await withFake(page, calls);
		let running = false;
		page.on('request', (r) => {
			const u = new URL(r.url()).pathname;
			if (r.method() === 'POST' && u.endsWith('/tailscale/install')) running = true;
			if (r.method() === 'POST' && u.endsWith('/tailscale/stop')) running = false;
			if (r.method() === 'POST' && u.endsWith('/tailscale/start')) running = true;
		});
		await page.route('**/api/v1/plugin-pages', (route) => route.fulfill({ json: { pages: running ? [{ plugin: 'tailscale', id: 'status', title: 'Status' }] : [] } }));
		await page.goto('/add-ons');
		const row = page.locator('[data-testid="plugin-row"][data-id="tailscale"]');
		const open = row.getByTestId('plugin-card-open');
		await expect(open).toHaveCount(0);
		await row.getByTestId('plugin-card-install').click();
		await page.getByTestId('plugin-detail').getByTestId('plugin-main-install').click();
		await expect(open).toBeVisible();
		await page.keyboard.press('Escape');
		await expect(page.getByTestId('plugin-detail')).toBeHidden();
		// Open and Stop split one fixed action box (wide Open, narrow pause segment), inside the card.
		const [o, st, c] = await Promise.all([open.boundingBox(), row.getByTestId('plugin-card-stop').boundingBox(), row.boundingBox()]);
		expect(Math.abs(o!.y - st!.y)).toBeLessThanOrEqual(1);
		expect(st!.x).toBeGreaterThan(o!.x);
		expect(Math.round(st!.x + st!.width - o!.x)).toBe(136);
		expect(o!.x).toBeGreaterThanOrEqual(c!.x);
		await noSidewaysScroll(page);
		await page.screenshot({ path: test.info().outputPath(`open-${width}.png`) });
		await row.getByTestId('plugin-card-stop').click();
		await expect(open).toHaveCount(0);
		await row.getByTestId('plugin-card-start').click();
		await expect(open).toBeVisible();
		// Not pinned: the sidebar doesn't get the page.
		await expect(page.locator('a[href$="/add-ons/tailscale/status"]').and(page.locator('[aria-label="Sidebar"] a'))).toHaveCount(0);
		await open.click();
		await expect(page).toHaveURL(/\/add-ons\/tailscale\/status$/);
		await expect(page.getByTestId('plugin-page')).toBeVisible();
		await page.screenshot({ path: test.info().outputPath(`page-${width}.png`) });
		await page.context().close();
	});
}

test('plugins: Build with AI copies the prompt at once', async ({ browser }) => {
	const page = await (await browser.newContext({ viewport: { width: 1280, height: 800 } })).newPage();
	await signIn(page, owner());
	await withFake(page, []);
	await page.goto('/add-ons');
	await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);
	await page.getByTestId('plugins-add').first().getByRole('button').click();
	await page.getByTestId('plugins-add-ai').click();
	await expect(page.getByTestId('plugins-add-ai-panel').getByRole('status')).toHaveText('Prompt copied', { timeout: 2_000 });
});

test('plugins: the Add folder button shows its whole label', async ({ browser }) => {
	const page = await (await browser.newContext({ viewport: { width: 1440, height: 900 } })).newPage();
	await signIn(page, owner());
	await page.route('**/api/v1/plugins**', (route) => route.fulfill({ json: { ...fake, plugins: [heavy] } }));
	await page.goto('/add-ons#heavy');
	const label = page.getByTestId('plugin-folder-add').locator('span');
	await label.scrollIntoViewIfNeeded();
	await page.waitForTimeout(400);
	await page.screenshot({ path: test.info().outputPath('add-folder.png') });
	expect(await label.evaluate((e) => e.scrollWidth - e.clientWidth)).toBeLessThanOrEqual(0);
});

test('plugins: a wrapped facts line never starts with a dot', async ({ browser }) => {
	const page = await (await browser.newContext({ viewport: { width: 1366, height: 768 } })).newPage();
	await signIn(page, owner());
	await page.route('**/api/v1/plugins**', (route) => route.fulfill({ json: { ...fake, plugins: stress } }));
	await page.goto('/add-ons#ultra');
	const facts = page.getByTestId('plugin-chips');
	await expect(facts).toBeVisible();
	await page.waitForTimeout(400);
	await page.screenshot({ path: test.info().outputPath('facts-wrap.png') });
	// A fact that starts a line sits its dot's width outside the window's text, where the dot is clipped away.
	const m = await facts.evaluate((dl) => {
		const edge = dl.parentElement!.getBoundingClientRect().left;
		const ds = [...dl.querySelectorAll('dd')].map((d) => ({ top: Math.round(d.getBoundingClientRect().top), left: d.getBoundingClientRect().left, dot: parseFloat(getComputedStyle(d, '::before').width) }));
		const starts = ds.filter((d, i) => i === 0 || d.top > ds[i - 1].top + 10);
		return { lines: starts.length, off: starts.filter((d) => Math.abs(d.left + d.dot - edge) > 1).length, clip: getComputedStyle(dl).clipPath };
	});
	expect(m.lines, 'the line wraps').toBeGreaterThan(1);
	expect(m.clip).toContain('inset');
	expect(m.off).toBe(0);
});

// A developer plugin shows the most actions; with the no file lock tag they no longer fit beside the name.
for (const [width, height] of [[1440, 900], [1024, 768], [390, 844], [320, 640]] as const) {
	test(`plugins: many actions leave the name readable and the window still at ${width}`, async ({ browser }) => {
		const page = await (await browser.newContext({ viewport: { width, height } })).newPage();
		await signIn(page, owner());
		const ov = { ...fake, blocklist_stale: false, dev_mode: true, no_file_lock: true, file_lock_reason: 'blocked', allow_no_file_lock: true, no_file_lock_asked: true, plugins: [{ id: 'whisper-subtitles', version: '0.4.0', dev: true, installed: true, running: true, enabled: true, name: 'Whisper Subtitles', access: { hosts: [], folders: [], actions: [], events: ['import.done'] }, settings: [{ key: 'model', label: 'Model', type: 'text' }] }] };
		await page.route('**/api/v1/plugins**', (route) => route.fulfill({ json: ov }));
		await page.goto('/add-ons#whisper-subtitles');
		const win = page.getByTestId('plugin-detail');
		await expect(win.getByTestId('plugin-dev-test-event')).toBeVisible();
		await expect(win.getByTestId('plugin-nolock')).toBeVisible();
		await page.waitForTimeout(300);
		await page.screenshot({ path: test.info().outputPath(`many-actions-${width}.png`) });
		const m = await win.evaluate((w) => {
			const box = (e: Element) => e.getBoundingClientRect();
			const hit = (a: DOMRect, b: DOMRect) => a.left < b.right - 1 && b.left < a.right - 1 && a.top < b.bottom - 1 && b.top < a.bottom - 1;
			const name = w.querySelector('.dname')!;
			const close = box(w.querySelector('[data-testid=plugin-detail-close]')!);
			const items = [...w.querySelector('[data-testid=plugin-acts]')!.children].filter((e) => (e as HTMLElement).offsetWidth > 0).map((e) => ({ id: e.getAttribute('data-testid') ?? e.className, r: box(e), cut: e.scrollWidth - e.clientWidth }));
			// The name breaks only between words: as many lines as words at most, never a word split over two.
			const words = (name.textContent ?? '').trim().split(/\s+/).length;
			const lines = Math.round(box(name).height / parseFloat(getComputedStyle(name).lineHeight));
			return {
				sideways: w.scrollWidth - w.clientWidth,
				covered: items.filter((i) => hit(i.r, box(name))).map((i) => i.id),
				underClose: items.filter((i) => hit(i.r, close)).map((i) => i.id),
				outside: items.filter((i) => i.r.right > box(w).right + 1).map((i) => i.id),
				cut: items.filter((i) => i.cut > 1).map((i) => i.id),
				// A button label ends in an ellipsis when its button is squeezed.
				labelCut: [...w.querySelectorAll('[data-testid=plugin-acts] .ui-btn > span')].filter((e) => e.scrollWidth - e.clientWidth > 1).map((e) => e.textContent),
				nameLines: lines,
				words
			};
		});
		expect(m.sideways, 'the window scrolls sideways').toBeLessThanOrEqual(0);
		expect(m.covered, 'actions over the name').toEqual([]);
		expect(m.underClose, 'actions under the close button').toEqual([]);
		expect(m.outside, 'actions past the window edge').toEqual([]);
		expect(m.cut, 'actions with cut text').toEqual([]);
		expect(m.labelCut, 'button labels cut short').toEqual([]);
		expect(m.nameLines, 'the name wraps inside a word').toBeLessThanOrEqual(m.words);
	});
}

test('plugins: the link to the code is called Source code', async ({ browser }) => {
	const page = await (await browser.newContext({ viewport: { width: 1280, height: 800 } })).newPage();
	await signIn(page, owner());
	await withFake(page, []);
	await page.goto('/add-ons#tailscale');
	const link = page.getByTestId('plugin-chips').locator('.repo a');
	await expect(link).toBeVisible();
	expect(await link.getAttribute('aria-label')).toBe('Source code: HolyArrs/HolyArrs-Plugins');
});

// #2147: the owner's switch puts a plugin page in the menu at its suggested place, at once; Stop takes it
// out with its heading and Start brings it back, all without a reload.
for (const [width, height] of [[1280, 800], [390, 844]]) {
	test(`plugins: a page pinned to the sidebar at ${width}`, async ({ browser }) => {
		test.setTimeout(120_000);
		const page = await (await browser.newContext({ viewport: { width, height } })).newPage();
		await signIn(page, owner());
		await withFake(page, []);
		let running = true;
		const pinned = new Map<string, { section: string; after?: string } | undefined>();
		page.on('request', (r) => {
			const u = new URL(r.url()).pathname;
			if (r.method() === 'POST' && u.endsWith('/mcp-server/stop')) running = false;
			if (r.method() === 'POST' && u.endsWith('/mcp-server/start')) running = true;
		});
		const pages = [
			{ plugin: 'mcp-server', id: 'live', title: 'Live Activity', sidebar: { section: 'activity', weight: 1 } },
			{ plugin: 'mcp-server', id: 'guide', title: 'TV Guide', sidebar: { section: 'live-tv', heading: 'Live TV' } },
			{ plugin: 'mcp-server', id: 'long', title: 'A page with a very long title that has to fit' }
		];
		await page.route('**/api/v1/plugin-pages', (route) => route.fulfill({ json: { pages: running ? pages.map((p) => ({ ...p, pinned: pinned.has(p.id), place: pinned.get(p.id) })) : [] } }));
		await page.route('**/api/v1/plugins/mcp-server/pages/*', (route) => {
			const id = new URL(route.request().url()).pathname.split('/').at(-1)!;
			const sent = route.request().postDataJSON();
			if (sent.pinned) pinned.set(id, sent.place);
			else pinned.delete(id);
			return route.fulfill({ status: 204 });
		});
		// The menu: the sidebar, or the phone's Manage sheet.
		const phone = width < 768;
		const menu = phone ? page.getByRole('navigation', { name: 'All places' }) : page.getByRole('complementary').getByRole('navigation');
		const openMenu = async () => { if (phone) await page.getByRole('button', { name: /^Manage/ }).click(); };
		const closeMenu = async () => { if (phone) await page.keyboard.press('Escape'); };
		// Bring it up to date, so its card offers Stop and not Update.
		await page.evaluate(() => fetch('/api/v1/plugins/mcp-server/install', { method: 'POST' }));
		await page.goto('/add-ons#mcp-server');
		await page.getByRole('tab', { name: /Can access/ }).click();
		const switches = page.getByTestId('plugin-page-pin');
		await expect(switches).toHaveCount(3);
		for (const i of [0, 1]) await expect(switches.nth(i)).not.toBeChecked();
		// A list read that was answered before the pin was saved, and lands after it, must not undo the switch.
		let late = true;
		await page.route('**/api/v1/plugin-pages', async (route) => {
			if (!late) return route.fallback();
			late = false;
			await page.waitForTimeout(1200);
			return route.fulfill({ json: { pages } });
		});
		await page.waitForTimeout(1600); // past the moment a finished read is shared, so this one really asks
		const asking = page.waitForRequest('**/api/v1/plugin-pages');
		await page.evaluate(() => window.dispatchEvent(new Event('focus')));
		await asking;
		await switches.nth(0).press('Space');
		await page.waitForTimeout(2000);
		await expect(switches.nth(0)).toBeChecked();
		await switches.nth(1).check();
		// The switches line up and the dialog never scrolls sideways.
		const [a, b] = await Promise.all([switches.nth(0).boundingBox(), switches.nth(1).boundingBox()]);
		expect(Math.abs(a!.x - b!.x)).toBeLessThanOrEqual(1);
		await noSidewaysScroll(page);
		await page.screenshot({ path: test.info().outputPath(`pin-${width}.png`) });
		await page.keyboard.press('Escape');
		await openMenu();
		const names = (await menu.getByRole('link').allInnerTexts()).map((x) => x.trim());
		expect(names.indexOf('Live Activity')).toBe(names.indexOf('History') + 1);
		await expect(menu.getByText('Live TV', { exact: true })).toBeVisible();
		await closeMenu();
		// The owner moves the guide: the plugin's own section goes, and the link sits after the row they picked.
		await page.goto('/add-ons#mcp-server');
		await page.reload();
		await page.getByRole('tab', { name: /Can access/ }).click();
		const where = page.getByRole('combobox', { name: 'Where TV Guide goes in the sidebar' });
		await expect(where).toHaveValue('');
		// Two choices in a row, as arrow keys make them: the first save is slow, and the last choice is the one that stays.
		let slow = true;
		await page.route('**/api/v1/plugins/mcp-server/pages/guide', async (route) => {
			if (slow) {
				slow = false;
				await new Promise((r) => setTimeout(r, 1000));
			}
			return route.fallback();
		});
		await where.selectOption({ label: 'Top of Library' });
		await where.selectOption({ label: 'After Downloads' });
		await page.waitForTimeout(1500);
		await page.waitForTimeout(500);
		await expect(where.locator('option:checked')).toHaveText('After Downloads');
		expect(pinned.get('guide')).toEqual({ section: 'activity', after: '/downloads' });
		await noSidewaysScroll(page);
		const long = (await page.getByRole('link', { name: /very long title/ }).last().boundingBox())!;
		const who = (await page.getByRole('combobox', { name: /Who can open A page with/ }).boundingBox())!;
		expect(long.x + long.width <= who.x || long.y + long.height <= who.y).toBe(true);
		await page.screenshot({ path: test.info().outputPath(`place-${width}.png`) });
		await page.keyboard.press('Escape');
		await openMenu();
		const moved = (await menu.getByRole('link').allInnerTexts()).map((x) => x.trim());
		expect(moved.slice(moved.indexOf('Downloads'), moved.indexOf('Downloads') + 4)).toEqual(['Downloads', 'TV Guide', 'History', 'Live Activity']);
		await expect(menu.getByText('Live TV', { exact: true })).toHaveCount(0);
		await closeMenu();
		const row = page.locator('[data-testid="plugin-row"][data-id="mcp-server"]');
		await row.getByTestId('plugin-card-stop').click();
		await expect(row.getByTestId('plugin-card-start')).toBeVisible();
		await openMenu();
		await expect(menu.getByRole('link', { name: 'Live Activity' })).toHaveCount(0);
		await expect(menu.getByText('Live TV', { exact: true })).toHaveCount(0);
		await closeMenu();
		await row.getByTestId('plugin-card-start').click();
		await expect(row.getByTestId('plugin-card-stop')).toBeVisible();
		await openMenu();
		await menu.getByRole('link', { name: 'Live Activity' }).click();
		await expect(page).toHaveURL(/\/add-ons\/mcp-server\/live$/);
		await page.context().close();
	});
}

// #2147: on a network let in without signing in, signing in as someone else never passes through signed out.
// The menu must follow the person at once, not on the next minute's read.
test('plugins: pinned pages follow the person signing in over a no-login visit', async ({ browser }) => {
	test.setTimeout(90_000);
	const own = await (await browser.newContext()).newPage();
	await signIn(own, owner());
	const { csrf } = (await (await own.request.get('/api/v1/auth/me')).json()) as { csrf: string };
	const headers = { 'X-CSRF-Token': csrf };
	const inv = (await (await own.request.post('/api/v1/users/invites', { headers, data: { role: 'member' } })).json()) as { path: string };
	const guest = await browser.newContext();
	const joined = await guest.request.post(`/api/v1/auth/invites/${inv.path.split('/').filter(Boolean).pop()}`, { data: { ...owner(), name: 'visitor' } });
	expect(joined.ok(), await joined.text()).toBe(true);
	const visitor = (await (await guest.request.get('/api/v1/auth/me')).json()) as { id: number };
	await guest.close();
	const skip = await own.request.put('/api/v1/auth/settings', { headers, data: { skip_login_local_network: true, local_networks: ['127.0.0.1/32'], local_person: visitor.id } });
	expect(skip.ok(), await skip.text()).toBe(true);
	try {
		const page = await (await browser.newContext({ viewport: { width: 1280, height: 800 } })).newPage();
		let signedIn = false;
		page.on('response', (r) => {
			if (r.url().endsWith('/api/v1/auth/login') && r.ok()) signedIn = true;
		});
		await page.route('**/api/v1/plugin-pages', (route) =>
			route.fulfill({ json: { pages: [{ plugin: 'p', id: 'x', title: signedIn ? 'Owner page' : 'Visitor page', pinned: true, sidebar: { section: 'activity' } }] } })
		);
		const menu = page.getByRole('complementary').getByRole('navigation');
		await page.goto('/');
		await expect(menu.getByRole('link', { name: 'Visitor page' })).toBeVisible();
		await signIn(page, owner());
		await expect(menu.getByRole('link', { name: 'Owner page' })).toBeVisible({ timeout: 15_000 });
		await expect(menu.getByRole('link', { name: 'Visitor page' })).toHaveCount(0);
		await page.context().close();
	} finally {
		await own.request.put('/api/v1/auth/settings', { headers, data: { skip_login_local_network: false } });
		await own.context().close();
	}
});

// #2537: on a phone a developer plugin's six actions wrap with whole labels instead of squeezing into one cut row.
for (const width of [320, 360, 390]) {
	test(`plugins: a developer plugin's actions keep whole labels on a ${width} px phone`, async ({ browser }) => {
		const page = await (await browser.newContext({ viewport: { width, height: 800 }, hasTouch: true, isMobile: true })).newPage();
		await signIn(page, owner());
		const ov = { ...fake, blocklist_stale: false, dev_mode: true, plugins: [{ id: 'whisper-subtitles', version: '0.4.0', dev: true, installed: true, running: true, enabled: true, name: 'Whisper Subtitles', access: { hosts: [], folders: [], actions: [], events: ['import.done'] }, settings: [{ key: 'model', label: 'Model', type: 'text' }] }] };
		await page.route('**/api/v1/plugins**', (route) => route.fulfill({ json: ov }));
		await page.goto('/add-ons#whisper-subtitles');
		const win = page.getByTestId('plugin-detail');
		await expect(win.getByTestId('plugin-dev-test-event')).toBeVisible();
		await page.waitForTimeout(300);
		await page.screenshot({ path: test.info().outputPath(`dev-actions-${width}.png`) });
		const m = await win.evaluate((w) => {
			const acts = w.querySelector('[data-testid=plugin-acts]')!;
			const wr = w.getBoundingClientRect();
			const btns = [...acts.querySelectorAll('.ui-btn')].filter((e) => (e as HTMLElement).offsetWidth > 0) as HTMLElement[];
			return {
				count: btns.length,
				cut: btns.filter((b) => { const s = b.querySelector('span') ?? b; return s.scrollWidth > s.clientWidth + 1 || b.scrollHeight > b.clientHeight + 1; }).map((b) => b.textContent?.trim()),
				narrow: btns.filter((b) => b.offsetWidth < 40).map((b) => b.textContent?.trim()),
				outside: btns.filter((b) => { const r = b.getBoundingClientRect(); return r.left < wr.left - 1 || r.right > wr.right + 1; }).map((b) => b.textContent?.trim()),
				rows: new Set(btns.map((b) => Math.round(b.getBoundingClientRect().top))).size,
				sideways: w.scrollWidth - w.clientWidth
			};
		});
		expect(m.count, 'all developer actions show').toBeGreaterThanOrEqual(5);
		expect(m.cut, 'actions with cut or wrapped labels').toEqual([]);
		expect(m.narrow, 'actions narrower than a tap target').toEqual([]);
		expect(m.outside, 'actions past the window edge').toEqual([]);
		expect(m.rows, 'rows of actions').toBeLessThanOrEqual(3);
		expect(m.sideways, 'the window scrolls sideways').toBeLessThanOrEqual(0);
	});
}
