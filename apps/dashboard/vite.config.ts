import { defineConfig } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';

// Dashboard SPA — Vite + Svelte 5 (bukan SvelteKit).
// Satu origin dengan API Go di produksi (Caddy: /v1/* -> Go, sisanya -> SPA).
// Di dev, Vite mem-proxy /v1/*, /media/*, dan /i/* ke API lokal agar cookie
// sesi mengalir sama seperti di produksi (tanpa CORS, tanpa token di
// localStorage) dan pratinjau/tautan publik undangan ikut tersaji.
// API dev default: http://127.0.0.1:18080 (lihat services/api .env HTTP_ADDR).
const API_TARGET = process.env.VITE_API_TARGET ?? 'http://127.0.0.1:18080';

export default defineConfig({
	plugins: [svelte()],
	server: {
		port: 5173,
		proxy: {
			'/v1': { target: API_TARGET, changeOrigin: true },
			'/media': { target: API_TARGET, changeOrigin: true },
			'/i/': { target: API_TARGET, changeOrigin: true },
			'/openapi.json': { target: API_TARGET, changeOrigin: true }
		}
	},
	preview: {
		port: 4173,
		proxy: {
			'/v1': { target: API_TARGET, changeOrigin: true },
			'/media': { target: API_TARGET, changeOrigin: true },
			'/i/': { target: API_TARGET, changeOrigin: true }
		}
	}
});
