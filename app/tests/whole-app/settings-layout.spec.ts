import { expect, test, type Page } from '@playwright/test';
import { noSidewaysScroll, owner, signIn } from '../helpers/helpers.ts';

// Settings layout (#2224): buttons keep their fill, help lines do not overlap, a long choice fits
// its box, and frosted Glass keeps the words off the card edges.
test.describe.configure({ mode: 'serial' });

let page: Page;
test.beforeAll(async ({ browser }) => {
	page = await (await browser.newContext({ viewport: { width: 1920, height: 1080 } })).newPage();
	await signIn(page, owner());
});
test.afterAll(async () => {
	await page.context().close();
});

test('a primary button standing directly in a form keeps its fill', async () => {
	await page.goto('/settings/api');
	const make = page.getByRole('button', { name: 'Make a key', exact: true }).first();
	await expect(make).toBeVisible();
	await expect(make).not.toHaveCSS('background-color', 'rgba(0, 0, 0, 0)');
});

test('the key name box keeps its top border', async () => {
	await expect(page.locator('#key-label')).not.toHaveCSS('border-top-width', '0px');
});

test('the help lines in a row are drawn under each other', async () => {
	await page.goto('/settings/api');
	const on = page.getByTestId('seerr-on');
	const was = await on.isChecked();
	if (!was) await on.locator('xpath=..').click();
	const hints = page.getByTestId('seerr-side-movies').or(page.locator('[data-testid^="seerr-side-"]')).first().locator('.hint');
	await expect(hints.nth(1)).toBeVisible();
	const [a, b] = [await hints.nth(0).boundingBox(), await hints.nth(1).boundingBox()];
	expect(b!.y).toBeGreaterThanOrEqual(a!.y + a!.height - 1);
	if (!was) await on.locator('xpath=..').click();
});

test('a long choice fits its select', async () => {
	await page.goto('/settings/search');
	const select = page.locator('select').filter({ hasText: 'a season pack wins when they are equal' });
	const short = await select.evaluate((el: HTMLSelectElement) => {
		const long = [...el.options].find((o) => o.text.includes('when they are equal'))!;
		el.value = long.value;
		const probe = el.cloneNode(true) as HTMLSelectElement;
		probe.style.cssText = 'position:absolute;width:max-content!important;min-width:0!important;max-width:none!important';
		el.parentElement!.append(probe);
		probe.value = long.value;
		const need = probe.getBoundingClientRect().width;
		probe.remove();
		return need - el.getBoundingClientRect().width;
	});
	expect(short).toBeLessThanOrEqual(1);
});

async function after(first: string, next: string) {
	await expect(page.locator(next)).toBeVisible();
	// Both are read in one go: the sheet may still be sliding in.
	const gap = await page.evaluate(([a, b]) => document.querySelector(b)!.getBoundingClientRect().top - document.querySelector(a)!.getBoundingClientRect().bottom, [first, next]);
	expect(gap, `${next} under ${first}`).toBeGreaterThanOrEqual(-1);
}

test('help under several controls comes after the last one', async () => {
	// A made-up member, so the edit form has someone to open.
	const member = { id: 9999, name: 'Robin', role: 'member', state: 'active', perms: ['ask'], two_factor: false, password: true, links: [], created_at: '2026-01-01T00:00:00Z' };
	await page.route('**/api/v1/users', (route) => route.fulfill({ json: { users: [member], perms: ['ask'] } }));
	for (const width of [320, 390, 1280]) {
		await page.setViewportSize({ width, height: 900 });
		await page.goto('/settings/users');
		await page.getByRole('button', { name: 'Invite someone' }).click();
		await after('[data-testid="invite-access-movies"]', '[data-testid="invite-access-shows"]');
		await after('[data-testid="invite-access-shows"]', '[data-testid="invite-access-music"]');
		await after('[data-testid="invite-access-music"]', '#invite-access-hint');
		await page.goto('/settings/users');
		await page.getByRole('button', { name: 'Change Robin' }).click();
		await after('[data-testid="edit-access-movies"]', '[data-testid="edit-access-shows"]');
		await after('[data-testid="edit-access-shows"]', '[data-testid="edit-access-music"]');
		await after('[data-testid="edit-access-music"]', '#edit-access-hint');
		await page.goto('/settings/pick-rules/new');
		await after('#pr-keep-add', '#pr-keep-hint');
		await after('#pr-group-add', '#pr-group-hint');
	}
	await page.unroute('**/api/v1/users');
	await page.setViewportSize({ width: 1920, height: 1080 });
});

