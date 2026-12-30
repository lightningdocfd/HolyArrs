import { expect, test, type Page } from '@playwright/test';
import { noSidewaysScroll, owner, signIn } from '../helpers/helpers.ts';

// The pop-up forms in Settings: the first box is ready to type in, focus goes back to the button that
// opened it, typed words are not lost to a stray tap or Escape, and the list behind keeps its place.

let page: Page;
const names = ['Forms one', 'Forms two'];
test.beforeAll(async ({ browser }) => {
	page = await (await browser.newContext({ viewport: { width: 1280, height: 900 } })).newPage();
	await signIn(page, owner());
	const { csrf } = (await (await page.request.get('/api/v1/auth/me')).json()) as { csrf: string };
	const post = async (path: string, data: unknown) => {
		const made = await page.request.post(`/api/v1${path}`, { headers: { 'X-CSRF-Token': csrf }, data });
		if (!made.ok() && !/that name/.test(await made.text())) throw new Error(`${path}: ${await made.text()}`);
	};
	await post('/downloaders', { name: 'Forms', kind: 'transmission', url: 'http://10.99.99.1:9091', allow_local_network: true, category: 'forms' });
	await post('/media-servers', { name: 'Forms', kind: 'jellyfin', url: 'http://10.99.99.1:8096', token: 'abc', allow_local_network: true });
	await post('/alerts', { name: 'Forms', kind: 'discord', enabled: true, moments: [], url: 'https://discord.com/api/webhooks/123/abc' });
	const { kinds } = (await (await page.request.get('/api/v1/subtitle-sites/kinds')).json()) as { kinds: { kind: string; needs_account: boolean; later: boolean }[] };
	const site = kinds.find((k) => !k.needs_account && !k.later)!;
	await post('/subtitle-sites', { kind: site.kind, name: 'Forms', url: 'http://10.99.99.1:9', priority: 25, allow_local_network: true, enabled: false, limits: { gap_ms: 10, per_window: 60, window_seconds: 3600, downloads_per_day: 0 } });
	const { library_folders: folders } = (await (await page.request.get('/api/v1/library-folders')).json()) as { library_folders: { id: number; kind: string }[] };
	await post('/outside-lists', { name: 'Forms', kind: 'tmdb_list', title_kind: 'movie', ref: '1', library_folder_id: folders.find((f) => f.kind === 'movie')!.id, enabled: false, sync_every_hours: 12 });
	const { sources } = (await (await page.request.get('/api/v1/sources')).json()) as { sources: { name: string }[] };
	for (const [i, name] of names.entries()) {
		if (sources.some((x) => x.name === name)) continue;
		const made = await page.request.post('/api/v1/sources', { headers: { 'X-CSRF-Token': csrf }, data: { name, url: `http://10.99.99.${i + 1}:9/api`, api_key: 'abc', format: 'newznab', protocol: 'usenet', priority: 25, allow_local_network: true } });
		expect(made.ok(), await made.text()).toBe(true);
	}
});
test.beforeEach(async () => {
	await page.setViewportSize({ width: 1280, height: 900 });
	await page.goto('/settings/sources');
});
test.afterAll(async () => {
	await page.context().close();
});

const row = (name: string) => page.getByTestId('source').filter({ hasText: name });
const change = (name: string) => row(name).getByRole('button', { name: 'Change' });
const form = () => page.getByRole('dialog', { name: /^(Change |Add an Indexer)/ });
const question = () => page.getByRole('dialog').filter({ hasText: 'Leave without saving?' });
const outside = () => page.mouse.click(8, 450);

test('the form opens with its first box focused, and the list behind keeps its place', async () => {
	await change(names[1]).click();
	await expect(form().getByLabel('Name', { exact: true })).toBeFocused();
	await expect(row(names[1])).toHaveCount(1);
});

for (const way of ['Cancel', 'Escape', 'Close', 'outside'] as const) {
	test(`focus goes back to Change after ${way}`, async () => {
		await change(names[1]).focus();
		await page.keyboard.press('Enter');
		await expect(form()).toBeVisible();
		if (way === 'Escape') await page.keyboard.press('Escape');
		else if (way === 'outside') await outside();
		else await form().getByRole('button', { name: way, exact: true }).click();
		await expect(form()).toHaveCount(0);
		await expect(change(names[1])).toBeFocused();
	});
}

test('focus goes back to Change after Save', async () => {
	await change(names[1]).click();
	await form().getByLabel('Name', { exact: true }).fill('Forms two');
	await form().getByRole('button', { name: 'Save', exact: true }).click();
	await expect(form()).toHaveCount(0);
	await expect(change(names[1])).toBeFocused();
});

test('focus goes back to Add an Indexer', async () => {
	const add = page.getByRole('button', { name: 'Add an Indexer' });
	await add.click();
	await page.keyboard.press('Escape');
	await expect(form()).toHaveCount(0);
	await expect(add).toBeFocused();
});

for (const [path, row] of [
	['downloaders', 'downloader'],
	['media-servers', 'media-server'],
	['alerts', 'alert'],
	['outside-lists', 'outside-list'],
	['subtitles', 'subtitle-site']
]) {
	test(`${path}: focus goes in and back, and typed words are kept`, async () => {
		await page.goto(`/settings/${path}`);
		const button = page.getByTestId(row).filter({ hasText: 'Forms' }).getByRole('button', { name: /^Change/ });
		await button.click();
		const name = page.getByRole('dialog', { name: 'Change Forms' }).getByLabel('Name', { exact: true });
		await expect(name).toBeFocused();
		await name.fill('Half typed');
		await page.keyboard.press('Escape');
		await question().getByRole('button', { name: 'Stay', exact: true }).click();
		await expect(question()).toHaveCount(0);
		await expect(name).toHaveValue('Half typed');
		await outside();
		await question().getByRole('button', { name: 'Leave without saving', exact: true }).click();
		await expect(page.getByRole('dialog')).toHaveCount(0);
		await expect(button).toBeFocused();
	});
}

test('a clean-up rule half filled in asks too', async () => {
	await page.goto('/settings/cleanup');
	await page.getByRole('button', { name: 'New rule' }).click();
	await expect(page.getByTestId('cleanup-name')).toBeFocused();
	await page.getByTestId('cleanup-name').fill('Half typed');
	await page.keyboard.press('Escape');
	await question().getByRole('button', { name: 'Stay', exact: true }).click();
	await expect(page.getByTestId('cleanup-name')).toHaveValue('Half typed');
});

