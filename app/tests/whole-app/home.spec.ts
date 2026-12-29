import { expect, test, type Page } from '@playwright/test';
import { noSidewaysScroll, owner, signIn } from '../helpers/helpers.ts';

// Home: the owner's overview, and the setup bar while setup is open, on a desktop and a phone.
for (const width of [1280, 390]) {
	test(`home at ${width}px: Library and Needs attention, setup steps fill the bar`, async ({ browser }) => {
		test.setTimeout(90_000);
		const ctx = await browser.newContext({ viewport: { width, height: 900 } });
		const page = await ctx.newPage();
		await signIn(page, owner());
		await page.goto('/');
		await expect(page.getByRole('heading', { name: 'Home', level: 1 })).toBeVisible();
		// The first visit waits (30 s at most) for Explore's lists, which the fake metadata server never builds.
		await expect(page.getByTestId('home-overview')).toBeVisible({ timeout: 35_000 });
		const welcome = page.getByTestId('home-welcome');
		if (await welcome.isVisible()) {
			// One segment per step, all the same width, filling the bar.
			const w = await welcome.locator('.segs i').evaluateAll((els) => els.map((e) => Math.round(e.getBoundingClientRect().width)));
			const bar = await welcome.locator('.segs').evaluate((e) => e.getBoundingClientRect().width);
			expect(w.length).toBe(await welcome.locator('.steps li').count());
			expect(Math.max(...w) - Math.min(...w)).toBeLessThanOrEqual(1);
			expect(w.reduce((t, x) => t + x, 0) + 4 * (w.length - 1)).toBeGreaterThan(bar - 3);
		} else {
			await expect(page.getByTestId('home-attention')).toBeVisible();
		}
		await noSidewaysScroll(page);
		await ctx.close();
	});
}

// On a touch phone every Home control is a tap of 44px or more.
test('home on a touch phone: every control is a 44px tap', async ({ browser }) => {
	const ctx = await browser.newContext({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true });
	const page = await ctx.newPage();
	await signIn(page, owner());
	await page.goto('/');
	await expect(page.getByRole('heading', { name: 'Home', level: 1 })).toBeVisible();
	await page.waitForLoadState('networkidle');
	const small = await page.evaluate(() =>
		[...document.querySelectorAll<HTMLElement>('.home a, .home button')]
			.filter((el) => el.getClientRects().length > 0)
			.map((el) => {
				// A stretched link taps its whole card; a link with a ::after hit area taps that area.
				const card = el.classList.contains('stretch') ? el.closest('li') : null;
				const r = (card ?? el).getBoundingClientRect();
				const after = getComputedStyle(el, '::after');
				const grow = after.position === 'absolute' ? -(parseFloat(after.top) || 0) - (parseFloat(after.bottom) || 0) : 0;
				return { name: (el.getAttribute('aria-label') || el.textContent || '').trim().slice(0, 40), h: Math.round(r.height + Math.max(0, grow)) };
			})
			.filter((c) => c.h < 44)
	);
	expect(small).toEqual([]);
	await ctx.close();
});

test('Home carousel shows each slide’s own badge', async ({ page }) => {
	await page.emulateMedia({ reducedMotion: 'reduce' });
	const at = new Date().toISOString();
	await page.route('**/api/v1/artwork/tmdb/**/home-badge-*.jpg', (route) => route.fulfill({
		contentType: 'image/png',
		body: Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII=', 'base64')
	}));
	await page.route('**/api/v1/home', (route) => route.fulfill({ json: {
		rows: ['arrived', 'new_season'],
		owner: true,
		kid: false,
		arrived: [{
			key: 'a901', title_id: 901, kind: 'movie', name: 'Fresh Movie', line: 'New movie',
			href: '/library/901', backdrop: '/api/v1/artwork/tmdb/original/home-badge-movie.jpg', at
		}],
		new_seasons: [{
			key: 's902', title_id: 902, kind: 'show', name: 'Returning Show', line: 'Season 2 · out now',
			href: '/library/902?season=2', backdrop: '/api/v1/artwork/tmdb/original/home-badge-show.jpg', season: 2, at
		}],
		following: [],
		soon: [],
		ask_progress: {}
	} }));
	await signIn(page, owner());

	const carousel = page.getByTestId('home-overview').locator('.slides');
	const slide = carousel.getByRole('link');
	await expect(slide.locator('.pill')).toHaveText('New season');
	await expect(slide.getByText('Season 2 · out now', { exact: true })).toBeVisible();

	await carousel.getByRole('button', { name: 'Fresh Movie' }).click();
	await expect(slide.locator('.pill')).toHaveText('New today');
	await expect(slide.getByText('New movie', { exact: true })).toBeVisible();
});

