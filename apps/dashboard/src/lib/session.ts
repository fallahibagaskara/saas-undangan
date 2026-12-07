// Sesi dashboard — sumber kebenaran adalah cookie `__Host-` di server.
// Store ini hanya menyimpan hasil GET /v1/me (profil), bukan token.
// Route terproteksi ditegakkan server per panggilan API; guard UI di sini
// hanya menyembunyikan halaman — server yang memutuskan.

import { writable, get } from 'svelte/store';
import { api, ApiError } from './api';
import type { UserDTO } from './types';

export type SessionState = 'loading' | 'authed' | 'guest';

export const user = writable<UserDTO | null>(null);
export const sessionState = writable<SessionState>('loading');

let loadPromise: Promise<UserDTO | null> | null = null;

/** Muat sesi sekali; panggilan berikutnya memakai hasil yang sama. */
export function loadSession(force = false): Promise<UserDTO | null> {
	if (!force && loadPromise) return loadPromise;
	loadPromise = api
		.me()
		.then((u) => {
			user.set(u);
			sessionState.set('authed');
			return u;
		})
		.catch((e) => {
			if (e instanceof ApiError && e.status === 401) {
				user.set(null);
				sessionState.set('guest');
				return null;
			}
			// Gangguan jaringan/server (bukan 401): perlakukan sebagai guest —
			// guard mengalihkan ke /masuk (graceful degradation, bukan
			// logout beneran); sesi dicek ulang saat login/navigasi berikut.
			sessionState.set('guest');
			user.set(null);
			return null;
		});
	return loadPromise;
}

export function isAuthed(): boolean {
	return get(sessionState) === 'authed' && get(user) !== null;
}

export async function logout(): Promise<void> {
	try {
		await api.logout();
	} catch {
		// Cookie mungkin sudah kedaluwarsa — tetap bersihkan state lokal.
	}
	user.set(null);
	sessionState.set('guest');
	loadPromise = null;
}
