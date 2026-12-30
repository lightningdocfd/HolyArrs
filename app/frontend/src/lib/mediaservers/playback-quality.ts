// How a play's picture is written, the same in the headline and in Details.

export type PlayQuality = { source_resolution?: string; output_height?: number; video_decision?: string; audio_decision?: string };

/** Whether the video is sent as it is in the file. */
function videoCopied(d: PlayQuality | undefined): boolean {
	return ['copy', 'directplay', 'directstream'].includes(d?.video_decision?.toLowerCase() ?? '');
}

/** Whether only the sound is re-encoded. */
export function audioOnly(d: PlayQuality | undefined): boolean {
	return videoCopied(d) && d?.audio_decision?.toLowerCase() === 'transcode';
}

/** The file's resolution: "1080p" (Plex may leave out the p), "4K", "SD". */
function fileResolution(d: PlayQuality | undefined): string {
	const res = d?.source_resolution ?? '';
	return /^\d+p?$/i.test(res) ? parseInt(res) + 'p' : res.toUpperCase();
}

/** "1080p → 720p", or just the file's resolution when the video is copied or sent at the same size. */
export function qualityLine(d: PlayQuality | undefined): string {
	const file = fileResolution(d);
	const sent = d?.output_height ? d.output_height + 'p' : '';
	if (file && (videoCopied(d) || sent === (file === '4K' ? '2160p' : file))) return file;
	return [file, sent].filter(Boolean).join(' → ');
}
