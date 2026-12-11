// Router History API internal dashboard — pengganti svelte-spa-router yang
// hash-based. URL bersih: rute dibaca dari location.pathname, navigasi via
// history.pushState, tombol back/forward ditangani lewat popstate. Refresh /
// deep-link ke rute mana pun aman karena server (Vite dev/preview dan Caddy
// di produksi) menyajikan index.html sebagai fallback SPA — KECUALI awalan
// /healthz, /readyz, /v1/*, /media/*, /i/* yang selalu diproksi ke API Go lebih dulu.
//
// Permukaan API sengaja meniru svelte-spa-router (store `location` &
// `querystring`, fungsi `push`/`replace`, action `link`, helper `wrap`)
// agar halaman-halaman tidak berubah logika — hanya sumber impornya.
//
// Kompatibilitas tautan lama: URL hash lama (/#/acara) yang masih terbuka
// di tab pengguna dialihkan sekali ke padanan path-nya saat router dimuat.

import { writable, derived } from 'svelte/store';
import type { Component } from 'svelte';

/** Rute terbungkus: komponen pembungkus + props tetap (cth. ShellPage). */
export interface WrappedRoute {
	// eslint-disable-next-line @typescript-eslint/no-explicit-any
	component: Component<any>;
	props?: Record<string, unknown>;
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any
export type RouteDef = Component<any> | WrappedRoute;

/** Menandai definisi rute sebagai terbungkus (paritas wrap svelte-spa-router). */
export function wrap(def: WrappedRoute): WrappedRoute {
	return def;
}

interface LocationState {
	path: string;
	search: string;
}

function readLocation(): LocationState {
	return {
		path: window.location.pathname || '/',
		search: window.location.search.replace(/^\?/, '')
	};
}

// Alihkan URL hash lama ke path bersih (sekali, tanpa entri riwayat baru).
if (window.location.hash.startsWith('#/')) {
	window.history.replaceState(null, '', window.location.hash.slice(1));
}

const state = writable<LocationState>(readLocation());

/** Pathname saat ini (tanpa query string), reaktif. */
export const location = derived(state, ($s) => $s.path);

/** Query string saat ini tanpa tanda '?' (string kosong bila tidak ada). */
export const querystring = derived(state, ($s) => $s.search);

function syncFromHistory() {
	state.set(readLocation());
}

window.addEventListener('popstate', syncFromHistory);

/** Navigasi ke path baru (boleh memuat query string) tanpa muat ulang. */
export function push(path: string): void {
	if (path !== window.location.pathname + window.location.search) {
		window.history.pushState(null, '', path);
	}
	syncFromHistory();
}

/** Seperti push(), tapi mengganti entri riwayat saat ini. */
export function replace(path: string): void {
	window.history.replaceState(null, '', path);
	syncFromHistory();
}

/**
 * Action untuk <a use:link>: klik kiri biasa pada tautan internal dicegat
 * dan diubah menjadi navigasi pushState (tanpa muat ulang halaman).
 * Klik dengan pengubah (ctrl/cmd/shift/alt — buka tab baru dsb.), tautan
 * bertarget selain _self, dan tautan non-internal dibiarkan ke perilaku
 * bawaan browser.
 */
export function link(node: HTMLAnchorElement) {
	function onClick(event: MouseEvent) {
		if (event.defaultPrevented || event.button !== 0) return;
		if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
		if (node.target && node.target !== '_self') return;
		const href = node.getAttribute('href');
		if (!href || !href.startsWith('/')) return;
		event.preventDefault();
		push(href);
	}
	node.addEventListener('click', onClick);
	return {
		destroy() {
			node.removeEventListener('click', onClick);
		}
	};
}
