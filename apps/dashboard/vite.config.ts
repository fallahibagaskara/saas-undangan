import { defineConfig, type ProxyOptions } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';

// Dashboard SPA — Vite + Svelte 5 (bukan SvelteKit).
// Satu origin dengan API Go di produksi (Caddy: /v1/* -> Go, sisanya -> SPA).
// Di dev, Vite mem-proxy /v1/*, /media/*, dan /i/* ke API lokal agar cookie
// sesi mengalir sama seperti di produksi (tanpa CORS, tanpa token di
// localStorage) dan pratinjau/tautan publik undangan ikut tersaji.
// API dev default: http://127.0.0.1:18080 (lihat services/api .env HTTP_ADDR).
const API_TARGET = process.env.VITE_API_TARGET ?? 'http://127.0.0.1:18080';

// API mewajibkan header Origin se-host dengan Host untuk setiap mutasi
// (middleware originCheck). changeOrigin mengganti Host ke target API,
// tapi Origin dari browser tetap menunjuk origin dev (mis.
// http://localhost:5173), sehingga mutasi lewat proxy ditolak 403
// "origin tidak diizinkan". Hook proxyReq di bawah menyelaraskan Origin
// ke target API agar se-host dengan Host, meniru kondisi produksi yang
// memang satu origin. Ini hanya konfigurasi proxy dev/preview —
// perilaku API dan produksi tidak berubah.
function apiProxy(): ProxyOptions {
	return {
		target: API_TARGET,
		changeOrigin: true,
		configure: (proxy) => {
			proxy.on('proxyReq', (proxyReq) => {
				proxyReq.setHeader('origin', API_TARGET);
			});
		}
	};
}

export default defineConfig({
	plugins: [svelte()],
	server: {
		port: 5173,
		// Tunnel publik sesekali (mis. Cloudflare Quick Tunnel untuk
		// peninjauan jarak jauh): host *.trycloudflare.com berubah tiap
		// sesi, jadi diizinkan sebagai wildcard domain, bukan satu host.
		allowedHosts: ['.trycloudflare.com'],
		proxy: {
			'/v1': apiProxy(),
			'/media': apiProxy(),
			'/i/': apiProxy(),
			'/openapi.json': apiProxy()
		}
	},
	preview: {
		port: 4173,
		allowedHosts: ['.trycloudflare.com'],
		proxy: {
			'/v1': apiProxy(),
			'/media': apiProxy(),
			'/i/': apiProxy(),
			'/openapi.json': apiProxy()
		}
	}
});
