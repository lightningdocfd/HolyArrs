import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';
import { noSidewaysScroll, openAdvanced, owner, signIn } from '../helpers/helpers.ts';

// Pick rules: copy a ready-made set, change a step and a trait, save, see it
// after a reload, change it again, remove the copy (asked first); a
// ready-made set keeps its name and cannot be removed; a phone and
// accessibility.
test.describe.configure({ mode: 'serial' });

let page: Page;
test.beforeAll(async ({ browser }) => {
	page = await (await browser.newContext()).newPage();
	await signIn(page, owner());
});
test.afterAll(async () => {
	await page.context().close();
});

/** row is one set on the Pick rules list, found by its exact name. */
const row = (name: string) => page.getByTestId('pick-rule').filter({ has: page.getByText(name, { exact: true }) });

async function more(name: string, item: string) {
	await row(name).getByRole('button', { name: `More for ${name}` }).click();
	await page.getByRole('menu', { name: `More for ${name}` }).getByRole('menuitem', { name: item }).click();
}

test('copy Standard, change a step and a trait, save, and the changes stay after a reload', async () => {
	await page.goto('/settings/pick-rules');
	await expect(row('Standard')).toBeVisible();
	await more('Standard', 'Make a copy');
	await expect(page).toHaveURL(/\/settings\/pick-rules\/new\?from=\d+$/);
	await expect(page.getByRole('heading', { name: 'Add a quality set', level: 1 })).toBeVisible();
	await expect(page.getByLabel('Name', { exact: true })).toHaveValue('Standard copy');

	// A step: 4K web on.
	const fourK = page.getByRole('switch', { name: '4K web' });
	await expect(fourK).not.toBeChecked();
	await fourK.check();
	// A trait: HEVC is worth 25 points instead of 10.
	const hevc = page.getByLabel('Points for HEVC (smaller files)');
	await expect(hevc).toHaveValue('10');
	await hevc.fill('25');
	// Two steps rank equal; the button keeps the focus as its row moves into the box.
	const equal = page.getByTestId('step-equal-1080p_web');
	await equal.click();
	await expect(equal).toHaveAttribute('aria-pressed', 'true');
	await expect(equal).toBeFocused();
	// Moving a block keeps focus on the arrow; at the top edge it moves to the other one.
	const down = page.locator('[data-testid^="step-down-"]:not(.unused)').first();
	const id = (await down.getAttribute('data-testid'))!.replace('step-down-', '');
	await down.click();
	await expect(page.getByTestId(`step-down-${id}`)).toBeFocused();
	await page.getByTestId(`step-up-${id}`).click();
	await expect(page.getByTestId(`step-down-${id}`)).toBeFocused();

	const bar = page.getByTestId('savebar');
	await bar.getByRole('button', { name: 'Save' }).click();
	await expect(page.getByText('Standard copy made')).toBeVisible();
	await expect(page).toHaveURL(/\/settings\/pick-rules\/\d+$/);
	await expect(bar).toHaveCount(0);

	await page.reload();
	await expect(page.getByTestId('step-equal-1080p_web')).toHaveAttribute('aria-pressed', 'true');
	await expect(page.getByRole('heading', { name: 'Standard copy', level: 1 })).toBeVisible();
	await expect(page.getByRole('switch', { name: '4K web' })).toBeChecked();
	await expect(page.getByRole('switch', { name: '720p web' })).toBeChecked();
	await expect(page.getByLabel('Points for HEVC (smaller files)')).toHaveValue('25');
	await expect(page.getByLabel('Good enough at')).toHaveValue('1080p_web');
});

