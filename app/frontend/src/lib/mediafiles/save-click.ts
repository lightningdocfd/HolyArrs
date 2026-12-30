import { t } from '#lib/core/i18n/i18n.svelte.ts';
import { toasts } from '#lib/core/toasts.svelte.ts';

/** How long the question may take, such as for a drive that has to wake up. After that the browser gets the link as it always did. */
const ASK_WAIT = 10_000;
const asking = new Set<string>();

/** Why the file can't be sent, or '' when it can or when the answer isn't HolyArrs's own (then the browser finds out, so a save that works is never held back). */
async function refusal(href: string): Promise<'' | 'missing' | 'failed' | 'silent'> {
	const stop = new AbortController();
	const timer = setTimeout(() => stop.abort(), ASK_WAIT);
	try {
		const res = await fetch(href, { method: 'HEAD', credentials: 'same-origin', cache: 'no-store', signal: stop.signal });
		const type = res.headers.get('Content-Type') ?? '';
		// HolyArrs says no in JSON. Its 404 is a file that is gone or can't be read; it says no more.
		if (!res.ok && type.includes('json')) return res.status === 404 ? 'missing' : 'failed';
		// A sign-in page in front would be saved as if it were the file.
		if (res.status === 401 || (res.ok && type.includes('html'))) return 'failed';
		// Something in front that can't reach HolyArrs. Any other answer only dislikes the question (HEAD).
		return res.status === 404 || res.status >= 502 ? 'silent' : '';
	} catch {
		return stop.signal.aborted ? '' : 'silent';
	} finally {
		clearTimeout(timer);
	}
}

/** A click on a Save to device link: asks whether the file can be sent before the browser starts, so a save that can't happen says so in the app instead of leaving a failed download. */
export async function saveClick(e: MouseEvent): Promise<void> {
	// Opening in a new tab and "save link as" stay the browser's own.
	if (e.defaultPrevented || e.button !== 0 || e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return;
	const href = (e.currentTarget as HTMLAnchorElement).getAttribute('href');
	if (!href) return;
	e.preventDefault();
	// A second press while the first is still asking would save the file twice.
	if (asking.has(href)) return;
	asking.add(href);
	const why = await refusal(href);
	asking.delete(href);
	if (why === 'missing') toasts.push(t('mediafiles.save.missing'), 'fail', {});
	else if (why) toasts.push(t('mediafiles.save.failed'), 'fail', why === 'silent' ? { body: t('core.api.notAnswering') } : {});
	else {
		const link = document.createElement('a');
		link.href = href;
		link.download = '';
		link.click();
	}
}
