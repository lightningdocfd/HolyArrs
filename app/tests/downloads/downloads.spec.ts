import AxeBuilder from '@axe-core/playwright';
import { devices, expect, test, type Page } from '@playwright/test';
import { noSidewaysScroll, owner, signIn } from '../helpers/helpers.ts';
import { qbitPort, sabPort } from '../fakes/index.mjs';

// The Downloads screen and Needs a decision. Runs after
// downloaders.spec.ts: Iron Lullaby's 720p copy is downloading at 40% in
// the fake qBittorrent and its 1080p copy is already turned down.
test.describe.configure({ mode: 'serial' });

let page: Page;
const qbit = `http://127.0.0.1:${qbitPort}`;

test.beforeAll(async ({ browser }) => {
	page = await (await browser.newContext()).newPage();
	await signIn(page, owner());
});

// The Downloads table: the copy still downloading is the one to act on.
const iron = () => page.locator('[data-testid="dl-table-row"][data-phase="downloading"]').filter({ hasText: 'Iron Lullaby' });
// The tabs are All · Waiting · In progress · Problems · Done. Needs a decision
// lives on the rows: Problems › Review, and the row's details panel holds the choices.
const decideChip = () => page.locator('[data-testid="dl-subseg-item"][data-key="decide"]');
const showProblems = () => page.locator('[data-testid="rail-item"][data-key="problems"]').click();
const pane = () => page.getByTestId('dl-pane');
const col = (r: ReturnType<typeof iron>, id: string) => r.locator(`[data-col="${id}"]`);
// A row opens its details panel in place; Mark failed is in the panel's More actions menu, Remove is the bin on the row.
const rowMenu = (r: ReturnType<typeof iron>) => r.getByTestId('dl-row-menu').getByRole('button').first();
const removeFromMenu = async (r: ReturnType<typeof iron>) => { await rowMenu(r).click(); await page.getByRole('menuitem', { name: 'Remove' }).click(); };
const openRow = (r: ReturnType<typeof iron>) => r.getByTestId('dl-line').click();

test('the Downloads screen shows progress, speed and time left, and follows it live', async () => {
	await page.goto('/downloads');
	await expect(page.getByRole('heading', { level: 1, name: 'Downloads' })).toBeVisible();
	const r = iron();
	await expect(col(r, 'status')).toContainText('Downloading');
	await expect(col(r, 'progress')).toContainText('40%');
	await expect(rowMenu(r)).toBeEnabled();
	// Speed and time left are in the row's details (Info).
	await openRow(r);
	await expect(pane()).toBeVisible();
	await expect(pane()).toContainText('/s');
	await expect(pane()).toContainText('Time left');
	// The Downloader moves on; the row and its details follow without a reload.
	await fetch(`${qbit}/set?progress=0.7&eta=120`);
	await expect(col(r, 'progress')).toContainText('70%', { timeout: 15_000 });
	await expect(pane()).toContainText('2m', { timeout: 15_000 });
	// A click opens a row's details; Escape from the row closes them.
	await r.getByTestId('dl-line').focus();
	await page.keyboard.press('Escape');
	await expect(pane()).toBeHidden();
});

