// Turnstile (backlog B-2) — pemuat skrip widget Cloudflare.
//
// Site key bersifat PUBLIK dan ditanam saat build lewat
// VITE_TURNSTILE_SITE_KEY (pasangannya di server: TURNSTILE_SITE_KEY +
// TURNSTILE_SECRET_KEY). Kosong = widget tidak dirender dan form tetap
// jalan tanpa token — hanya sah untuk development lokal, karena server
// production menolak start tanpa kunci dan menolak OTP/register tanpa
// token yang lolos verifikasi server-side.
//
// Token Turnstile SEKALI PAKAI: setelah submit (sukses maupun gagal)
// widget wajib di-reset agar token baru diterbitkan untuk percobaan
// berikutnya — lihat TurnstileWidget.svelte.

export const TURNSTILE_SITE_KEY: string =
	(import.meta.env.VITE_TURNSTILE_SITE_KEY as string | undefined)?.trim() ?? '';

export const turnstileEnabled = TURNSTILE_SITE_KEY !== '';

interface TurnstileRenderOptions {
	sitekey: string;
	action?: string;
	language?: string;
	theme?: 'auto' | 'light' | 'dark';
	callback?: (token: string) => void;
	'expired-callback'?: () => void;
	'error-callback'?: () => void;
	'timeout-callback'?: () => void;
}

interface TurnstileAPI {
	render: (container: HTMLElement, options: TurnstileRenderOptions) => string;
	reset: (widgetId?: string) => void;
	remove: (widgetId?: string) => void;
}

declare global {
	interface Window {
		turnstile?: TurnstileAPI;
	}
}

let scriptPromise: Promise<TurnstileAPI> | null = null;

// loadTurnstile memuat api.js Cloudflare sekali (render eksplisit:
// widget dirender manual oleh komponen, bukan otomatis dari class).
export function loadTurnstile(): Promise<TurnstileAPI> {
	if (window.turnstile) return Promise.resolve(window.turnstile);
	if (scriptPromise) return scriptPromise;
	scriptPromise = new Promise<TurnstileAPI>((resolve, reject) => {
		const script = document.createElement('script');
		script.src = 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit';
		script.async = true;
		script.defer = true;
		script.onload = () => {
			if (window.turnstile) resolve(window.turnstile);
			else reject(new Error('Turnstile tidak tersedia'));
		};
		script.onerror = () => {
			scriptPromise = null;
			reject(new Error('Gagal memuat pemeriksaan keamanan'));
		};
		document.head.appendChild(script);
	});
	return scriptPromise;
}