test('a mistake is named on its field before anything is sent, and Save keeps a change', async () => {
	// Turning off the Good enough step is caught on the page.
	await page.getByRole('switch', { name: '1080p web' }).uncheck();
	const bar = page.getByTestId('savebar');
	await bar.getByRole('button', { name: 'Save' }).click();
	await expect(page.getByText('Good enough must be a step that is on.')).toBeVisible();
	await bar.getByRole('button', { name: 'Discard' }).click();
	await expect(page.getByRole('switch', { name: '1080p web' })).toBeChecked();
	await expect(page.getByText('Good enough must be a step that is on.')).toHaveCount(0);

	await page.getByLabel('Wait for Usenet').fill('30');
	await bar.getByRole('button', { name: 'Save' }).click();
	await expect(page.getByText('Quality set saved')).toBeVisible();
	await expect(bar).toHaveCount(0);
	await page.reload();
	await expect(page.getByLabel('Wait for Usenet')).toHaveValue('30');
	await expect(page.getByLabel('Points for HEVC (smaller files)')).toHaveValue('25');
});

test('removing asks first, and then the copy is gone', async () => {
	await page.goto('/settings/pick-rules');
	await expect(row('Standard copy')).toContainText('Not used yet');
	await more('Standard copy', 'Remove');
	const sheet = page.getByRole('dialog', { name: 'Remove this quality set?' });
	await expect(sheet).toContainText('Standard copy');
	await sheet.getByRole('button', { name: 'Cancel' }).click();
	await expect(sheet).toBeHidden();
	await expect(row('Standard copy')).toHaveCount(1);

	await more('Standard copy', 'Remove');
	await sheet.getByRole('button', { name: 'Remove', exact: true }).click();
	await expect(page.getByText('Standard copy removed')).toBeVisible();
	await expect(row('Standard copy')).toHaveCount(0);
	await page.reload();
	await expect(row('Standard')).toHaveCount(1);
	await expect(row('Standard copy')).toHaveCount(0);
});

test('a ready-made set cannot be removed or renamed, but can be copied and changed', async () => {
	await page.goto('/settings/pick-rules');
	await row('Standard').getByRole('button', { name: 'More for Standard' }).click();
	const menu = page.getByRole('menu', { name: 'More for Standard' });
	await expect(menu.getByRole('menuitem', { name: 'Make a copy' })).toBeVisible();
	await expect(menu.getByRole('menuitem', { name: /^Remove/ })).toHaveCount(0);
	await page.keyboard.press('Escape');

	await row('Standard').getByRole('link', { name: 'Change' }).click();
	await expect(page.getByRole('heading', { name: 'Standard', level: 1 })).toBeVisible();
	await expect(page.getByTestId('preset-name')).toContainText('Standard');
	await expect(page.getByLabel('Name', { exact: true })).toHaveCount(0);
	await expect(page.getByRole('switch', { name: '1080p web' })).toBeVisible();
	await expect(page.getByRole('link', { name: 'Make a copy' })).toBeVisible();
});

test('a new set starts for movies and TV shows; ticking Music switches to the music steps', async () => {
	await page.goto('/settings/pick-rules/new');
	await expect(page.getByLabel('Movies', { exact: true })).toBeChecked();
	await expect(page.getByLabel('TV shows', { exact: true })).toBeChecked();
	await expect(page.getByRole('switch', { name: '1080p web' })).toBeVisible();
	await page.getByLabel('Music', { exact: true }).check();
	await expect(page.getByLabel('Movies', { exact: true })).not.toBeChecked();
	await expect(page.getByRole('switch', { name: 'Lossless (CD quality)' })).toBeChecked();
	await expect(page.getByRole('switch', { name: '1080p web' })).toHaveCount(0);
	// Nothing was made: leaving asks first.
	// The page header has no back link; leave through the Settings menu.
	await page.getByRole('navigation', { name: 'Main', exact: true }).getByRole('link', { name: 'Quality Rules', exact: true }).click();
	await page.getByRole('dialog', { name: 'Leave without saving?' }).getByRole('button', { name: 'Leave without saving' }).click();
	await expect(page).toHaveURL(/\/settings\/pick-rules$/);
});

