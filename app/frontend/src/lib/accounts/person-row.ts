import type { Perm, Role } from '#lib/core/session.svelte.ts';

/** A person as Settings > Users lists them. */
export interface User {
	id: number;
	name: string;
	role: Role;
	state: 'active' | 'disabled' | 'locked';
	perms: Perm[];
	two_factor: boolean;
	password: boolean;
	links: { provider: string; name: string }[];
	sso_links?: { kind: 'oidc' | 'forward_auth'; issuer: string; name: string }[];
	created_at: string;
	avatar?: string | null;
	last_seen_at?: string;
	max_rating?: string;
	email?: string;
	rating_country?: string;
	off_reason?: string;
	hidden_parts?: string[];
	personal_view?: boolean;
}

/** What a new admin or member may do before anyone changes it. */
export const defaults: Record<'admin' | 'member', Perm[]> = {
	admin: ['ask', 'ask_four_k', 'auto_approve', 'auto_approve_shows', 'approve', 'manage_library'],
	member: ['ask']
};

/** The host of a sign-in issuer, for the person's line. */
export const issuerHost = (u: string) => {
	try {
		return new URL(u).host;
	} catch {
		return u;
	}
};