// The column headers sort, resize and pick columns, so a wide screen shows them above the rows,
// each over its own column, and a click on one sorts the list; a phone shows the rows as cards and has no headers.
test('the column headers show over their columns and sort on a wide screen, and hide on a phone (#3224)', async () => {
	const row = { id: 990101, phase: 'import_refused', state: 'completed', label: 'Completed', text: '', progress: 1, speed: 0, active: false, name: 'Quiet.Meridian.2024.1080p.WEB-DL.x264-GROUP', title: 'Quiet Meridian', year: 2024, version: 'Main', kind: 'movie', downloader: 'qBittorrent', downloader_kind: 'qbittorrent', protocol: 'torrent', size: 48_000_000, finished_at: '2026-12-17T10:00:00Z', updated_at: '2026-12-17T10:05:00Z', can_act: true, can_import: true, refused_why: 'The file is a sample', import_folder: '/downloads/complete/Quiet.Meridian.2024' };
	await page.route('**/api/v1/downloads/view**', async (route) => {
		const res = await route.fetch();
		const big = { ...row, id: 990102, name: 'Amber.Fathom.2023.1080p.WEB-DL.x264-GROUP', title: 'Amber Fathom', year: 2023, size: 9_000_000_000, import_folder: '/downloads/complete/Amber.Fathom.2023' };
		const mid = { ...row, id: 990103, name: 'Cobalt.Harbor.2022.1080p.WEB-DL.x264-GROUP', title: 'Cobalt Harbor', year: 2022, size: 2_000_000_000, import_folder: '/downloads/complete/Cobalt.Harbor.2022' };
		await route.fulfill({ response: res, json: { ...(await res.json()), downloads: [row, big, mid] } });
	});
	await page.goto('/downloads');
	const r = page.locator('[data-testid="dl-table-row"]').filter({ hasText: 'Quiet Meridian' });
	await expect(r).toBeVisible();
	const head = page.getByTestId('dl-colhead');
	await expect(head).toBeVisible();
	const x = async (l: typeof r) => (await l.boundingBox())!.x;
	for (const id of ['title', 'status', 'size']) {
		const h = head.locator(`[data-col="${id}"]`);
		await expect(h).toBeVisible();
		await expect.poll(async () => Math.abs((await x(h)) - (await x(col(r, id)))), { message: id }).toBeLessThanOrEqual(2);
	}
	await page.screenshot({ path: test.info().outputPath('column-headers-desktop.png') });
	// A click on Size sorts by it: high to low first, then low to high, then back to the list's own order.
	const names = ['Quiet Meridian', 'Amber Fathom', 'Cobalt Harbor'];
	const order = async () => (await page.getByTestId('dl-table-row').allInnerTexts()).map((s) => names.find((n) => s.includes(n))).filter(Boolean);
	await expect.poll(async () => (await order()).length).toBe(3);
	const own = await order();
	const sizeHead = head.locator('[data-col="size"]');
	await sizeHead.click();
	await expect(sizeHead).toHaveAttribute('aria-label', 'Size, sorted high to low');
	await expect.poll(order).toEqual(['Amber Fathom', 'Cobalt Harbor', 'Quiet Meridian']);
	await sizeHead.click();
	await expect(sizeHead).toHaveAttribute('aria-label', 'Size, sorted low to high');
	await expect.poll(order).toEqual(['Quiet Meridian', 'Cobalt Harbor', 'Amber Fathom']);
	await sizeHead.click();
	await expect(sizeHead).toHaveAttribute('aria-label', 'Size');
	await expect.poll(order).toEqual(own);
	const size = page.viewportSize()!;
	for (const [width, shown] of [[641, true], [640, false], [390, false]] as const) {
		await page.setViewportSize({ width, height: 844 });
		await expect(r).toBeVisible();
		await (shown ? expect(head).toBeVisible() : expect(head).toBeHidden());
	}
	await page.setViewportSize(size);
	await expect(head).toBeVisible();
	// On an empty tab there is nothing to pick, so the header's select-all box is off.
	const pickAll = page.getByTestId('dl-head-pick');
	await expect(pickAll).toBeEnabled();
	const tab = (name: string) => page.locator('[data-testid="dl-subseg-item"], [role="tab"]').filter({ hasText: name }).first();
	await tab('Waiting').click();
	await expect(page.getByTestId('dl-table-row')).toHaveCount(0);
	await expect(pickAll).toBeDisabled();
	await tab('All').click();
	await expect(pickAll).toBeEnabled();
	await page.unroute('**/api/v1/downloads/view**');
});

