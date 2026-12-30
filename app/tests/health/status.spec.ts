import { expect, test, type Page } from '@playwright/test';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { noSidewaysScroll, signIn, setUpFresh } from '../helpers/helpers.ts';
import { axe } from '../helpers/axe.ts';
import { dataDir } from '../helpers/data-folder.ts';

// Status: every tab at desktop width and at
// 390, the tabs work from the keyboard, and the Jobs table keeps its labels
// on a phone. About hands an admin the support bundle; a member never gets it. Own fresh app: npx playwright test -c e2e/status.config.ts
test.describe.configure({ mode: 'serial' });

const tmp = dataDir('phone');
// A fresh password each run, as helpers.ts newOwner() makes.
const pw = `e2e-${Math.random().toString(36).slice(2)}-pw`;
const owner = () => ({ name: 'luis', password: pw });

test.beforeAll(async ({ browser }) => {
	test.setTimeout(240_000);
	const page = await browser.newPage();
	// Music and Requests on, as the main suite's first run has them.
	await setUpFresh(page, owner(), join(tmp, 'movies'), { music: true, invite: true });
	await page.context().close();
});

const tabs = ['parts', 'jobs', 'updates', 'about'];

async function open(page: Page, url: string) {
	await page.goto(url);
	await expect(page.getByTestId('status-sections')).toBeVisible();
	await page.waitForLoadState('networkidle');
}

for (const width of [1280, 390]) {
	test(`status: every tab at ${width}`, async ({ browser }) => {
		const page = await (await browser.newContext({ viewport: { width, height: 844 } })).newPage();
		await signIn(page, owner());
		for (const t of tabs) {
			await open(page, `/health?tab=${t}`);
			await expect(page.getByRole('tablist', { name: 'Status view' }).getByRole('tab', { selected: true })).toHaveAttribute('id', `st-tab-${t}`);
			await expect(page.locator('#st-panel-' + t)).toBeVisible();
			await noSidewaysScroll(page);
		}
		// The Jobs tab draws the coming day beside the timeline; the last job row stays reachable.
		await open(page, '/health?tab=jobs');
		await expect(page.getByTestId('status-live')).toBeVisible();
		await expect(page.getByTestId('status-live-pills')).toHaveCount(0);
		// The job rows fold behind "Show all" until asked for.
		const showAll = page.locator('.sx-more button[aria-expanded="false"]');
		if (await showAll.count()) await showAll.first().click();
		const last = page.getByTestId('status-row').last();
		await last.scrollIntoViewIfNeeded();
		await expect(last).toBeInViewport();
		if (width === 390) await expect(last.getByText('Next run', { exact: true })).toBeVisible();
		await page.context().close();
	});
}

for (const width of [420, 390]) {
	test(`status: the Log level label stays on one line at ${width}`, async ({ browser }) => {
		const page = await (await browser.newContext({ viewport: { width, height: 844 } })).newPage();
		await signIn(page, owner());
		await page.goto('/health?tab=logs');
		const label = page.locator('#lg-write-l');
		const levels = page.getByTestId('log-level');
		await expect(levels).toBeVisible();
		expect(await label.evaluate((el) => { const r = document.createRange(); r.selectNodeContents(el); return new Set([...r.getClientRects()].map((c) => c.top)).size; }), 'lines the label takes').toBe(1);
		const [l, b] = [(await label.boundingBox())!, (await levels.boundingBox())!];
		expect(b.y, 'the buttons sit under the label').toBeGreaterThanOrEqual(l.y + l.height);
		await noSidewaysScroll(page);
		await page.context().close();
	});
}

for (const width of [1280, 390]) {
	test(`status: About downloads the support bundle at ${width}`, async ({ browser }) => {
		const page = await (await browser.newContext({ viewport: { width, height: 844 }, acceptDownloads: true })).newPage();
		await signIn(page, owner());
		await open(page, '/health?tab=about');
		const button = page.getByTestId('status-support-bundle');
		await expect(button).toBeVisible();
		await button.scrollIntoViewIfNeeded();
		const [download] = await Promise.all([page.waitForEvent('download'), button.click()]);
		expect(download.suggestedFilename()).toMatch(/^holyarrs-support-.+\.zip$/);
		// A zip keeps each file name in plain text in its directory.
		const zip = readFileSync((await download.path())!);
		expect(zip.subarray(0, 2).toString()).toBe('PK');
		for (const name of ['log.txt', 'about.json', 'doctor.txt', 'health.json']) expect(zip.includes(name), name).toBe(true);
		await noSidewaysScroll(page);
		await page.context().close();
	});
}