for (const way of ['a link in the form', 'Back'] as const) {
	test(`typed words are kept until you say so: ${way}`, async () => {
		await page.goto('/settings/alerts');
		await page.getByRole('link', { name: 'Indexers', exact: true }).first().click();
		await expect(page).toHaveURL(/\/settings\/sources$/);
		await page.getByRole('button', { name: 'Add an Indexer' }).click();
		const name = form().getByLabel('Name', { exact: true });
		await name.fill('Half typed');
		const leave = async () => (way === 'Back' ? page.evaluate(() => history.back()) : form().getByTestId('sources-builtin-link').click());
		await leave();
		await question().getByRole('button', { name: 'Stay', exact: true }).click();
		await expect(question()).toHaveCount(0);
		await expect(name).toHaveValue('Half typed');
		await expect(page).toHaveURL(/\/settings\/sources$/);
		await leave();
		await question().getByRole('button', { name: 'Leave without saving', exact: true }).click();
		await expect(page).toHaveURL(way === 'Back' ? /\/settings\/alerts$/ : /\/add-ons\/indexers$/);
	});
}

test('a media server card reads its libraries again after a change', async () => {
	let title = 'Old films';
	await page.route(/\/api\/v1\/media-servers\/\d+\/libraries$/, (r) => r.fulfill({ json: { libraries: [{ key: '1', title, kind: 'movie' }] } }));
	await page.goto('/settings/media-servers');
	const card = page.getByTestId('media-server').filter({ hasText: 'Forms' });
	await card.getByTestId('owned-toggle').click();
	await expect(card).toContainText('Old films');
	title = 'New films';
	await card.getByRole('button', { name: 'Change', exact: true }).click();
	await page.locator('form.sc-form').getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('dialog')).toHaveCount(0);
	await expect(card).not.toContainText('Old films');
	await card.getByTestId('owned-toggle').click();
	await expect(card).toContainText('New films');
	await page.unroute(/\/api\/v1\/media-servers\/\d+\/libraries$/);
});

for (const way of ['Escape', 'Close', 'outside'] as const) {
	test(`typed words are kept until you say so: ${way}`, async () => {
		const leave = async () => (way === 'Escape' ? page.keyboard.press('Escape') : way === 'outside' ? outside() : form().getByRole('button', { name: 'Close', exact: true }).click());
		await change(names[0]).click();
		await form().getByLabel('Name', { exact: true }).fill('Half typed');
		await leave();
		await question().getByRole('button', { name: 'Stay', exact: true }).click();
		await expect(question()).toHaveCount(0);
		await expect(form().getByLabel('Name', { exact: true })).toHaveValue('Half typed');
		await leave();
		await question().getByRole('button', { name: 'Leave without saving', exact: true }).click();
		await expect(form()).toHaveCount(0);
		await expect(change(names[0])).toBeFocused();
		// A form opened after that starts clean and closes without a question.
		await change(names[0]).click();
		await expect(form().getByLabel('Name', { exact: true })).toHaveValue(names[0]);
		await page.keyboard.press('Escape');
		await expect(form()).toHaveCount(0);
	});
}

test('Escape pressed again and again never drops typed words', async () => {
	await change(names[0]).click();
	const name = form().getByLabel('Name', { exact: true });
	await name.fill('Half typed');
	// The browser holds back one Escape in a row for a page and closes the dialog itself on a later one.
	for (let i = 1; i <= 6; i++) {
		await page.keyboard.press('Escape');
		await expect(question()).toHaveCount(i % 2);
		await expect(name, `after Escape ${i}`).toHaveValue('Half typed');
	}
	await page.keyboard.press('Escape');
	await question().getByRole('button', { name: 'Leave without saving', exact: true }).click();
	await expect(form()).toHaveCount(0);
	await expect(change(names[0])).toBeFocused();
});

test('a tag taken off with a press counts as a change', async () => {
	await change(names[0]).click();
	const tags = form().getByPlaceholder('Type a tag, then Enter');
	await tags.fill('keepme');
	await tags.press('Enter');
	await form().getByRole('button', { name: 'Save', exact: true }).click();
	await expect(form()).toHaveCount(0);
	await change(names[0]).click();
	await form().getByRole('button', { name: 'Remove keepme', exact: true }).click();
	await outside();
	await question().getByRole('button', { name: 'Leave without saving', exact: true }).click();
	await expect(form()).toHaveCount(0);
	await change(names[0]).click();
	await expect(form().getByRole('button', { name: 'Remove keepme', exact: true })).toHaveCount(1);
	await page.keyboard.press('Escape');
	await expect(form()).toHaveCount(0);
});

test('a question still open when the save lands goes away', async () => {
	let go = () => {};
	const held = new Promise<void>((r) => (go = r));
	await page.route(/\/api\/v1\/sources\/\d+$/, async (r) => (r.request().method() === 'PUT' ? (await held, r.continue()) : r.continue()));
	await change(names[0]).click();
	await form().getByLabel('Name', { exact: true }).fill(names[0]);
	await form().getByRole('button', { name: 'Save', exact: true }).click();
	await page.keyboard.press('Escape');
	await expect(question()).toHaveCount(1);
	go();
	await expect(form()).toHaveCount(0);
	await expect(question()).toHaveCount(0);
	await page.unroute(/\/api\/v1\/sources\/\d+$/);
});

test('the pop-up keeps its title and boxes while it closes', async () => {
	await change(names[0]).click();
	const seen = await form().evaluate(async (el) => {
		const title = el.querySelector('h2')!.textContent;
		[...el.querySelectorAll('button')].find((b) => b.textContent!.trim() === 'Cancel')!.click();
		const out: string[] = [];
		while ((el as HTMLDialogElement).open) {
			if (el.querySelector('h2')!.textContent !== title || !el.querySelector('form')) out.push(el.querySelector('h2')!.textContent!);
			await new Promise((r) => requestAnimationFrame(r));
		}
		return out;
	});
	expect(seen).toEqual([]);
});

test('Tab reaches the buttons in the order they are drawn, both ways round', async () => {
	for (const dir of ['ltr', 'rtl']) {
		await page.evaluate((d) => document.documentElement.setAttribute('dir', d), dir);
		await change(names[0]).click();
		const x = await form().evaluate((el) => [...el.querySelectorAll('.ui-actions button')].map((b) => b.getBoundingClientRect().x));
		expect(x.length).toBeGreaterThan(1);
		expect(x).toEqual([...x].sort((a, b) => (dir === 'ltr' ? a - b : b - a)));
		await page.keyboard.press('Escape');
		await expect(form()).toHaveCount(0);
	}
	await page.evaluate(() => document.documentElement.removeAttribute('dir'));
});

test('frosted Glass draws one frame around a pop-up form', async () => {
	await change(names[0]).click();
	await page.evaluate(() => document.documentElement.setAttribute('data-frosted', ''));
	await expect(form().locator('section.ui-settings').first()).toHaveCSS('box-shadow', 'none');
});

test('a phone fits the pop-up form and its question', async () => {
	await page.setViewportSize({ width: 390, height: 844 });
	await change(names[0]).click();
	await form().getByLabel('Name', { exact: true }).fill('Half typed');
	await noSidewaysScroll(page);
	await page.keyboard.press('Escape');
	await expect(question().getByRole('button', { name: 'Stay', exact: true })).toBeInViewport();
	await question().getByRole('button', { name: 'Leave without saving', exact: true }).click();
	await expect(form()).toHaveCount(0);
});