// The header row is sticky, so a row the arrow keys move to must stop below it, never under it.
test('a row reached with the arrow keys is never under the column headers', async () => {
	const rows = Array.from({ length: 24 }, (_, i) => {
		const n = String(i + 1).padStart(2, '0');
		return { id: 990200 + i, phase: 'import_refused', state: 'completed', label: 'Completed', text: '', progress: 1, speed: 0, active: false, name: `Still.Water.${n}.2024.1080p.WEB-DL.x264-GROUP`, title: `Still Water ${n}`, year: 2024, version: 'Main', kind: 'movie', downloader: 'qBittorrent', downloader_kind: 'qbittorrent', protocol: 'torrent', size: 48_000_000, finished_at: '2026-12-17T10:00:00Z', updated_at: '2026-12-17T10:05:00Z', can_act: true, can_import: true, refused_why: 'The file is a sample', import_folder: `/downloads/complete/Still.Water.${n}.2024` };
	});
	await page.route('**/api/v1/downloads/view**', async (route) => {
		const res = await route.fetch();
		await route.fulfill({ response: res, json: { ...(await res.json()), downloads: rows } });
	});
	await page.goto('/downloads');
	await expect(page.getByTestId('dl-table-row')).toHaveCount(24);
	const head = page.getByTestId('dl-colhead');
	await expect(head).toBeVisible();
	const focused = page.locator('[data-dl-id] > .dline:focus');
	for (let i = 0; i < 24; i++) await page.keyboard.press('ArrowDown');
	await expect(focused).toContainText('Still Water 24');
	const gap = async () => {
		const h = (await head.boundingBox())!;
		return (await focused.boundingBox())!.y - (h.y + h.height);
	};
	for (let i = 23; i >= 1; i--) {
		await page.keyboard.press('ArrowUp');
		await expect(focused).toContainText(`Still Water ${String(i).padStart(2, '0')}`);
		await expect.poll(gap, { message: `row ${i}` }).toBeGreaterThanOrEqual(-1);
	}
	// With a row ticked, the selection toolbar sticks above the header row and stays usable, and rows stop below both.
	await page.getByTestId('dl-table-row').filter({ hasText: 'Still Water 01' }).getByTestId('dl-pick').check();
	const bar = page.getByTestId('dl-selbar');
	await expect(bar).toBeVisible();
	await page.locator('[data-dl-id] > .dline').filter({ hasText: 'Still Water 24' }).focus();
	for (let i = 23; i >= 10; i--) {
		await page.keyboard.press('ArrowUp');
		await expect(focused).toContainText(`Still Water ${i}`);
		await expect.poll(gap, { message: `ticked, row ${i}` }).toBeGreaterThanOrEqual(-1);
	}
	await expect.poll(async () => {
		const b = (await bar.boundingBox())!;
		return (await head.boundingBox())!.y - (b.y + b.height);
	}).toBeGreaterThanOrEqual(-1);
	await page.getByTestId('dl-bulk-clear').click();
	await expect(bar).toBeHidden();
	// With the toolbar gone, the header row sticks to the top of the list again.
	const box = page.getByTestId('dl-listbox');
	await expect.poll(async () => Math.abs((await head.boundingBox())!.y - (await box.boundingBox())!.y)).toBeLessThanOrEqual(1);
	await page.unroute('**/api/v1/downloads/view**');
});

