import { expect, test, type Browser, type Page } from '@playwright/test';
import { readFileSync } from 'node:fs';
import { owner, signIn } from '../helpers/helpers.ts';

// Themes: the owner picks one on Appearance, it shows before the app code runs on a reload (no flash),
// follows the account to a new browser, and only the owner and admins see the server part. Only HolyArrs is built in: Matrix and
// Retro are theme packs from the theme list, installed here from local copies so the run never reaches the theme list address.
test.describe.configure({ mode: 'serial' });

let own: Page;
let member: Page;
const memberPw = 'theme-member-pw-1';

async function fresh(browser: Browser): Promise<Page> {
	return (await browser.newContext()).newPage();
}

test.beforeAll(async ({ browser }) => {
	own = await fresh(browser);
	await signIn(own, owner());
	const { csrf } = (await (await own.request.get('/api/v1/auth/me')).json()) as { csrf: string };
	for (const id of ['matrix', 'retro']) {
		const res = await own.request.post('/api/v1/theme-packs/import?unsigned=1', { headers: { 'X-CSRF-Token': csrf }, multipart: { file: { name: `${id}-1.0.0.theme`, mimeType: 'application/zip', buffer: readFileSync(new URL(`../fakes/themes/${id}-1.0.0.theme`, import.meta.url)) } } });
		expect(res.ok(), await res.text()).toBe(true);
	}
});

const installed = (p: Page) => p.getByRole('radiogroup', { name: 'Installed' });
test.afterAll(async () => {
	await own.context().close();
	await member?.context().close();
});

test('custom CSS loads before sign-in and for the signed-in owner', async ({ browser }) => {
	const { csrf } = (await (await own.request.get('/api/v1/auth/me')).json()) as { csrf: string };
	const saved = (await (await own.request.get('/api/v1/settings/theme/css')).json()) as { css: string };
	const put = (css: string) => own.request.put('/api/v1/settings/theme/css', { headers: { 'X-CSRF-Token': csrf }, data: { css } });
	const css = ':root { --custom-css-check: loaded; }';
	const anonymous = await fresh(browser);
	try {
		expect((await put(css)).ok()).toBe(true);
		const response = anonymous.waitForResponse((r) => new URL(r.url()).pathname.endsWith('/api/v1/public/custom.css'));
		await anonymous.goto('/login');
		const stylesheet = await response;
		expect(stylesheet.status()).toBe(200);
		expect(stylesheet.headers()['content-type']).toContain('text/css');
		expect(await stylesheet.text()).toBe(css);
		await expect.poll(() => anonymous.evaluate(() => getComputedStyle(document.documentElement).getPropertyValue('--custom-css-check').trim())).toBe('loaded');
		await own.reload();
		await expect.poll(() => own.evaluate(() => getComputedStyle(document.documentElement).getPropertyValue('--custom-css-check').trim())).toBe('loaded');
		expect((await put('')).ok()).toBe(true);
		await anonymous.reload();
		await expect(anonymous.locator('link[data-custom-css]')).toHaveCount(0);
	} finally {
		expect((await put(saved.css)).ok()).toBe(true);
		await anonymous.context().close();
	}
});

test('saving custom CSS in Settings restyles the page at once, and the sign-in page after sign-out', async ({ browser }) => {
	const page = await fresh(browser);
	await signIn(page, owner());
	const probe = () => page.evaluate(() => getComputedStyle(document.documentElement).getPropertyValue('--custom-css-check').trim());
	await page.goto('/settings/appearance');
	const toggle = page.getByTestId('theme-css-on');
	try {
		await expect(page.locator('link[data-custom-css]')).toHaveCount(0);
		await toggle.locator('..').click();
		for (const value of ['first', 'second']) {
			await page.getByTestId('theme-css').fill(`:root { --custom-css-check: ${value}; }`);
			await page.getByTestId('theme-css-save').click();
			await expect.poll(probe).toBe(value);
		}
		const { csrf } = (await (await page.request.get('/api/v1/auth/me')).json()) as { csrf: string };
		expect((await page.request.post('/api/v1/auth/logout', { headers: { 'X-CSRF-Token': csrf } })).ok()).toBe(true);
		await page.goto('/login');
		await expect.poll(probe).toBe('second');
		await signIn(page, owner());
		await page.goto('/settings/appearance');
		await toggle.locator('..').click();
		await expect(page.locator('link[data-custom-css]')).toHaveCount(0);
		await expect.poll(probe).toBe('');
	} finally {
		const { csrf } = (await (await own.request.get('/api/v1/auth/me')).json()) as { csrf: string };
		await own.request.put('/api/v1/settings/theme/css', { headers: { 'X-CSRF-Token': csrf }, data: { css: '' } });
		await page.context().close();
	}
});