// Your own traits: made on the list page (mistakes named first), used
// in a copy's Never, and taken out of it again when removed. Whatever the
// test made is removed at the end, pass or fail.
test('your own trait is made, used in Never and taken out of the rules when removed', async () => {
	test.setTimeout(90_000);
	const me = (await (await page.request.get('/api/v1/auth/me')).json()) as { csrf: string };
	const call = (method: string, path: string, data?: unknown) => page.request.fetch(`/api/v1${path}`, { method, data, headers: { 'X-CSRF-Token': me.csrf } });
	try {
		await page.goto('/settings/pick-rules');
		const card = page.locator('#own-traits');
		await expect(card).toContainText('No traits of your own');
		await card.getByRole('button', { name: 'Make a trait' }).click();
		const sheet = page.getByRole('dialog', { name: 'Make a trait' });
		await sheet.getByLabel('Name').fill('Dutch subs');
		await sheet.getByRole('button', { name: 'Make trait' }).click();
		await expect(sheet.getByText('List at least one word or pattern.')).toBeVisible();
		await sheet.getByLabel('Words').fill('NLSubs\n/(open/');
		await sheet.getByRole('button', { name: 'Make trait' }).click();
		await expect(sheet.getByText('/(open/ is not a pattern HolyArrs can read (missing closing )).')).toBeVisible();
		await sheet.evaluate((el) => Promise.all(el.getAnimations().map((x) => x.finished)));
		expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
		await sheet.getByLabel('Words').fill('NLSubs\n/\\bdutch\\b/');
		await sheet.getByRole('button', { name: 'Make trait' }).click();
		await expect(page.getByText('Dutch subs made')).toBeVisible();
		await expect(page.getByTestId('own-trait')).toContainText('Name has: NLSubs, /\\bdutch\\b/');

		// A copy of Standard never takes it.
		await more('Standard', 'Make a copy');
		const never = page.getByLabel('Add to Never');
		await expect(never.locator('optgroup[label="Your traits"] option', { hasText: 'Dutch subs' })).toHaveCount(1);
		await never.selectOption({ label: 'Dutch subs' });
		await expect(page.getByTestId('never').getByText('Dutch subs')).toBeVisible();
		await page.getByTestId('savebar').getByRole('button', { name: 'Save' }).click();
		await expect(page).toHaveURL(/\/settings\/pick-rules\/\d+$/);
		const copy = page.url();
		await page.reload();
		await expect(page.getByTestId('never').getByText('Dutch subs')).toBeVisible();

		// Removing the trait takes it out of the copy.
		await page.goto('/settings/pick-rules');
		await page.getByTestId('own-trait').getByRole('button', { name: 'More for Dutch subs' }).click();
		await page.getByRole('menu', { name: 'More for Dutch subs' }).getByRole('menuitem', { name: 'Remove' }).click();
		await page.getByRole('dialog', { name: 'Remove this trait?' }).getByRole('button', { name: 'Remove', exact: true }).click();
		await expect(page.getByText('Dutch subs removed')).toBeVisible();
		await expect(page.getByTestId('own-trait')).toHaveCount(0);
		await page.goto(copy);
		await expect(page.getByTestId('never')).not.toContainText('Dutch subs');
	} finally {
		const ts = ((await (await call('GET', '/own-traits')).json()) as { own_traits: { id: number }[] }).own_traits;
		for (const t of ts) await call('DELETE', `/own-traits/${t.id}`);
		const rs = ((await (await call('GET', '/pick-rules')).json()) as { pick_rules: { id: number; name: string }[] }).pick_rules;
		for (const r of rs.filter((x) => x.name === 'Standard copy')) await call('DELETE', `/pick-rules/${r.id}`);
	}
});