// A live update used to rebuild the tab row, which dropped the focus and made the toolbar flicker.
test('a progress update keeps the focused tab, and picking a tab moves nothing', async () => {
	await page.goto('/downloads');
	await expect(iron()).toBeVisible();
	const tab = page.locator('[data-testid="rail-item"][data-key="progress"]');
	const row = page.getByTestId('dl-tabrow');
	const places = () => page.locator('[data-testid="dl-strip"] input, [data-testid="dl-strip"] button, [data-testid="rail-item"]').evaluateAll((els) => els.map((e) => Math.round(e.getBoundingClientRect().x)));
	// The row fits itself once as it opens; its places count from then on.
	let before: number[] = [];
	await expect.poll(async () => { const now = await places(); const same = now.join() === before.join(); before = now; return same; }, { intervals: [250] }).toBe(true);
	await tab.click();
	await expect(tab).toHaveAttribute('aria-selected', 'true');
	await expect.poll(places).toEqual(before);
	// The keyboard reaches the tab's own steps: Tab goes to them, the arrows move between them.
	await tab.focus();
	await page.keyboard.press('Tab');
	const steps = page.getByTestId('dl-subseg-item');
	await expect(steps.first()).toBeFocused();
	await page.keyboard.press('ArrowRight');
	await expect(steps.nth(1)).toBeFocused();
	await expect(steps.nth(1)).toHaveAttribute('aria-selected', 'true');
	await page.keyboard.press('Escape');
	await expect(tab).toBeFocused();
	// On a narrow window the steps slide into view.
	await page.setViewportSize({ width: 768, height: 800 });
	await page.locator('[data-testid="rail-item"][data-key="done"]').click();
	await tab.click();
	await expect(steps.last()).toBeInViewport({ ratio: 1 });
	await page.setViewportSize({ width: 1280, height: 720 });
	await tab.focus();
	await row.evaluate((el) => ((el as HTMLElement).dataset.same = 'yes'));
	await fetch(`${qbit}/set?progress=0.72&eta=110`);
	await expect(col(iron(), 'progress')).toContainText('72%', { timeout: 15_000 });
	await expect(tab).toBeFocused();
	await expect(row).toHaveAttribute('data-same', 'yes');
	await fetch(`${qbit}/set?progress=0.7&eta=120`);
	await expect(col(iron(), 'progress')).toContainText('70%', { timeout: 15_000 });
});

// Held and Turned down open from More status on a wide screen; a phone has them in the All downloads menu.
test('Held files opens from More status, with Turned down one tab over', async () => {
	await page.goto('/downloads');
	const held = page.getByTestId('dl-held-link');
	const more = page.getByRole('button', { name: 'More status' });
	await more.click();
	await expect(held).toBeVisible();
	await expect(held).toHaveText('Held files');
	await page.keyboard.press('Escape');
	await expect(held).toBeHidden();
	// A narrow window (no phone bar above 640 px) shows it next to the speeds, as an icon; a phone has it in the All downloads menu instead.
	await page.setViewportSize({ width: 760, height: 720 });
	await expect(held).toBeVisible();
	await expect(held).toHaveAccessibleName('Held files');
	await page.setViewportSize({ width: 390, height: 844 });
	await expect(held).toBeHidden();
	await page.setViewportSize({ width: 1280, height: 720 });
	await more.click();
	await held.click();
	await expect(page).toHaveURL(/\/library\/held$/);
	await page.getByRole('link', { name: 'Turned down' }).click();
	await expect(page).toHaveURL(/\/library\/turned-down$/);
	// Iron Lullaby's 1080p copy was turned down before this file runs.
	await expect(page.getByTestId('listed-undo').filter({ hasText: 'Take off' }).first()).toBeVisible();
	await expect(page.getByText(/Iron Lullaby/).first()).toBeVisible();
	// The tests after this one start from the Downloads screen.
	await page.goto('/downloads');
});

// A grab held for space has no row yet, so the page itself says why (#2712): the
// status button on a wide screen, the list on top on a phone.
test('a grab waiting for space says why on a wide screen and on a phone', async () => {
	const wait = { name: 'Quiet.Meridian.2024.1080p.WEB-DL.x264-GROUP', unknown: true };
	await page.route('**/api/v1/downloads/view**', async (route) => {
		const res = await route.fetch();
		await route.fulfill({ response: res, json: { ...(await res.json()), space_waits: [wait, { ...wait }] } });
	});
	const why = `${wait.name} · Cannot check space. Check the folders in Settings > Download Handling.`;
	await page.goto('/downloads');
	await expect(page.getByTestId('space-waits')).toBeHidden();
	await page.getByRole('button', { name: 'More status' }).click();
	await page.waitForTimeout(400);
	await page.screenshot({ path: test.info().outputPath('space-wait-desktop.png') });
	const line = page.getByTestId('dl-note').filter({ hasText: why });
	await expect(line).toHaveCount(1);
	// A long release name wraps instead of running out of the box.
	expect((await line.boundingBox())!.width).toBeLessThanOrEqual(400);
	await page.keyboard.press('Escape');
	const size = page.viewportSize()!;
	for (const width of [700, 390]) {
		await page.setViewportSize({ width, height: 800 });
		await expect(page.getByTestId('space-waits').getByText(wait.name).first()).toBeVisible();
	}
	await page.screenshot({ path: test.info().outputPath('space-wait-phone.png') });
	await page.setViewportSize(size);
	await page.unroute('**/api/v1/downloads/view**');
});