test('status: a member never gets the support bundle, even with Status open', async ({ browser }) => {
	const own = await (await browser.newContext()).newPage();
	await signIn(own, owner());
	await own.goto('/settings/users');
	await own.getByRole('button', { name: 'Invite someone' }).click();
	await own.getByLabel('Note for yourself').fill('Uma');
	await own.getByRole('button', { name: 'Make an invite link' }).click();
	const link = (await own.locator('.fresh code').textContent())!.trim();
	const uma = await (await browser.newContext()).newPage();
	const umaPw = `e2e-${Math.random().toString(36).slice(2)}-pw`;
	await uma.goto(new URL(link).pathname);
	await uma.getByLabel('Name').fill('uma');
	await uma.getByLabel('Password', { exact: true }).fill(umaPw);
	await uma.getByLabel('Confirm password').fill(umaPw);
	await uma.getByRole('button', { name: 'Join and sign in' }).click();
	await expect(uma).toHaveURL(/\/$/);
	await uma.goto('/health?tab=about');
	await expect(uma).not.toHaveURL(/\/health/);
	expect((await uma.request.get('/api/v1/support/bundle')).status()).toBe(403);
	// Run the Library opens Status, but the bundle stays with the owner and admins.
	await own.goto('/settings/users');
	await own.getByRole('button', { name: 'Change uma' }).click();
	await own.getByRole('dialog').getByLabel('Run the Library').check();
	await own.getByRole('dialog').getByRole('button', { name: 'Save' }).click();
	await expect(own.getByText('uma saved')).toBeVisible();
	await open(uma, '/health?tab=about');
	await expect(uma.locator('#st-panel-about')).toBeVisible();
	await expect(uma.getByTestId('status-support-bundle')).toHaveCount(0);
	expect((await uma.request.get('/api/v1/support/bundle')).status()).toBe(403);
	await uma.context().close();
	await own.context().close();
});

test('status: tabs move with the arrow keys and keep focus', async ({ browser }) => {
	const page = await (await browser.newContext({ viewport: { width: 1280, height: 900 } })).newPage();
	await signIn(page, owner());
	await open(page, '/health');
	await page.getByRole('tablist', { name: 'Status view' }).getByRole('tab', { name: /^Status/ }).focus();
	await page.keyboard.press('ArrowRight');
	await expect(page).toHaveURL(/tab=jobs/);
	await expect(page.getByRole('tablist', { name: 'Status view' }).getByRole('tab', { name: /^Jobs/ })).toBeFocused();
	await page.keyboard.press('End');
	await expect(page).toHaveURL(/tab=about/);
	await expect(page.getByText('Draft')).toHaveCount(0);
	await page.keyboard.press('Home');
	await expect(page).not.toHaveURL(/tab=(jobs|updates|about)/);
	await page.getByRole('button', { name: 'Check again' }).click();
	await expect(page.getByText('Checks ran')).toBeVisible();
	await page.context().close();
});