// A trait built from an indexer flag condition keeps the flag picked.
test('a trait is made from an indexer flag condition', async () => {
	const me = (await (await page.request.get('/api/v1/auth/me')).json()) as { csrf: string };
	try {
		await page.goto('/settings/pick-rules');
		await page.locator('#own-traits').getByRole('button', { name: 'Make a trait' }).click();
		const sheet = page.getByRole('dialog', { name: 'Make a trait' });
		await sheet.getByLabel('Name').fill('From inside');
		await sheet.getByTestId('ot-match').getByText('Conditions', { exact: true }).click();
		// The four choices don't fit on one line here: they wrap, and nothing slides sideways (#3444).
		const sideways = await sheet.locator('form').evaluate((f) => f.parentElement!.scrollWidth - f.parentElement!.clientWidth);
		expect(sideways).toBeLessThanOrEqual(0);
		const cond = sheet.getByTestId('ot-condition');
		await cond.getByLabel('What condition 1 tests').selectOption({ label: 'Indexer flag' });
		await expect(cond.getByLabel('Value')).toHaveValue('freeleech');
		await cond.getByLabel('Value').selectOption({ label: 'Internal' });
		await sheet.getByRole('button', { name: 'Make trait' }).click();
		await expect(page.getByTestId('own-trait')).toContainText('Indexer flag: Internal');
		await page.reload();
		await expect(page.getByTestId('own-trait')).toContainText('Indexer flag: Internal');
	} finally {
		const ts = ((await (await page.request.get('/api/v1/own-traits')).json()) as { own_traits: { id: number }[] }).own_traits;
		for (const t of ts) await page.request.delete(`/api/v1/own-traits/${t.id}`, { headers: { 'X-CSRF-Token': me.csrf } });
	}
});

// A trait an app sent keeps its tests; only its name is yours to change,
// and the app sending it again leaves that name.
test('a trait an app sent is renamed and keeps the name when sent again', async () => {
	const me = (await (await page.request.get('/api/v1/auth/me')).json()) as { csrf: string };
	const call = (method: string, path: string, data?: unknown) => page.request.fetch(`/api/v1${path}`, { method, data, headers: { 'X-CSRF-Token': me.csrf } });
	const was = (await (await call('GET', '/settings/old-app-api')).json()) as { enabled: boolean };
	expect((await call('PUT', '/settings/old-app-api', { enabled: true })).ok()).toBe(true);
	const made = (await (await call('POST', '/settings/old-app-api/keys/sonarr')).json()) as { key: string };
	const format = { name: 'Remux-2160p (shows)', specifications: [{ name: 'remux', implementation: 'ReleaseTitleSpecification', negate: false, required: false, fields: [{ name: 'value', value: 'remux' }] }] };
	const headers = { 'X-Api-Key': made.key, 'Content-Type': 'application/json' };
	let formatId = 0;
	try {
		const sent = await page.request.post('/sonarr/api/v3/customformat', { headers, data: format });
		expect(sent.status()).toBe(201);
		formatId = ((await sent.json()) as { id: number }).id;
		await page.goto('/settings/pick-rules');
		const group = page.getByTestId('imported-traits');
		await group.locator('summary').click();
		await group.getByRole('button', { name: 'More for Remux-2160p (shows)' }).click();
		await page.getByRole('menu').getByRole('menuitem', { name: 'Rename' }).click();
		const sheet = page.getByRole('dialog', { name: 'Rename' });
		await sheet.getByLabel('Name').fill(' ');
		await sheet.getByRole('button', { name: 'Save' }).click();
		await expect(sheet.locator('#ot-rename-error')).toBeVisible();
		await sheet.getByLabel('Name').fill('Remux-2160p');
		await sheet.evaluate((el) => Promise.all(el.getAnimations().map((x) => x.finished)));
		expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
		await page.setViewportSize({ width: 390, height: 844 });
		await noSidewaysScroll(page);
		await sheet.getByRole('button', { name: 'Save' }).click();
		await expect(page.getByText('Remux-2160p saved')).toBeVisible();
		await page.setViewportSize({ width: 1280, height: 720 });
		expect((await page.request.put(`/sonarr/api/v3/customformat/${formatId}`, { headers, data: { ...format, id: formatId } })).ok()).toBe(true);
		await page.reload();
		await group.locator('summary').click();
		await expect(group.getByText('Remux-2160p', { exact: true })).toBeVisible();
	} finally {
		if (formatId) await page.request.delete(`/sonarr/api/v3/customformat/${formatId}`, { headers });
		await call('PUT', '/settings/old-app-api', { enabled: was.enabled });
		await page.setViewportSize({ width: 1280, height: 720 });
	}
});

