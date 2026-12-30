import { devices, expect, test, type Page } from '@playwright/test';
import { noSidewaysScroll, owner, signIn } from '../helpers/helpers.ts';

// Pressing a control must not move the controls around it, and a page must not jump as it loads.
const places = (page: Page, sel: string) => page.locator(sel).evaluateAll((els) => els.map((e) => { const r = e.getBoundingClientRect(); return [Math.round(r.x), Math.round(r.width)]; }));

test('the Library toolbar stays put when the view changes', async ({ page }) => {
	await signIn(page, owner());
	await page.goto('/library?kind=movie');
	const parts = '.toolbar.topbar :is(button, a, input)';
	const views = page.getByRole('radiogroup', { name: 'View' });
	await views.getByRole('radio', { name: 'Rows' }).click();
	const before = await places(page, parts);
	expect(before.length).toBeGreaterThan(8);
	for (const name of ['Banners', 'Posters', 'Overview', 'Rows']) {
		await views.getByRole('radio', { name }).click();
		await expect.poll(() => places(page, parts), { message: name }).toEqual(before);
	}
});

test('the Search tabs stay put when the type changes', async ({ page }) => {
	await signIn(page, owner());
	await page.goto('/search?q=a');
	const tabs = page.getByTestId('search-scope');
	await expect(tabs).toBeVisible();
	const before = await places(page, '[data-testid="search-scope"] button');
	for (const name of await tabs.getByRole('radio').allInnerTexts()) {
		await tabs.getByRole('radio', { name }).click();
		await expect.poll(() => places(page, '[data-testid="search-scope"] button'), { message: name }).toEqual(before);
	}
});

test('the page stays put when the top bar hides and comes back', async ({ page }) => {
	await signIn(page, owner());
	await page.goto('/settings');
	await page.addStyleTag({ content: 'main { min-height: 3000px; }' });
	const html = page.locator('html');
	await expect(html).toHaveAttribute('data-topbar', 'bar');
	const before = await places(page, 'main');
	expect(before).toHaveLength(1);
	await page.mouse.move(700, 300);
	await page.mouse.wheel(0, 600);
	await expect(html).toHaveAttribute('data-topbar', 'away');
	expect(await places(page, 'main')).toEqual(before);
	await expect.poll(() => page.evaluate(() => scrollY)).toBe(600);
	await page.mouse.wheel(0, -200);
	await expect(html).toHaveAttribute('data-topbar', 'bar');
	expect(await places(page, 'main')).toEqual(before);
});

test('an album page keeps a light scrollbar on a light theme', async ({ page }) => {
	await page.emulateMedia({ colorScheme: 'light' });
	await signIn(page, owner());
	await page.goto('/settings');
	const thumb = () => page.evaluate(() => getComputedStyle(document.documentElement, '::-webkit-scrollbar-thumb').backgroundColor);
	await expect(page.locator('html')).toHaveAttribute('data-topbar', 'bar');
	await page.evaluate(() => (document.documentElement.dataset.tint = 'album'));
	expect(await thumb()).toBe('rgba(255, 255, 255, 0.28)');
});

test('phone pages do not jump as they load', async ({ browser }) => {
	const ctx = await browser.newContext({ ...devices['Pixel 7'] });
	const page = await ctx.newPage();
	await signIn(page, owner());
	await page.addInitScript(() => {
		const w = window as unknown as { shift: number };
		w.shift = 0;
		new PerformanceObserver((l) => { for (const e of l.getEntries()) w.shift += (e as unknown as { value: number }).value; }).observe({ type: 'layout-shift', buffered: true });
	});
	for (const url of ['/library?kind=movie', '/downloads/history', '/settings/libraries']) {
		await page.goto(url);
		await page.waitForLoadState('networkidle');
		await page.waitForTimeout(500);
		// 0.1 is where a jump becomes noticeable (web.dev, Cumulative Layout Shift); these pages sat at 0.07 to 0.36.
		expect(await page.evaluate(() => (window as unknown as { shift: number }).shift), url).toBeLessThan(0.05);
	}
	await ctx.close();
});

test('the phone Library toolbar stays on the screen, with the amber music buttons too', async ({ browser }) => {
	const ctx = await browser.newContext({ ...devices['Pixel 7'] });
	const page = await ctx.newPage();
	await signIn(page, owner());
	await page.route('**/api/v1/library/unmatched-music', (r) => r.fulfill({ json: { total: 3, artists: [{ title_id: 1, name: 'Someone', files: 3 }] } }));
	for (const width of [320, 360, 390]) {
		await page.setViewportSize({ width, height: 800 });
		for (const kind of ['movie', 'artist', 'artist&show=missing']) {
			await page.goto(`/library?kind=${kind}`);
			if (kind !== 'movie') await expect(page.getByTestId('unmatched-music')).toBeVisible();
			else await expect(page.locator('.toolbar button').last()).toBeVisible();
			const ends = await page.locator('.toolbar button:visible').evaluateAll((els) => els.map((e) => e.getBoundingClientRect().right));
			expect(Math.max(...ends), `${kind} at ${width}`).toBeLessThanOrEqual(width);
		}
	}
	await ctx.close();
});