// Support: five links, all the same height, and the Why HolyArrs note ends with the
// same five, its labels and buttons straight. Shots go to SUPPORT_SHOTS when it is set.
const supportHrefs = [
	['Sponsor on GitHub', 'https://github.com/sponsors/CoderLuii'],
	['Buy me a coffee', 'https://buymeacoffee.com/coderluii'],
	['Send crypto', 'https://holyarrs.com/donate/#crypto'],
	['Star on GitHub', 'https://github.com/HolyArrs/HolyArrs'],
	['Send a note', 'mailto:support@holyarrs.com?subject=A%20note%20about%20HolyArrs']
];
for (const width of [1280, 390]) {
	test(`status: Support shows the five ways to help at ${width}`, async ({ browser }) => {
		for (const colorScheme of ['light', 'dark'] as const) {
			const page = await (await browser.newContext({ viewport: { width, height: 844 }, colorScheme })).newPage();
			await signIn(page, owner());
			await open(page, '/health?tab=support');
			const panel = page.getByTestId('status-support');
			await expect(panel.getByRole('heading', { name: 'HolyArrs is built by one person, in the open.' })).toBeVisible();
			await expect(panel.getByRole('heading', { name: 'What your support does' })).toBeVisible();
			await expect(panel.getByRole('listitem')).toHaveCount(3);
			await expect(panel.getByText('Read the note')).toHaveCount(0);
			const heights = new Set<number>();
			for (const [name, href] of supportHrefs) {
				const link = panel.getByRole('link', { name });
				await expect(link).toHaveAttribute('href', href);
				if (href.startsWith('mailto:')) await expect(link).not.toHaveAttribute('target', /./);
				else { await expect(link).toHaveAttribute('target', '_blank'); await expect(link).toHaveAttribute('rel', 'noopener'); }
				heights.add(Math.round((await link.boundingBox())!.height));
			}
			expect([...heights]).toHaveLength(1);
			await noSidewaysScroll(page);
			const shots = process.env.SUPPORT_SHOTS;
			if (shots) await panel.screenshot({ path: join(shots, `support-${width}-${colorScheme}.png`) });
			await page.context().close();
		}
	});
}

test('status: the Why HolyArrs note ends with the same five ways to help', async ({ browser }) => {
	const page = await (await browser.newContext({ viewport: { width: 1280, height: 900 }, reducedMotion: 'reduce' })).newPage();
	await signIn(page, owner());
	await open(page, '/health?tab=about');
	await page.getByTestId('why-open').click();
	const dialog = page.getByRole('dialog');
	for (const [name, href] of supportHrefs) await expect(dialog.getByRole('link', { name })).toHaveAttribute('href', href);
	for (const label of await dialog.locator('.wchip, .wone, .sponsor').all()) await expect(label).toHaveCSS('transform', 'none');
	// The five ways fit in two rows, and the name can be heard.
	expect(new Set(await dialog.locator('.sponsor').evaluateAll((all) => all.map((a) => Math.round(a.getBoundingClientRect().top)))).size).toBe(2);
	const [said] = await Promise.all([page.waitForResponse('**/why/name.mp3'), page.getByTestId('why-hear').click()]);
	expect(said.ok()).toBe(true);
	// The pirate tells it too: his words light up as he goes, and a second press stops him with the whole line left to read.
	const pirate = page.getByTestId('why-pirate');
	const [told] = await Promise.all([page.waitForResponse('**/why/pirate.mp3'), pirate.click()]);
	expect(told.ok()).toBe(true);
	const yarn = page.getByTestId('why-yarn');
	await expect(yarn).toContainText('Say it like a pirate: Arr!');
	await expect(pirate).toHaveAttribute('aria-pressed', 'true');
	await expect.poll(() => yarn.locator('.lit').count()).toBeGreaterThan(2);
	await pirate.click();
	await expect(pirate).toHaveAttribute('aria-pressed', 'false');
	await expect(yarn.locator('span:not(.lit)')).toHaveCount(0);
	const shots = process.env.SUPPORT_SHOTS;
	if (shots) { const box = dialog.locator('.thanks'); await box.scrollIntoViewIfNeeded(); await box.screenshot({ path: join(shots, 'why-thanks-1280.png') }); }
	await page.context().close();
});

