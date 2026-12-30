import { expect, test, type Page } from '@playwright/test';

// A plugin page is a sandboxed frame with no cookie and never sees a stream address. For video it says
// play({file_id}); HolyArrs shows its own player over the page and plays the file with the person's own sign-in,
// and the page gets events back. Own app with a stub player plugin:
// npx playwright test -c ../tests/setups/plugin-page-stream.config.ts
const pw = `e2e-${Math.random().toString(36).slice(2)}-pw`;
const owner = { name: 'luis', password: pw };

// The first-run wizard needs the part switches of the full program, which this app does not have:
// the first test makes the owner and finishes setup the way the wizard's last step does; later ones sign in.
async function signedIn(page: Page) {
	const made = await page.request.post('/api/v1/auth/setup', { data: owner });
	if (made.status() === 409) {
		expect((await page.request.post('/api/v1/auth/login', { data: owner })).status()).toBe(200);
		return;
	}
	expect(made.status()).toBe(201);
	const { csrf } = await made.json();
	expect((await page.request.post('/api/v1/auth/setup/done', { headers: { 'X-CSRF-Token': csrf } })).status()).toBe(200);
}

test('a plugin page asks the app to play: the app streams a range, the page gets events and never an address', async ({ page }) => {
	test.setTimeout(300_000);
	await signedIn(page);

	const streams: { status: number; range?: string; cookie?: string }[] = [];
	page.on('response', async (r) => {
		if (!r.url().includes('/api/v1/plugin-stream/')) return;
		const h = await r.request().allHeaders();
		streams.push({ status: r.status(), range: h['range'], cookie: h['cookie'] });
	});

	await page.setViewportSize({ width: 390, height: 844 });
	await page.goto('/add-ons/player/player');
	const frame = page.frameLocator('iframe');
	const out = frame.locator('#out');

	// The app's own player shows over the page, with the person's session on its range request.
	const player = page.getByTestId('plugin-player');
	await expect(player).toBeVisible();
	await expect.poll(() => streams.find((s) => s.status === 206)?.status).toBe(206);
	const got = streams.find((s) => s.status === 206)!;
	expect(got.range).toMatch(/^bytes=\d+-/);
	expect(got.cookie).toBeTruthy();

	// At phone width the player fits and the page does not scroll sideways.
	const box = await player.locator('video').boundingBox();
	expect(box!.width).toBeLessThanOrEqual(390);
	expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);

	// The page was told it worked, and nothing it can read holds an address or token.
	await expect(out).toContainText('"status":200');
	const seen = await frame.locator('html').evaluate((el) => el.outerHTML + ' ' + location.href.split('/').slice(0, 4).join('/'));
	expect(seen).not.toContain('plugin-stream');
	expect(seen).not.toMatch(/hms_[A-Z0-9]{20,}\?|"url"/);

	// Keyboard close: Escape closes the player and the page hears about it.
	await page.keyboard.press('Escape');
	await expect(player).toBeHidden();
	await expect(out).toContainText('"type":"closed"');

	// #1012: the frame fills the room under the top bar and only the frame scrolls, never the window as well,
	// and the frame has no rounded corners that would cut the plugin's own page.
	for (const size of [{ width: 1280, height: 800 }, { width: 390, height: 844 }, { width: 320, height: 568 }, { width: 1280, height: 500 }]) {
		await page.setViewportSize(size);
		await expect.poll(() => page.evaluate(() => document.documentElement.scrollHeight - window.innerHeight)).toBeLessThanOrEqual(0);
		const fit = await page.locator('iframe').evaluate((el) => ({ h: el.getBoundingClientRect().height, radius: getComputedStyle(el).borderTopLeftRadius }));
		expect(fit.h).toBeGreaterThan(size.height / 2);
		// #1452: the frame runs edge to edge under the top bar, so its scrollbar sits at the window's right edge
		// and it reaches the bottom (on phones, the top of the tab bar): no padding beside it, no band under it.
		const edge = await page.evaluate(() => {
			const r = document.querySelector('iframe')!.getBoundingClientRect();
			const tab = document.querySelector('nav.tabbar');
			const floor = tab && tab.getClientRects().length ? tab.getBoundingClientRect().top : window.innerHeight;
			return { left: r.left, right: window.innerWidth - r.right, gap: floor - r.bottom };
		});
		expect(Math.abs(edge.right)).toBeLessThanOrEqual(1);
		expect(Math.abs(edge.gap)).toBeLessThanOrEqual(1);
		expect(fit.radius).toBe('0px');
	}

});