// A save that is slower than the person: its answer must not reach a form it was not sent from.

/** Keeps the matching requests waiting until go() is called, then answers them or lets them through. */
async function hold(url: RegExp, method: string, answer?: { status?: number; json: unknown }) {
	let release = () => {};
	const held = new Promise<void>((r) => (release = r));
	const sent: { url: string; body: Record<string, unknown> }[] = [];
	await page.route(url, async (r) => {
		const q = r.request();
		if (q.method() !== method) return r.fallback();
		sent.push({ url: q.url(), body: q.postDataJSON() });
		await held;
		return answer ? r.fulfill(answer) : r.fallback();
	});
	return {
		sent,
		/** Answers what waits and returns once the page has had time to act on it. */
		async go() {
			const landed = page.waitForResponse((r) => r.request().method() === method && sent.some((s) => s.url === r.url()));
			release();
			await (await landed).finished();
			await page.waitForTimeout(500);
		},
		off: () => page.unroute(url)
	};
}
const refused = { status: 400, json: { error: 'No room left' } };
const press = (name: string) => page.getByRole('dialog').getByRole('button', { name, exact: true }).click();
const nameBox = () => page.getByRole('dialog').getByLabel('Name', { exact: true });
const saveButton = () => page.getByRole('dialog').getByRole('button', { name: 'Save', exact: true });

async function sabnzbd() {
	const { csrf } = (await (await page.request.get('/api/v1/auth/me')).json()) as { csrf: string };
	const headers = { 'X-CSRF-Token': csrf };
	for (const name of ['Slow one', 'Slow two']) {
		const made = await page.request.post('/api/v1/downloaders', { headers, data: { name, kind: 'sabnzbd', url: 'http://10.99.99.2:8080', secret: 'abc', allow_local_network: true, category: 'slow' } });
		if (!made.ok() && !/that name/.test(await made.text())) throw new Error(await made.text());
	}
	const settings = await (await page.request.get('/api/v1/settings/downloaders')).json();
	const put = async (data: unknown) => expect((await page.request.put('/api/v1/settings/downloaders', { headers, data })).ok()).toBe(true);
	await put({ ...settings, downloads_sab_outside: true });
	await page.goto('/settings/downloaders');
	return () => put(settings);
}
const downloader = (name: string) => page.getByTestId('downloader').filter({ hasText: name }).getByRole('button', { name: 'Change', exact: true });

test('a slow SABnzbd save writes its own values and leaves the next form alone', async () => {
	const restore = await sabnzbd();
	const first = await hold(/\/api\/v1\/settings\/downloaders$/, 'PUT');
	const writes: { url: string; body: Record<string, unknown> }[] = [];
	page.on('request', (q) => {
		if (q.method() === 'PUT' && /\/api\/v1\/downloaders\/\d+$/.test(q.url())) writes.push({ url: q.url(), body: q.postDataJSON() });
	});
	await downloader('Slow one').click();
	await page.getByLabel('Priority', { exact: true }).fill('7');
	await page.getByTestId('dl-outside-jobs').uncheck();
	await press('Save');
	await press('Cancel');
	await downloader('Slow two').click();
	await nameBox().fill('Half typed');
	await expect.soft(saveButton()).toBeEnabled();
	await first.go();
	await expect.poll(() => writes.length).toBe(1);
	expect(writes[0].body).toMatchObject({ name: 'Slow one', priority: 7 });
	await expect(nameBox()).toHaveValue('Half typed');
	// A box not touched in this form follows the stored choice.
	await expect(page.getByTestId('dl-outside-jobs')).not.toBeChecked();
	page.removeAllListeners('request');
	await first.off();
	await page.keyboard.press('Escape');
	await press('Leave without saving');
	await restore();
});

test('a slow save does not put back a box ticked in the next form', async () => {
	const restore = await sabnzbd();
	const first = await hold(/\/api\/v1\/settings\/downloaders$/, 'PUT');
	await downloader('Slow one').click();
	await page.getByTestId('dl-outside-jobs').uncheck();
	await press('Save');
	await press('Cancel');
	await downloader('Slow two').click();
	await page.getByTestId('dl-outside-jobs').uncheck();
	await page.getByTestId('dl-outside-jobs').check();
	await first.go();
	await expect(page.getByTestId('dl-outside-jobs')).toBeChecked();
	await first.off();
	await page.keyboard.press('Escape');
	await press('Leave without saving');
	await restore();
});

for (const [path, row, api] of [
	['downloaders', 'downloader', 'downloaders'],
	['media-servers', 'media-server', 'media-servers'],
	['alerts', 'alert', 'alerts'],
	['sources', 'source', 'sources'],
	['outside-lists', 'outside-list', 'outside-lists'],
	['subtitles', 'subtitle-site', 'subtitle-sites']
]) {
	const item = path === 'sources' ? 'Forms one' : 'Forms';
	const changeItem = () => page.getByTestId(row).filter({ hasText: item }).getByRole('button', { name: /^Change/ }).click();
	const url = new RegExp(`/api/v1/${api}/\\d+$`);

	test(`${path}: a late answer leaves the form opened again as it is`, async () => {
		await page.goto(`/settings/${path}`);
		const slow = await hold(url, 'PUT');
		await changeItem();
		await press('Save');
		await press('Cancel');
		await changeItem();
		await nameBox().fill('Half typed');
		await expect.soft(saveButton()).toBeEnabled();
		await slow.go();
		await expect(nameBox()).toHaveValue('Half typed');
		await slow.off();
		await page.keyboard.press('Escape');
		await press('Leave without saving');
	});

	test(`${path}: the same item opened again before the answer shows what was saved`, async () => {
		await page.goto(`/settings/${path}`);
		const slow = await hold(url, 'PUT');
		await changeItem();
		await nameBox().fill(`${item} new`);
		await press('Save');
		await page.keyboard.press('Escape');
		await press('Leave without saving');
		await expect(page.getByRole('dialog')).toHaveCount(0);
		await changeItem();
		await expect(nameBox()).toHaveValue(item);
		await slow.go();
		await slow.off();
		await expect.soft(nameBox()).toHaveValue(`${item} new`);
		await nameBox().fill(item);
		await saveButton().click();
		await expect(page.getByRole('dialog')).toHaveCount(0);
	});

	test(`${path}: a save that fails after Cancel is told in a message`, async () => {
		await page.goto(`/settings/${path}`);
		const slow = await hold(url, 'PUT', refused);
		await changeItem();
		await press('Save');
		await press('Cancel');
		await slow.go();
		await expect(page.getByText(`Couldn't save ${item}`, { exact: true })).toBeVisible();
		await slow.off();
	});
}

test('Save pressed twice sends once', async () => {
	const slow = await hold(/\/api\/v1\/sources\/\d+$/, 'PUT');
	await change(names[0]).click();
	await press('Save');
	await form().getByLabel('Name', { exact: true }).press('Enter');
	await expect(saveButton()).toBeDisabled();
	await slow.go();
	await expect(form()).toHaveCount(0);
	expect(slow.sent).toHaveLength(1);
	await slow.off();
});