// No update installs in the app here, so the server's answers stand in: the
// older version needs its own data, and nothing goes back before a yes.
for (const width of [1280, 390]) {
	test(`status: going back asks before the older data comes back at ${width}`, async ({ browser }) => {
		const page = await (await browser.newContext({ viewport: { width, height: 844 } })).newPage();
		await signIn(page, owner());
		const sent: unknown[] = [];
		let progress: Record<string, unknown> = { phase: 'idle' };
		const view = () => ({ available: true, mode: 'ask', mode_locked: false, check_on: true, source: 'update', previous: '1.2.0', launch: {}, running: '1.3.0', installing: progress.phase === 'copying', progress });
		await page.route('**/api/v1/app/update/install*', (route) => route.fulfill({ json: view() }));
		await page.route('**/api/v1/app/update/go-back', (route) => {
			const body = route.request().postDataJSON() as { data?: boolean } | null;
			sent.push(body);
			if (!body?.data) return route.fulfill({ status: 409, json: { error: 'the data has to go back too', data_from: '2026-12-01T09:30:00Z' } });
			if (!fresh) return route.fulfill({ status: 403, json: { error: 'confirm your local password again before using this route', code: 'reauth' } });
			progress = { phase: 'copying', version: '1.3.0', back: true };
			return route.fulfill({ status: 202, json: view() });
		});
		// The sign-in counts as an old one until the password is typed again.
		let fresh = false;
		await page.route('**/api/v1/auth/me', async (route) => {
			const response = await route.fetch();
			await route.fulfill({ response, json: { ...((await response.json()) as object), recent_proof: fresh } });
		});
		await page.route('**/api/v1/auth/reauth', async (route) => {
			const response = await route.fetch();
			fresh = response.ok();
			await route.fulfill({ response });
		});
		await open(page, '/health?tab=updates');
		const back = page.getByTestId('in-app-go-back');
		await back.click();
		await expect(page.getByTestId('ask-text')).toHaveText(/^Go back to 1\.2\.0\? HolyArrs restarts with your data from just before the update \(.*Dec 1.*\)\. Changes since then are lost\.$/);
		await noSidewaysScroll(page);
		await page.getByTestId('ask-no').click();
		await expect(page.getByTestId('ask-text')).toBeHidden();
		await expect(back).toBeEnabled();
		expect(sent).toEqual([null]);
		// After the yes comes the password, and then it goes on by itself.
		const prompt = page.getByTestId('confirm-sign-in');
		for (const last of [false, true]) {
			await back.click();
			await expect(page.getByTestId('ask-yes')).toHaveText('Go back to 1.2.0');
			await page.getByTestId('ask-yes').click();
			await expect(page.getByTestId('ask-text')).toBeHidden();
			await expect(prompt).toBeVisible();
			await noSidewaysScroll(page);
			if (last) await prompt.locator('input[type=password]').fill(pw);
			await prompt.getByRole('button', { name: last ? 'Confirm' : 'Cancel', exact: true }).click();
			await expect(prompt).toHaveCount(0);
		}
		const phase = page.getByTestId('in-app-phase');
		await expect(phase).toHaveText('Putting back your data from before the update…');
		await expect(back).toHaveCount(0);
		expect(sent).toEqual([null, null, { data: true }, null, { data: true }, { data: true }]);
		progress = { phase: 'failed', version: '1.3.0', back: true, message: 'the older version cannot read the data from before the update, so nothing was changed; see the log' };
		await expect(phase).toHaveText("Couldn't go back: the older version cannot read the data from before the update, so nothing was changed; see the log");
		await expect(back).toBeEnabled();
		await noSidewaysScroll(page);
		await page.context().close();
	});
}