test('a plugin page is told the theme picked in HolyArrs, not the device', async ({ browser }) => {
	test.setTimeout(300_000);
	// The device is light; the person picked Dark in HolyArrs.
	const ctx = await browser.newContext({ colorScheme: 'light' });
	await ctx.addInitScript(() => localStorage.setItem('holyarrs-theme', 'dark'));
	const page = await ctx.newPage();
	await signedIn(page);
	await page.goto('/plugins/player/player');
	const frame = page.frameLocator('iframe');
	// The stub page writes down every message it gets; the last { theme } one is the theme it was told.
	const told = () => frame.locator('#out').evaluate((el) => (JSON.parse(el.textContent || '[]') as { theme?: string }[]).filter((m) => m && m.theme).at(-1)?.theme);

	// Dark from the first paint, in the address, and again by message once the page has loaded.
	expect(await frame.locator('html').evaluate(() => new URLSearchParams(location.search).get('theme'))).toBe('dark');
	await expect.poll(told).toBe('dark');

	// Picking Light while the page is open reaches the page without reloading it.
	if (await page.getByTestId('plugin-player').isVisible()) await page.keyboard.press('Escape');
	const src = await page.locator('iframe').getAttribute('src');
	await page.getByRole('button', { name: /account and appearance/ }).click();
	await page.getByRole('menuitemradio', { name: 'Light', exact: true }).click();
	await expect.poll(told).toBe('light');
	expect(await page.locator('iframe').getAttribute('src')).toBe(src);

	// System follows the device again.
	await page.emulateMedia({ colorScheme: 'dark' });
	await page.getByRole('button', { name: /account and appearance/ }).click();
	await page.getByRole('menuitemradio', { name: 'System', exact: true }).click();
	await expect.poll(told).toBe('dark');
	await ctx.close();
});

// Browsers paint a page that doesn't say it is dark solid white inside the dark app. In the default theme only a page
// with light text is marked dark; one with dark text, or none of its own, needs that white.
test('a plugin page with light text is marked dark in the default dark theme, other pages are left alone', async ({ browser }) => {
	test.setTimeout(300_000);
	for (const [mode, other] of [['dark', 'light'], ['light', 'dark']] as const) {
		// The device is the opposite of what the person picks.
		const ctx = await browser.newContext({ colorScheme: other });
		const page = await ctx.newPage();
		await signedIn(page);
		const pick = async (m: 'dark' | 'light') => {
			const saved = page.waitForResponse((r) => r.url().endsWith('/my/theme') && r.request().method() === 'PUT');
			await page.getByRole('button', { name: /account and appearance/ }).click();
			await page.getByRole('menuitemradio', { name: m === 'dark' ? 'Dark' : 'Light', exact: true }).click();
			await saved;
		};
		const scheme = () => page.frameLocator('iframe').locator('html').evaluate((el) => getComputedStyle(el).colorScheme);
		const dark = mode === 'dark' ? /only/ : /^normal$/;
		await page.goto('/add-ons/player/fade');
		await pick(mode);
		for (const [id, want] of [['night', dark], ['own', /^dark$/], ['meta', /^normal$/], ['paper', /^normal$/], ['player', /^normal$/], ['fade', dark]] as const) {
			await page.goto(`/add-ons/player/${id}`);
			await expect(page.locator('iframe.shown')).toBeVisible();
			await expect.poll(scheme, `${id} in ${mode}`).toMatch(want);
			// Fields keep their colours: black text on night's white one, light text on pages that say they are dark.
			const field = page.frameLocator('iframe').locator('input');
			if (id === 'night') await expect(field).toHaveCSS('color', 'rgb(0, 0, 0)');
			if (id === 'own' || id === 'meta') await expect(field).toHaveCSS('color', 'rgb(255, 255, 255)');
		}
		// Switching while the page is open: it fades to its new colour, and its color-scheme ends up right too.
		await pick(other);
		await page.waitForTimeout(700);
		expect(await scheme(), `fade after switching to ${other}`).toMatch(other === 'dark' ? /only/ : /^normal$/);
		await ctx.close();
	}
});