test('Cancel, then Save on another item: each save goes to its own', async () => {
	const slow = await hold(/\/api\/v1\/sources\/\d+$/, 'PUT');
	await change(names[0]).click();
	await press('Save');
	await press('Cancel');
	await change(names[1]).click();
	await press('Save');
	await expect.poll(() => slow.sent.length).toBe(2);
	expect(slow.sent.map((s) => s.body.name)).toEqual(names);
	await slow.go();
	await expect(form()).toHaveCount(0);
	await slow.off();
});

test('a save that fails after the page was left is told in a message', async () => {
	await page.goto('/settings/alerts');
	await page.getByRole('link', { name: /^Indexers/ }).first().click();
	const slow = await hold(/\/api\/v1\/sources\/\d+$/, 'PUT', refused);
	await change(names[0]).click();
	await press('Save');
	await page.evaluate(() => history.back());
	await expect(page).toHaveURL(/\/settings\/alerts$/);
	await slow.go();
	await expect(page.getByText(`Couldn't save ${names[0]}`, { exact: true })).toBeVisible();
	await slow.off();
});

// Made-up people, keys and member lists: the answers come from the test, so nothing is changed.
const people = ['Ann', 'Ben'].map((name, i) => ({ id: 900 + i, name, role: 'member', state: 'active', perms: ['ask'], links: [], sso_links: [], hidden_parts: [], created_at: '2026-01-01T00:00:00Z' }));
async function fakePeople() {
	await page.route(/\/api\/v1\/users$/, async (r) => {
		const real = (await (await r.fetch()).json()) as { users: unknown[] };
		await r.fulfill({ json: { ...real, users: [...real.users, ...people] } });
	});
	await page.goto('/settings/users');
}

test('users: a late save leaves the next person’s window as it is', async () => {
	await fakePeople();
	const slow = await hold(/\/api\/v1\/users\/\d+$/, 'PUT', { json: {} });
	await page.getByRole('button', { name: 'Change Ann' }).click();
	await press('Save');
	await press('Cancel');
	await page.getByRole('button', { name: 'Change Ben' }).click();
	await slow.go();
	await expect(page.getByRole('dialog', { name: 'Change Ben' })).toBeVisible();
	await slow.off();
	await page.keyboard.press('Escape');
	await page.unroute(/\/api\/v1\/users$/);
});

test('users: a late new password leaves the next person’s window as it is', async () => {
	await fakePeople();
	const slow = await hold(/\/api\/v1\/users\/\d+\/password$/, 'POST', { json: {} });
	const box = () => page.getByRole('dialog').locator('input[type=password]');
	await page.getByRole('button', { name: 'Set a new password for Ann' }).click();
	await box().fill('for Ann 1234');
	await press('Set password');
	await press('Cancel');
	await page.getByRole('button', { name: 'Set a new password for Ben' }).click();
	await box().fill('half typed');
	await slow.go();
	await expect(box()).toBeVisible();
	await expect(box()).toHaveValue('half typed');
	await slow.off();
	await page.keyboard.press('Escape');
	await page.unroute(/\/api\/v1\/users$/);
});

test('users: a late invite leaves the form opened again as it is', async () => {
	await page.goto('/settings/users');
	const slow = await hold(/\/api\/v1\/users\/invites$/, 'POST', { json: { path: '/invite/made-up', max_uses: 1 } });
	const open = () => page.getByRole('button', { name: 'Invite someone', exact: true }).first().click();
	await open();
	await page.locator('#invite-form').evaluate((f: HTMLFormElement) => f.requestSubmit());
	await page.keyboard.press('Escape');
	await expect(page.getByRole('dialog')).toHaveCount(0);
	await open();
	await page.locator('#inv-note').fill('half typed');
	await slow.go();
	await expect(page.locator('#inv-note')).toBeVisible();
	await expect(page.locator('#inv-note')).toHaveValue('half typed');
	await slow.off();
	await page.keyboard.press('Escape');
});

test('AI keys: a late save leaves the next key’s window as it is', async () => {
	const keys = ['First key', 'Second key'].map((label, i) => ({ id: 900 + i, label, hint: 'ab', scopes: ['mcp'], mcp_groups: ['see'], created_at: '2026-01-01T00:00:00Z' }));
	await page.route(/\/api\/v1\/auth\/keys$/, (r) => r.fulfill({ json: { keys } }));
	await page.goto('/settings/ai');
	const slow = await hold(/\/api\/v1\/auth\/keys\/\d+$/, 'PUT', { json: { mcp_groups: ['see'] } });
	const edit = (label: string) => page.getByTestId('ai-key-edit').and(page.getByRole('button', { name: `Change what ${label} may do` })).click();
	await edit('First key');
	await press('Save');
	await page.keyboard.press('Escape');
	await expect(page.getByRole('dialog')).toHaveCount(0);
	await edit('Second key');
	await slow.go();
	await expect(page.getByRole('dialog', { name: /Second key/ })).toBeVisible();
	await slow.off();
	await page.keyboard.press('Escape');
	await page.unroute(/\/api\/v1\/auth\/keys$/);
});

test('Library folders: a late failure is told in a message and leaves the form opened again as it is', async () => {
	await page.goto('/settings/library-folders');
	const slow = await hold(/\/api\/v1\/library-folders$/, 'POST', refused);
	await page.getByTestId('lf-add').click();
	await page.locator('#lf-path').fill('/media/slow');
	await page.locator('#lf-add-form').evaluate((f: HTMLFormElement) => f.requestSubmit());
	await press('Cancel');
	await page.getByTestId('lf-add').click();
	await page.locator('#lf-path').fill('/media/half-typed');
	await slow.go();
	await expect(page.locator('#lf-path')).toBeVisible();
	await expect(page.locator('#lf-path')).toHaveValue('/media/half-typed');
	await expect(page.getByRole('dialog').locator('.form-error')).toHaveCount(0);
	await expect(page.getByText("Couldn't save /media/slow", { exact: true })).toBeVisible();
	await slow.off();
	await page.keyboard.press('Escape');
});

test('Sign-in: a late member list stays out of another server’s window', async () => {
	await page.route(/\/api\/v1\/auth\/settings$/, async (r) => {
		const real = (await (await r.fetch()).json()) as Record<string, Record<string, unknown>>;
		await r.fulfill({ json: { ...real, jellyfin: { ...real.jellyfin, url: 'http://10.99.99.1:8096' }, emby: { ...real.emby, url: 'http://10.99.99.1:8097' } } });
	});
	await page.goto('/settings/sign-in');
	const slow = await hold(/\/api\/v1\/auth\/import\/jellyfin\/preview$/, 'POST', { json: { people: [{ id: 'x', name: 'From Jellyfin', kid: false, server_admin: false }] } });
	const open = (app: string) => page.locator('form.way').filter({ has: page.locator(`#${app}-url`) }).getByRole('button', { name: 'Import members' }).click();
	await open('jellyfin');
	await page.locator('form.imp input').nth(0).fill('admin');
	await page.locator('form.imp input').nth(1).fill('made up');
	await page.locator('form.imp').evaluate((f: HTMLFormElement) => f.requestSubmit());
	await press('Cancel');
	await open('emby');
	await slow.go();
	await expect(page.getByRole('dialog')).not.toContainText('From Jellyfin');
	await slow.off();
	await page.keyboard.press('Escape');
	await page.unroute(/\/api\/v1\/auth\/settings$/);
});