test('the notes under the SABnzbd key never share a line', async () => {
	let answer: Record<string, unknown> = {};
	await page.route('**/api/v1/migrate/key-lookup', (route) => route.fulfill({ json: answer }));
	const field = '.field:has(#dl-secret)';
	const note = `${field} > .hint[role="status"]`;
	const help = `${field} > .hint:not([role])`;
	for (const width of [320, 390, 1280]) {
		await page.setViewportSize({ width, height: 900 });
		await page.goto('/settings/downloaders');
		await page.getByRole('button', { name: 'Add a downloader' }).first().click();
		await page.getByRole('radio', { name: /SABnzbd/ }).or(page.getByRole('button', { name: /SABnzbd/ })).first().click();
		await page.locator('#dl-url').fill('http://sab.invalid:8080');
		await after('#dl-secret', help);
		const fetchGets = async (next: Record<string, unknown>, says: RegExp) => {
			answer = next;
			await page.getByTestId('dl-key-fetch').click();
			await expect(page.locator(note)).toHaveText(says);
			await after(note, help);
		};
		await fetchGets({}, /Couldn.t read the key/);
		await after('#dl-secret', note);
		await fetchGets({ need_login: true }, /asks for a sign-in/);
		await after('[data-testid="dl-sab-pass"]', note);
		await fetchGets({ problem: 'wrong_login' }, /didn.t accept/);
		await after('[data-testid="dl-sab-pass"]', note);
		await fetchGets({ key: 'abc123' }, /Got the key/);
		await after('#dl-secret', note);
	}
	await page.unroute('**/api/v1/migrate/key-lookup');
	await page.setViewportSize({ width: 1920, height: 1080 });
});

test('a unit stays inside its box, with the help under both', async () => {
	for (const width of [320, 390, 1280]) {
		await page.setViewportSize({ width, height: 900 });
		await page.goto('/settings/health');
		await expect(page.locator('#hs-low-unit')).toBeVisible();
		const [box, unit] = [await page.locator('#hs-low').boundingBox(), await page.locator('#hs-low-unit').boundingBox()];
		expect(unit!.y).toBeGreaterThanOrEqual(box!.y);
		expect(unit!.y + unit!.height).toBeLessThanOrEqual(box!.y + box!.height);
		await after('#hs-low', '#hs-low-hint');
		await page.goto('/settings/naming');
		// The example sits in a folded group.
		await page.locator('#multi-style').evaluate((el) => { for (let d = el.closest('details'); d; d = d.parentElement!.closest('details')) d.open = true; });
		await after('[data-testid="multi-style-example"]', '#multi-style-hint');
	}
	await page.setViewportSize({ width: 1920, height: 1080 });
});

test('frosted Glass pads each section', async () => {
	await page.goto('/settings/api');
	const section = page.locator('section.ui-settings').first();
	await expect(section).toBeVisible();
	await page.evaluate(() => document.documentElement.setAttribute('data-frosted', ''));
	await expect(section).toHaveCSS('padding-left', '22px');
});

// Stress: every width from a small phone to 200% zoom, and right to left. Nothing runs off the side,
// no two help lines share a spot, the button is filled and inside the page, and Glass keeps its padding.
for (const [label, width, rtl] of [['320px', 320, false], ['700px', 700, false], ['200% zoom', 960, false], ['right to left', 1440, true]] as const) {
	test(`holds at ${label}`, async () => {
		await page.setViewportSize({ width, height: 900 });
		for (const path of ['/settings/api', '/settings/search', '/settings/account']) {
			await page.goto(path);
			await expect(page.locator('section.ui-settings').first()).toBeVisible();
			if (rtl) await page.evaluate(() => document.documentElement.setAttribute('dir', 'rtl'));
			await page.evaluate(() => document.documentElement.setAttribute('data-frosted', ''));
			await noSidewaysScroll(page);
			const overlaps = await page.evaluate(() => {
				const hits: string[] = [];
				for (const row of document.querySelectorAll('.srow .txt')) {
					const hs = [...row.querySelectorAll(':scope > .hint')].map((h) => h.getBoundingClientRect());
					for (let i = 1; i < hs.length; i++) if (hs[i].top < hs[i - 1].bottom - 1) hits.push(row.textContent!.slice(0, 40));
				}
				return hits;
			});
			expect(overlaps, `${path} at ${label}`).toEqual([]);
			const s = await page.locator('section.ui-settings').first().evaluate((el) => getComputedStyle(el).paddingInlineStart);
			// Every section is a card: 14px of room on a pane up to 600px wide, 22px on a wider one.
			expect(s, `${path} at ${label}`).toBe(width <= 600 ? '14px' : '22px');
		}
		await page.goto('/settings/api');
		const make = page.getByRole('button', { name: 'Make a key', exact: true }).first();
		await expect(make).not.toHaveCSS('background-color', 'rgba(0, 0, 0, 0)');
		const box = (await make.boundingBox())!;
		expect(box.x).toBeGreaterThanOrEqual(0);
		expect(box.x + box.width).toBeLessThanOrEqual(width);
	});
}

