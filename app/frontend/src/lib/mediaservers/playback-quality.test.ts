import { describe, expect, it } from 'vitest';
import { render } from 'svelte/server';
import StreamDetails from './StreamDetails.svelte';
import { audioOnly, qualityLine } from './playback-quality.ts';

describe('qualityLine', () => {
	it('shows the height a re-encoded video is sent at', () => {
		expect(qualityLine({ source_resolution: '1080p', output_height: 720, video_decision: 'transcode' })).toBe('1080p → 720p');
	});
	it('leaves out the height when the video is copied', () => {
		expect(qualityLine({ source_resolution: '1080p', output_height: 1080, video_decision: 'copy' })).toBe('1080p');
		expect(qualityLine({ source_resolution: '4k', output_height: 2160, video_decision: 'Copy' })).toBe('4K');
		expect(qualityLine({ source_resolution: '1080p', output_height: 1080, video_decision: 'directplay' })).toBe('1080p');
		expect(qualityLine({ source_resolution: '1080p', output_height: 1080, video_decision: 'directstream' })).toBe('1080p');
	});
	it('leaves out a sent height that is the same as the file', () => {
		expect(qualityLine({ source_resolution: '1080p', output_height: 1080, video_decision: 'transcode' })).toBe('1080p');
		expect(qualityLine({ source_resolution: '4k', output_height: 2160, video_decision: 'transcode' })).toBe('4K');
	});
	it('knows when only the sound is re-encoded', () => {
		expect(audioOnly({ video_decision: 'copy', audio_decision: 'transcode' })).toBe(true);
		expect(audioOnly({ video_decision: 'transcode', audio_decision: 'transcode' })).toBe(false);
		expect(audioOnly({ video_decision: 'copy', audio_decision: 'copy' })).toBe(false);
		expect(audioOnly({ audio_decision: 'transcode' })).toBe(false);
		expect(audioOnly(undefined)).toBe(false);
	});
	it('keeps the height when no decision is known', () => {
		expect(qualityLine({ source_resolution: '1080p', output_height: 720 })).toBe('1080p → 720p');
	});
	it('keeps the sent height when it is all that is known', () => {
		expect(qualityLine({ output_height: 1080, video_decision: 'copy' })).toBe('1080p');
	});
	it('writes a bare Plex height with its p, and leaves other names', () => {
		expect(qualityLine({ source_resolution: '1080' })).toBe('1080p');
		expect(qualityLine({ source_resolution: '1080', output_height: 720, video_decision: 'transcode' })).toBe('1080p → 720p');
		expect(qualityLine({ source_resolution: 'sd', output_height: 480, video_decision: 'copy' })).toBe('SD');
	});
	it('is empty with nothing known', () => {
		expect(qualityLine(undefined)).toBe('');
	});
});

describe('StreamDetails', () => {
	it('shows only the file resolution for a copied video', () => {
		const { body } = render(StreamDetails, { props: { details: { source_resolution: '4k', output_height: 2160, video_decision: 'copy', buffer_ms: 0, buffer_events: 0 } } });
		expect(body).toContain('4K');
		expect(body).not.toContain('2160p');
	});
	it('shows the sent height for a re-encoded video', () => {
		const { body } = render(StreamDetails, { props: { details: { source_resolution: '4k', output_height: 1080, video_decision: 'transcode', buffer_ms: 0, buffer_events: 0 } } });
		expect(body).toContain('4K → 1080p');
	});
});