test('Sign-in: an import that fails after Cancel is told in a message', async () => {
	await page.route(/\/api\/v1\/auth\/settings$/, async (r) => {
		const real = (await (await r.fetch()).json()) as Record<string, Record<string, unknown>>;
		await r.fulfill({ json: { ...real, jellyfin: { ...real.jellyfin, url: 'http://10.99.99.1:8096' } } });
	});
	await page.route(/\/api\/v1\/auth\/import\/jellyfin\/preview$/, (r) => r.fulfill({ json: { people: [{ id: 'x', name: 'From Jellyfin', kid: false, server_admin: false }] } }));
	await page.goto('/settings/sign-in');
	const slow = await hold(/\/api\/v1\/auth\/import\/jellyfin$/, 'POST', refused);
	await page.locator('form.way').filter({ has: page.locator('#jellyfin-url') }).getByRole('button', { name: 'Import members' }).click();
	await page.locator('form.imp input').nth(0).fill('admin');
	await page.locator('form.imp input').nth(1).fill('made up');
	await page.locator('form.imp').evaluate((f: HTMLFormElement) => f.requestSubmit());
	await press('Import 1');
	await press('Cancel');
	await slow.go();
	await expect(page.getByText('No room left.', { exact: true })).toBeVisible();
	await expect(page.getByText('Import members from Jellyfin', { exact: true }).filter({ visible: true })).toBeVisible();
	await slow.off();
	await page.unroute(/\/api\/v1\/auth\/import\/jellyfin\/preview$/);
	await page.unroute(/\/api\/v1\/auth\/settings$/);
});

test('users: a slow weekly-limit save leaves the next person’s Save usable', async () => {
	await page.route(/\/api\/v1\/ask-limits$/, (r) => {
		const row = (id: number) => ({ user_id: id, movies_per_week: 1, shows_per_week: 1, music_per_week: 1, used: { movies: 0, shows: 0, music: 0 }, no_limit: false, qualities: { movie: null, show: null }, folders: { movie: 0, show: 0, music: 0 } });
		return r.fulfill({ json: { limits: people.map((p) => row(p.id)) } });
	});
	await page.route(/\/api\/v1\/users\/\d+$/, (r) => r.fulfill({ json: {} }));
	await fakePeople();
	const slow = await hold(/\/api\/v1\/ask-limits\/\d+$/, 'PUT', { json: {} });
	await page.getByRole('button', { name: 'Change Ann' }).click();
	await press('Save');
	await expect.poll(() => slow.sent.length).toBe(1);
	await press('Cancel');
	await page.getByRole('button', { name: 'Change Ben' }).click();
	await slow.go();
	await expect(page.getByRole('dialog', { name: 'Change Ben' })).toBeVisible();
	await expect(saveButton()).toBeEnabled();
	await slow.off();
	await page.unrouteAll({ behavior: 'ignoreErrors' });
});

test('Downloaders: a late SABnzbd key stays out of the next Downloader', async () => {
	const restore = await sabnzbd();
	const slow = await hold(/\/api\/v1\/migrate\/key-lookup$/, 'POST', { json: { key: 'keyofone' } });
	await downloader('Slow one').click();
	await page.getByTestId('dl-key-fetch').click();
	await press('Cancel');
	await downloader('Slow two').click();
	await slow.go();
	await expect(page.getByRole('dialog')).toBeVisible();
	await expect(page.getByTestId('dl-secret')).not.toHaveValue('keyofone');
	await expect(page.getByTestId('dl-key-fetch')).toBeEnabled();
	await slow.off();
	await restore();
});

// Escape closes a form with typed words only after the question.
async function leaveForm() {
	await page.keyboard.press('Escape');
	await question().getByRole('button', { name: 'Leave without saving', exact: true }).click();
	await expect(page.getByRole('dialog')).toHaveCount(0);
}

test('clean-up rules: a late save leaves the form opened again as it is', async () => {
	await page.goto('/settings/cleanup');
	const slow = await hold(/\/api\/v1\/library\/cleanup-rules$/, 'POST', { json: {} });
	const fill = async (name: string) => {
		await page.getByTestId('cleanup-add').click();
		await page.getByTestId('cleanup-name').fill(name);
		await page.getByTestId('cleanup-collection').fill('x');
	};
	await fill('one');
	await press('Save');
	await expect.poll(() => slow.sent.length).toBe(1);
	await leaveForm();
	await fill('half typed');
	await slow.go();
	await expect(page.getByTestId('cleanup-name')).toBeVisible();
	await expect(page.getByTestId('cleanup-name')).toHaveValue('half typed');
	await slow.off();
	await leaveForm();
});

test('storage groups: a late save leaves the form opened again as it is', async () => {
	await page.route(/\/api\/v1\/storage-groups$/, (r) => (r.request().method() === 'GET' ? r.fulfill({ json: { on: true, storage_groups: [] } }) : r.fallback()));
	await page.goto('/settings/library-folders');
	const slow = await hold(/\/api\/v1\/storage-groups$/, 'POST', { json: { on: true, storage_groups: [] } });
	const fill = async (name: string) => {
		await page.getByTestId('storage-add').click();
		await page.getByTestId('storage-name').fill(name);
	};
	await fill('one');
	await page.getByTestId('storage-save').click();
	await expect.poll(() => slow.sent.length).toBe(1);
	await page.keyboard.press('Escape');
	if (await question().isVisible()) await question().getByRole('button', { name: 'Leave without saving', exact: true }).click();
	await expect(page.getByRole('dialog')).toHaveCount(0);
	await fill('half typed');
	await slow.go();
	await expect(page.getByTestId('storage-name')).toBeVisible();
	await expect(page.getByTestId('storage-name')).toHaveValue('half typed');
	await slow.off();
	await page.unrouteAll({ behavior: 'ignoreErrors' });
});

const madeTraits = ['First', 'Second'].map((n, i) => ({ id: 900 + i, name: `${n} trait`, match: 'name', terms: ['x'] }));
async function fakeTraits(own: unknown[]) {
	await page.route(/\/api\/v1\/own-traits$/, (r) => (r.request().method() === 'GET' ? r.fulfill({ json: { own_traits: own } }) : r.fallback()));
	await page.goto('/settings/pick-rules');
}