// #3182: on a phone the Library tab opens the kind used last, so the way to the other kinds must be in plain sight.
test('the phone Library switches between Movies, TV shows and Music in its top row, in one tap', async ({ browser }) => {
	const ctx = await browser.newContext({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true });
	const page = await ctx.newPage();
	await signIn(page, owner());
	const kinds = page.getByRole('main').getByRole('radio', { name: /^(Movies|TV shows|Music)$/ });
	const kind = (name: string) => page.getByRole('main').getByRole('radio', { name, exact: true });
	for (const width of [320, 390, 640, 700, 767]) {
		await page.setViewportSize({ width, height: 844 });
		await page.goto('/library?kind=show&show=missing');
		await expect(kinds, `kinds at ${width}`).toHaveCount(3);
		for (const one of await kinds.all()) await expect(one, `kind at ${width}`).toBeInViewport({ ratio: 1 });
		// In the row with the tools: no row of its own.
		await expect(page.getByRole('toolbar').getByTestId('library-kind')).toBeVisible();
		const tops = await page.locator('.toolbar button:visible').evaluateAll((els) => els.map((e) => { const r = e.getBoundingClientRect(); return r.top + r.height / 2; }));
		expect(Math.max(...tops) - Math.min(...tops), `one row at ${width}`).toBeLessThan(4);
		await noSidewaysScroll(page);
	}
	await page.setViewportSize({ width: 390, height: 844 });
	await page.goto('/library?kind=show');
	await kind('Movies').tap();
	await expect(page).toHaveURL(/kind=movie/);
	await expect(page.getByRole('heading', { level: 1, name: 'Movies' })).toBeAttached();
	await expect(kind('Movies')).toBeChecked();
	// Arrow keys keep working after a switch: the focus stays on the switch.
	await page.keyboard.press('ArrowRight');
	await expect(page).toHaveURL(/kind=show/);
	await expect(kind('TV shows')).toBeFocused();
	// The views and Columns moved into the ⋯ menu to make room.
	await page.getByRole('button', { name: 'More actions' }).tap();
	await page.getByRole('menuitemradio', { name: 'Banners' }).tap();
	// A wide phone list has banner sizes, and keeps the way to them.
	await page.setViewportSize({ width: 740, height: 900 });
	await page.getByTestId('library-sort-filter').tap();
	await expect(page.getByRole('region', { name: 'Banners' })).toBeVisible();
	await page.keyboard.press('Escape');
	await page.setViewportSize({ width: 390, height: 844 });
	await page.getByRole('button', { name: 'More actions' }).tap();
	await page.getByRole('menuitemradio', { name: 'Rows' }).tap();
	await page.getByRole('button', { name: 'More actions' }).tap();
	await expect(page.getByRole('menuitemradio', { name: 'Rows' })).toBeChecked();
	await page.getByRole('menuitem', { name: 'Columns' }).tap();
	await expect(page.getByRole('dialog', { name: 'Columns' }).getByRole('checkbox').first()).toBeVisible();
	await page.keyboard.press('Escape');
	// The side menu has the three from 768 px up.
	await page.setViewportSize({ width: 768, height: 844 });
	await expect(kinds).toHaveCount(0);
	await ctx.close();
});

test('the phone Library offers only the kinds this person has, and none before it knows', async ({ browser }) => {
	const ctx = await browser.newContext({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true });
	const page = await ctx.newPage();
	await signIn(page, owner());
	type Part = { part: string; on: boolean; hidden_for_you?: boolean };
	let change: (p: Part) => Part = (p) => p;
	let answer = () => {};
	let held = Promise.resolve();
	await page.route('**/api/v1/parts', async (r) => {
		const res = await r.fetch();
		const body = (await res.json()) as { parts: Part[] };
		await held;
		await r.fulfill({ response: res, json: { ...body, parts: body.parts.map((p) => change(p)) } });
	});
	const kinds = page.getByTestId('library-kind').getByRole('radio');
	const names = async () => { await expect(kinds).toHaveCount(2); return kinds.evaluateAll((els) => els.map((e) => e.getAttribute('aria-label'))); };
	// Music hidden from this person: no Music, and a plain Library link does not open it either.
	change = (p) => (p.part === 'music' ? { ...p, hidden_for_you: true } : p);
	await page.goto('/library?kind=movie');
	expect(await names()).toEqual(['Movies', 'TV shows']);
	await page.evaluate(() => localStorage.setItem('holyarrs.library-last-kind', 'artist'));
	await page.getByRole('link', { name: 'Library', exact: true }).tap();
	await expect(page).toHaveURL(/kind=movie/);
	// A Kid never gets Music: it carries no age rating.
	change = (p) => p;
	await page.route('**/api/v1/auth/me', async (r) => {
		const res = await r.fetch();
		await r.fulfill({ response: res, json: { ...(await res.json()), max_rating: 'PG' } });
	});
	await page.goto('/library?kind=movie');
	expect(await names()).toEqual(['Movies', 'TV shows']);
	await page.unroute('**/api/v1/auth/me');
	// Only Movies on: nothing to switch, and nothing flashes while the answer is on its way.
	change = (p) => (p.part === 'music' || p.part === 'shows' ? { ...p, on: false } : p);
	held = new Promise<void>((done) => { answer = done; });
	await page.goto('/library?kind=movie');
	await expect(page.getByTestId('library-kind')).toBeAttached();
	await expect(kinds).toHaveCount(0);
	answer();
	await expect(page.getByTestId('library-kind')).not.toBeAttached();
	await ctx.close();
});