test('Seeding rules: the sheet opens from the details, sets a ratio and saves it to qBittorrent', async () => {
	const r = iron();
	await openRow(r);
	await pane().getByTestId('dl-more').getByRole('button').first().click();
	await page.getByRole('menuitem', { name: 'Seeding rules…' }).click();
	const sheet = page.getByRole('dialog');
	await expect(sheet.getByRole('heading', { name: 'Seeding rules' })).toBeVisible();
	await sheet.getByTestId('steer-ratio-set').click();
	await sheet.getByTestId('steer-ratio-value').fill('1.5');
	await sheet.getByTestId('steer-seed-none').click();
	const before = (await (await fetch(`${qbit}/state`)).json()).shareLimits.length;
	await sheet.getByTestId('steer-submit').click();
	await expect(page.getByText('Seeding rules set for this torrent')).toBeVisible();
	await expect(sheet).toBeHidden();
	const got = (await (await fetch(`${qbit}/state`)).json()).shareLimits;
	expect(got.length).toBe(before + 1);
	// Ratio 1.5, no seeding time limit (-1), the idle limit left to qBittorrent's own rule (-2).
	expect(got.at(-1)).toMatchObject({ ratioLimit: '1.5', seedingTimeLimit: '-1', inactiveSeedingTimeLimit: '-2' });
	await r.getByTestId('dl-line').focus();
	await page.keyboard.press('Escape');
	await expect(pane()).toBeHidden();
});

// A padded torrent has two files of one name, and a torrent can have two trackers of one site in one tier (#3348).
test('two files, trackers or peers that read the same are all shown', async () => {
	const file = (index: number, name: string) => ({ index, name, size: 100, progress: 0.5, priority: 1 });
	const tracker = (ref: string, message: string) => ({ url: 'https://one.example', tier: 0, status: 'not_working', message, seeds: -1, peers: -1, next_check: 60, ref });
	const peer = { address: '192.0.2.9:51413', client: 'Test', progress: 1, speed: 0, up_speed: 0, country: '' };
	await page.route('**/api/v1/**/files', (r) => r.fulfill({ json: { files: [file(0, 'Pack/a.mkv'), file(1, 'Pack/.pad/6384'), file(2, 'Pack/b.mkv'), file(3, 'Pack/.pad/6384')] } }));
	await page.route('**/api/v1/**/swarm', (r) => r.fulfill({ json: { trackers: [tracker('t1', 'Not registered'), tracker('t2', 'Too many requests')], peers: [peer, peer] } }));
	const r = iron();
	await openRow(r);
	await pane().getByRole('tab', { name: 'Files' }).click();
	await expect(pane().getByTestId('dl-filerow').filter({ hasText: '6384' })).toHaveCount(2);
	await pane().getByRole('tab', { name: 'Peers' }).click();
	await expect(pane().getByTestId('dl-peerrow')).toHaveCount(2);
	await pane().getByRole('tab', { name: 'Trackers' }).click();
	const trackers = pane().getByTestId('dl-trackerrow');
	await expect(trackers).toHaveCount(2);
	await trackers.first().click();
	await expect(pane().locator('[data-testid="dl-trackerrow"].sel')).toHaveCount(1);
	// A phone scrolls the table sideways, and the name is still readable.
	await page.setViewportSize({ width: 375, height: 812 });
	await expect.poll(() => trackers.first().locator('.c-name .fn').evaluate((el) => el.clientWidth)).toBeGreaterThan(120);
	await page.setViewportSize({ width: 1280, height: 720 });
	await page.unroute('**/api/v1/**/files');
	await page.unroute('**/api/v1/**/swarm');
	await r.getByTestId('dl-line').focus();
	await page.keyboard.press('Escape');
	await expect(pane()).toBeHidden();
});

