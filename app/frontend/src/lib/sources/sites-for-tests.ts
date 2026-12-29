// The site list as the server sends it, for tests: the sample cards and UNIT3D.
import { readdirSync, readFileSync } from 'node:fs';
import type { BuiltInSite, SiteAnswer } from './site-list.svelte.ts';

const dir = new URL('../../../../backend/internal/sources/testdata/cards/', import.meta.url);

type Card = { id: string; name: string; about: string; languages: string[]; kinds: string[]; private: boolean; addresses: string[]; sign_in: { type: BuiltInSite['sign_in']; user?: string }; pacing: { gap_ms: number; per_hour: number; timeout_ms: number } };

export function shippedSites(): SiteAnswer {
	const cards: Card[] = readdirSync(dir).map((f) => JSON.parse(readFileSync(new URL(f, dir), 'utf8')));
	const unit3d: BuiltInSite = { id: 'unit3d', name: 'UNIT3D', url: '', private: true, sign_in: 'key', kinds: ['movie', 'tv'], gap_ms: 2500, per_hour: 100, timeout_ms: 30000 };
	const sites = [unit3d, ...cards.map((c) => ({ id: c.id, name: c.name, url: c.addresses[0], private: c.private, sign_in: c.sign_in.type, user: c.sign_in.user, kinds: c.kinds, ...c.pacing }))];
	return {
		sites: sites.sort((a, b) => a.name.toLowerCase().localeCompare(b.name.toLowerCase())),
		facts: Object.fromEntries(cards.map((c) => [c.id, { about: c.about, languages: c.languages }]))
	};
}