test('a phone: the list and the editor fit without sideways scroll', async () => {
	await page.setViewportSize({ width: 320, height: 720 });
	await page.goto('/settings/pick-rules');
	await expect(row('Standard')).toBeVisible();
	await noSidewaysScroll(page);
	await row('Standard').getByRole('link', { name: 'Change' }).click();
	await expect(page.getByRole('switch', { name: '1080p web' })).toBeVisible();
	await openAdvanced(page);
	await noSidewaysScroll(page);
	await page.setViewportSize({ width: 1280, height: 720 });
});

test('accessibility: the list, the remove sheet and a copy in the editor with Advanced open', async () => {
	await page.goto('/settings/pick-rules');
	await expect(row('Standard')).toBeVisible();
	expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
	// The remove sheet, on a set nothing uses (a fresh copy, made and then removed).
	await more('Standard', 'Make a copy');
	await page.getByTestId('savebar').getByRole('button', { name: 'Save' }).click();
	await expect(page).toHaveURL(/\/settings\/pick-rules\/\d+$/);
	await page.goto('/settings/pick-rules');
	await more('Standard copy', 'Remove');
	const sheet = page.getByRole('dialog', { name: 'Remove this quality set?' });
	await expect(sheet).toBeVisible();
	await sheet.evaluate((el) => Promise.all(el.getAnimations().map((x) => x.finished)));
	expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
	await sheet.getByRole('button', { name: 'Remove', exact: true }).click();
	await expect(row('Standard copy')).toHaveCount(0);
	await more('Standard', 'Make a copy');
	// Wait for the editor: the list's own trait windows also hold a Name field.
	await expect(page).toHaveURL(/\/settings\/pick-rules\/new\?from=\d+$/);
	await expect(page.getByLabel('Name', { exact: true })).toHaveValue('Standard copy');
	await openAdvanced(page);
	// The save bar rises in (opacity from 0); check its colours once it has settled.
	const bar = page.getByTestId('savebar');
	await bar.evaluate((el) => Promise.all(el.getAnimations({ subtree: true }).map((x) => x.finished)));
	expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
});