test('Remove asks first, starts from the settings and can block the release and search again', async () => {
	const r = iron();
	await removeFromMenu(r);
	const dialog = page.getByRole('dialog');
	await expect(dialog.getByRole('heading', { name: 'Remove this download?' })).toBeVisible();
	await expect(dialog.getByRole('radio', { name: /^Remove it/ })).toBeChecked();
	await expect(dialog.getByRole('radio', { name: 'Block, search again' })).toBeChecked();
	await expect(dialog.getByRole('radio', { name: /^Leave it there/ })).not.toBeChecked();
	await dialog.getByRole('button', { name: 'Cancel' }).click();
	await expect(dialog).toBeHidden();

	const before = (await (await fetch(`${qbit}/state`)).json()).deleted.length;
	await removeFromMenu(r);
	// The confirm button names what goes: "Remove and delete files" here.
	await dialog.getByTestId('dl-remove-confirm').click();
	await expect(page.getByText('Download removed')).toBeVisible();
	await expect.poll(async () => (await (await fetch(`${qbit}/state`)).json()).deleted.length).toBe(before + 1);
	// The copy is no longer downloading; it turns into Needs a decision once the search runs out.
	await expect(iron()).toHaveCount(0);
	// The cam copy is the only one left and the Pick rules refuse it: the
	// movie now needs a decision, and Problems › Needs a decision says so.
	await showProblems();
	await expect(decideChip()).toHaveAttribute('data-count', '1', { timeout: 30_000 });
});