// The server's answers stand in here too: one press asks, starts on the
// Updates tab, and the screen follows every step to its end.
for (const width of [1280, 390]) {
	test(`status: Update asks once and shows its steps at ${width}`, async ({ browser }) => {
		const page = await (await browser.newContext({ viewport: { width, height: 844 }, reducedMotion: 'reduce' })).newPage();
		await signIn(page, owner());
		const ready = { phase: 'ready', version: '1.3.1' };
		let progress: Record<string, unknown> = ready;
		let installing = false;
		let running = '1.3.0';
		let presses = 0;
		let away = '';
		const view = () => ({ available: true, mode: 'ask', mode_locked: false, check_on: true, source: 'image', launch: {}, ready: '1.3.1', skipped: 'chosen', running, installing, progress });
		await page.route('**/api/v1/app/update', (route) => route.fulfill({ json: { on: true, feed: '', newer: running === '1.3.0', latest: '1.3.1', version: running, checked_at: '2026-12-26T09:00:00Z' } }));
		await page.route('**/api/v1/app/update/install*', (route) => {
			if (route.request().method() === 'POST') {
				presses++;
				installing = true;
				progress = { phase: 'downloading', version: '1.3.1' };
				return route.fulfill({ status: 202, json: view() });
			}
			return away ? route.fulfill({ status: 503, body: 'HolyArrs is updating its data, back soon.\n' }) : route.fulfill({ json: view() });
		});
		await page.route('**/healthz', (route) => route.fulfill(away ? { json: { state: away } } : { body: 'ok\n' }));
		await open(page, '/health');
		const row = page.getByTestId('status-update-row').getByRole('button', { name: 'Update', exact: true });
		await row.click();
		await expect(page.getByTestId('ask-text')).toHaveText(/^Update to 1\.3\.1\? .*HolyArrs went back from 1\.3\.1 before\.$/s);
		await page.getByTestId('ask-no').click();
		expect(presses).toBe(0);
		// The question came on the Updates tab, where it starts after a yes.
		await expect(page).toHaveURL(/tab=updates/);
		await page.getByTestId('in-app-update-now').click();
		await page.getByTestId('ask-yes').click();
		const screen = page.getByTestId('update-screen');
		await expect(screen.getByRole('heading', { name: 'Updating to 1.3.1' })).toBeVisible();
		const now = screen.locator('[aria-current="step"]');
		await expect(now).toContainText('Downloading 1.3.1');
		await expect(screen.getByRole('progressbar')).toHaveCount(0); // no made-up number
		progress = { phase: 'downloading', version: '1.3.1', got: 30, size: 60 };
		await expect(screen.getByRole('progressbar')).toHaveAttribute('aria-valuenow', '50');
		progress = { phase: 'waiting', version: '1.3.1', message: 'Dune: Part Two' };
		await expect(now).toHaveText(/Waiting for Dune: Part Two to finish/);
		await noSidewaysScroll(page);
		await axe(page, 'the update screen');
		// Closed, the row keeps saying what runs, and its button opens the screen again.
		await page.keyboard.press('Escape');
		await expect(screen).toBeHidden();
		await expect(page.getByTestId('status-updates')).toContainText('Waiting for Dune: Part Two to finish');
		await page.getByTestId('in-app-update-now').click();
		await expect(screen).toBeVisible();
		expect(presses).toBe(1);
		// It stops: the reason, the version that stays, and another try.
		installing = false;
		progress = { phase: 'failed', version: '1.3.1', message: 'not enough free space in the config folder for the 60 MB download' };
		await expect(page.getByTestId('update-end')).toHaveText('The update stopped: not enough free space in the config folder for the 60 MB download');
		await expect(screen).toContainText('You have 1.3.0.');
		await page.getByTestId('update-retry').click();
		await expect(now).toContainText('Downloading');
		await expect.poll(() => presses).toBe(2);
		progress = { phase: 'waiting', version: '1.3.1', message: 'an import' };
		await expect(now).toHaveText(/Waiting for an import to finish/);
		progress = { phase: 'copying', version: '1.3.1' };
		await expect(now).toContainText('Copying the database');
		await expect(screen.locator('[data-step="waiting"]')).toContainText('Waiting for an import to finish');
		await expect(page.getByTestId('update-close')).toHaveCount(0);
		away = 'updating';
		await expect(now).toContainText('Getting your data ready');
		await page.keyboard.press('Escape');
		await expect(screen).toBeVisible();
		// The new version answers: the page reloads by itself and says so.
		away = '';
		running = '1.3.1';
		installing = false;
		progress = { phase: 'idle' };
		await expect(page.getByText('Updated to 1.3.1')).toBeVisible({ timeout: 20_000 });
		await expect(screen).toBeHidden();
		await expect(page.getByTestId('status-updates')).toContainText('You have 1.3.1.');
		await page.context().close();
	});
}