test('own traits: a late save leaves the form opened again as it is', async () => {
	await fakeTraits([]);
	const slow = await hold(/\/api\/v1\/own-traits$/, 'POST', { json: { id: 77, name: 'one', match: 'name', terms: ['x'] } });
	const fill = async (name: string) => {
		await page.getByTestId('own-trait-add').click();
		await page.locator('#ot-name').fill(name);
		await page.locator('#ot-terms').fill('somegroup');
	};
	await fill('one');
	await page.locator('#own-trait-form').evaluate((f: HTMLFormElement) => f.requestSubmit());
	await expect.poll(() => slow.sent.length).toBe(1);
	await press('Cancel');
	await expect(page.getByRole('dialog')).toHaveCount(0);
	await fill('half typed');
	await slow.go();
	await expect(page.locator('#ot-name')).toBeVisible();
	await expect(page.locator('#ot-name')).toHaveValue('half typed');
	await slow.off();
	await page.unrouteAll({ behavior: 'ignoreErrors' });
});

for (const [what, item, path, method, toast] of [
	['rename', 'Rename', /\/api\/v1\/own-traits\/\d+\/name$/, 'PUT', "Couldn't save First trait"],
	['remove', 'Remove', /\/api\/v1\/own-traits\/\d+$/, 'DELETE', "Couldn't remove First trait"]
] as const) {
	test(`own traits: a ${what} that fails late leaves the next window as it is`, async () => {
		await fakeTraits(madeTraits.map((o) => ({ ...o, source: 'import', match: 'specs', specs: [] })));
		await page.getByTestId('imported-traits').locator('summary').click();
		const slow = await hold(path, method, refused);
		const openFor = async (name: string) => {
			await page.getByRole('button', { name: `More for ${name}` }).click();
			await page.getByRole('menuitem', { name: item }).click();
		};
		const send = () => page.getByRole('dialog').locator('form').evaluate((f: HTMLFormElement) => f.requestSubmit());
		await openFor('First trait');
		await send();
		await expect.poll(() => slow.sent.length).toBe(1);
		await press('Cancel');
		await expect(page.getByRole('dialog')).toHaveCount(0);
		await openFor('Second trait');
		await slow.go();
		await expect(page.getByRole('dialog')).toBeVisible();
		await expect(page.getByRole('dialog').locator('.form-error')).toHaveCount(0);
		await expect(page.getByText(toast, { exact: true })).toBeVisible();
		await slow.off();
		await page.unrouteAll({ behavior: 'ignoreErrors' });
	});
}

const cleanupRules = ['First', 'Second'].map((n, i) => ({ id: 900 + i, name: `${n} rule`, kind: 'movie', library_folder_id: null, conditions: {}, grace_days: 7, never_add: false, plex_label: false, state: 'preview', previewed_at: null }));
const picks = (name: string) => ({ matches: [{ title_id: 1, name, year: 2000, why: [], bytes: 1 }], skipped: [], bytes: 1, folder_titles: 9, too_wide: false, watch_history: false });
for (const [what, answer] of [
	['answer', { json: picks('Only in the first') }],
	['failure', { status: 500, json: { error: 'no' } }]
] as const) {
	test(`clean-up preview: a late ${what} leaves the next rule's preview as it is`, async () => {
		await page.route(/\/library\/cleanup-rules$/, (r) => r.fulfill({ json: { rules: cleanupRules, watch_history: false, people: [] } }));
		await page.route(/\/cleanup-rules\/901\/preview$/, (r) => r.fulfill({ json: picks('Only in the second') }));
		const slow = await hold(/\/cleanup-rules\/900\/preview$/, 'GET', answer);
		await page.goto('/settings/cleanup');
		const show = (i: number) => page.getByTestId('cleanup-rule').nth(i).getByRole('button', { name: 'Preview' }).click();
		await show(0);
		await expect.poll(() => slow.sent.length).toBe(1);
		await page.keyboard.press('Escape');
		await expect(page.getByRole('dialog')).toHaveCount(0);
		await show(1);
		await slow.go();
		await expect(page.getByRole('dialog')).toContainText('Second rule');
		await expect(page.getByTestId('cleanup-match')).toContainText('Only in the second');
		await page.unrouteAll();
	});
}

test('media servers: a late Plex search leaves the next server as it is', async () => {
	const slow = await hold(/\/auth\/plex\/servers$/, 'GET', { json: { servers: [{ id: 'x', name: 'Plex box', address: '10.99.99.7', port: 32400, local: true, url: 'http://10.99.99.7:32400' }] } });
	await page.goto('/settings/media-servers');
	await page.getByRole('button', { name: 'Add a media server' }).click();
	await page.getByRole('radio', { name: 'Plex' }).focus();
	await page.keyboard.press('Space');
	await page.getByTestId('plex-pick-find').click();
	await expect.poll(() => slow.sent.length).toBe(1);
	await press('Cancel');
	await expect(page.getByRole('dialog')).toHaveCount(0);
	await page.getByRole('button', { name: 'Change', exact: true }).first().click();
	const box = page.locator('#ms-url');
	await expect(box).toHaveValue('http://10.99.99.1:8096');
	await slow.go();
	await expect(box).toHaveValue('http://10.99.99.1:8096');
	await slow.off();
});

test('Downloaders: late categories stay out of the next Downloader', async () => {
	const back = await sabnzbd();
	const found = { json: { listed: true, categories: ['films'], picks: { movie: 'films' } } };
	const cards = page.getByTestId('downloader');
	const slow = await hold(/\/downloaders\/\d+\/categories$/, 'GET', found);
	await cards.filter({ hasText: 'Slow one' }).getByRole('button', { name: 'Change', exact: true }).click();
	await expect.poll(() => slow.sent.length).toBeGreaterThan(0);
	await press('Cancel');
	await expect(page.getByRole('dialog')).toHaveCount(0);
	await page.getByRole('button', { name: /^Add a/ }).first().click();
	await page.getByRole('radio', { name: 'SABnzbd' }).focus();
	await page.keyboard.press('Space');
	await nameBox().fill('Third');
	await slow.go();
	await slow.off();
	let body: Record<string, unknown> = {};
	await page.route(/\/api\/v1\/downloaders$/, (r) => {
		if (r.request().method() !== 'POST') return r.fallback();
		body = r.request().postDataJSON();
		return r.fulfill({ status: 400, json: { error: 'no' } });
	});
	await page.locator('#dl-url').fill('http://10.99.99.3:8080');
	await page.locator('#dl-secret').fill('abc');
	await saveButton().click();
	await expect.poll(() => body.name).toBe('Third');
	expect(body.category_movies ?? '').toBe('');
	await page.unrouteAll();
	await leaveForm();
	await back();
});

