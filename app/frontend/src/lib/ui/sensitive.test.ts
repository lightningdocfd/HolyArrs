import { describe, expect, it } from 'vitest';
import { needsConfirm, outsideWay, signInFirst } from './sensitive.ts';

describe('needsConfirm', () => {
	it('asks before a password change or a link without a recent local sign-in', () => {
		expect(needsConfirm('password', { localRecent: false, via: 'session' })).toBe(true);
		expect(needsConfirm('link', { localRecent: false, via: 'session' })).toBe(true);
	});
	it('goes straight on after a recent local sign-in', () => {
		expect(needsConfirm('password', { localRecent: true, via: 'session' })).toBe(false);
		expect(needsConfirm('link', { localRecent: true, via: 'session' })).toBe(false);
	});
	it('has nothing to confirm for a first password', () => {
		expect(needsConfirm('password', { localRecent: false, via: 'session', hasPassword: false })).toBe(false);
		expect(needsConfirm('link', { localRecent: false, via: 'session', hasPassword: false })).toBe(true);
	});
	it('asks before two-factor changes without a recent local sign-in', () => {
		expect(needsConfirm('two-factor', { localRecent: false, via: 'session' })).toBe(true);
		expect(needsConfirm('two-factor', { localRecent: true, via: 'session' })).toBe(false);
		expect(needsConfirm('two-factor', { localRecent: false, via: 'local_network' })).toBe(true);
	});
	it('lets an administrator who must enroll set up two-factor straight away', () => {
		expect(needsConfirm('two-factor', { localRecent: false, via: 'session', mustTwoFactor: true })).toBe(false);
	});
	it('sends a visit that skipped sign-in to the sign-in page and back', () => {
		expect(signInFirst({ via: 'local_network' }, '/settings/sign-in')).toBe('/login?next=%2Fsettings%2Fsign-in');
		expect(signInFirst({ via: 'local_network' }, '/settings/users?tab=a&b=1')).toBe('/login?next=%2Fsettings%2Fusers%3Ftab%3Da%26b%3D1');
		expect(signInFirst({ via: 'session' }, '/settings/sign-in')).toBe('');
	});
});

describe('outsideWay', () => {
	it('names the way a person with no password signs in again with', () => {
		expect(outsideWay({ via: 'session', hasPassword: false, authMethod: 'plex' })).toBe('Plex');
		expect(outsideWay({ via: 'session', hasPassword: false, authMethod: 'jellyfin' })).toBe('Jellyfin');
		expect(outsideWay({ via: 'session', hasPassword: false, authMethod: 'emby' })).toBe('Emby');
		expect(outsideWay({ via: 'session', hasPassword: false, authMethod: 'silo' })).toBe('Silo');
		expect(outsideWay({ via: 'session', hasPassword: false, authMethod: 'oidc' })).toBe('single sign-on');
	});
	it('keeps the password box for everyone else', () => {
		expect(outsideWay({ via: 'session', hasPassword: true, authMethod: 'plex' })).toBe('');
		expect(outsideWay({ via: 'session', authMethod: 'plex' })).toBe('');
		expect(outsideWay({ via: 'session', hasPassword: false, authMethod: 'forward_auth' })).toBe('');
		expect(outsideWay({ via: 'local_network', hasPassword: false, authMethod: 'plex' })).toBe('');
	});
});