test('opening a set, or undoing a change by hand, shows no unsaved change; a real one does', async () => {
	test.setTimeout(90_000); // every set, and thirteen changes made and put back
	const me = (await (await page.request.get('/api/v1/auth/me')).json()) as { csrf: string };
	const call = (method: string, path: string, data?: unknown) => page.request.fetch(`/api/v1${path}`, { method, data, headers: { 'X-CSRF-Token': me.csrf } });
	type Rules = { id: number; name: string; kinds: string[]; body: Record<string, unknown> };
	const all = ((await (await call('GET', '/pick-rules')).json()) as { pick_rules: Rules[] }).pick_rules;
	const standard = (await (await call('GET', `/pick-rules/${all.find((r) => r.name === 'Standard')!.id}`)).json()) as Rules;
	// Prefers torrents with "first" off, has equal steps, and carries a TRaSH Guides profile.
	const body = { ...standard.body, protocol: { prefer: 'torrent', wait_minutes_torrent: 0, wait_minutes_usenet: 0, skip_wait_at_good_enough: false }, equal_steps: [['1080p_web', '1080p_tv']], synced: { from: 'trash', app: 'radarr', profile_id: 'x', name: 'Guide', at: '2026-01-01T00:00:00Z' } };
	const sent = await call('POST', '/pick-rules', { name: 'Guide set', kinds: ['movie', 'show'], body, movie_folder_id: 0, show_folder_id: 0 });
	expect(sent.status(), await sent.text()).toBeLessThan(300);
	const made = (await sent.json()) as Rules;
	const bar = page.getByTestId('savebar');
	const open = async (id: number) => {
		await page.goto(`/settings/pick-rules/${id}`);
		await expect(page.locator('#pr-replace-small')).toBeVisible();
	};
	try {
		expect(all.some((r) => r.kinds.includes('music'))).toBe(true);
		for (const r of [...all, made]) {
			await open(r.id);
			await expect(bar, r.name).toHaveCount(0);
		}
		await expect(page.getByTestId('trash-resync')).toBeEnabled();
		await openAdvanced(page);

		// Each change shows the bar, and putting it back by hand hides it.
		const box = (id: string, v: string) => () => page.locator(id).fill(v);
		const chip = (name: string) => () => page.getByRole('button', { name, exact: true }).first().click();
		const pick = (name: string) => () => page.getByRole('radio', { name, exact: true }).click();
		const undo: [string, () => Promise<unknown>, () => Promise<unknown>][] = [
			['small files', () => page.locator('#pr-replace-small').check(), () => page.locator('#pr-replace-small').uncheck()],
			['prefer', pick('Either'), pick('Torrent')],
			['torrents first', () => page.locator('#pr-protocol-first').check(), () => page.locator('#pr-protocol-first').uncheck()],
			['good enough points', box('#pr-good-enough-points', '5'), box('#pr-good-enough-points', '')],
			['fixed copies age', box('#pr-proper-age', '3'), box('#pr-proper-age', '')],
			['size', box('#pr-size-max', '7'), box('#pr-size-max', '6')],
			['language', chip('French'), chip('French')],
			['equal steps', () => page.getByTestId('step-equal-1080p_tv').click(), () => page.getByTestId('step-equal-1080p_tv').click()],
			['name', box('#pr-name', 'Other'), box('#pr-name', 'Guide set')],
			['kinds', () => page.locator('#pr-kinds').getByLabel('TV shows').uncheck(), () => page.locator('#pr-kinds').getByLabel('TV shows').check()],
			['movie folder', () => page.locator('#pr-folder-movie').selectOption({ index: 1 }), () => page.locator('#pr-folder-movie').selectOption({ index: 0 })],
			['show folder', () => page.locator('#pr-folder-show').selectOption({ index: 1 }), () => page.locator('#pr-folder-show').selectOption({ index: 0 })],
			['a step size', () => page.locator('#pr-size-add').selectOption('1080p_web'), () => page.getByTestId('own-sizes').getByRole('button').click()]
		];
		for (const [what, change, back] of undo) {
			await change();
			await expect(bar, `${what} changed`).toBeVisible();
			await back();
			await expect(bar, `${what} put back`).toHaveCount(0);
		}
		// Leaving the empty blocked group box adds nothing; a group added and taken off neither.
		const group = page.locator('#pr-group-add');
		await group.focus();
		await group.blur();
		await expect(bar).toHaveCount(0);
		await group.fill('AAA');
		await group.press('Enter');
		await expect(bar).toBeVisible();
		await page.getByRole('button', { name: 'Remove AAA' }).click();
		await expect(bar).toHaveCount(0);
		// With a change, leaving asks first; with it put back, it asks nothing.
		const away = page.locator('aside').getByRole('link', { name: 'Quality Rules', exact: true });
		const ask = page.getByRole('dialog', { name: 'Leave without saving?' });
		await page.locator('#pr-replace-small').check();
		await away.click();
		await ask.getByRole('button', { name: 'Stay' }).click();
		await expect(ask).toBeHidden();
		await page.locator('#pr-replace-small').uncheck();
		await away.click();
		await expect(page).toHaveURL(/\/settings\/pick-rules$/);
		await expect(ask).toHaveCount(0);

		// A real change is still kept, and stays after a reload.
		await open(made.id);
		await page.locator('#pr-replace-small').check();
		await bar.getByRole('button', { name: 'Save' }).click();
		await expect(bar).toHaveCount(0);
		await page.reload();
		await expect(page.locator('#pr-replace-small')).toBeChecked();
		await expect(bar).toHaveCount(0);
	} finally {
		await call('DELETE', `/pick-rules/${made.id}`);
	}
});