test('Needs a decision says why and offers every choice in the row\'s details; stopping clears it', async () => {
	// Search again runs a real search round and Stop looking waits for the next refresh: more than the default 30 s in all.
	test.setTimeout(90_000);
	await decideChip().click();
	const r = page.getByTestId('dl-table-row').filter({ hasText: 'Iron Lullaby' }).filter({ hasText: 'Review' });
	// The row itself says why: nothing was there to import.
	await expect(r.getByTestId('dl-why')).toContainText('no other Release passed the Pick rules');
	await expect(r).not.toContainText('Import blocked');
	await r.getByTestId('dl-line').click();
	// The choices are in the row's details pane.
	const card = pane().getByTestId('decision');
	await card.getByTestId('decision-why').click();
	await expect(card.getByTestId('decision-why-box')).toContainText('HolyArrs ran out of Releases that pass the Pick rules.');
	await expect(card.getByTestId('decision-reason')).toContainText('no other Release passed the Pick rules');
	// Search again is the main choice; the others are under More.
	await expect(card.getByRole('button', { name: 'Search again' })).toBeVisible();
	await card.getByRole('button', { name: /^More/ }).click();
	for (const name of ['Add to Turned down', 'Stop looking']) await expect(page.getByRole('menuitem', { name })).toBeVisible();
	await expect(page.getByRole('menuitem', { name: 'Choose a release by hand' })).toHaveAttribute('href', /\/library\/\d+\?tab=library&pick=1#h-rel$/);
	await expect(page.getByRole('menuitem', { name: 'Add another Version' })).toHaveAttribute('href', /\/library\/\d+\?tab=library#h-versions$/);
	await page.keyboard.press('Escape');

	// Search again: nothing new passes, so it comes back here.
	await card.getByRole('button', { name: 'Search again' }).click();
	await expect(page.getByText('Searching again for Iron Lullaby')).toBeVisible();
	await expect(card).toBeVisible({ timeout: 30_000 });
	await expect(decideChip()).toHaveAttribute('data-count', '1', { timeout: 30_000 });

	// The card may draw once more as the search's last news lands: open the menu again if it went.
	await expect(async () => {
		if (!(await page.getByRole('menuitem', { name: 'Stop looking' }).isVisible())) await card.getByRole('button', { name: /^More/ }).click();
		await page.getByRole('menuitem', { name: 'Stop looking' }).click({ timeout: 2000 });
	}).toPass({ timeout: 20_000 });
	await page.getByTestId('ask-yes').click();
	await expect(page.getByText('Stopped looking for Iron Lullaby')).toBeVisible();
	await expect(card).toHaveCount(0, { timeout: 30_000 });
	await expect(decideChip()).toHaveAttribute('data-count', '0', { timeout: 30_000 });
});

test('A link to a tab, followed while the page is open, picks that tab every time (#940)', async () => {
	await page.goto('/downloads');
	const tab = (k: string) => page.locator(`[data-testid="rail-item"][data-key="${k}"]`);
	const follow = () => page.evaluate(() => {
		const a = Object.assign(document.createElement('a'), { href: '/downloads?show=problems.decide' });
		document.body.append(a);
		a.click();
		a.remove();
	});
	for (let i = 0; i < 2; i++) {
		await tab('active').click();
		await expect(tab('active')).toHaveAttribute('aria-selected', 'true');
		await follow();
		await expect(tab('problems')).toHaveAttribute('aria-selected', 'true');
		await expect(decideChip()).toHaveAttribute('aria-selected', 'true');
	}
});

test('both screens pass the accessibility scan and fit a phone', async ({ browser }) => {
	for (const scheme of ['light', 'dark'] as const) {
		const ctx = await browser.newContext({ colorScheme: scheme });
		await ctx.addInitScript((t) => localStorage.setItem('holyarrs-theme', t), scheme);
		const p = await ctx.newPage();
		await signIn(p, owner());
		for (const where of ['/downloads', '/downloads?show=problems.decide']) {
			await p.goto(where);
			await expect(p.getByRole('heading', { level: 1 })).toBeVisible();
			await expect(p.locator('.sk')).toHaveCount(0);
			await p.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
			const r = await new AxeBuilder({ page: p }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa']).analyze();
			const bad = r.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical');
			expect.soft(bad.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(' ')).slice(0, 3).join(', ')}`), `${where} (${scheme})`).toEqual([]);
		}
		await ctx.close();
	}
	const phone = await browser.newContext({ ...devices['Pixel 7'] });
	const p = await phone.newPage();
	await signIn(p, owner());
	await p.goto('/downloads');
	await expect(p.getByTestId('dl-list').locator('li').first()).toBeVisible();
	await noSidewaysScroll(p);
	// The old Needs a decision address lands on Problems › Needs a decision.
	await p.goto('/downloads/decide');
	await expect(p).toHaveURL(/\/downloads\?show=problems\.decide$/);
	await expect(p.getByRole('heading', { level: 1, name: 'Downloads' })).toBeVisible();
	await noSidewaysScroll(p);
	await phone.close();
});

test('a failed download its Downloader no longer has can still be removed (#695)', async () => {
	// Mark failed in downloaders.spec.ts left Iron Lullaby's 1080p copy failed
	// and already deleted from qBittorrent.
	await page.goto('/downloads');
	const failed = page.locator('[data-testid="dl-table-row"][data-phase="failed"]').filter({ hasText: 'Iron Lullaby' });
	await expect(failed).toHaveCount(1);
	await openRow(failed);
	await pane().getByTestId('dl-panel-remove').click();
	await page.getByTestId('dl-remove-confirm').click();
	await expect(page.getByText('Download removed')).toBeVisible();
	await expect(failed).toHaveCount(0);
});

test('a read-only Downloader: Select all + Remove hides its finished jobs and leaves them there (#2547)', async () => {
	const list = (await (await page.request.get('/api/v1/downloaders')).json()) as Record<string, unknown>[] | { downloaders: Record<string, unknown>[] };
	const dl = (Array.isArray(list) ? list : list.downloaders).find((d) => d.kind === 'qbittorrent' || d.adapter === 'qbittorrent')!;
	const { csrf } = (await (await page.request.get('/api/v1/auth/me')).json()) as { csrf: string };
	const put = (writable: boolean) => page.request.put(`/api/v1/downloaders/${dl.id}`, { headers: { 'X-CSRF-Token': csrf }, data: { name: dl.name, kind: dl.kind ?? dl.adapter, url: dl.url, writable } });
	await fetch(`${qbit}/set?outside=3`);
	expect((await put(false)).ok()).toBe(true);
	try {
		await page.goto('/downloads');
		const old = page.locator('[data-testid="dl-table-row"]').filter({ hasText: 'Old.Outside.Job' });
		await expect(old).toHaveCount(3, { timeout: 30_000 });
		await openRow(old.first());
		await expect(pane().getByTestId('dl-panel-remove')).toBeEnabled();
		for (const box of await old.getByTestId('dl-pick').all()) await box.click();
		await page.getByTestId('tb-remove-btn').click();
		const dialog = page.getByRole('dialog');
		await expect(dialog.getByTestId('dl-remove-hide-only')).toContainText('only hides them here');
		await expect(dialog.getByTestId('dl-remove-files')).toHaveCount(0);
		const before = (await (await fetch(`${qbit}/state`)).json()).deleted.length;
		await expect(dialog.getByTestId('dl-remove-confirm')).toHaveText('Hide 3');
		await dialog.getByTestId('dl-remove-confirm').click();
		await expect(page.getByText('3 downloads hidden')).toBeVisible();
		await expect(old).toHaveCount(0);
		await page.reload();
		await expect(page.getByRole('heading', { level: 1, name: 'Downloads' })).toBeVisible();
		await expect(old).toHaveCount(0);
		// The Downloader keeps them: nothing was deleted there.
		expect((await (await fetch(`${qbit}/state`)).json()).deleted.length).toBe(before);
	} finally {
		await put(true);
	}
});

test('torrents that can go and jobs of a read-only SABnzbd leave in one Remove, each counted right (#2547)', async () => {
	const { downloaders } = (await (await page.request.get('/api/v1/downloaders')).json()) as { downloaders: Record<string, unknown>[] };
	const dl = downloaders.find((d) => d.name === 'Lab SABnzbd')!;
	const { csrf } = (await (await page.request.get('/api/v1/auth/me')).json()) as { csrf: string };
	const put = (writable: boolean) => page.request.put(`/api/v1/downloaders/${dl.id}`, { headers: { 'X-CSRF-Token': csrf }, data: { name: dl.name, kind: dl.kind, url: dl.url, category: dl.category, priority: dl.priority, allow_local_network: dl.allow_local_network, writable } });
	const sab = `http://127.0.0.1:${sabPort}`;
	const qbitDeleted = async () => (await (await fetch(`${qbit}/state`)).json()).deleted.length;
	// Jobs 1 to 3 were hidden above; 4 and 5 are new.
	await fetch(`${qbit}/set?outside=5`);
	await fetch(`${sab}/set?history=3`);
	const saved = await put(false);
	expect(saved.ok(), await saved.text()).toBe(true);
	try {
		await page.goto('/downloads');
		const torrents = page.locator('[data-testid="dl-table-row"]').filter({ hasText: /Old\.Outside\.Job\.[45]/ });
		const usenet = page.locator('[data-testid="dl-table-row"]').filter({ hasText: 'Old.Usenet.Job' });
		await expect(torrents).toHaveCount(2, { timeout: 30_000 });
		await expect(usenet).toHaveCount(3, { timeout: 60_000 });
		for (const box of [...(await torrents.getByTestId('dl-pick').all()), ...(await usenet.getByTestId('dl-pick').all())]) await box.click();
		await expect(page.getByTestId('tb-remove-btn')).toContainText('5');
		await page.getByTestId('tb-remove-btn').click();
		const dialog = page.getByRole('dialog');
		await expect(dialog.getByTestId('dl-remove-hide-only')).toContainText('Lab SABnzbd');
		const before = await qbitDeleted();
		await dialog.getByTestId('dl-remove-confirm').click();
		await expect(page.getByText('2 downloads removed')).toBeVisible();
		await expect(page.getByText('3 downloads hidden')).toBeVisible();
		await expect(torrents).toHaveCount(0);
		await expect(usenet).toHaveCount(0);
		// The torrents left qBittorrent; SABnzbd was never asked to delete anything.
		expect(await qbitDeleted()).toBe(before + 2);
		expect((await (await fetch(`${sab}/state`)).json()).deletes).toBe(0);
	} finally {
		await fetch(`${sab}/set?history=0`);
		await put(true);
	}
});