// Keep the server's other live events out of this test so each reload has a known cause.
async function controlHomeEvents(page: Page) {
	await page.addInitScript(() => {
		window.EventSource = class {
			onopen: ((event: Event) => void) | null = null;
			onmessage: ((event: MessageEvent) => void) | null = null;
			send = (event: Event) => this.onmessage?.(new MessageEvent('message', { data: JSON.stringify({ topic: (event as CustomEvent<string>).detail, data: {} }) }));
			constructor() {
				window.addEventListener('test-home-event', this.send);
				setTimeout(() => this.onopen?.(new Event('open')), 0);
			}
			close() {
				window.removeEventListener('test-home-event', this.send);
			}
		} as unknown as typeof EventSource;
	});
}

for (const leave of [false, true]) {
	test(leave ? 'leaving Home drops the pending live refresh' : 'Home coalesces live events while a secondary read is outstanding', async ({ page, baseURL }) => {
		await controlHomeEvents(page);
		const signed = await page.request.post('/api/v1/auth/login', { headers: { Origin: new URL(baseURL!).origin }, data: owner() });
		expect(signed.ok()).toBe(true);
		let homeReads = 0, askReads = 0;
		let release!: () => void, delivered!: () => void;
		const firstDelivered = new Promise<void>(resolve => { delivered = resolve; });
		const held = new Promise<void>(resolve => { release = resolve; });
		await page.route('**/api/v1/home', async route => {
			homeReads++;
			await route.continue();
		});
		await page.route('**/api/v1/asks?mine=1', async route => {
			const response = await route.fetch();
			askReads++;
			await held;
			try {
				await route.fulfill({ response });
			} finally {
				delivered();
			}
		});
		try {
			// Enter through the app; a direct document load also has an independent early Home prefetch.
			await page.goto('/search');
			await page.locator('a[href="/"]').filter({ visible: true }).first().click();
			await expect.poll(() => askReads, {timeout: 35000}).toBe(1);
			await expect(page.getByTestId('home-overview')).toBeVisible({ timeout: 35000 });
			for (const topic of ['title', 'health', 'import']) {
				await page.evaluate(async topic => {
					window.dispatchEvent(new CustomEvent('test-home-event', { detail: topic }));
					// Space the events beyond Home's 250 ms debounce so each reaches the reload coordinator.
					await new Promise(resolve => setTimeout(resolve, 350));
				}, topic);
			}
			expect({ homeReads, askReads }).toEqual({ homeReads: 1, askReads: 1 });
			if (leave) {
				await page.locator('.home a[href="/search"]').first().click();
				await expect(page).toHaveURL(/\/search$/);
			}
			release();
			await firstDelivered;
			if (!leave) {
				await expect.poll(() => homeReads).toBe(2);
				await expect.poll(() => askReads).toBe(2);
			}
			await page.evaluate(() => new Promise(resolve => setTimeout(resolve, 350)));
			expect(homeReads).toBe(leave ? 1 : 2);
			expect(askReads).toBe(leave ? 1 : 2);
		} finally {
			release();
		}
	});
}

test('Home keeps Retry busy through a queued refresh after failure', async ({ page, baseURL }) => {
	await controlHomeEvents(page);
	const signed = await page.request.post('/api/v1/auth/login', { headers: { Origin: new URL(baseURL!).origin }, data: owner() });
	expect(signed.ok()).toBe(true);
	let liveStarted = false, retryStarted = false;
	let phase: 'initial' | 'live' | 'retry' = 'initial';
	let finishLive!: () => void, finishRetry!: () => void;
	const liveRead = new Promise<void>(resolve => { finishLive = resolve; });
	const retryRead = new Promise<void>(resolve => { finishRetry = resolve; });
	await page.route('**/api/v1/home', async route => {
		if (phase === 'live') {
			liveStarted = true;
			await liveRead;
		} else if (phase === 'retry') {
			retryStarted = true;
			await retryRead;
			return route.continue();
		}
		await route.fulfill({ status: 503, json: { error: 'test failure' } });
	});
	try {
		await page.goto('/');
		const retry = page.getByRole('button', { name: 'Try again', exact: true });
		await expect(retry).toBeVisible({ timeout: 35000 });
		phase = 'live';
		await page.evaluate(() => window.dispatchEvent(new CustomEvent('test-home-event', { detail: 'title' })));
		await expect.poll(() => liveStarted).toBe(true);
		phase = 'retry';
		await retry.click();
		await expect(retry).toBeDisabled();
		expect(retryStarted).toBe(false);
		finishLive();
		await expect.poll(() => retryStarted).toBe(true);
		await expect(retry).toBeDisabled();
		finishRetry();
		await expect(page.getByTestId('home-overview')).toBeVisible({ timeout: 35000 });
		await expect(retry).toHaveCount(0);
	} finally {
		finishLive();
		finishRetry();
	}
});