// Closed, and typing somewhere else when it stops: the screen stays away and a
// notice says it. The server's own no to a one-way version leads to the
// question, and a proxy's page is no answer.
test('status: a closed update never comes over typing, and odd answers end clearly', async ({ browser }) => {
	const page = await (await browser.newContext({ viewport: { width: 1280, height: 844 }, reducedMotion: 'reduce' })).newPage();
	await signIn(page, owner());
	let progress: Record<string, unknown> = { phase: 'idle' };
	let installing = false;
	let answer: 'start' | 'one-way' | 'proxy' = 'start';
	const sent: unknown[] = [];
	const view = () => ({ available: true, mode: 'off', mode_locked: false, check_on: true, source: 'image', launch: {}, running: '1.3.0', installing, progress });
	await page.route('**/api/v1/app/update', (route) => route.fulfill({ json: { on: true, feed: '', newer: true, latest: '1.3.1', version: '1.3.0', checked_at: '2026-12-26T09:00:00Z' } }));
	await page.route('**/api/v1/app/update/install*', (route) => {
		if (route.request().method() !== 'POST') return route.fulfill({ json: view() });
		const body = route.request().postDataJSON() as { one_way?: boolean } | null;
		sent.push(body);
		if (answer === 'proxy') return route.fulfill({ status: 200, contentType: 'text/html', body: '<!doctype html><p>Sign in</p>' });
		if (answer === 'one-way' && !body?.one_way) return route.fulfill({ status: 409, json: { error: 'no going back', one_way: true } });
		installing = true;
		progress = { phase: 'downloading', version: '1.3.1' };
		return route.fulfill({ status: 202, json: view() });
	});
	await open(page, '/health?tab=updates');
	const screen = page.getByTestId('update-screen');
	const update = async () => {
		await page.getByTestId('in-app-update-now').click();
		await page.getByTestId('ask-yes').click();
	};
	await update();
	await page.getByTestId('update-close').click();
	await expect(screen).toBeHidden();
	const field = page.getByRole('searchbox').or(page.getByRole('combobox')).or(page.locator('header input, [data-topbar] input')).first();
	await field.click();
	await page.keyboard.type('half a sen');
	installing = false;
	progress = { phase: 'failed', version: '1.3.1', message: 'the download stopped part way' };
	await expect(page.locator('.toasts')).toContainText('The update stopped: the download stopped part way');
	await expect(screen).toBeHidden();
	await expect(field).toHaveValue('half a sen');
	await page.getByTestId('toast-action').click();
	await expect(page.getByTestId('update-end')).toBeVisible();
	await page.getByTestId('update-close').click();

	await open(page, '/health?tab=updates');
	progress = { phase: 'idle' };
	answer = 'proxy';
	await update();
	await expect(page.getByTestId('update-end')).toHaveText('HolyArrs is not answering. Check that it is running.');
	answer = 'one-way';
	await page.getByTestId('update-retry').click();
	await expect(page.getByTestId('ask-text')).toHaveText("After this update you can't go back to an older version.");
	await page.getByTestId('ask-yes').click();
	await expect(screen.locator('[aria-current="step"]')).toContainText('Downloading 1.3.1');
	expect(sent).toEqual([null, null, null, { one_way: true }]);
	await page.context().close();
});

// The proxy in front lets /healthz through (docs/run/probes.md) but its own
// sign-in ended: every answer about the update is its page. There is a way out.
test('status: an update cut off by a proxy offers a way out', async ({ browser }) => {
	const page = await (await browser.newContext({ viewport: { width: 390, height: 844 }, reducedMotion: 'reduce' })).newPage();
	await signIn(page, owner());
	let cut = false;
	let phase = 'idle';
	const view = () => ({ available: true, mode: 'off', mode_locked: false, check_on: true, source: 'image', launch: {}, running: '1.3.0', installing: phase !== 'idle', progress: { phase, version: '1.3.1' } });
	await page.route('**/api/v1/app/update', (route) => route.fulfill({ json: { on: true, feed: '', newer: true, latest: '1.3.1', version: '1.3.0', checked_at: '2026-12-26T09:00:00Z' } }));
	await page.route('**/api/v1/app/update/install*', (route) => {
		if (cut) return route.fulfill({ status: 403, contentType: 'text/html', body: '<!doctype html><p>Sign in</p>' });
		if (route.request().method() === 'POST') phase = 'restarting';
		return route.fulfill({ json: view() });
	});
	await open(page, '/health?tab=updates');
	await page.clock.install();
	await page.getByTestId('in-app-update-now').click();
	await page.getByTestId('ask-yes').click();
	const screen = page.getByTestId('update-screen');
	await expect(screen.locator('[aria-current="step"]')).toContainText('Restarting');
	await expect(screen.getByRole('button')).toHaveCount(0);
	cut = true;
	for (let i = 0; i < 20; i++) {
		await page.clock.runFor(5_000);
		await page.waitForTimeout(50);
	}
	await expect(page.getByTestId('update-reload')).toBeVisible();
	await expect(screen).not.toContainText('doctype');
	// While nothing answers at all it stays: this page comes back by itself, a browser's error page doesn't.
	await page.route('**/healthz', (route) => route.abort());
	await page.getByTestId('update-reload').click();
	await page.waitForTimeout(500);
	await expect(screen).toBeVisible();
	// Something answers: the reload brings up whatever sign-in is in front.
	await page.unroute('**/healthz');
	phase = 'idle';
	cut = false;
	await Promise.all([page.waitForEvent('load'), page.getByTestId('update-reload').click()]);
	await page.context().close();
});

