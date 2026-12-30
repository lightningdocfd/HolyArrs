import { describe, expect, it } from 'vitest';
import { mayCopy, shownHealth } from './folder-card.ts';

const at = '2026-01-02T03:04:05Z';

describe('a folder whose hardlinks could not be tested', () => {
	it('is told apart from one never checked', () => {
		expect(shownHealth({ health: 'unknown', health_checked_at: at })).toBe('unknown');
		expect(shownHealth({ health: 'unknown' })).toBe('');
		expect(shownHealth({ health: 'ok' })).toBe('ok');
	});
	it('can have copying marked as expected, like one without hardlinks', () => {
		expect(mayCopy({ health: 'unknown', health_checked_at: at })).toBe(true);
		expect(mayCopy({ health: 'no_hardlink', health_checked_at: at })).toBe(true);
		expect(mayCopy({ health: 'unknown' })).toBe(false);
		expect(mayCopy({ health: 'ok', health_checked_at: at })).toBe(false);
	});
});