test('custom CSS wins over the styles of a page opened from the menu', async ({ browser }) => {
	const page = await fresh(browser);
	await signIn(page, owner());
	const { csrf } = (await (await own.request.get('/api/v1/auth/me')).json()) as { csrf: string };
	const put = (css: string) => own.request.put('/api/v1/settings/theme/css', { headers: { 'X-CSRF-Token': csrf }, data: { css } });
	const library = page.locator('.library').first();
	const display = () => library.evaluate((el) => getComputedStyle(el).display);
	try {
		await page.goto('/library');
		await expect(library).toBeVisible();
		expect(await display()).not.toBe('table');
		// As specific as the app's own rule, so only the order decides.
		const scope = await library.evaluate((el) => [...el.classList].find((c) => c.startsWith('svelte-')));
		expect(scope).toBeTruthy();
		expect((await put(`.library.${scope} { display: table; }`)).ok()).toBe(true);
		await page.goto('/library');
		await expect.poll(display).toBe('table');
		// The Library's own styles now arrive after the custom CSS.
		const styles = page.waitForResponse((r) => new URL(r.url()).pathname.endsWith('/api/v1/public/custom.css'));
		await page.goto('/');
		await styles;
		await page.getByRole('link', { name: 'Movies', exact: true }).click();
		await expect(page).toHaveURL(/\/library\?kind=movie$/);
		await expect(library).toBeVisible();
		await expect.poll(display).toBe('table');
	} finally {
		expect((await put('')).ok()).toBe(true);
		await page.context().close();
	}
});

test('the owner picks Matrix: the page changes at once, Undo is offered, and the account keeps it', async () => {
	await own.goto('/settings/appearance');
	await expect(own.getByRole('radiogroup', { name: 'Built in' }).getByRole('radio', { name: /HolyArrs/ })).toHaveAttribute('aria-checked', 'true');
	const cards = installed(own);
	const saved = own.waitForRequest((r) => r.url().endsWith('/api/v1/my/theme') && r.method() === 'PUT');
	await cards.getByRole('radio', { name: /Matrix/ }).click();
	expect((await saved).postDataJSON()).toMatchObject({ id: 'matrix' });
	await expect(own.locator('html')).toHaveAttribute('data-glow', '');
	await expect(own.getByText('Theme changed to Matrix')).toBeVisible();
	await expect(cards.getByRole('radio', { name: /Matrix/ })).toHaveAttribute('aria-checked', 'true');
	const meta = await own.locator('meta[name=theme-color]').getAttribute('content');
	expect(meta).toBe(await own.evaluate(() => getComputedStyle(document.documentElement).getPropertyValue('--bg').trim()));
});

