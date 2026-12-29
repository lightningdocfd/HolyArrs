// The built-in sites, as the server lists them now. The add form, the pickers and Add-ons share this one copy.
import { api } from '../core/api.ts';
import { live } from '../core/live.svelte.ts';

export interface BuiltInSite {
	id: string;
	name: string;
	url: string;
	private: boolean;
	// sign_in is what the site asks for; password is a user name and a password, or a cookie.
	sign_in: 'none' | 'key' | 'cookie' | 'password';
	// user is what the site calls the user id it asks beside the key.
	user?: string;
	// uses is the type a named site is read as; key_name and key_where are its own words for the key.
	uses?: 'torznab' | 'newznab' | 'unit3d' | 'rss' | 'avistaz';
	key_name?: string;
	key_where?: string;
	// second_name is what the site calls the secret it asks beside a password.
	second_name?: string;
	kinds: string[];
	gap_ms: number;
	per_hour: number;
	timeout_ms: number;
}
// experimental: nobody has tried the site with an account yet.
export type SiteFacts = { about: string; languages: string[]; experimental?: boolean };
export type SiteCheck = { ok: boolean; code: number; at: string };
export type SiteAnswer = { sites: BuiltInSite[]; facts?: Record<string, SiteFacts>; status?: Record<string, SiteCheck> | null };

// sites is null until the list is read once.
export const siteList = $state<{ sites: BuiltInSite[] | null; facts: Record<string, SiteFacts>; checks: Record<string, SiteCheck> }>({ sites: null, facts: {}, checks: {} });

export function takeSites(a: SiteAnswer): void {
	siteList.sites = a.sites;
	siteList.facts = a.facts ?? {};
	siteList.checks = a.status ?? {};
}

// loadSites reads the list. The server answers with what it has and looks for newer sites by itself;
// refresh makes it look first. A failed read keeps the list already here and throws.
export async function loadSites(refresh = false): Promise<void> {
	takeSites(await api.get<SiteAnswer>(refresh ? '/sources/sites?refresh=1' : '/sources/sites'));
}

// followSites reads the list again when the server found a newer one, until the returned function is called.
export const followSites = () => live.on('source_sites', () => void loadSites().catch(() => {}));
