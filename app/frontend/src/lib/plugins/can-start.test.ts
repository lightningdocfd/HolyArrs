import { describe, it, expect } from 'vitest';
import { canStart } from './view.ts';
// Start for an off plugin (#1473): retries after it stopped on its own; other reasons stay blocked.
const p = (r?: string) => ({ disabled_reason: r }) as any;
describe('canStart', () => {
	it.each([
		[undefined, true], ['', true], ['stopped by the owner', true], ['signed out by the owner', true],
		['stopped on its own', true], ['stopped on its own (exit status 1)', true], ['stopped on its own (signal: killed)', true],
		['plugin resources refused: 4 CPUs is more than this server has (2)', true],
		['stopped on its own and more', false], ['Stopped on its own', false], ['needs a folder', false],
		['cached blocklist: bad', false], ['no file lock (Landlock)', false], ['no net lock (seccomp user-notify)', false],
	])('%s -> %s', (r, want) => expect(canStart(p(r), null)).toBe(want));
	it('locks allowed', () => {
		expect(canStart(p('x (Landlock)'), { allow_no_file_lock: true } as any)).toBe(true);
		expect(canStart(p('x (seccomp user-notify)'), { allow_no_net_lock: true } as any)).toBe(true);
	});
});