test('a session from an API key names its sign-in method in words', async ({ browser }) => {
	await page.setViewportSize({ width: 1920, height: 1080 });
	await page.goto('/settings/api');
	await page.locator('#key-label').fill('layout-check');
	const made = page.waitForResponse((r) => r.url().endsWith('/api/v1/auth/keys') && r.request().method() === 'POST');
	await page.getByRole('button', { name: 'Make a key', exact: true }).first().click();
	const { key } = await (await made).json();
	const ctx = await browser.newContext({ extraHTTPHeaders: { 'X-Api-Key': key } });
	const p = await ctx.newPage();
	await p.goto('/settings/account');
	await expect(p.locator('main')).toContainText('Sign-in method');
	await expect(p.locator('main')).not.toContainText('accounts.account.');
	const keys = p.locator('#keys-me');
	await keys.locator('summary').click();
	await expect(keys).toContainText('Sign in through the browser without an API key');
	await expect(keys.getByTestId('confirm-sign-in')).toHaveCount(0);
	await ctx.close();
});

// Particles never run through a section's words (#2224, follow-up from #2229): each section is a card with its
// own fill, so the heading needs no band of its own, and the line under it runs straight to both ends.
// Frosted Glass draws its fill on a layer under the card.
for (const [label, attrs, filled] of [
	['a particle theme', ['data-particles'], true],
	['frosted Glass', ['data-frosted'], false],
	['frosted Glass with particles', ['data-frosted', 'data-particles'], false]
] as const) {
	test(`the section heading line runs straight with ${label}`, async () => {
		await page.setViewportSize({ width: 1920, height: 1080 });
		await page.goto('/settings/api');
		const header = page.locator('section.ui-settings > header').first();
		await expect(header).toBeVisible();
		await page.evaluate((names) => {
			const root = document.documentElement;
			for (const n of ['data-particles-off', 'data-particles-idle', 'data-motion']) root.removeAttribute(n);
			for (const n of names) root.setAttribute(n, '');
		}, [...attrs]);
		await expect(header).toHaveCSS('border-bottom-left-radius', '0px');
		await expect(header).toHaveCSS('border-bottom-right-radius', '0px');
		await expect(header).toHaveCSS('background-color', 'rgba(0, 0, 0, 0)');
		await expect(header).toHaveCSS('padding-top', '0px');
		await expect(header).toHaveCSS('padding-left', '0px');
		if (filled) await expect(page.locator('section.ui-settings').first()).not.toHaveCSS('background-color', 'rgba(0, 0, 0, 0)');
	});
}

test('the posters behind Settings come from the newest titles, not the whole Library (#2359)', async ({ page }) => {
	await signIn(page, owner());
	await page.addInitScript(() => localStorage.setItem('holyarrs-backdrop', 'posters'));
	const whole: string[] = [];
	page.on('request', (r) => {
		if (/\/api\/v1\/titles\?brief=1/.test(r.url())) whole.push(r.url());
	});
	await page.route(/\/api\/v1\/titles\?newest=16$/, (r) =>
		r.fulfill({ json: { titles: [{ id: 3, kind: 'show', artwork: ['/api/v1/artwork/bbbb.jpg'] }, { id: 2, kind: 'movie', artwork: ['/api/v1/artwork/aaaa.jpg'] }] } })
	);
	await page.goto('/settings');
	const posters = page.locator('[data-poster-wall] img');
	await expect(posters.first()).toHaveAttribute('src', '/api/v1/artwork/bbbb.jpg?size=250');
	await expect(posters.nth(1)).toHaveAttribute('src', '/api/v1/artwork/aaaa.jpg?size=250');
	expect(whole).toEqual([]);
});

test('the Settings cards only blur when something is drawn behind them (#3126)', async ({ page }) => {
	await signIn(page, owner());
	await page.route(/\/api\/v1\/titles\?newest=16$/, (r) => r.fulfill({ json: { titles: [{ id: 2, kind: 'movie', artwork: ['/api/v1/artwork/aaaa.jpg'] }] } }));
	await page.goto('/settings');
	const card = page.locator('.sx-face').first();
	await expect(card).toHaveCSS('backdrop-filter', 'none');
	await page.evaluate(() => (document.documentElement.dataset.pattern = 'grid'));
	await expect(card).toHaveCSS('backdrop-filter', /blur/);
	await page.evaluate(() => localStorage.setItem('holyarrs-backdrop', 'posters'));
	await page.reload();
	await expect(page.locator('[data-poster-wall] img').first()).toBeAttached();
	await expect(card).toHaveCSS('backdrop-filter', /blur/);
});
