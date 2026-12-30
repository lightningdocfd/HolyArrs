import { expect, test } from '@playwright/test';
import { owner, signIn } from '../helpers/helpers.ts';

// Picking a streaming service leaves the chips where they were scrolled to, and the new list starts at its first title.

const names = ['Netflix', 'Prime Video', 'Apple TV+', 'Disney+', 'Hulu', 'Max', 'Paramount+', 'Peacock'];
const services = names.map((name, i) => ({
	service: i + 1,
	key: name,
	name,
	source: 'streaming-availability',
	fetched_at: '',
	age_seconds: 0,
	stale: false,
	ranked: true,
	items: Array.from({ length: 10 }, (_, j) => ({ tmdb_id: String(800000 + i * 100 + j), kind: 'show', name: `${name} title ${j + 1}`, year: 2024, rank: j + 1 }))
}));

test('picking a service keeps the chips scrolled', async ({ page }) => {
	await page.route('**/api/v1/explore/service-top?**', (r) => r.fulfill({ json: { region: 'US', attribution: 'stand-in', services } }));
	await signIn(page, owner());
	await page.goto('/explore?type=shows');
	const row = page.getByTestId('top-services-row');
	const chips = row.getByRole('group', { name: 'Services' });
	const cards = row.locator('.ui-shelf .row');
	await expect(cards).toBeVisible();
	await cards.evaluate((e) => (e.scrollLeft = 600));
	await chips.evaluate((e) => (e.scrollLeft = e.scrollWidth));
	const before = await chips.evaluate((e) => e.scrollLeft);
	expect(before).toBeGreaterThan(100);
	await row.getByRole('button', { name: 'Peacock', exact: true }).click();
	await expect(row.getByText('Peacock title 1', { exact: true })).toBeVisible();
	await expect.poll(() => cards.evaluate((e) => e.scrollLeft)).toBeLessThan(30);
	expect(await chips.evaluate((e) => e.scrollLeft)).toBe(before);
});

test('picking a chip cut off at the edge brings it fully into view', async ({ page }) => {
	await page.route('**/api/v1/explore/service-top?**', (r) => r.fulfill({ json: { region: 'US', attribution: 'stand-in', services } }));
	await signIn(page, owner());
	await page.goto('/explore?type=shows');
	const row = page.getByTestId('top-services-row');
	const chips = row.getByRole('group', { name: 'Services' });
	const chip = row.getByRole('button', { name: 'Apple TV+', exact: true });
	await expect(chip).toBeVisible();
	const start = (await chip.boundingBox())!;
	const strip = (await chips.boundingBox())!;
	await chips.evaluate((e, by) => (e.scrollLeft += by), start.x + start.width / 2 - strip.x);
	expect((await chip.boundingBox())!.x).toBeLessThan(strip.x);
	await page.mouse.click(strip.x + 15, start.y + start.height / 2);
	await expect(row.getByText('Apple TV+ title 1', { exact: true })).toBeVisible();
	await expect.poll(async () => (await chip.boundingBox())!.x).toBeGreaterThanOrEqual(strip.x);
});