test('a reload paints the theme before any app code runs', async () => {
	// With the app's scripts blocked, only the first-paint script in the page head runs.
	await own.route('**/_app/**/*.js', (r) => r.abort());
	await own.reload({ waitUntil: 'domcontentloaded' });
	await expect(own.locator('html')).toHaveAttribute('data-glow', '');
	const bg = await own.evaluate(() => document.documentElement.style.getPropertyValue('--bg'));
	expect(bg).toMatch(/^#[0-9a-f]{6}$/);
	await own.unroute('**/_app/**/*.js');
	await own.reload();
});

test('Retro has serif titles and hard shadows; HolyArrs puts every value back', async () => {
	await own.goto('/settings/appearance');
	await installed(own).getByRole('radio', { name: /Retro/ }).click();
	await expect(own.locator('html')).toHaveAttribute('data-shadow', 'hard');
	await expect(own.locator('html')).toHaveAttribute('data-theme', 'light');
	// The serif is for page titles only (the Home greeting); card values and buttons keep the app font.
	await own.goto('/');
	expect(await own.locator('h1').first().evaluate((h) => getComputedStyle(h).fontFamily)).toContain('Georgia');
	expect(await own.getByRole('button').first().evaluate((b) => getComputedStyle(b).fontFamily)).not.toContain('Georgia');
	// Retro's square corners reach the Home cards.
	const card = own.locator('[data-testid=home-welcome], .tile').first();
	if (await card.count()) expect(await card.evaluate((c) => getComputedStyle(c).borderTopLeftRadius)).not.toBe('20px');
	await own.goto('/settings/appearance');
	await own.getByRole('radiogroup', { name: 'Built in' }).getByRole('radio', { name: /HolyArrs/ }).click();
	await expect(own.locator('html')).not.toHaveAttribute('data-shadow', /./);
	expect(await own.evaluate(() => document.documentElement.style.getPropertyValue('--bg'))).toBe('');
});

test('the theme follows the account to another browser', async ({ browser }) => {
	await own.goto('/settings/appearance');
	await installed(own).getByRole('radio', { name: /Matrix/ }).click();
	await expect(own.locator('html')).toHaveAttribute('data-glow', '');
	const other = await fresh(browser);
	await signIn(other, owner());
	await expect(other.locator('html')).toHaveAttribute('data-glow', '');
	expect(await other.evaluate(() => JSON.parse(localStorage.getItem('holyarrs-theme-v2') || '{}').id)).toBe('matrix');
	await other.context().close();
});

test('the profile menu offers the last themes and a link to all of them', async () => {
	await own.goto('/');
	await own.getByRole('button', { name: /account and appearance/ }).click();
	await expect(own.getByRole('menuitemcheckbox', { name: 'Matrix' }).or(own.getByRole('menuitemradio', { name: 'Matrix' })).or(own.getByRole('menuitem', { name: 'Matrix' }))).toBeVisible();
	await own.getByRole('menuitem', { name: 'All themes…' }).click();
	await expect(own).toHaveURL(/\/settings\/appearance#theme$/);
});

test('owners see the server part; a member does not', async ({ browser }) => {
	await own.goto('/settings/appearance');
	await expect(own.getByTestId('theme-admin')).toBeVisible();
	await expect(own.getByTestId('theme-default')).toHaveValue('holyarrs');

	await own.goto('/settings/users');
	await own.getByRole('button', { name: 'Invite someone' }).click();
	await own.getByLabel('Note for yourself').fill('Mia');
	await own.getByRole('button', { name: 'Make an invite link' }).click();
	const link = (await own.locator('.fresh code').textContent())!.trim();
	member = await fresh(browser);
	await member.goto(new URL(link).pathname);
	await member.getByLabel('Name').fill('mia_theme');
	await member.getByLabel('Password', { exact: true }).fill(memberPw);
	await member.getByLabel('Confirm password').fill(memberPw);
	await member.getByRole('button', { name: 'Join and sign in' }).click();
	await expect(member).toHaveURL(/\/$/);
	await member.goto('/settings/appearance');
	await expect(member.getByTestId('theme-picker')).toBeVisible();
	await expect(member.getByTestId('theme-admin')).toHaveCount(0);
	// A member's own pick never changes the owner's.
	await installed(member).getByRole('radio', { name: /Retro/ }).click();
	await expect(member.locator('html')).toHaveAttribute('data-theme', 'light');
	await own.goto('/settings/appearance');
	await expect(own.locator('html')).toHaveAttribute('data-glow', '');
	// Put the owner back on HolyArrs for the specs that run after this one.
	// The pick must reach the server before the next test opens another page, or the account keeps Matrix.
	const saved = own.waitForResponse((r) => r.url().endsWith('/api/v1/my/theme') && r.request().method() === 'PUT');
	await own.getByRole('radiogroup', { name: 'Built in' }).getByRole('radio', { name: /HolyArrs/ }).click();
	await expect(own.locator('html')).not.toHaveAttribute('data-glow', /./);
	await saved;
});

test('Import takes a hostile .holytheme file safely and Share downloads a .holytheme file', async () => {
	await own.goto('/settings/appearance');
	await own.getByTestId('theme-import').click();
	await own.getByTestId('themes-import-file').setInputFiles({ name: 'x.holytheme', mimeType: 'application/json', buffer: Buffer.from('{"id":"x","name":"<script>","light":{"bg":"url(https://example.com)"},"css":"body{display:none}"}') });
	await own.getByTestId('themes-import-go').click();
	await expect(own.getByTestId('themes-add-sheet')).toBeHidden();
	await expect(own.locator('html')).not.toHaveAttribute('style', /url\(/);
	await own.getByTestId('theme-share').click();
	await expect(own.getByTestId('theme-share-download')).toBeVisible();
	const [file] = await Promise.all([own.waitForEvent('download'), own.getByTestId('theme-share-download').click()]);
	expect(file.suggestedFilename()).toMatch(/\.holytheme$/);
});

test('Add-ons › Themes lists the themes, applies one, and the old Plugins address forwards', async () => {
	await own.goto('/plugins');
	await expect(own).toHaveURL(/\/add-ons$/);
	await own.getByTestId('addons-tabs').getByRole('link', { name: 'Themes' }).click();
	await expect(own).toHaveURL(/\/add-ons\/themes$/);
	await expect(own.getByTestId('addons-tabs').getByRole('link', { name: 'Themes' })).toHaveAttribute('aria-current', 'page');
	await own.getByRole('button', { name: 'Apply Matrix' }).click();
	await expect(own.locator('html')).toHaveAttribute('data-glow', '');
	await own.goto('/settings/appearance');
	await expect(own.getByTestId('theme-ai')).toBeVisible();
	await expect(own.getByTestId('theme-import')).toBeVisible();
	await expect(installed(own).getByRole('radio', { name: /Matrix/ })).toHaveAttribute('aria-checked', 'true');
	await own.getByRole('radiogroup', { name: 'Built in' }).getByRole('radio', { name: /HolyArrs/ }).click();
	await expect(own.locator('html')).not.toHaveAttribute('data-glow', /./);
});

test('a plugin\'s themes show under From plugins with its name', async () => {
	const sunset = { format: 1, id: 'sunset', name: 'Sunset', author: '', version: '', light: { bg: '#fff8f0', 'surface-1': '#ffffff', 'surface-2': '#f2f2f4', 'surface-3': '#e9e9ec', line: '#e0e0e0', 'line-strong': '#cccccc', text: '#201010', 'text-muted': '#6e6e73', 'text-faint': '#8e8e93', accent: '#d04020', 'accent-text': '#b03010', ok: '#248a3d', wait: '#b25000', fail: '#d70015', info: '#0071e3', scrim: 'rgb(0 0 0 / 40%)' }, type: { display: 'geist', ui: 'geist', weight: 700, uppercase: false, tracking: 0 }, shape: { radius: 12, border: 1, shadow: 'soft' }, effects: { glass: false, glow: false, pattern: 'none', motion: 'normal' } };
	await own.route('**/api/v1/my/themes', async (r) => {
		if (r.request().method() !== 'GET') return r.continue();
		const res = await r.fetch();
		await r.fulfill({ response: res, json: { ...(await res.json()), plugins: [{ plugin: 'sun-pack', plugin_name: 'Sun pack', theme: sunset }] } });
	});
	await own.goto('/settings/appearance');
	const group = own.getByRole('radiogroup', { name: 'From plugins' });
	await expect(group.getByRole('radio', { name: /Sunset/ })).toContainText('From Sun pack');
	await own.unroute('**/api/v1/my/themes');
});

test('a theme pack set as the server default shows on the sign-in page, also on a phone with reduced motion', async ({ browser }) => {
	const { csrf } = (await (await own.request.get('/api/v1/auth/me')).json()) as { csrf: string };
	const put = (body: object) => own.request.put('/api/v1/settings/theme', { headers: { 'X-CSRF-Token': csrf }, data: body });
	expect((await put({ id: 'matrix', mode: 'dark' })).ok()).toBe(true);
	const ctx = await browser.newContext({ viewport: { width: 375, height: 812 }, reducedMotion: 'reduce' });
	try {
		const p = await ctx.newPage();
		await p.goto('/login');
		await expect(p.locator('html')).toHaveAttribute('data-glow', '');
		await expect(p.locator('html')).toHaveAttribute('data-theme', 'dark');
		// Matrix's own page colour, not HolyArrs Default's.
		const bg = await p.evaluate(() => getComputedStyle(document.documentElement).getPropertyValue('--bg').trim());
		expect(bg).not.toBe('#0b0b0c');
		expect(await p.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(375);
	} finally {
		await ctx.close();
		expect((await put({ id: 'holyarrs', mode: 'system' })).ok()).toBe(true);
	}
});