// Another person's update: a page with text somebody filled in, even once the
// field is left, stays theirs. One with nothing to lose shows the screen.
for (const [doing, name] of [['typed', 'leaves filled in text alone'], ['matched', 'leaves matches made by hand alone'], ['nothing', 'shows on a free page']]) {
	test(`status: another person's update ${name}`, async ({ browser }) => {
		const page = await (await browser.newContext({ viewport: { width: 1280, height: 844 }, reducedMotion: 'reduce' })).newPage();
		await signIn(page, owner());
		let tell = false;
		await page.route(/\/live(\?|$)/, (route) => (tell ? route.fulfill({ contentType: 'text/event-stream', body: 'id: x-1\ndata: {"topic":"update","data":{"from":"1.3.0","to":"1.3.1","back":false}}\n\n' }) : route.abort()));
		await page.route('**/api/v1/app/update/install*', (route) => route.fulfill({ json: { available: true, mode: 'off', mode_locked: false, check_on: true, source: 'image', launch: {}, running: '1.3.0', installing: true, progress: { phase: 'restarting', version: '1.3.1' } } }));
		const field = page.locator('#if-paths');
		if (doing === 'matched') {
			// Import files by hand: the matches live only on the page.
			await page.route('**/api/v1/manual-import/scan', (route) => route.fulfill({ json: { path: '/dl', more: false, files: [{ path: '/dl/Copper.Valley.S01E02.mkv', name: 'Copper.Valley.S01E02.mkv', size: 10, kind: 'video', guess: { title_id: 7, title_name: 'Copper Valley', title_kind: 'show', year: 2025, version_id: 3, season: 1, episode: 2, confidence: 1 } }] } }));
			await page.goto('/library/import-files?path=/dl');
			await expect(page.getByTestId('import-file')).toContainText('Copper Valley');
		} else {
			// This form has a Save button of its own, and no bar that says there are unsaved changes.
			await page.goto('/settings/library-folders');
			await page.waitForLoadState('networkidle');
			await expect(field).toBeEditable();
			if (doing === 'typed') await field.fill('/media/extra');
		}
		await page.locator('h1').first().click();
		tell = true;
		if (doing !== 'nothing') {
			await page.waitForTimeout(6_000);
			await expect(page.getByTestId('update-screen')).toBeHidden();
			if (doing === 'typed') await expect(field).toHaveValue('/media/extra');
			else await expect(page.getByTestId('import-file')).toContainText('Copper Valley');
		} else await expect(page.getByTestId('update-screen')).toBeVisible({ timeout: 15_000 });
		await page.context().close();
	});
}

// Two pages follow an update that fails; Try again on one of them works. The
// other drops the old failure and follows the new one.
test('status: a page that shows a failed update follows the next one', async ({ browser }) => {
	const page = await (await browser.newContext({ viewport: { width: 1280, height: 844 }, reducedMotion: 'reduce' })).newPage();
	await signIn(page, owner());
	let tell = false;
	let progress: Record<string, unknown> = { phase: 'idle' };
	let installing = false;
	await page.route(/\/live(\?|$)/, (route) => (tell ? route.fulfill({ contentType: 'text/event-stream', body: 'id: x-1\ndata: {"topic":"update","data":{"from":"1.3.0","to":"1.3.1","back":false}}\n\n' }) : route.abort()));
	await page.route('**/api/v1/app/update', (route) => route.fulfill({ json: { on: true, feed: '', newer: true, latest: '1.3.1', version: '1.3.0', checked_at: '2026-12-26T09:00:00Z' } }));
	await page.route('**/api/v1/app/update/install*', (route) => {
		if (route.request().method() === 'POST') progress = { phase: 'failed', version: '1.3.1', message: 'the download stopped part way', at: '2026-12-26T10:00:00Z' };
		return route.fulfill({ json: { available: true, mode: 'off', mode_locked: false, check_on: true, source: 'image', launch: {}, running: '1.3.0', installing, progress } });
	});
	await open(page, '/health?tab=updates');
	await page.getByTestId('in-app-update-now').click();
	await page.getByTestId('ask-yes').click();
	await expect(page.getByTestId('update-end')).toBeVisible();
	progress = { phase: 'restarting', version: '1.3.1', at: '2026-12-26T10:01:00Z' };
	installing = true;
	tell = true;
	await expect(page.getByTestId('update-screen').getByRole('heading', { name: 'Updating to 1.3.1' })).toBeVisible({ timeout: 15_000 });
	await expect(page.getByTestId('update-end')).toHaveCount(0);
	await page.context().close();
});

