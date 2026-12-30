import { expect, test, type APIRequestContext, type Locator } from '@playwright/test';
import { noSidewaysScroll, signIn } from '../helpers/helpers.ts';

// A plugin acting as a media server: the owner adds it "From a plugin", Test asks the plugin, its watch history
// comes in, the owner links a person on it (never a sign-in way), and when the plugin stops the card says so
// while the history stays. Own app with a fake plugin:
// npx playwright test -c ../tests/setups/plugin-media-server.config.ts
const pw = () => `e2e-${Math.random().toString(36).slice(2)}-pw`;
const owner = { name: 'luis', password: pw() };
const member = { name: 'ana', password: pw() };
const control = `http://127.0.0.1:${process.env.HOLYARRS_FAKE_CONTROL_PORT ?? '18742'}`;

// Plugins run only on Linux, so the Plugins list is answered here: one installed plugin approved to act as a media server.
const overview = {
	plugins: [{ id: 'fake-ms', name: 'Tofa', version: '1.0.0', installed: true, running: true, enabled: true, access: { hosts: [], folders: [], actions: ['media-servers.provider'] } }]
};

type Watched = { people: { name: string; server_kind: string; linked: boolean; user_name?: string; movies: number; episodes: number }[] };
const watched = async (req: APIRequestContext) => ((await (await req.get('/api/v1/library/stats/watched')).json()) as Watched).people.filter((p) => p.server_kind === 'plugin');

test('a plugin serves a media server: add, test, watch history, owner-only link, plugin stops', async ({ page, browser }) => {
	test.setTimeout(240_000);
	// The first-run wizard needs the part switches of the full program: make the owner and finish setup as its last step does.
	const made = await page.request.post('/api/v1/auth/setup', { data: owner });
	expect(made.status()).toBe(201);
	const { csrf } = await made.json();
	const h = { 'X-CSRF-Token': csrf };
	expect((await page.request.post('/api/v1/auth/setup/done', { headers: h })).status()).toBe(200);
	await page.route('**/api/v1/plugins', (r) => r.fulfill({ json: overview }));

	// Add sheet at phone width: From a plugin, pick the fake; nothing sticks out sideways.
	await page.setViewportSize({ width: 390, height: 844 });
	await page.goto('/settings/media-servers');
	await page.getByRole('button', { name: 'Add a media server' }).first().click();
	await page.getByRole('radio', { name: 'From a plugin' }).check();
	await page.getByTestId('ms-plugin').selectOption('fake-ms');
	await expect(page.getByLabel('Name', { exact: true })).toHaveValue('Tofa');
	await noSidewaysScroll(page);
	await page.getByRole('button', { name: 'Save' }).click();
	const card = page.getByTestId('media-server').filter({ hasText: 'Tofa' });
	await expect(card).toContainText('plugin://fake-ms');
	await page.setViewportSize({ width: 1280, height: 900 });

	// Test asks the plugin's health: name and version.
	await card.getByRole('button', { name: 'Test' }).click();
	await expect(card.getByTestId('media-test')).toContainText('2.1');

	// Read watch history: the fake's plays come in for the titles in the library.
	await page.getByTestId('watch-history-switch').check();
	await expect.poll(async () => (await watched(page.request)).map((p) => `${p.name}:${p.movies}/${p.episodes}`).sort(), { timeout: 30_000 }).toEqual(['Ana on Tofa:1/0', 'Bo on Tofa:0/2']);

	// A member joins with a password.
	const inv = await page.request.post('/api/v1/users/invites', { headers: h, data: { role: 'member' } });
	expect(inv.status()).toBe(201);
	const token = ((await inv.json()) as { path: string }).path.replace('/invite/', '');
	const anaCtx = await browser.newContext();
	expect((await anaCtx.request.post(`/api/v1/auth/invites/${token}`, { data: member })).status()).toBe(201);
	await anaCtx.close();

	// The owner links the fake's person to the member in Settings > Users.
	await page.goto('/settings/users');
	const row = page.locator('li.person').filter({ hasText: member.name });
	await row.getByRole('button', { name: 'Server account' }).click();
	await row.getByLabel('Pick an account on a media server').selectOption({ label: 'Ana on Tofa' });
	await row.getByRole('button', { name: 'Link', exact: true }).click();
	await expect(row).toContainText('Ana on Tofa');
	await expect.poll(async () => (await watched(page.request)).find((p) => p.name === 'Ana on Tofa')?.user_name, { timeout: 30_000 }).toBe(member.name);

	// The member can't sign in through it: the sign-in page offers no Tofa way, and the route refuses.
	const ana = await browser.newPage();
	await ana.goto('/login');
	await expect(ana.getByRole('button', { name: /Tofa|fake-ms/ })).toHaveCount(0);
	expect((await ana.request.post('/api/v1/auth/media-server/plugin:fake-ms', { data: { name: 'u-ana', password: 'x' } })).status()).not.toBe(200);
	// Signed in with the password, the member sees the link but no Unlink button for it.
	await signIn(ana, member);
	await ana.goto('/settings/account');
	await expect(ana.getByText('fake-ms, as Ana on Tofa')).toBeVisible();
	await expect(ana.getByRole('button', { name: 'Unlink' })).toHaveCount(0);
	expect((await (await ana.request.get('/api/v1/auth/media-link')).json()).servers ?? []).toEqual([]);
	const { csrf: anaCsrf } = (await (await ana.request.get('/api/v1/auth/me')).json()) as { csrf: string };
	const picture = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==', 'base64');
	expect((await ana.request.put('/api/v1/account/avatar', { headers: { 'X-CSRF-Token': anaCsrf, 'Content-Type': 'application/octet-stream' }, data: picture })).ok()).toBe(true);
	await ana.close();

	// Who watched what: the linked member's own picture, a placeholder for the person nobody linked.
	await page.goto('/library/stats?tab=watched');
	const people = page.getByTestId('stats-person');
	const face = people.filter({ hasText: member.name }).locator('.ui-avatar img');
	await expect.poll(() => face.evaluate((i: HTMLImageElement) => i.naturalWidth)).toBeGreaterThan(0);
	await expect(people.filter({ hasText: 'Bo on Tofa' }).locator('.ui-avatar')).toBeVisible();
	await expect(people.filter({ hasText: 'Bo on Tofa' }).locator('.ui-avatar img')).toHaveCount(0);
	// The clean-up card's text starts where the names above it start their row.
	const inset = (l: Locator) => l.evaluate((el) => getComputedStyle(el).paddingInlineStart);
	expect(await inset(page.getByTestId('watched-cleanup'))).toBe(await inset(people.first()));

	// The plugin stops: Test says the plugin is not running, and the watch rows stay.
	expect((await page.request.post(`${control}/stop`)).ok()).toBe(true);
	await page.goto('/settings/media-servers');
	await card.getByRole('button', { name: 'Test' }).click();
	await expect(card.getByTestId('media-result')).toContainText(/plugin not running/i);
	expect((await watched(page.request)).length).toBe(2);
});
