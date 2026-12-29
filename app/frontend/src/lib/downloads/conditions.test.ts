import { describe, expect, it } from 'vitest';
import { blankSpec, checkSpecs, specOf, specRow } from './pick-rules.ts';

// conditions a person builds go to the server as the imported ones are stored.
describe('trait conditions', () => {
	it('round-trips size and year rows', () => {
		expect(specOf(specRow({ kind: 'size', value: '1-5' }))).toMatchObject({ kind: 'size', value: '1-5' });
		expect(specOf(specRow({ kind: 'year', value: '1990-2030', negate: true }))).toMatchObject({ kind: 'year', value: '1990-2030', negate: true });
		expect(specRow({ kind: 'modifier', value: 'remux' }).kind).toBe('source');
	});
	it('starts pick lists on a usable value', () => {
		expect(blankSpec('language').value).toBe('original');
		expect(specOf(blankSpec('release_type')).value).toBe('season_pack');
		expect(specOf(blankSpec('indexer_flag')).value).toBe('freeleech');
	});
	it('flags what the server would refuse', () => {
		expect(checkSpecs([])).not.toBeNull();
		expect(checkSpecs([blankSpec('name')])?.at).toBe(0);
		expect(checkSpecs([blankSpec('language'), { ...blankSpec('year'), lo: '2020', hi: '1990' }])?.at).toBe(1);
		expect(checkSpecs([blankSpec('language'), { ...blankSpec('name'), value: 'CASTELLANO' }])).toBeNull();
	});
});