test('pick rules: a late removal answer leaves the next question as it is', async () => {
	const { pick_rules: all } = await (await page.request.get('/api/v1/pick-rules')).json();
	const own = ['First', 'Second'].map((n, i) => ({ ...all[0], id: 900 + i, name: `${n} pick`, preset: '' }));
	await page.route(/\/api\/v1\/pick-rules$/, (r) => r.fulfill({ json: { pick_rules: own } }));
	const slow = await hold(/\/pick-rules\/900$/, 'DELETE', { status: 409, json: { error: 'still used', in_use: 3 } });
	await page.goto('/settings/pick-rules');
	const askRemoval = async (i: number) => {
		await page.getByTestId('pick-rule').nth(i).getByRole('button', { name: /^More/ }).click();
		await page.getByRole('menuitem', { name: 'Remove' }).click();
	};
	await askRemoval(0);
	await press('Remove');
	await expect.poll(() => slow.sent.length).toBe(1);
	await press('Cancel');
	await expect(page.getByRole('dialog')).toHaveCount(0);
	await askRemoval(1);
	await slow.go();
	await expect(page.getByRole('dialog')).toContainText('Second pick');
	await expect(page.getByTestId('remove-error')).toHaveCount(0);
	await expect(page.getByText("Couldn't remove First pick")).toBeVisible();
	await page.unrouteAll();
});

test('connections: a late save never removes or changes the next connection', async () => {
	const bridges = [900, 901].map((id) => ({ id, kind: 'prowlarr', url: `http://10.99.99.${id - 890}:9696`, callback_url: 'http://10.99.99.1:6262', sources: 2, enabled: true, state: 'working', text: '' }));
	const removed: string[] = [];
	await page.route(/\/api\/v1\/bridges\/\d+/, (r) => {
		if (r.request().method() === 'DELETE') removed.push(new URL(r.request().url()).pathname.split('/').pop()!);
		return r.fulfill({ json: {} });
	});
	await page.route(/\/api\/v1\/bridges$/, (r) => (r.request().method() === 'GET' ? r.fulfill({ json: { bridges } }) : r.fallback()));
	const slow = await hold(/\/api\/v1\/bridges$/, 'POST', { json: { ...bridges[0], id: 905 } });
	await page.goto('/settings/sources');
	const changeBridge = (i: number) => page.getByTestId('bridge-edit').nth(i).click();
	await changeBridge(0);
	await page.locator('#br-url').fill('http://10.99.99.50:9696');
	await page.locator('#br-key').fill('abc');
	await page.getByTestId('bridge-connect').click();
	await expect.poll(() => slow.sent.length).toBe(1);
	await changeBridge(1);
	await page.locator('#br-key').fill('half typed');
	await slow.go();
	expect(removed).toEqual(['900']);
	await expect(page.locator('#br-url')).toHaveValue(bridges[1].url);
	await expect(page.locator('#br-key')).toHaveValue('half typed');
	await page.unrouteAll();
});

test('users: the same person opened again before the answer shows what was saved', async () => {
	await fakePeople();
	const slow = await hold(/\/api\/v1\/users\/900$/, 'PUT', { json: {} });
	await page.getByRole('button', { name: 'Change Ann' }).click();
	await press('Save');
	await press('Cancel');
	await page.getByRole('button', { name: 'Change Ann' }).click();
	const [ann] = people;
	const was = ann.perms;
	ann.perms = ['ask', 'ask_four_k', 'auto_approve', 'auto_approve_shows', 'approve', 'manage_library'];
	const ticked = () => page.getByRole('dialog').locator('input[type=checkbox]:checked').count();
	const before = await ticked();
	await slow.go();
	await expect.poll(ticked).toBeGreaterThan(before);
	ann.perms = was;
	await slow.off();
	await page.keyboard.press('Escape');
	await page.unrouteAll();
});

test('Downloaders: a SABnzbd sign-in typed in the form opened again is kept', async () => {
	const back = await sabnzbd();
	const cards = page.getByTestId('downloader');
	const open = () => cards.filter({ hasText: 'Slow one' }).getByRole('button', { name: 'Change', exact: true }).click();
	await page.route(/\/migrate\/key-lookup$/, (r) => r.fulfill({ json: { need_login: true } }));
	const slow = await hold(/\/api\/v1\/downloaders\/\d+$/, 'PUT');
	await open();
	await press('Save');
	await press('Cancel');
	await open();
	await page.getByTestId('dl-key-fetch').click();
	await page.getByTestId('dl-sab-user').fill('me');
	await slow.go();
	await expect(page.getByTestId('dl-sab-user')).toHaveValue('me');
	await page.unrouteAll();
	await page.keyboard.press('Escape');
	await back();
});

test('clean-up rules: the same rule opened again before the answer shows what was saved', async () => {
	let name = cleanupRules[0].name;
	await page.route(/\/library\/cleanup-rules$/, (r) => r.fulfill({ json: { rules: [{ ...cleanupRules[0], name, conditions: { in_collection: 'x' } }], watch_history: false, people: [] } }));
	const slow = await hold(/\/cleanup-rules\/900$/, 'PUT', { json: {} });
	await page.goto('/settings/cleanup');
	const open = () => page.getByTestId('cleanup-rule').getByRole('button', { name: 'Edit' }).click();
	await open();
	await page.getByTestId('cleanup-name').fill('Rule new');
	await press('Save');
	await expect.poll(() => slow.sent.length).toBe(1);
	await leaveForm();
	await open();
	await expect(page.getByTestId('cleanup-name')).toHaveValue('First rule');
	name = 'Rule new';
	await slow.go();
	await expect(page.getByTestId('cleanup-name')).toHaveValue('Rule new');
	await page.unrouteAll();
});

test('storage groups: the same group opened again before the answer shows what was saved', async () => {
	const group = { id: 900, name: 'First group', priority: 1, strategy: 'most_free', min_free_space: 0, enabled: true, library_folder_ids: [] };
	await page.route(/\/api\/v1\/storage-groups$/, (r) => r.fulfill({ json: { on: true, storage_groups: [group] } }));
	const slow = await hold(/\/storage-groups\/900$/, 'PUT', { json: {} });
	await page.goto('/settings/library-folders');
	const open = () => page.getByTestId('storage-group').getByRole('button', { name: 'Edit' }).click();
	await open();
	await page.getByTestId('storage-name').fill('Group new');
	await page.getByTestId('storage-save').click();
	await expect.poll(() => slow.sent.length).toBe(1);
	await page.keyboard.press('Escape');
	await expect(page.getByRole('dialog')).toHaveCount(0);
	await open();
	await expect(page.getByTestId('storage-name')).toHaveValue('First group');
	group.name = 'Group new';
	await slow.go();
	await expect(page.getByTestId('storage-name')).toHaveValue('Group new');
	await page.unrouteAll();
});

test('own traits: the same trait opened again before the answer shows what was saved', async () => {
	await fakeTraits([madeTraits[0]]);
	const slow = await hold(/\/own-traits\/900$/, 'PUT', { json: { ...madeTraits[0], name: 'Trait new' } });
	const open = () => page.getByTestId('own-trait').getByRole('button', { name: 'Change', exact: true }).click();
	await open();
	await page.locator('#ot-name').fill('Trait new');
	await page.locator('#own-trait-form').evaluate((f: HTMLFormElement) => f.requestSubmit());
	await expect.poll(() => slow.sent.length).toBe(1);
	await press('Cancel');
	await expect(page.getByRole('dialog')).toHaveCount(0);
	await open();
	await expect(page.locator('#ot-name')).toHaveValue('First trait');
	await slow.go();
	await expect(page.locator('#ot-name')).toHaveValue('Trait new');
	await page.unrouteAll();
});