for (const width of [1280, 390]) {
	test(`status: storage that fails to load says so, and Try again asks every time at ${width}`, async ({ browser }) => {
		const page = await (await browser.newContext({ viewport: { width, height: 844 } })).newPage();
		await signIn(page, owner());
		let asked = 0;
		let answer: (() => void) | undefined;
		await page.route('**/api/v1/health/disks', async (r) => {
			asked++;
			if (asked > 1) await new Promise<void>((done) => (answer = done));
			if (asked < 3) return r.fulfill({ status: 500, json: { error: 'down' } });
			return r.fulfill({ json: { disks: [{ path: '/movies', kind: 'movie', label: 'Films', free_bytes: 5e9, total_bytes: 0 }] } });
		});
		await page.goto('/health?tab=parts');
		const card = page.locator('section[aria-labelledby="s-disk"]');
		const again = card.getByRole('button', { name: 'Try again' });
		for (const n of [2, 3]) {
			await expect(again).toHaveAttribute('aria-busy', 'false');
			await again.press('Enter');
			await expect.poll(() => asked).toBe(n);
			// While it waits: still the failed line, never "no folders", and focus stays put.
			await expect(card).toContainText('Could not load storage.');
			await expect(card).not.toContainText('No library folders yet');
			await expect(again).toBeFocused();
			answer!();
			// A press that fails again says so; the line itself looks the same.
			if (n === 2) await expect(page.locator('.ui-toast, [data-testid="toast"], .toast').filter({ hasText: 'Could not load storage.' })).toBeVisible();
		}
		await expect(card).toContainText('Films');
		await expect(again).toHaveCount(0);
		// The size of the disk is unknown here, so there is no meter without a value.
		await expect(card.getByRole('meter')).toHaveCount(0);
		await noSidewaysScroll(page);
		await page.context().close();
	});

	test(`my alerts: the followed list stays usable while filtering and unfollowing at ${width}`, async ({ browser }) => {
		const page = await (await browser.newContext({ viewport: { width, height: 844 } })).newPage();
		await signIn(page, owner());
		const follows = Array.from({ length: 9 }, (_, i) => ({ title_id: i + 1, kind: 'movie', name: i < 2 ? `Pokémon ${i + 1}` : `Film ${i + 1}`, year: 1979 + i, unfollow: `/my/follows/test-${i + 1}` }));
		await page.route('**/api/v1/my/follows', (r) => r.fulfill({ json: { follows } }));
		await page.route('**/api/v1/my/follows/test-*', (r) => r.fulfill({ json: {} }));
		await page.goto('/settings/my-alerts');
		const rows = page.getByTestId('follows').getByRole('listitem');
		const find = page.getByRole('searchbox', { name: 'Filter followed titles' });
		await expect(rows).toHaveCount(9);
		await find.fill('pokemon');
		await expect(rows).toHaveCount(2);
		await rows.first().getByRole('button', { name: 'Unfollow' }).click();
		// Eight are left: the box still shows what filters the list, and clearing it brings the rest back.
		await expect(rows).toHaveCount(1);
		await expect(find).toHaveValue('pokemon');
		await find.fill('zzz');
		await expect(page.locator('#follows-me')).toContainText('Nothing matches.');
		await find.fill('');
		await expect(rows).toHaveCount(8);
		await noSidewaysScroll(page);
		await page.context().close();
	});
}

test('settings: the last tab is fully in view after a direct load on a phone', async ({ browser }) => {
	const page = await (await browser.newContext({ viewport: { width: 390, height: 844 } })).newPage();
	await signIn(page, owner());
	await page.goto('/settings/library-folders');
	const row = page.getByTestId('settings-nav');
	// The warning dots come in after the page and widen the row.
	await expect(row.locator('.flag').first()).toBeVisible();
	await expect(row.locator('[aria-current="page"]')).toBeInViewport({ ratio: 0.99 });
	await page.context().close();
});