// A page with on_titles is an entry in the More menu of a movie or show and opens with that title.
for (const size of [{ width: 1280, height: 800 }, { width: 390, height: 844 }]) {
	test(`a plugin's action sits in a title's menu and opens its page with the title (${size.width})`, async ({ page }) => {
		test.setTimeout(300_000);
		await signedIn(page);
		await page.setViewportSize(size);
		for (const [id, kind] of [[1, 'movie'], [2, 'show']] as const) {
			await page.goto(`/library/${id}`);
			await page.getByRole('button', { name: 'More actions' }).first().click();
			await page.getByRole('menuitem', { name: /Player/ }).click();
			await expect(page).toHaveURL(new RegExp(`/add-ons/player/player\\?title_id=${id}&kind=${kind}$`));
			await expect(page.locator('iframe')).toHaveAttribute('src', new RegExp(`title_id=${id}&kind=${kind}`));
		}
	});
}

// The same page in an episode's menu opens with the show, the episode and its files.
for (const size of [{ width: 1280, height: 800 }, { width: 390, height: 844 }]) {
	test(`a plugin's action sits in an episode's menu and opens its page with the episode (${size.width})`, async ({ page }) => {
		test.setTimeout(300_000);
		await signedIn(page);
		await page.setViewportSize(size);
		for (const [episode, address] of [[1, 'title_id=2&kind=episode&episode_id=1&file_id=1'], [2, 'title_id=2&kind=episode&episode_id=2']] as const) {
			await page.goto('/library/2');
			await page.getByRole('button', { name: /^Episode actions for/ }).nth(episode - 1).click();
			const entry = page.getByRole('menuitem', { name: /Player/ });
			await entry.scrollIntoViewIfNeeded();
			// The whole menu is on the screen, and so is its last entry.
			for (const it of [page.getByRole('menu'), entry]) {
				const box = (await it.boundingBox())!;
				expect(box.x).toBeGreaterThanOrEqual(0);
				expect(box.y).toBeGreaterThanOrEqual(0);
				expect(box.x + box.width).toBeLessThanOrEqual(size.width);
				expect(box.y + box.height).toBeLessThanOrEqual(size.height);
			}
			await page.screenshot({ path: test.info().outputPath(`episode-menu-${episode}.png`) });
			await entry.click();
			await expect(page).toHaveURL(new RegExp(`/add-ons/player/player\\?${address}$`));
			await expect(page.locator('iframe')).toHaveAttribute('src', new RegExp(`${address}$`));
		}
	});
}

// The address a page loads its files from ends ten minutes after its last renewal, so the app renews it while the page
// is open: the same address every time, since a new one would reload the page and lose what the person did in it.
test('an open plugin page has its address renewed and loads files without reloading', async ({ page }) => {
	test.setTimeout(300_000);
	await signedIn(page);
	await page.clock.install();
	await page.goto('/add-ons/player/late');
	const frame = page.frameLocator('iframe');
	await frame.getByRole('button', { name: 'Load' }).click();
	await expect(frame.locator('#out')).toHaveText('+');
	const src = await page.locator('iframe').getAttribute('src');
	for (let i = 0; i < 2; i++) {
		const renewed = page.waitForResponse((r) => r.url().endsWith('/plugin-pages/player/late/open'));
		await page.clock.fastForward(61_000);
		const r = await renewed;
		expect(r.status()).toBe(200);
		expect(r.request().postDataJSON()).toEqual({ keep: src!.split('/')[4] });
	}
	expect(await page.locator('iframe').getAttribute('src')).toBe(src);
	await frame.getByRole('button', { name: 'Load' }).click();
	await expect(frame.locator('#out')).toHaveText('++');

	// Leaving for another page of the app, without a full load, ends the renewals.
	await page.locator('a[href="/"]').first().click();
	await expect(page.locator('iframe')).toHaveCount(0);
	let late = 0;
	page.on('request', (q) => void (q.url().endsWith('/player/late/open') && late++));
	await page.clock.fastForward(121_000);
	expect(late).toBe(0);
});

test('a slow answer for a plugin page already left does not replace the one now open', async ({ page }) => {
	test.setTimeout(300_000);
	await signedIn(page);
	let answer = () => {};
	const held = new Promise<void>((done) => (answer = done));
	await page.route('**/plugin-pages/player/late/open', async (route) => (await held, await route.continue()));
	const asked = page.waitForRequest('**/plugin-pages/player/late/open');
	await page.goto('/add-ons/player/late');
	await asked;
	await page.evaluate(() => {
		const a = Object.assign(document.createElement('a'), { href: '/add-ons/player/paper', id: 'go' });
		document.body.append(a);
		a.click();
	});
	await expect(page.locator('iframe')).toHaveAttribute('src', /paper\.html/);
	const came = page.waitForResponse('**/plugin-pages/player/late/open');
	answer();
	await came;
	await page.waitForTimeout(300);
	await expect(page.locator('iframe')).toHaveAttribute('src', /paper\.html/);
});