test('AI keys: the same key opened again before the answer shows what was saved', async () => {
	await page.route(/\/api\/v1\/auth\/keys$/, (r) => r.fulfill({ json: { keys: [{ id: 900, label: 'First key', hint: 'ab', scopes: ['mcp'], mcp_groups: ['see'], created_at: '2026-01-01T00:00:00Z' }] } }));
	await page.goto('/settings/ai');
	const slow = await hold(/\/auth\/keys\/900$/, 'PUT', { json: { mcp_groups: ['see', 'add'] } });
	const open = () => page.getByTestId('ai-key-edit').click();
	const add = page.getByRole('dialog').locator('input[value=add]');
	await open();
	await press('Save');
	await expect.poll(() => slow.sent.length).toBe(1);
	await page.keyboard.press('Escape');
	await expect(page.getByRole('dialog')).toHaveCount(0);
	await open();
	await expect(add).not.toBeChecked();
	await slow.go();
	await expect(add).toBeChecked();
	await page.unrouteAll();
});

test('own traits: the same trait renamed again before the answer shows the new name', async () => {
	await fakeTraits([{ ...madeTraits[0], source: 'import', match: 'specs', specs: [] }]);
	await page.getByTestId('imported-traits').locator('summary').click();
	const slow = await hold(/\/own-traits\/900\/name$/, 'PUT', { json: { ...madeTraits[0], source: 'import', match: 'specs', specs: [], name: 'Trait new' } });
	const open = async () => {
		await page.getByRole('button', { name: 'More for First trait' }).click();
		await page.getByRole('menuitem', { name: 'Rename' }).click();
	};
	const box = page.getByRole('dialog').locator('input');
	await open();
	await box.fill('Trait new');
	await page.getByRole('dialog').locator('form').evaluate((f: HTMLFormElement) => f.requestSubmit());
	await expect.poll(() => slow.sent.length).toBe(1);
	await press('Cancel');
	await expect(page.getByRole('dialog')).toHaveCount(0);
	await open();
	await expect(box).toHaveValue('First trait');
	await slow.go();
	await expect(box).toHaveValue('Trait new');
	await page.unrouteAll();
});

// Two made-up connections; what is sent for them never leaves the test.
async function fakeBridges() {
	const bridges = [900, 901].map((id) => ({ id, kind: 'prowlarr', url: `http://10.99.99.${id - 890}:9696`, callback_url: 'http://10.99.99.1:6262', sources: 2, sites: 2 }));
	await page.route(/\/api\/v1\/bridges\/\d+/, (r) => r.fulfill({ json: {} }));
	await page.route(/\/api\/v1\/bridges$/, (r) => (r.request().method() === 'GET' ? r.fulfill({ json: { bridges, home_ip: '10.99.99.3' } }) : r.fallback()));
	return bridges;
}
const changeBridge = (i: number) => page.getByTestId('bridge-edit').nth(i).click();

test('connections: the same one opened again before the answer shows and changes what was saved', async () => {
	const bridges = await fakeBridges();
	const made = { ...bridges[0], id: 905, url: 'http://10.99.99.50:9696' };
	const slow = await hold(/\/api\/v1\/bridges$/, 'POST', { json: made });
	await page.goto('/settings/sources');
	await changeBridge(0);
	await page.locator('#br-url').fill(made.url);
	await page.locator('#br-key').fill('abc');
	await page.getByTestId('bridge-connect').click();
	await expect.poll(() => slow.sent.length).toBe(1);
	await changeBridge(0);
	await expect(page.locator('#br-url')).toHaveValue(bridges[0].url);
	bridges[0] = made;
	await slow.go();
	await expect(page.locator('#br-url')).toHaveValue(made.url);
	const removed = page.waitForRequest((q) => q.method() === 'DELETE' && /\/bridges\//.test(q.url()));
	await page.route(/\/api\/v1\/bridges$/, (r) => (r.request().method() === 'POST' ? r.fulfill({ json: { ...made, id: 906 } }) : r.fallback()));
	await page.locator('#br-key').fill('abc');
	await page.getByTestId('bridge-connect').click();
	expect((await removed).url()).toMatch(/\/bridges\/905$/);
	await page.unrouteAll();
});

test('connections: a late failure is told in a message and "replace keys" stays with its own form', async () => {
	await fakeBridges();
	await page.route(/\/api\/v1\/bridges$/, (r) => (r.request().method() === 'POST' ? r.fulfill({ status: 409, json: { error: 'Keys needed', need: 'keys', sides: ['sonarr'] } }) : r.fallback()));
	await page.goto('/settings/sources');
	await changeBridge(0);
	await page.locator('#br-key').fill('abc');
	await page.getByTestId('bridge-connect').click();
	await page.getByTestId('bridge-new-keys').check();
	const slow = await hold(/\/api\/v1\/bridges$/, 'POST', refused);
	await page.getByTestId('bridge-connect').click();
	await expect.poll(() => slow.sent.length).toBe(1);
	expect(slow.sent[0].body.new_keys).toBe(true);
	await changeBridge(1);
	await page.locator('#br-key').fill('half typed');
	await slow.go();
	await expect(page.getByText("Couldn't save Prowlarr", { exact: true })).toBeVisible();
	await expect(page.getByTestId('bridge-result')).toHaveCount(0);
	await expect(page.locator('#br-key')).toHaveValue('half typed');
	await page.getByTestId('bridge-connect').click();
	await expect.poll(() => slow.sent.length).toBe(2);
	expect(slow.sent[1].body.new_keys).toBe(false);
	await page.unrouteAll();
});

for (const [what, answer, toast] of [
	['answer', { json: {} }, ''],
	['failure', refused, "Couldn't remove Prowlarr"]
] as const) {
	test(`connections: a late unlink ${what} leaves the next question as it is`, async () => {
		const bridges = await fakeBridges();
		const slow = await hold(/\/bridges\/900$/, 'DELETE', answer);
		await page.goto('/settings/sources');
		await page.getByTestId('bridge-remove').nth(0).click();
		await press('Unlink');
		await expect.poll(() => slow.sent.length).toBe(1);
		await press('Cancel');
		await expect(page.getByRole('dialog')).toHaveCount(0);
		await page.getByTestId('bridge-remove').nth(1).click();
		await slow.go();
		await expect(page.getByRole('dialog')).toContainText(bridges[1].url);
		await expect(page.getByRole('dialog').locator('.form-error')).toHaveCount(0);
		if (toast) await expect(page.getByText(toast, { exact: true })).toBeVisible();
		await page.unrouteAll();
	});
}
