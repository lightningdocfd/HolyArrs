import { expect, test, type Locator, type Page } from '@playwright/test';
import { noSidewaysScroll, owner, signIn } from '../helpers/helpers.ts';

// #2853: adopting many folders takes minutes. Its progress stays on screen wherever the page is scrolled, and the end
// opens at the results. The answers of the scan and the import are made up, so the import runs as long as the test needs.
const folders = Array.from({ length: 50 }, (_, i) => {
	const name = `Artist ${String(i + 1).padStart(2, '0')}`;
	return { folder: name, parsed_name: name, videos: [], others: [], status: 'matched', why: '', match: { id: `artist-${i}`, tmdb_id: '', name, year: 0, score: 1 } };
});

/** seen is true when the whole element is inside the window with nothing on top of its middle. */
const seen = (l: Locator) =>
	l.evaluate((el) => {
		const b = el.getBoundingClientRect();
		const top = document.elementFromPoint(b.x + b.width / 2, b.y + b.height / 2);
		return b.top >= 0 && b.bottom <= innerHeight && !!top && (el.contains(top) || top.contains(el));
	});

async function start(page: Page) {
	const job = { finished: false };
	await page.route('**/api/v1/library-folders', (r) => r.fulfill({ json: { library_folders: [{ id: 1, kind: 'music', path: '/music' }] } }));
	await page.route('**/api/v1/library-folders/1/scan', (r) => r.fulfill({ json: { job_id: 1 } }));
	await page.route('**/api/v1/library-folders/1/adopt', (r) => r.fulfill({ json: { job_id: 2 } }));
	await page.route('**/api/v1/jobs/1', (r) => r.fulfill({ json: { State: 'done', Result: { plan: { kind: 'music', library_folder_id: 1, path: '/music', folders, more: false } } } }));
	await page.route('**/api/v1/jobs/2', (r) =>
		r.fulfill({
			json: job.finished
				? { State: 'failed', Error: { message: 'The Follow step did not finish' }, Result: { results: folders.map((f, i) => ({ folder: f.folder, title_id: i + 1 })) } }
				: { State: 'running', ProgressNote: '12/50' }
		})
	);
	await page.goto('/library/import');
	await page.getByRole('button', { name: 'Scan', exact: true }).click();
	await page.getByRole('button', { name: /^Adopt 50/ }).click();
	return job;
}

for (const [name, viewport] of [
	['a desktop', { width: 1280, height: 800 }],
	['a phone', { width: 390, height: 844 }],
	['a phone held sideways', { width: 844, height: 390 }]
] as const)
	test(`the progress of an import stays on screen on ${name}, and its end opens at the results`, async ({ page }) => {
		await page.setViewportSize(viewport);
		await signIn(page, owner());
		const job = await start(page);
		const progress = page.getByTestId('adopt-progress');
		await expect(progress).toContainText('12 of 50');
		await expect.poll(() => seen(progress), { message: 'where Adopt was pressed' }).toBe(true);
		for (const part of [0, 0.5, 1]) {
			await page.evaluate((p) => scrollTo(0, (document.documentElement.scrollHeight - innerHeight) * p), part);
			await expect.poll(() => seen(progress), { message: `scrolled to ${part * 100}%` }).toBe(true);
		}
		await noSidewaysScroll(page);
		job.finished = true;
		const done = page.getByRole('heading', { name: 'Done', exact: true });
		await expect(done).toBeFocused({ timeout: 30_000 });
		await expect(progress).toHaveCount(0);
		await expect.poll(() => seen(done)).toBe(true);
		await expect.poll(() => seen(page.getByText('The Follow step did not finish')), { message: 'the problem beside the results' }).toBe(true);
	});
